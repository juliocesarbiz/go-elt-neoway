package main

// etc
import (
	"context"
	"encoding/csv"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/cenkalti/backoff/v4"
	"github.com/shopspring/decimal"

	"github.com/example/go-etl-agnostic/internal/config"
	"github.com/example/go-etl-agnostic/internal/idempotency"
	"github.com/example/go-etl-agnostic/internal/logx"
	"github.com/example/go-etl-agnostic/internal/schema"
	"github.com/example/go-etl-agnostic/internal/storage"
	"github.com/example/go-etl-agnostic/internal/transform"
)

const (
	pollInterval   = 2 * time.Second
	maxEmptyRounds = 30 // 30 * 2s = ~1 minuto esperando
)

func detectDelimiter(sample string) rune {
	cands := []rune{';', ',', '\t', '|'}
	best := ','
	maxc := -1
	for _, c := range cands {
		count := strings.Count(sample, string(c))
		if count > maxc {
			maxc = count
			best = c
		}
	}
	return best
}

func main() {
	logx.Setup("silver")
	cfg := config.Load()

	// Graceful shutdown: cancel context on SIGINT/SIGTERM
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	store, err := storage.NewStore(ctx, cfg.DatabaseDialect, cfg.DatabaseURL)
	if err != nil {
		logx.Errorf("store: %v", err)
		return
	}
	// Best-effort cleanup of open silver batches on shutdown/crash resumes
	defer func() { _ = store.CancelOpenSilverBatches(ctx) }()

	if err := store.EnsureSchema(ctx); err != nil {
		logx.Errorf("schema: %v", err)
		return
	}

	sc, err := schema.Load(cfg.SchemaFile)
	if err != nil {
		logx.Errorf("schema load: %v", err)
		return
	}

	var emptyRounds int
	var processedBatches int

	for {
		// Exit promptly on context cancellation
		select {
		case <-ctx.Done():
			logx.Infof("context cancelled, exiting")
			return
		default:
		}

		ids, err := store.FindClosedBronzeBatches(ctx, 5)
		if err != nil {
			logx.Warnf("buscar bronze fechados: %v", err)
			time.Sleep(pollInterval)
			continue
		}

		if len(ids) == 0 {
			emptyRounds++
			if cfg.OneShot {
				if processedBatches > 0 && emptyRounds >= maxEmptyRounds {
					logx.Infof("OneShot: processados %d batches, sem trabalho por %d rounds - finalizando", processedBatches, emptyRounds)
					return
				}
				if processedBatches == 0 && emptyRounds >= maxEmptyRounds {
					logx.Infof("OneShot: nenhum batch encontrado após %d tentativas - finalizando", emptyRounds)
					return
				}
			}
			time.Sleep(pollInterval)
			continue
		}

		// Reset contador quando encontra trabalho
		emptyRounds = 0

		for _, bid := range ids {
			sid, err := store.OpenSilverBatch(ctx, bid)
			if err != nil {
				logx.Errorf("open silver: %v", err)
				continue
			}
			logx.Infof("silver %s processando bronze %s", sid, bid)

			var header []string
			headerParsed := false
			var chunk []storage.SilverRecord
			var delimiter rune = ','
			if cfg.Delimiter != "" {
				delimiter = rune(cfg.Delimiter[0])
			}

			var seen, droppedDLQ, inserted int64

			flush := func() {
				if len(chunk) == 0 {
					return
				}
				bo := backoff.NewExponentialBackOff()
				bo.MaxElapsedTime = 30 * time.Second

				var batchInserted int64
				op := func() error {
					n, e := store.InsertSilver(ctx, chunk)
					if e != nil {
						return e
					}
					batchInserted = n
					return nil
				}
				if err := backoff.Retry(op, bo); err != nil {
					var successCount int64
					for _, rec := range chunk {
						errInd := backoff.Retry(func() error {
							_, e := store.InsertSilver(ctx, []storage.SilverRecord{rec})
							return e
						}, bo)
						if errInd != nil {
							payload := fmt.Sprintf("emitente=%v, documento=%v, contrato=%v, categoria=%v, qtdnota=%v, fatura=%v, valor=%v, data_compra=%v, data_pagamento=%v",
								rec.Emitente, rec.Documento, rec.Contrato, rec.Categoria, rec.QtdNota, rec.Fatura, rec.Valor, rec.DataCompra, rec.DataPagamento)
							_ = store.ToDLQ(ctx, "silver", rec.SilverBatchID, rec.SeqNo, payload, fmt.Sprintf("insert failed: %v", errInd))
							droppedDLQ++
							logx.Errorf("silver insert failed record seq=%d erro=%v", rec.SeqNo, errInd)
						} else {
							successCount++
						}
					}
					inserted += successCount
					logx.Errorf("silver bulk insert failed lote=%d erro=%v, inseridos individualmente=%d", len(chunk), err, successCount)
				} else {
					inserted += batchInserted
					logx.Infof("silver: inseridos %d", batchInserted)
					if _, err := store.InsertSilverSnapshot(ctx, chunk); err != nil {
						logx.Errorf("silver snapshot insert failed: %v", err)
					}
				}
				chunk = chunk[:0]
			}

			err = store.StreamBronze(ctx, bid, func(seq int64, raw string) error {
				if !headerParsed {
					if cfg.Delimiter == "" { // only auto-detect when not provided by env
						delimiter = detectDelimiter(raw)
						logx.Infof("delimiter detectado: %q", delimiter)
					}
				}

				r := csv.NewReader(strings.NewReader(raw))
				r.Comma = delimiter
				r.LazyQuotes = true
				r.ReuseRecord = true
				rec, e := r.Read()
				if e != nil {
					_ = store.ToDLQ(ctx, "silver", sid, seq, raw, fmt.Sprintf("csv parse: %v", e))
					droppedDLQ++
					return nil
				}
				if !headerParsed {
					header = append([]string(nil), rec...)
					headerParsed = true
					return nil
				}
				seen++
				m, key, e := transform.NormalizeMap(sc, header, rec)
				if e != nil {
					_ = store.ToDLQ(ctx, "silver", sid, seq, strings.Join(rec, ","), e.Error())
					droppedDLQ++
					return nil
				}
				record := storage.SilverRecord{
					SilverBatchID: sid,
					SeqNo:         seq,
					IdemKey:       key,
					Checksum:      fmt.Sprintf("%x", idempotency.Checksum([]byte(strings.Join(rec, ",")))),
				}

				if val, ok := m["emitente"].(string); ok {
					record.Emitente = val
				}
				if val, ok := m["documento"].(string); ok {
					record.Documento = &val
				}
				if val, ok := m["contrato"].(string); ok {
					record.Contrato = &val
				}
				if val, ok := m["categoria"].(string); ok {
					record.Categoria = &val
				}
				if val, ok := m["qtdnota"].(int64); ok {
					record.QtdNota = &val
				}
				if val, ok := m["fatura"].(string); ok {
					record.Fatura = &val
				}

				if val, ok := m["valor"].(decimal.Decimal); ok {
					record.Valor = &val
				} else {
					logx.Warnf("valor missing or invalid type: %v", m["valor"])
				}
				if val, ok := m["data_compra"].(time.Time); ok {
					record.DataCompra = &val
				}
				if val, ok := m["data_pagamento"].(time.Time); ok {
					record.DataPagamento = &val
				}

				chunk = append(chunk, record)

				if len(chunk) >= cfg.BatchSize {
					flush()
				}
				return nil
			})
			if err != nil {
				logx.Warnf("stream bronze: %v", err)
			}
			flush()

			logx.Infof("silver %s resumo: lidas=%d, inseridas=%d, dlq=%d", sid, seen, inserted, droppedDLQ)
			if err := store.CloseSilverBatch(ctx, sid); err != nil {
				logx.Errorf("close silver: %v", err)
			} else {
				logx.Infof("silver %s fechado", sid)
			}
			processedBatches++
		}
	}
}
