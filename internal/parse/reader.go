package parse

import (
	"bufio"
	"encoding/csv"

	"os"
	"strings"
)

type Reader interface {
	ReadHeader() ([]string, error)
	ReadRow() (string, error) // raw line (bronze)
	Close() error
}

type csvReader struct {
	f         *os.File
	r         *bufio.Reader
	csvr      *csv.Reader
	delimiter rune
}

func detectDelimiter(sample string) rune {
	cands := []rune{';', ',', '\t', '|'}
	best := ','
	maxc := 0
	for _, c := range cands {
		count := strings.Count(sample, string(c))
		if count > maxc {
			maxc = count
			best = c
		}
	}
	return best
}

func NewCSVReader(path string, delimiter string) (Reader, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	br := bufio.NewReader(f)
	peek, _ := br.Peek(4096)
	sep := ','
	if delimiter != "" {
		sep = ([]rune(delimiter))[0]
	} else {
		sep = detectDelimiter(string(peek))
	}
	cr := csv.NewReader(br)
	cr.Comma = sep
	cr.LazyQuotes = true
	cr.ReuseRecord = true
	return &csvReader{f: f, r: br, csvr: cr, delimiter: sep}, nil
}

func (c *csvReader) ReadHeader() ([]string, error) {
	rec, err := c.csvr.Read()
	if err != nil {
		return nil, err
	}
	out := append([]string(nil), rec...)
	if len(out) > 0 {
		out[0] = strings.TrimPrefix(out[0], "\uFEFF")
	}
	for i := range out {
		out[i] = strings.TrimSpace(out[i])
	}
	return out, nil
}

func (c *csvReader) ReadRow() (string, error) {
	rec, err := c.csvr.Read()
	if err != nil {
		return "", err
	}
	for i := range rec {
		rec[i] = strings.TrimSpace(rec[i])
	}
	return strings.Join(rec, string(c.delimiter)), nil
}

func (c *csvReader) Close() error { return c.f.Close() }
