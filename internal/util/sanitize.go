package util

import (
	"strings"
	"unicode"

	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

func SanitizeString(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, "\"")
	s = strings.ToUpper(s)
	t := transform.Chain(norm.NFD, transform.RemoveFunc(func(r rune) bool {
		return unicode.Is(unicode.Mn, r)
	}), norm.NFC)
	result, _, _ := transform.String(t, s)
	return result
}

func SanitizeDecimalString(s string, locale string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, "\"")
	if locale == "pt-BR" {
		s = strings.ReplaceAll(s, ".", "")
		s = strings.ReplaceAll(s, ",", ".")
	}
	return s
}

func SanitizeEmitente(s string) string {
	// Start with the general sanitization
	s = SanitizeString(s)

	// Standardize company type variations
	replacements := map[string]string{
		"S.A.":  "SA",
		"S/A":   "SA",
		"LTDA.": "LTDA",
		"- EI":  "EI",
	}
	for old, new := range replacements {
		s = strings.ReplaceAll(s, old, new)
	}

	// Remove dots and hyphens that may remain
	s = strings.ReplaceAll(s, ".", "")
	s = strings.ReplaceAll(s, "-", "")

	// Split into words to handle duplicates and specific abbreviations
	words := strings.Fields(s)
	uniqueWords := make([]string, 0, len(words))
	seen := make(map[string]bool)

	// Filter out ME "CASTRO LTDA. ME" → "CASTRO LTDA" and remove duplicate words (like LTDA LTDA)
	for _, word := range words {
		if word == "ME" || word == "EI" {
			continue
		}
		if _, ok := seen[word]; !ok {
			uniqueWords = append(uniqueWords, word)
			seen[word] = true
		}
	}

	return strings.Join(uniqueWords, " ")
}

// SanitizeCode normaliza identificadores de código (documento/contrato/fatura):
// - trim, remove aspas, CAIXA ALTA, sem acentos
// - remove qualquer caractere não alfanumérico
// - colapsa espaços múltiplos
func SanitizeCode(s string) string {
	s = SanitizeString(s)
	b := strings.Builder{}
	for _, r := range s {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Levenshtein distance para correção de pequenos erros de digitação
func levenshtein(a, b string) int {
	ra := []rune(a)
	rb := []rune(b)
	la, lb := len(ra), len(rb)
	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}
	dp := make([]int, lb+1)
	for j := 0; j <= lb; j++ {
		dp[j] = j
	}
	for i := 1; i <= la; i++ {
		prev := dp[0]
		dp[0] = i
		for j := 1; j <= lb; j++ {
			temp := dp[j]
			cost := 0
			if ra[i-1] != rb[j-1] {
				cost = 1
			}
			ins := dp[j] + 1
			del := dp[j-1] + 1
			sub := prev + cost
			if ins < del {
				if ins < sub {
					dp[j] = ins
				} else {
					dp[j] = sub
				}
			} else {
				if del < sub {
					dp[j] = del
				} else {
					dp[j] = sub
				}
			}
			prev = temp
		}
	}
	return dp[lb]
}

// NormalizeCategoria tenta mapear categorias com sinônimos e tolerância a erros
func NormalizeCategoria(s string) string {
	s = SanitizeString(s)
	if s == "" {
		return s
	}
	canonical := []string{
		"ALIMENTACAO",
		"ENERGIA",
		"AGUA",
		"TELECOM",
		"TRANSPORTE",
		"MATERIAL",
		"SAUDE",
		"SERVICO",
		"IMPOSTO",
	}
	syns := map[string][]string{
		"ALIMENTACAO": {"ALIMENTAR", "ALIM", "REFEICAO", "REFEICOES", "ALIMENTA", "ALIMENTACOES"},
		"ENERGIA":     {"LUZ", "ENERGIAELETRICA", "ELET", "ELETRICA"},
		"AGUA":        {"AGUAEESGOTO", "AGUA ESGOTO", "AGUAS", "AG", "ESGOTO"},
		"TELECOM":     {"TELEFONE", "TELEFONIA", "INTERNET", "CELULAR", "DADOS", "BANDALARGA", "TELCO", "TI"},
		"TRANSPORTE":  {"COMBUSTIVEL", "GASOLINA", "DIESEL", "FRETE", "LOGISTICA"},
		"MATERIAL":    {"MATERIAIS", "MERCADORIA", "MERCADORIAS", "SUPRIMENTOS"},
		"SAUDE":       {"PLANO", "ODONTO", "MEDICO", "HOSPITAL"},
		"SERVICO":     {"SERVICOS", "SERVICO", "MAO DE OBRA", "TERCEIRIZACAO"},
		"IMPOSTO":     {"TRIBUTO", "TAXA", "TARIFA", "CONTRIBUICAO"},
	}
	// Match exato em canônicos ou sinônimos
	for _, c := range canonical {
		if s == c {
			return c
		}
		for _, alt := range syns[c] {
			if s == alt {
				return c
			}
		}
	}
	// Tolerância a erro de digitação com Levenshtein
	best := ""
	bestD := 999
	cmp := func(a, b string) {
		d := levenshtein(a, b)
		if d < bestD {
			bestD = d
			best = b
		}
	}
	for _, c := range canonical {
		cmp(s, c)
		for _, alt := range syns[c] {
			cmp(s, alt)
		}
	}
	// limiar baseado no comprimento: curto (<=5) tolera 1, médio (<=10) 2, senão 3
	th := 3
	ln := len([]rune(s))
	if ln <= 5 {
		th = 1
	} else if ln <= 10 {
		th = 2
	}
	if bestD <= th {
		// converter o melhor match para seu canônico
		for _, c := range canonical {
			if best == c {
				return c
			}
			for _, alt := range syns[c] {
				if best == alt {
					return c
				}
			}
		}
	}
	// fallback: retorna apenas sanitizado
	return s
}
