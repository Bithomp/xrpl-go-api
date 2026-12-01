// Package testconfig loads the local configuration for live ledger tests and examples.
package testconfig

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Bithomp/xrpl-go-api/models"
	"github.com/Bithomp/xrpl-go-api/network"
)

type Config struct {
	XRPL struct {
		Connections map[string][]Endpoint `json:"connections"`
	} `json:"xrpl"`
	Log struct {
		Level string `json:"level"`
	} `json:"log"`
}

type Endpoint struct {
	URL               string            `json:"url"`
	Type              string            `json:"type"`
	NetworkID         *models.NetworkID `json:"networkID"`
	Timeout           int               `json:"timeout"`
	ConnectionTimeout int               `json:"connectionTimeout"`
}

// Endpoints converts the configured endpoints for a ledger network.
func (c Config) Endpoints(name string) []network.Endpoint {
	configured := c.XRPL.Connections[name]
	endpoints := make([]network.Endpoint, len(configured))
	for index, endpoint := range configured {
		endpoints[index] = network.Endpoint{
			URL:            endpoint.URL,
			Type:           endpoint.Type,
			NetworkID:      endpoint.NetworkID,
			RequestTimeout: time.Duration(endpoint.Timeout) * time.Millisecond,
			ConnectTimeout: time.Duration(endpoint.ConnectionTimeout) * time.Millisecond,
		}
	}
	return endpoints
}

// NewLogger writes JSON records at the configured log level, defaulting to warn.
func (c Config) NewLogger(output io.Writer) (*slog.Logger, error) {
	level := slog.LevelWarn
	if value := strings.TrimSpace(c.Log.Level); value != "" {
		if err := level.UnmarshalText([]byte(value)); err != nil {
			return nil, fmt.Errorf("invalid log.level: %w", err)
		}
	}
	return slog.New(slog.NewJSONHandler(output, &slog.HandlerOptions{Level: level})), nil
}

var errProjectRootNotFound = errors.New("could not find project root containing go.mod")

// Read loads config/test.json from the Go module root.
func Read() (Config, error) {
	dir, err := os.Getwd()
	if err != nil {
		return Config{}, err
	}
	for {
		_, err := os.Stat(filepath.Join(dir, "go.mod"))
		if err == nil {
			break
		}
		if !errors.Is(err, os.ErrNotExist) {
			return Config{}, err
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return Config{}, errProjectRootNotFound
		}
		dir = parent
	}

	path := filepath.Join(dir, "config", "test.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var config Config
	if err := json.Unmarshal(raw, &config); err != nil {
		return Config{}, fmt.Errorf("decode config/test.json: %w", err)
	}
	return config, nil
}

// Load reads config/test.json and skips the calling test if the file is missing.
func Load(t *testing.T) Config {
	t.Helper()
	config, err := Read()
	if errors.Is(err, os.ErrNotExist) {
		t.Skip("local config/test.json is missing")
	}
	if err != nil {
		t.Fatal(err)
	}
	return config
}
