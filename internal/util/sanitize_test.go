package util

import "testing"

func TestSanitizeString(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{`  "José da Silva"  `, "JOSE DA SILVA"},
		{`"áéíóú ç  `, "AEIOU C"},
		{"Sem Acento", "SEM ACENTO"},
	}
	for i, tc := range cases {
		got := SanitizeString(tc.in)
		if got != tc.want {
			t.Fatalf("case %d: got %q want %q", i, got, tc.want)
		}
	}
}

func TestSanitizeDecimalString(t *testing.T) {
	cases := []struct {
		in     string
		locale string
		want   string
	}{
		{" 1.234,56 ", "pt-BR", "1234.56"},
		{"\"123,45\"", "pt-BR", "123.45"},
		{" 1,234.56 ", "en-US", "1,234.56"},
	}
	for i, tc := range cases {
		got := SanitizeDecimalString(tc.in, tc.locale)
		if got != tc.want {
			t.Fatalf("case %d: got %q want %q", i, got, tc.want)
		}
	}
}

func TestSanitizeEmitente(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"Castro Ltda. ME", "CASTRO LTDA"},
		{"ACME S.A. - EI", "ACME SA"},
		{"VAREJO LTDA LTDA", "VAREJO LTDA"},
	}
	for i, tc := range cases {
		got := SanitizeEmitente(tc.in)
		if got != tc.want {
			t.Fatalf("case %d: got %q want %q", i, got, tc.want)
		}
	}
}

func TestSanitizeCode(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"  ab-c 12.3 /  ", "ABC123"},
		{"ãbç-12", "ABC12"},
	}
	for i, tc := range cases {
		got := SanitizeCode(tc.in)
		if got != tc.want {
			t.Fatalf("case %d: got %q want %q", i, got, tc.want)
		}
	}
}

func TestNormalizeCategoria(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"Água", "AGUA"},          // sinônimo com acento
		{"Luz", "ENERGIA"},        // sinônimo
		{"telefon", "TELECOM"},    // aproximação (Levenshtein de "TELEFONE")
		{"materiais", "MATERIAL"}, // sinônimo plural
		{"abcxyz", "ABCXYZ"},      // fallback sanitizado
	}
	for i, tc := range cases {
		got := NormalizeCategoria(tc.in)
		if got != tc.want {
			t.Fatalf("case %d: got %q want %q", i, got, tc.want)
		}
	}
}

func TestLevenshtein(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"kitten", "sitting", 3},
		{"", "abc", 3},
		{"a", "a", 0},
	}
	for i, tc := range cases {
		got := levenshtein(tc.a, tc.b)
		if got != tc.want {
			t.Fatalf("case %d: got %d want %d", i, got, tc.want)
		}
	}
}
