package parse

import (
	"os"
	"reflect"
	"testing"
)

func writeTempFile(t *testing.T, content string) string {
	t.Helper()
	f, err := os.CreateTemp("", "reader-test-*.csv")
	if err != nil {
		t.Fatalf("CreateTemp: %v", err)
	}
	defer f.Close()
	if _, err := f.WriteString(content); err != nil {
		t.Fatalf("write temp: %v", err)
	}
	return f.Name()
}

func TestDetectDelimiter(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want rune
	}{
		{"semicolon", "a;b;c\n", ';'},
		{"comma", "a,b,c\n", ','},
		{"tab", "a\tb\tc\n", '\t'},
		{"pipe", "a|b|c|d\n", '|'},
		{"fallback-comma", "abc\n", ','},
		{"mixed-pick-first-max", "a;b,c|d\n", ';'},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := detectDelimiter(tc.in)
			if got != tc.want {
				t.Fatalf("detectDelimiter(%q) got %q want %q", tc.in, string(got), string(tc.want))
			}
		})
	}
}

func TestCSVReader_AutoDetectAndParsing_Semicolon_WithBOM(t *testing.T) {
	// Header com BOM e espaços, autodetect deve escolher ';'
	content := "\uFEFF Emitente ; Doc ; Valor\n ACME ; DOC ; 123,45\nBETA;DOC2;987,65\n"
	path := writeTempFile(t, content)
	defer os.Remove(path)

	r, err := NewCSVReader(path, "")
	if err != nil {
		t.Fatalf("NewCSVReader: %v", err)
	}
	defer r.Close()

	h, err := r.ReadHeader()
	if err != nil {
		t.Fatalf("ReadHeader: %v", err)
	}
	wantHeader := []string{"Emitente", "Doc", "Valor"}
	if !reflect.DeepEqual(h, wantHeader) {
		t.Fatalf("header got %#v want %#v", h, wantHeader)
	}

	line1, err := r.ReadRow()
	if err != nil {
		t.Fatalf("ReadRow #1: %v", err)
	}
	if line1 != "ACME;DOC;123,45" {
		t.Fatalf("row1 got %q want %q", line1, "ACME;DOC;123,45")
	}
	line2, err := r.ReadRow()
	if err != nil {
		t.Fatalf("ReadRow #2: %v", err)
	}
	if line2 != "BETA;DOC2;987,65" {
		t.Fatalf("row2 got %q want %q", line2, "BETA;DOC2;987,65")
	}
	_, err = r.ReadRow()
	if err == nil {
		t.Fatalf("expected EOF on third ReadRow")
	}
}

func TestCSVReader_ExplicitDelimiter_OverridesDetection(t *testing.T) {
	content := "a|b|c\n1| 2 |3\n"
	path := writeTempFile(t, content)
	defer os.Remove(path)

	r, err := NewCSVReader(path, "|")
	if err != nil {
		t.Fatalf("NewCSVReader: %v", err)
	}
	defer r.Close()

	h, err := r.ReadHeader()
	if err != nil {
		t.Fatalf("ReadHeader: %v", err)
	}
	wantHeader := []string{"a", "b", "c"}
	if !reflect.DeepEqual(h, wantHeader) {
		t.Fatalf("header got %#v want %#v", h, wantHeader)
	}
	line1, err := r.ReadRow()
	if err != nil {
		t.Fatalf("ReadRow: %v", err)
	}
	if line1 != "1|2|3" {
		t.Fatalf("row got %q want %q", line1, "1|2|3")
	}
}
