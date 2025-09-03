package storage

import (
	"context"
	"testing"
	"encoding/json"
)

// Garante em tempo de compilação que PostgresStore implementa a interface Store
var _ Store = (*PostgresStore)(nil)

// Testa caminhos reais sem necessidade de banco: slices vazias retornam (0,nil)
func TestInsertBronze_EmptySlice_NoDB(t *testing.T) {
	s := &PostgresStore{pool: nil}
	n, err := s.InsertBronze(context.Background(), nil)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if n != 0 {
		t.Fatalf("expected 0 rows affected, got %d", n)
	}
}

func TestInsertSilver_EmptySlice_NoDB(t *testing.T) {
	s := &PostgresStore{pool: nil}
	n, err := s.InsertSilver(context.Background(), nil)
	if err != nil || n != 0 {
		t.Fatalf("expected (0,nil) got (%d,%v)", n, err)
	}
}

func TestInsertSilverSnapshot_EmptySlice_NoDB(t *testing.T) {
	s := &PostgresStore{pool: nil}
	n, err := s.InsertSilverSnapshot(context.Background(), nil)
	if err != nil || n != 0 {
		t.Fatalf("expected (0,nil) got (%d,%v)", n, err)
	}
}

// Factory: dialeto desconhecido deve falhar
func TestNewStore_UnsupportedDialect(t *testing.T) {
	if _, err := NewStore(context.Background(), "sqlite", ""); err == nil {
		t.Fatalf("expected error for unsupported dialect, got nil")
	}
}

// toJSON helper: deve serializar structs corretamente
func TestToJSON_Struct_RoundTrip(t *testing.T) {
	type sample struct{
		A string `json:"a"`
		N int    `json:"n"`
	}
	in := sample{A: "x", N: 7}
	b := toJSON(in)
	if len(b) == 0 {
		t.Fatalf("expected non-empty json bytes")
	}
	var out sample
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if out != in {
		t.Fatalf("roundtrip got %+v want %+v", out, in)
	}
}

// toJSON helper: tipos não serializáveis devem retornar bytes vazios (erro ignorado)
func TestToJSON_InvalidType_ReturnsEmpty(t *testing.T) {
	ch := make(chan int)
	b := toJSON(ch)
	if len(b) != 0 {
		t.Fatalf("expected empty bytes for invalid type, got %q", string(b))
	}
}
