//go:build integration
// +build integration

package storage

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

// helpers compartilhados para os testes de integração
func strPtr(s string) *string                   { return &s }
func int64Ptr(n int64) *int64                   { return &n }
func timePtr(t time.Time) *time.Time            { return &t }
func decPtr(d decimal.Decimal) *decimal.Decimal { return &d }
// helper genérico
func ptr[T any](v T) *T { return &v }

func contains(ss []string, s string) bool {
	for _, v := range ss {
		if v == s {
			return true
		}
	}
	return false
}

func newStoreForTest(t *testing.T) (*PostgresStore, context.Context) {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL to run integration tests")
	}
	ctx := context.Background()
	s, err := NewPostgres(ctx, url)
	if err != nil {
		t.Fatalf("NewPostgres: %v", err)
	}
	if err := s.EnsureSchema(ctx); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}
	// Garante existência de gold_published para consultas de FindUnpublishedSilver
	if err := s.OpenGoldPublish(ctx); err != nil {
		t.Fatalf("OpenGoldPublish (setup): %v", err)
	}
	return s, ctx
}

// Exercita Bronze -> Stream -> Silver Snapshot -> Gold (records)
func TestPostgres_Integration_BronzeToGold(t *testing.T) {
	s, ctx := newStoreForTest(t)
	defer s.pool.Close()

	// Bronze: open, insert, stream, close
	bronzeID, err := s.OpenBronzeBatch(ctx, "integration-test-source")
	if err != nil {
		t.Fatalf("OpenBronzeBatch: %v", err)
	}

	recs := []BronzeRecord{
		{BatchID: bronzeID, SeqNo: 1, RawLine: "line-1"},
		{BatchID: bronzeID, SeqNo: 2, RawLine: "line-2"},
		{BatchID: bronzeID, SeqNo: 3, RawLine: "line-3"},
	}
	if n, err := s.InsertBronze(ctx, recs); err != nil {
		t.Fatalf("InsertBronze: %v", err)
	} else if n != int64(len(recs)) {
		t.Fatalf("InsertBronze: got %d want %d", n, len(recs))
	}

	var streamed []string
	if err := s.StreamBronze(ctx, bronzeID, func(seq int64, raw string) error {
		streamed = append(streamed, raw)
		return nil
	}); err != nil {
		t.Fatalf("StreamBronze: %v", err)
	}
	if len(streamed) != 3 || streamed[0] != "line-1" || streamed[2] != "line-3" {
		t.Fatalf("StreamBronze unexpected rows: %+v", streamed)
	}
	if err := s.CloseBronzeBatch(ctx, bronzeID); err != nil {
		t.Fatalf("CloseBronzeBatch: %v", err)
	}

	// Silver: open batch, insert snapshot, publish to gold
	silverID, err := s.OpenSilverBatch(ctx, bronzeID)
	if err != nil {
		t.Fatalf("OpenSilverBatch: %v", err)
	}

	// Useful values
	emitente := "ACME SA"
	documento := "DOC-1"
	contrato := "CTR-1"
	fatura := "FAT-1"
	dv := decimal.NewFromFloat(123.45)
	ac := time.Now().AddDate(0, 0, -1).UTC()
	ap := time.Now().UTC()

	snap := []SilverRecord{
		{
			SilverBatchID: silverID,
			SeqNo:         1,
			Emitente:      emitente,
			Documento:     ptr(documento),
			Contrato:      ptr(contrato),
			Categoria:     ptr("ENERGIA"),
			QtdNota:       ptr(int64(1)),
			Fatura:        ptr(fatura),
			Valor:         &dv,
			DataCompra:    &ac,
			DataPagamento: &ap,
		},
	}
	if n, err := s.InsertSilverSnapshot(ctx, snap); err != nil {
		t.Fatalf("InsertSilverSnapshot: %v", err)
	} else if n != 1 {
		t.Fatalf("InsertSilverSnapshot: got %d want 1", n)
	}

	if err := s.PublishFromSilver(ctx, silverID, false /* snapshot=false => gold.records */); err != nil {
		t.Fatalf("PublishFromSilver: %v", err)
	}

	// Validate in gold.records
	var gotEmitente string
	bk := emitente + "|" + documento + "|" + contrato
	if err := s.pool.QueryRow(ctx, `SELECT data->>'emitente' FROM gold.records WHERE business_key=$1`, bk).Scan(&gotEmitente); err != nil {
		t.Fatalf("query gold.records: %v", err)
	}
	if gotEmitente != emitente {
		t.Fatalf("gold.records: emitente got %q want %q", gotEmitente, emitente)
	}

	// Cleanup best-effort
	_, _ = s.pool.Exec(ctx, `DELETE FROM gold.records WHERE business_key=$1`, bk)
	_, _ = s.pool.Exec(ctx, `DELETE FROM silver.records_snapshot WHERE silver_batch_id=$1`, silverID)
	_, _ = s.pool.Exec(ctx, `DELETE FROM silver.records WHERE emitente=$1 AND documento=$2 AND contrato=$3 AND fatura=$4`, emitente, documento, contrato, fatura)
	_, _ = s.pool.Exec(ctx, `DELETE FROM silver.batches WHERE silver_batch_id=$1`, silverID)
	_, _ = s.pool.Exec(ctx, `DELETE FROM bronze.batches WHERE batch_id=$1`, bronzeID)
}

// Verifica o ciclo Bronze -> FindClosed -> Silver e exclusão da lista após abrir Silver
func TestIntegration_Bronze_FindClosed_Then_ExcludedAfterOpenSilver(t *testing.T) {
	s, ctx := newStoreForTest(t)
	defer s.pool.Close()

	bronzeID, err := s.OpenBronzeBatch(ctx, "findclosed-test")
	if err != nil {
		t.Fatalf("OpenBronzeBatch: %v", err)
	}
	if err := s.CloseBronzeBatch(ctx, bronzeID); err != nil {
		t.Fatalf("CloseBronzeBatch: %v", err)
	}

	ids, err := s.FindClosedBronzeBatches(ctx, 100)
	if err != nil {
		t.Fatalf("FindClosedBronzeBatches: %v", err)
	}
	if !contains(ids, bronzeID) {
		t.Fatalf("esperava bronzeID %s entre fechados: got %v", bronzeID, ids)
	}

	// Abrir um silver para este bronze remove da lista
	if _, err := s.OpenSilverBatch(ctx, bronzeID); err != nil {
		t.Fatalf("OpenSilverBatch: %v", err)
	}
	ids2, err := s.FindClosedBronzeBatches(ctx, 100)
	if err != nil {
		t.Fatalf("FindClosedBronzeBatches(2): %v", err)
	}
	if contains(ids2, bronzeID) {
		t.Fatalf("não esperava bronzeID %s entre fechados após abrir silver: %v", bronzeID, ids2)
	}

	// limpeza best-effort
	_, _ = s.pool.Exec(ctx, `DELETE FROM silver.batches WHERE bronze_batch_id=$1`, bronzeID)
	_, _ = s.pool.Exec(ctx, `DELETE FROM bronze.batches WHERE batch_id=$1`, bronzeID)
}

// Verifica publicação para gold.records, sinalização de publicado e remoção da lista de não publicados
func TestIntegration_Silver_Publish_And_MarkPublished(t *testing.T) {
	s, ctx := newStoreForTest(t)
	defer s.pool.Close()

	bronzeID, err := s.OpenBronzeBatch(ctx, "publish-test")
	if err != nil {
		t.Fatalf("OpenBronzeBatch: %v", err)
	}
	if err := s.CloseBronzeBatch(ctx, bronzeID); err != nil {
		t.Fatalf("CloseBronzeBatch: %v", err)
	}
	silverID, err := s.OpenSilverBatch(ctx, bronzeID)
	if err != nil {
		t.Fatalf("OpenSilverBatch: %v", err)
	}

	emitente := "ACME SA"
	documento := "DOC-X"
	contrato := "CTR-X"
	fatura := "FAT-X"
	cat := "ENERGIA"
	dv := decimal.NewFromFloat(50.00)
	now := time.Now().UTC()

	snap := []SilverRecord{{
		SilverBatchID: silverID,
		SeqNo:         1,
		Emitente:      emitente,
		Documento:     ptr(documento),
		Contrato:      ptr(contrato),
		Categoria:     &cat,
		QtdNota:       ptr(int64(1)),
		Fatura:        ptr(fatura),
		Valor:         &dv,
		DataCompra:    &now,
		DataPagamento: &now,
	}}
	if n, err := s.InsertSilverSnapshot(ctx, snap); err != nil || n != 1 {
		t.Fatalf("InsertSilverSnapshot: (%d,%v)", n, err)
	}
	if err := s.CloseSilverBatch(ctx, silverID); err != nil {
		t.Fatalf("CloseSilverBatch: %v", err)
	}

	unpub, err := s.FindUnpublishedSilver(ctx, 100)
	if err != nil {
		t.Fatalf("FindUnpublishedSilver: %v", err)
	}
	if !contains(unpub, silverID) {
		t.Fatalf("esperava %s em não publicados: got %v", silverID, unpub)
	}

	if err := s.PublishFromSilver(ctx, silverID, false); err != nil {
		t.Fatalf("PublishFromSilver: %v", err)
	}
	bk := emitente + "|" + documento + "|" + contrato
	var gotEmitente string
	if err := s.pool.QueryRow(ctx, `SELECT data->>'emitente' FROM gold.records WHERE business_key=$1`, bk).Scan(&gotEmitente); err != nil {
		t.Fatalf("gold.records select: %v", err)
	}
	if gotEmitente != emitente {
		t.Fatalf("gold.records emitente got %q want %q", gotEmitente, emitente)
	}

	if err := s.OpenGoldPublish(ctx); err != nil {
		t.Fatalf("OpenGoldPublish: %v", err)
	}
	if err := s.MarkPublished(ctx, silverID); err != nil {
		t.Fatalf("MarkPublished: %v", err)
	}
	unpub2, err := s.FindUnpublishedSilver(ctx, 100)
	if err != nil {
		t.Fatalf("FindUnpublishedSilver(2): %v", err)
	}
	if contains(unpub2, silverID) {
		t.Fatalf("não esperava %s em não publicados após MarkPublished: %v", silverID, unpub2)
	}

	// limpeza
	_, _ = s.pool.Exec(ctx, `DELETE FROM gold.records WHERE business_key=$1`, bk)
	_, _ = s.pool.Exec(ctx, `DELETE FROM gold_published WHERE silver_batch_id=$1`, silverID)
	_, _ = s.pool.Exec(ctx, `DELETE FROM silver.records_snapshot WHERE silver_batch_id=$1`, silverID)
	_, _ = s.pool.Exec(ctx, `DELETE FROM silver.batches WHERE silver_batch_id=$1`, silverID)
	_, _ = s.pool.Exec(ctx, `DELETE FROM bronze.batches WHERE batch_id=$1`, bronzeID)
}

// Garante conflito de PK em silver.records (ON CONFLICT DO NOTHING)
func TestIntegration_InsertSilver_OnConflict(t *testing.T) {
	s, ctx := newStoreForTest(t)
	defer s.pool.Close()

	emitente := "ACME SA"
	documento := "DOC-2"
	contrato := "CTR-2"
	fatura := "FAT-2"
	cat := "ENERGIA"
	qtd := int64(2)
	dv := decimal.NewFromFloat(10.00)
	now := time.Now().UTC()

	recs := []SilverRecord{
		{Emitente: emitente, Documento: ptr(documento), Contrato: ptr(contrato), Categoria: &cat, QtdNota: &qtd, Fatura: &fatura, Valor: &dv, DataCompra: &now, DataPagamento: &now},
		{Emitente: emitente, Documento: ptr(documento), Contrato: ptr(contrato), Categoria: &cat, QtdNota: &qtd, Fatura: &fatura, Valor: &dv, DataCompra: &now, DataPagamento: &now},
	}
	n, err := s.InsertSilver(ctx, recs)
	if err != nil {
		t.Fatalf("InsertSilver: %v", err)
	}
	if n != 1 {
		t.Fatalf("InsertSilver RowsAffected got %d want 1", n)
	}
	var cnt int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM silver.records WHERE emitente=$1 AND documento=$2 AND contrato=$3 AND fatura=$4`, emitente, documento, contrato, fatura).Scan(&cnt); err != nil {
		t.Fatalf("count silver.records: %v", err)
	}
	if cnt != 1 {
		t.Fatalf("silver.records count got %d want 1", cnt)
	}
	_, _ = s.pool.Exec(ctx, `DELETE FROM silver.records WHERE emitente=$1 AND documento=$2 AND contrato=$3 AND fatura=$4`, emitente, documento, contrato, fatura)
}

// DLQ e cancelamento de silver aberto
func TestIntegration_DLQ_And_CancelOpenSilver(t *testing.T) {
	s, ctx := newStoreForTest(t)
	defer s.pool.Close()

	bronzeID, err := s.OpenBronzeBatch(ctx, "dlq-cancel-test")
	if err != nil {
		t.Fatalf("OpenBronzeBatch: %v", err)
	}
	if err := s.CloseBronzeBatch(ctx, bronzeID); err != nil {
		t.Fatalf("CloseBronzeBatch: %v", err)
	}
	silverID, err := s.OpenSilverBatch(ctx, bronzeID)
	if err != nil {
		t.Fatalf("OpenSilverBatch: %v", err)
	}

	if err := s.ToDLQ(ctx, "ingest", bronzeID, 99, "payload-x", "erro y"); err != nil {
		t.Fatalf("ToDLQ: %v", err)
	}
	var dlqCount int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM dlq.records WHERE stage='ingest' AND batch_id=$1 AND seq_no=99 AND payload='payload-x'`, bronzeID).Scan(&dlqCount); err != nil {
		t.Fatalf("query dlq.records: %v", err)
	}
	if dlqCount != 1 {
		t.Fatalf("dlq count got %d want 1", dlqCount)
	}

	if err := s.CancelOpenSilverBatches(ctx); err != nil {
		t.Fatalf("CancelOpenSilverBatches: %v", err)
	}
	var status string
	if err := s.pool.QueryRow(ctx, `SELECT status FROM silver.batches WHERE silver_batch_id=$1`, silverID).Scan(&status); err != nil {
		t.Fatalf("query silver.batches: %v", err)
	}
	if status != "cancelled" {
		t.Fatalf("status got %q want 'cancelled'", status)
	}

	_, _ = s.pool.Exec(ctx, `DELETE FROM dlq.records WHERE batch_id=$1`, bronzeID)
	_, _ = s.pool.Exec(ctx, `DELETE FROM silver.batches WHERE silver_batch_id=$1`, silverID)
	_, _ = s.pool.Exec(ctx, `DELETE FROM bronze.batches WHERE batch_id=$1`, bronzeID)
}
