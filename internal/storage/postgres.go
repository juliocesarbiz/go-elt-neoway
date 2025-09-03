package storage

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/example/go-etl-agnostic/internal/logx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed sql/postgres/*.sql
var pgsql embed.FS

type PostgresStore struct{ pool *pgxpool.Pool }

// Register the postgres driver at init time so factory stays agnostic
func init() {
	RegisterDriver("postgres", func(ctx context.Context, dsn string) (Store, error) {
		return NewPostgres(ctx, dsn)
	})
}

func NewPostgres(ctx context.Context, url string) (*PostgresStore, error) {
	logx.Infof("postgres: conectando em %s", logx.MaskDSN(url))
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		return nil, err
	}
	logx.Infof("postgres: ping ok")
	return &PostgresStore{pool: pool}, nil
}

func (s *PostgresStore) EnsureSchema(ctx context.Context) error {
	files := []string{"sql/postgres/001_schema.sql"}
	for _, f := range files {
		logx.Infof("migrate: executando %s", f)
		b, err := pgsql.ReadFile(f)
		if err != nil {
			return err
		}
		if _, err := s.pool.Exec(ctx, string(b)); err != nil {
			logx.Errorf("migrate: erro em %s: %v", f, err)
			return fmt.Errorf("ddl %s: %w", f, err)
		}
	}
	logx.Infof("migrate: concluído")
	return nil
}

func (s *PostgresStore) OpenBronzeBatch(ctx context.Context, source string) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx, `INSERT INTO bronze.batches(file_name,status) VALUES($1,'open') RETURNING batch_id`, source).Scan(&id)
	return id, err
}
func (s *PostgresStore) CloseBronzeBatch(ctx context.Context, batchID string) error {
	_, err := s.pool.Exec(ctx, `UPDATE bronze.batches SET status='closed', closed_at=now() WHERE batch_id=$1`, batchID)
	return err
}

func (s *PostgresStore) InsertBronze(ctx context.Context, records []BronzeRecord) (int64, error) {
	if len(records) == 0 {
		return 0, nil
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return 0, err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback(ctx)
		}
	}()
	n, err := tx.CopyFrom(ctx, pgx.Identifier{"bronze", "records"},
		[]string{"batch_id", "seq_no", "raw_line"},
		pgx.CopyFromSlice(len(records), func(i int) ([]any, error) {
			r := records[i]
			return []any{r.BatchID, r.SeqNo, r.RawLine}, nil
		}))
	if err != nil {
		return 0, err
	}
	if err = tx.Commit(ctx); err != nil {
		return 0, err
	}
	return n, nil
}

func (s *PostgresStore) FindClosedBronzeBatches(ctx context.Context, limit int) ([]string, error) {
	rows, err := s.pool.Query(ctx, `
SELECT b.batch_id 
FROM bronze.batches b
LEFT JOIN silver.batches s ON s.bronze_batch_id=b.batch_id
WHERE b.status='closed' AND s.bronze_batch_id IS NULL
ORDER BY b.closed_at ASC NULLS LAST
LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *PostgresStore) StreamBronze(ctx context.Context, batchID string, fn func(seq int64, raw string) error) error {
	rows, err := s.pool.Query(ctx, `SELECT seq_no, raw_line FROM bronze.records WHERE batch_id=$1 ORDER BY seq_no ASC`, batchID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var seq int64
		var raw string
		if err := rows.Scan(&seq, &raw); err != nil {
			return err
		}
		if err := fn(seq, raw); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (s *PostgresStore) OpenSilverBatch(ctx context.Context, bronzeBatchID string) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx, `INSERT INTO silver.batches(silver_batch_id, bronze_batch_id,status) VALUES('s_'||$1,$1,'open') RETURNING silver_batch_id`, bronzeBatchID).Scan(&id)
	return id, err
}
func (s *PostgresStore) CloseSilverBatch(ctx context.Context, silverBatchID string) error {
	_, err := s.pool.Exec(ctx, `UPDATE silver.batches SET status='closed', closed_at=now() WHERE silver_batch_id=$1`, silverBatchID)
	return err
}

func (s *PostgresStore) InsertSilver(ctx context.Context, recs []SilverRecord) (int64, error) {
	if len(recs) == 0 {
		return 0, nil
	}

	const batchSize = 1000
	var totalInserted int64

	for start := 0; start < len(recs); start += batchSize {
		end := start + batchSize
		if end > len(recs) {
			end = len(recs)
		}
		batch := recs[start:end]

		query := `INSERT INTO silver.records (emitente, documento, contrato, categoria, qtdnota, fatura, valor, data_compra, data_pagamento) VALUES `
		args := []interface{}{}
		placeholders := []string{}
		argPos := 1

		for _, r := range batch {
			placeholders = append(placeholders, fmt.Sprintf("($%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d)",
				argPos, argPos+1, argPos+2, argPos+3, argPos+4, argPos+5, argPos+6, argPos+7, argPos+8))
			argPos += 9
			args = append(args, r.Emitente, r.Documento, r.Contrato, r.Categoria, r.QtdNota, r.Fatura, r.Valor, r.DataCompra, r.DataPagamento)
		}

		query += strings.Join(placeholders, ",")
		query += " ON CONFLICT DO NOTHING"

		cmdTag, err := s.pool.Exec(ctx, query, args...)
		if err != nil {
			return totalInserted, err
		}

		// cmdTag.RowsAffected() retorna int64
		totalInserted += cmdTag.RowsAffected()
	}

	return totalInserted, nil
}

func (s *PostgresStore) InsertSilverSnapshot(ctx context.Context, recs []SilverRecord) (int64, error) {
	if len(recs) == 0 {
		return 0, nil
	}

	const batchSize = 1000
	var totalInserted int64

	for start := 0; start < len(recs); start += batchSize {
		end := start + batchSize
		if end > len(recs) {
			end = len(recs)
		}
		batch := recs[start:end]

		query := `INSERT INTO silver.records_snapshot (silver_batch_id, seq_no, emitente, documento, contrato, categoria, qtdnota, fatura, valor, data_compra, data_pagamento) VALUES `
		args := []interface{}{}
		placeholders := []string{}
		argPos := 1

		for _, r := range batch {
			placeholders = append(placeholders, fmt.Sprintf("($%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d)",
				argPos, argPos+1, argPos+2, argPos+3, argPos+4, argPos+5, argPos+6, argPos+7, argPos+8, argPos+9, argPos+10))
			argPos += 11
			args = append(args, r.SilverBatchID, r.SeqNo, r.Emitente, r.Documento, r.Contrato, r.Categoria, r.QtdNota, r.Fatura, r.Valor, r.DataCompra, r.DataPagamento)
		}

		query += strings.Join(placeholders, ",")
		query += " ON CONFLICT DO NOTHING"

		cmdTag, err := s.pool.Exec(ctx, query, args...)
		if err != nil {
			return totalInserted, err
		}

		totalInserted += cmdTag.RowsAffected()
	}

	return totalInserted, nil
}

func (s *PostgresStore) OpenGoldPublish(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS gold_published(silver_batch_id TEXT PRIMARY KEY, published_at TIMESTAMPTZ NOT NULL DEFAULT now())`)
	return err
}

func (s *PostgresStore) PublishFromSilver(ctx context.Context, silverBatchID string, snapshot bool) error {
	if snapshot {
		_, err := s.pool.Exec(ctx, `
WITH v AS (SELECT COALESCE(MAX(version),0)+1 AS version FROM gold.snapshots)
INSERT INTO gold.snapshots(version, business_key, data)
SELECT v.version,
       CONCAT_WS('|', COALESCE(emitente,''), COALESCE(documento,''), COALESCE(contrato,'')) AS business_key,
       to_jsonb(r.*) - 'silver_batch_id' - 'seq_no' AS data
FROM silver.records_snapshot r, v
WHERE r.silver_batch_id=$1
`, silverBatchID)
		return err
	}
	_, err := s.pool.Exec(ctx, `
INSERT INTO gold.records(business_key, data, version)
SELECT
	CONCAT_WS('|', COALESCE(emitente,''), COALESCE(documento,''), COALESCE(contrato,'')) AS business_key,
	to_jsonb(r.*) - 'silver_batch_id' - 'seq_no' AS data,
	1
FROM silver.records_snapshot r WHERE r.silver_batch_id=$1
ON CONFLICT (business_key) DO UPDATE SET data=EXCLUDED.data, version=gold.records.version+1, updated_at=now()
`, silverBatchID)
	return err
}

func (s *PostgresStore) MarkPublished(ctx context.Context, silverBatchID string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO gold_published(silver_batch_id) VALUES($1) ON CONFLICT DO NOTHING`, silverBatchID)
	return err
}

func (s *PostgresStore) FindUnpublishedSilver(ctx context.Context, limit int) ([]string, error) {
	rows, err := s.pool.Query(ctx, `
SELECT s.silver_batch_id FROM silver.batches s
LEFT JOIN gold_published gp ON gp.silver_batch_id=s.silver_batch_id
WHERE s.status='closed' AND gp.silver_batch_id IS NULL
ORDER BY s.closed_at ASC NULLS LAST
LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *PostgresStore) ToDLQ(ctx context.Context, stage string, batchID string, seqNo int64, payload string, errMsg string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO dlq.records(stage,batch_id,seq_no,payload,error) VALUES($1,$2,$3,$4,$5)`, stage, batchID, seqNo, payload, errMsg)
	return err
}

func (s *PostgresStore) CancelOpenSilverBatches(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `UPDATE silver.batches SET status='cancelled', closed_at=now() WHERE status='open'`)
	return err
}

func toJSON(v any) []byte { b, _ := json.Marshal(v); return b }
