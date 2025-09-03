package transform

import (
	"testing"
	"time"

	"github.com/example/go-etl-agnostic/internal/schema"
	"github.com/shopspring/decimal"
)

func testSchema() *schema.Schema {
	return &schema.Schema{
		Fields: []schema.FieldSpec{
			{Name: "emitente", Type: schema.String, Required: true},
			{Name: "documento", Aliases: []string{"doc"}, Type: schema.String, Required: true},
			{Name: "contrato", Type: schema.String},
			{Name: "categoria", Type: schema.String},
			{Name: "qtdnota", Type: schema.Integer},
			{Name: "fatura", Type: schema.String, Required: true},
			{Name: "valor", Type: schema.Decimal, Locale: "pt-BR"},
			{Name: "data_compra", Aliases: []string{"datacompra", "data compra"}, Type: schema.Date, Format: []string{"02/01/2006"}},
			{Name: "data_pagamento", Aliases: []string{"datapagamento", "data pagamento"}, Type: schema.Date, Format: []string{"02/01/2006"}},
		},
		BusinessKey: []string{"emitente", "documento", "contrato", "fatura"},
	}
}

func TestNormalizeMap_Success_PTBR(t *testing.T) {
	sc := testSchema()
	header := []string{"Emitente", "Doc", "Contrato", "Categoria", "QtdNota", "Fatura", "Valor", "DataCompra", "Data Pagamento"}
	values := []string{"Acme S.A.", "doc123", "ctr1", "Luz", "1.234,00", "fat9", "1.234,56", "31/12/2023", "01/01/2024"}

	m, key, err := NormalizeMap(sc, header, values)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Strings sanitizados e normalizados
	if got, want := m["emitente"], "ACME SA"; got != want {
		t.Fatalf("emitente got %v want %v", got, want)
	}
	if got, want := m["documento"], "DOC123"; got != want {
		t.Fatalf("documento got %v want %v", got, want)
	}
	if got, want := m["contrato"], "CTR1"; got != want {
		t.Fatalf("contrato got %v want %v", got, want)
	}
	if got, want := m["categoria"], "ENERGIA"; got != want {
		t.Fatalf("categoria got %v want %v", got, want)
	}

	// Integer e Decimal tratados no padrão pt-BR
	if got, want := m["qtdnota"].(int64), int64(1234); got != want {
		t.Fatalf("qtdnota got %v want %v", got, want)
	}
	dv, ok := m["valor"].(decimal.Decimal)
	if !ok {
		t.Fatalf("valor should be decimal, got %T", m["valor"])
	}
	if dv.StringFixed(2) != "1234.56" {
		t.Fatalf("valor got %s want 1234.56", dv.StringFixed(2))
	}

	// Datas
	dc := m["data_compra"].(time.Time)
	if dc.Format("2006-01-02") != "2023-12-31" {
		t.Fatalf("data_compra got %s", dc)
	}
	dp := m["data_pagamento"].(time.Time)
	if dp.Format("2006-01-02") != "2024-01-01" {
		t.Fatalf("data_pagamento got %s", dp)
	}

	// Business key
	if key != "ACME SA|DOC123|CTR1|FAT9" {
		t.Fatalf("key got %q", key)
	}
}

func TestNormalizeMap_MissingRequired(t *testing.T) {
	sc := testSchema()
	header := []string{"Emitente", "Doc", "Fatura"}
	values := []string{"   ", "doc123", "fat9"}
	_, _, err := NormalizeMap(sc, header, values)
	if err == nil {
		t.Fatalf("expected error for missing required emitente")
	}
}

func TestNormalizeMap_InvalidDate(t *testing.T) {
	sc := testSchema()
	header := []string{"Emitente", "Doc", "Fatura", "DataCompra"}
	values := []string{"Acme", "doc123", "fat9", "32/13/2023"}
	_, _, err := NormalizeMap(sc, header, values)
	if err == nil {
		t.Fatalf("expected error for invalid date")
	}
}

func TestNormalizeMap_DefaultsForOptional(t *testing.T) {
	sc := testSchema()
	header := []string{"Emitente", "Doc", "Fatura", "Categoria", "DataCompra"}
	values := []string{"Acme", "doc123", "fat9", "", ""}
	m, _, err := NormalizeMap(sc, header, values)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := m["categoria"]; got != "" {
		t.Fatalf("categoria default got %v want empty string", got)
	}
	if dc, ok := m["data_compra"].(time.Time); !ok || dc.Format("2006-01-02") != "1900-01-01" {
		t.Fatalf("data_compra default got %v", m["data_compra"])
	}
}
