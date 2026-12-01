package testconfig

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/Bithomp/xrpl-go-api/models"
)

func TestLoadFromNestedPackage(t *testing.T) {
	root := t.TempDir()
	configDir := filepath.Join(root, "config")
	packageDir := filepath.Join(root, "internal", "example")
	for _, dir := range []string{configDir, packageDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/test"), 0o600); err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{"xrpl":{"connections":{"testnet":[{"url":"wss://example.com","networkID":1,"connectionTimeout":1000}]}},"log":{"level":"debug"}}`)
	if err := os.WriteFile(filepath.Join(configDir, "test.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(packageDir)

	config := Load(t)
	endpoints := config.XRPL.Connections["testnet"]
	if len(endpoints) != 1 || endpoints[0].URL != "wss://example.com" ||
		endpoints[0].NetworkID == nil || *endpoints[0].NetworkID != models.NetworkXRPLTestnet || endpoints[0].ConnectionTimeout != 1000 {
		t.Fatalf("unexpected testnet endpoints: %+v", endpoints)
	}
	logger, err := config.NewLogger(io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !logger.Enabled(t.Context(), slog.LevelDebug) {
		t.Fatal("expected configured debug logging")
	}
}

func TestLoggerDefaultsToWarn(t *testing.T) {
	var output bytes.Buffer
	logger, err := (Config{}).NewLogger(&output)
	if err != nil {
		t.Fatal(err)
	}
	if logger.Enabled(t.Context(), slog.LevelInfo) || !logger.Enabled(t.Context(), slog.LevelWarn) {
		t.Fatal("expected warn logging by default")
	}
	logger.WarnContext(t.Context(), "test warning")
	var record struct {
		Level   string `json:"level"`
		Message string `json:"msg"`
	}
	if err := json.NewDecoder(&output).Decode(&record); err != nil {
		t.Fatal(err)
	}
	if record.Level != "WARN" || record.Message != "test warning" {
		t.Fatalf("unexpected JSON log record: %+v", record)
	}
}
