package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"flag"
	"io"
	"log"
	"strings"
	"sync"

	"github.com/example/go-etl-agnostic/internal/config"
	"github.com/example/go-etl-agnostic/internal/logx"
	"github.com/example/go-etl-agnostic/internal/parse"
	"github.com/example/go-etl-agnostic/internal/storage"
)

// encodeCSV serializa um slice de campos como uma linha CSV com vírgula,
// cotando automaticamente campos que contêm vírgula/aspas.
func encodeCSV(fields []string) string {
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	w.Comma = ',' // bronze padroniza vírgula independentemente do arquivo de origem
	_ = w.Write(fields)
	w.Flush()
	// csv.Writer termina com '\n'; removemos para armazenar só a linha
	return strings.TrimRight(b.String(), "\n")
}

func main() {
	logx.Setup("ingest")
	cfg := config.Load()

	input := flag.String("input", "", "caminho do arquivo CSV/TXT")
	flag.Parse()
	if *input == "" {
		log.Fatal("-input é obrigatório")
	}

	ctx := context.Background()
	store, err := storage.NewStore(ctx, cfg.DatabaseDialect, cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	if err := store.EnsureSchema(ctx); err != nil {
		log.Fatal(err)
	}

	// Reader de origem: usa DELIMITER do .env (ou autodetecta no parse.NewCSVReader)
	rd, err := parse.NewCSVReader(*input, cfg.Delimiter)
	if err != nil {
		log.Fatal(err)
	}
	defer rd.Close()

	batchID, err := store.OpenBronzeBatch(ctx, *input)
	if err != nil {
		log.Fatal(err)
	}
	logx.Infof("bronze batch aberto %s", batchID)

	// --- HEADER ---
	header, err := rd.ReadHeader()
	if err != nil {
		log.Fatal(err)
	}
	lineHeader := encodeCSV(header) // <<< serializa corretamente (com aspas quando necessário)
	recHeader := storage.BronzeRecord{
		BatchID: batchID,
		SeqNo:   0,
		RawLine: lineHeader,
		//Checksum: idempotency.Checksum([]byte(lineHeader)),
	}
	if _, err := store.InsertBronze(ctx, []storage.BronzeRecord{recHeader}); err != nil {
		logx.Warnf("falha ao inserir header no bronze: %v", err)
	}

	sem := make(chan struct{}, cfg.MaxInFlight)
	var wg sync.WaitGroup
	var seq int64 = 1
	var rows [][]string

	// O re-parse abaixo usa vírgula porque o bronze foi padronizado para vírgula.
	var delimiter rune = ','
	if cfg.Delimiter != "" {
		// manter compatibilidade se você quiser reparsear com o mesmo sep do .env
		// (não é necessário, mas não atrapalha)
		delimiter = ([]rune(cfg.Delimiter))[0]
	}

	for {
		line, err := rd.ReadRow()
		if errors.Is(err, io.EOF) {
			if len(rows) > 0 {
				start := seq
				seq += int64(len(rows))
				sem <- struct{}{}
				wg.Add(1)
				go flush(ctx, store, batchID, rows, start, &wg, sem)
			}
			break
		}
		if err != nil {
			logx.Warnf("erro leitura: %v", err)
			continue
		}
		if strings.TrimSpace(line) == "" {
			// descarta linhas completamente vazias
			continue
		}

		// Re-parse da linha normalizada: agora sempre consistente
		r := csv.NewReader(strings.NewReader(line))
		r.Comma = delimiter
		r.LazyQuotes = true
		r.ReuseRecord = true
		rec, e := r.Read()
		if e != nil {
			// fallback bruto se algo estranho acontecer
			rec = []string{line}
		}
		for i := range rec {
			rec[i] = strings.TrimSpace(rec[i])
		}
		rows = append(rows, rec)

		if len(rows) >= cfg.BatchSize {
			start := seq
			seq += int64(len(rows))
			local := rows
			rows = nil
			sem <- struct{}{}
			wg.Add(1)
			go flush(ctx, store, batchID, local, start, &wg, sem)
		}
	}
	wg.Wait()
	if err := store.CloseBronzeBatch(ctx, batchID); err != nil {
		log.Fatal(err)
	}
	logx.Infof("batch %s fechado; silver pode iniciar independente", batchID)
}

func flush(ctx context.Context, store storage.Store, batchID string, rows [][]string, seqStart int64, wg *sync.WaitGroup, sem chan struct{}) {
	defer wg.Done()
	defer func() { <-sem }()

	records := make([]storage.BronzeRecord, len(rows))
	for i, row := range rows {
		line := encodeCSV(row)
		records[i] = storage.BronzeRecord{
			BatchID: batchID,
			SeqNo:   seqStart + int64(i),
			RawLine: line,
		}
	}

	if _, err := store.InsertBronze(ctx, records); err != nil {
		logx.Errorf("falha ao inserir batch: %v", err)
	}
}
