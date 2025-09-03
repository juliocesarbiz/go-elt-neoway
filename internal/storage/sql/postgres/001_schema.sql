CREATE SCHEMA IF NOT EXISTS bronze;
CREATE SCHEMA IF NOT EXISTS silver;
CREATE SCHEMA IF NOT EXISTS gold;
CREATE SCHEMA IF NOT EXISTS dlq;

CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS bronze.batches (
    batch_id TEXT PRIMARY KEY DEFAULT gen_random_uuid()::text,
    file_name TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'open',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    closed_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS bronze.records (
    batch_id TEXT NOT NULL REFERENCES bronze.batches(batch_id) ON DELETE CASCADE,
    seq_no BIGINT NOT NULL,
    raw_line TEXT NOT NULL,
    PRIMARY KEY (batch_id, seq_no)
);

CREATE TABLE IF NOT EXISTS silver.batches (
    silver_batch_id TEXT PRIMARY KEY,
    bronze_batch_id TEXT UNIQUE NOT NULL REFERENCES bronze.batches(batch_id),
    status TEXT NOT NULL DEFAULT 'open',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    closed_at TIMESTAMPTZ
);

-- Silver layer: normalized data
CREATE TABLE IF NOT EXISTS silver.records (
    emitente TEXT NOT NULL,
    documento TEXT,
    contrato TEXT,
    categoria TEXT,
    qtdnota BIGINT,
    fatura TEXT,
    valor NUMERIC(15,2),
    data_compra DATE,
    data_pagamento DATE,
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now(),
    PRIMARY KEY (emitente, documento, contrato, fatura)
);

-- Silver snapshot: historical data with batch tracking
CREATE TABLE IF NOT EXISTS silver.records_snapshot (
    silver_batch_id TEXT NOT NULL,
    seq_no BIGINT NOT NULL,
    emitente TEXT NOT NULL,
    documento TEXT,
    contrato TEXT,
    categoria TEXT,
    qtdnota BIGINT,
    fatura TEXT,
    valor NUMERIC(15,2),
    data_compra DATE,
    data_pagamento DATE,
    created_at TIMESTAMPTZ DEFAULT now(),
    PRIMARY KEY (silver_batch_id, seq_no, emitente, documento, contrato, fatura)
);

CREATE TABLE IF NOT EXISTS dlq.records (
    id BIGSERIAL PRIMARY KEY,
    stage TEXT NOT NULL,
    batch_id TEXT,
    seq_no BIGINT,
    payload TEXT,
    error TEXT,
    attempts INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Tabela gold.records para armazenar dados da visão dimensão
CREATE SCHEMA IF NOT EXISTS gold;

CREATE TABLE IF NOT EXISTS gold.records (
	business_key TEXT PRIMARY KEY,
	data JSONB NOT NULL,
	version BIGINT NOT NULL DEFAULT 1,
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);


TRUNCATE TABLE silver.records;