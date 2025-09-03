package transform

import (
	"fmt"
	"strings"
	"time"

	"github.com/example/go-etl-agnostic/internal/schema"
	"github.com/example/go-etl-agnostic/internal/util"
	"github.com/segmentio/ksuid"
	"github.com/shopspring/decimal"
)

func NormalizeMap(sc *schema.Schema, header []string, values []string) (map[string]any, string, error) {
	m := make(map[string]any)
	canon := map[string]string{}
	for i, h := range header {
		if name, ok := sc.HeaderToCanonical(h); ok {
			canon[h] = name
			_ = i
		}
	}
	for i, h := range header {
		name, ok := canon[h]
		if !ok {
			continue
		}
		if i >= len(values) {
			continue
		}
		val := strings.TrimSpace(values[i])
		fs := sc.Field(name)
		if fs == nil {
			continue
		}
		// Tratar vazio: se for obrigatório, erro; senão, deixa ausente (NULL)
		if val == "" {
			if fs.Required {
				return nil, "", fmt.Errorf("campo %s obrigatório vazio", name)
			}
			// Para campos não obrigatórios, define um valor padrão
			switch fs.Type {
			case schema.String:
				m[name] = ""
			case schema.Date:
				defaultDate, _ := time.Parse("2006-01-02", "1900-01-01")
				m[name] = defaultDate
			}
			continue
		}
		var tv any
		var err error
		switch fs.Type {
		case schema.String:
			// sanitização específica por campo
			switch name {
			case "emitente":
				tv = util.SanitizeEmitente(val)
			case "categoria":
				tv = util.NormalizeCategoria(val)
			case "documento", "contrato", "fatura":
				tv = util.SanitizeCode(val)
			default:
				tv = util.SanitizeString(val)
			}
		case schema.Integer:
			v := strings.ReplaceAll(val, ".", "")
			if strings.Contains(v, ",") {
				v = strings.Split(v, ",")[0]
			}
			var iv int64
			_, err = fmt.Sscan(v, &iv)
			tv = iv
		case schema.Decimal:
			v := val
			if fs.Locale == "pt-BR" {
				v = util.SanitizeDecimalString(v, fs.Locale)
			}
			d, e := decimal.NewFromString(v)
			if e != nil {
				err = e
			} else {
				tv = d
			}
		case schema.Date:
			var parsed time.Time
			var ok bool
			for _, f := range fs.Format {
				if t, e := time.Parse(f, val); e == nil {
					parsed = t
					ok = true
					break
				}
			}
			if !ok {
				if t, e := time.Parse(time.RFC3339, val); e == nil {
					parsed = t
					ok = true
				}
			}
			if !ok {
				return nil, "", fmt.Errorf("data inválida em %s: %s", name, val)
			}
			tv = parsed
		default:
			tv = val
		}
		if err != nil {
			return nil, "", fmt.Errorf("falha ao converter %s: %v", name, err)
		}
		m[name] = tv
	}
	for _, f := range sc.Fields {
		if f.Required {
			if _, ok := m[f.Name]; !ok {
				return nil, "", fmt.Errorf("campo obrigatório ausente: %s", f.Name)
			}
		}
	}
	var keyParts []string
	for _, k := range sc.BusinessKey {
		if k == "idem_key" {
			continue
		}
		if v, ok := m[k]; ok {
			keyParts = append(keyParts, fmt.Sprint(v))
		}
	}
	var key string
	if len(keyParts) > 0 {
		key = strings.Join(keyParts, "|")
	} else {
		key = ksuid.New().String()
	}
	return m, key, nil
}
