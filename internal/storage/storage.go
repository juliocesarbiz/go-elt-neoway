package storage

import (
	"context"
	"time"

	"github.com/shopspring/decimal"
)

type BronzeRecord struct {
	BatchID string
	SeqNo   int64
	RawLine string
}

type SilverRecord struct {
	SilverBatchID string
	SeqNo         int64
	IdemKey       string
	Checksum      string
	Emitente      string  // Assumindo que sempre haverá um emitente, conforme schema
	Documento     *string // Ponteiros para permitir valores NULL
	Contrato      *string
	Categoria     *string
	QtdNota       *int64
	Fatura        *string
	Valor         *decimal.Decimal
	DataCompra    *time.Time
	DataPagamento *time.Time
}

type Store interface {
	EnsureSchema(ctx context.Context) error

	OpenBronzeBatch(ctx context.Context, source string) (string, error)
	CloseBronzeBatch(ctx context.Context, batchID string) error
	InsertBronze(ctx context.Context, records []BronzeRecord) (int64, error)

	FindClosedBronzeBatches(ctx context.Context, limit int) ([]string, error)
	StreamBronze(ctx context.Context, batchID string, fn func(seq int64, raw string) error) error

	OpenSilverBatch(ctx context.Context, bronzeBatchID string) (string, error)
	CloseSilverBatch(ctx context.Context, silverBatchID string) error
	InsertSilver(ctx context.Context, recs []SilverRecord) (int64, error)
	InsertSilverSnapshot(ctx context.Context, recs []SilverRecord) (int64, error)

	ToDLQ(ctx context.Context, stage string, batchID string, seqNo int64, payload string, errMsg string) error

	CancelOpenSilverBatches(ctx context.Context) error
}
