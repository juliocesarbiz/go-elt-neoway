package logx

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Level int

const (
	DEBUG Level = iota
	INFO
	WARN
	ERROR
)

var current = INFO

func parseLevel(s string) Level {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "DEBUG":
		return DEBUG
	case "WARN":
		return WARN
	case "ERROR":
		return ERROR
	default:
		return INFO
	}
}

func Setup(service string) {
	current = parseLevel(getenv("LOG_LEVEL", "INFO"))

	if dir := os.Getenv("LOG_DIR"); dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}
	out := []io.Writer{os.Stdout}
	if fp := os.Getenv("LOG_FILE"); fp != "" {
		_ = os.MkdirAll(filepath.Dir(fp), 0o755)
		if f, err := os.OpenFile(fp, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
			out = append(out, f)
		} else {
			log.Printf("[WARN] logx: não consegui abrir LOG_FILE=%s: %v", fp, err)
		}
	}
	log.SetOutput(io.MultiWriter(out...))
	log.SetFlags(log.LstdFlags) // Include timestamp and date
	Infof("=== %s iniciado em %s ===", service, time.Now().Format(time.RFC3339))
}

func Debugf(fmtStr string, a ...any) { if current <= DEBUG { log.Printf("[DEBUG] "+fmtStr, a...) } }
func Infof(fmtStr string, a ...any)  { if current <= INFO  { log.Printf("[INFO] "+fmtStr, a...) } }
func Warnf(fmtStr string, a ...any)  { if current <= WARN  { log.Printf("[WARN] "+fmtStr, a...) } }
func Errorf(fmtStr string, a ...any) { log.Printf("[ERROR] "+fmtStr, a...) }

func getenv(k, d string) string { if v := os.Getenv(k); v != "" { return v }; return d }

func MaskDSN(dsn string) string {
	if i := strings.Index(dsn, "://"); i >= 0 {
		if j := strings.Index(dsn[i+3:], "@"); j > 0 {
			return dsn[:i+3] + "***:***" + dsn[i+3+j:]
		}
	}
	return dsn
}

func KV(kv ...any) string {
	sb := strings.Builder{}
	for i := 0; i < len(kv)-1; i += 2 {
		if i > 0 { sb.WriteByte(' ') }
		sb.WriteString(fmt.Sprint(kv[i]))
		sb.WriteByte('=')
		sb.WriteString(fmt.Sprint(kv[i+1]))
	}
	return sb.String()
}
