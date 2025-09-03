package schema

import (
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

type FieldType string

const (
	String  FieldType = "string"
	Integer FieldType = "int"
	Decimal FieldType = "decimal"
	Date    FieldType = "date"
)

type FieldSpec struct {
	Name     string    `yaml:"name"`
	Aliases  []string  `yaml:"aliases,omitempty"`
	Type     FieldType `yaml:"type"`
	Required bool      `yaml:"required,omitempty"`
	Format   []string  `yaml:"format,omitempty"`
	Locale   string    `yaml:"locale,omitempty"`
}

type Schema struct {
	Fields       []FieldSpec `yaml:"fields"`
	BusinessKey  []string    `yaml:"business_key"`
	Deduplicate  bool        `yaml:"deduplicate"`
	Versioned    bool        `yaml:"versioned"`
}

func Load(path string) (*Schema, error) {
	b, err := os.ReadFile(path)
	if err != nil { return nil, err }
	var s Schema
	if err := yaml.Unmarshal(b, &s); err != nil { return nil, err }
	for i := range s.Fields {
		s.Fields[i].Name = strings.TrimSpace(strings.ToLower(s.Fields[i].Name))
		for j := range s.Fields[i].Aliases {
			s.Fields[i].Aliases[j] = strings.TrimSpace(strings.ToLower(s.Fields[i].Aliases[j]))
		}
	}
	for i := range s.BusinessKey {
		s.BusinessKey[i] = strings.TrimSpace(strings.ToLower(s.BusinessKey[i]))
	}
	return &s, nil
}

func (s *Schema) HeaderToCanonical(h string) (string, bool) {
	lh := strings.TrimSpace(strings.ToLower(h))
	for _, f := range s.Fields {
		if lh == f.Name {
			return f.Name, true
		}
		for _, a := range f.Aliases {
			if lh == a {
				return f.Name, true
			}
		}
	}
	return "", false
}

func (s *Schema) Field(name string) *FieldSpec {
	l := strings.ToLower(name)
	for i := range s.Fields {
		if s.Fields[i].Name == l {
			return &s.Fields[i]
		}
	}
	return nil
}
