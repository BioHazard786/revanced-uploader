package config

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var required = []string{"API_ID=1", "API_HASH=h", "BOT_TOKEN=t", "CHANNEL_ID=-1001234567890"}

func writeEnv(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDefaults(t *testing.T) {
	t.Chdir(t.TempDir()) // no .env here: a missing default file is fine
	cfg, err := Load(nil, required)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.GitHubRepo != "j-hc/revanced-magisk-module" || cfg.PollSeconds != 600 || cfg.NumWorkers != 2 ||
		cfg.StateFile != "data/state.json" || cfg.SessionFile != "data/session.json" || cfg.ChannelID != -1001234567890 {
		t.Errorf("unexpected defaults: %+v", cfg)
	}
}

func TestPrecedence(t *testing.T) {
	file := writeEnv(t, "POLL_INTERVAL=10\nNUM_WORKERS=3\nGITHUB_REPO=file/repo\nSTATE_FILE=file.json\n")
	environ := append(slices.Clone(required), "POLL_INTERVAL=20", "NUM_WORKERS=4", "GITHUB_REPO=")
	cfg, err := Load([]string{"--env-file", file, "--poll-interval", "30"}, environ)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PollSeconds != 30 {
		t.Errorf("flag should win: %d", cfg.PollSeconds)
	}
	if cfg.NumWorkers != 4 {
		t.Errorf("env should beat .env: %d", cfg.NumWorkers)
	}
	if cfg.GitHubRepo != "file/repo" {
		t.Errorf("empty env must not override .env: %q", cfg.GitHubRepo)
	}
	if cfg.StateFile != "file.json" {
		t.Errorf(".env should beat default: %q", cfg.StateFile)
	}
}

func TestFlagSatisfiesRequired(t *testing.T) {
	t.Chdir(t.TempDir())
	cfg, err := Load([]string{"--channel-id", "-1001234567891"}, required[:3])
	if err != nil || cfg.ChannelID != -1001234567891 || cfg.LastTag != "" {
		t.Fatalf("cfg=%+v err=%v", cfg, err)
	}
}

func TestErrors(t *testing.T) {
	t.Chdir(t.TempDir())
	tests := []struct {
		name    string
		args    []string
		environ []string
		want    string
	}{
		{"missing required", nil, required[1:], "API_ID"},
		{"bad int", []string{"--num-workers", "x"}, required, "NumWorkers"},
		{"zero workers", []string{"--num-workers", "0"}, required, "NUM_WORKERS"},
		{"negative poll", nil, append(slices.Clone(required), "POLL_INTERVAL=-1"), "POLL_INTERVAL"},
		{"not a channel", []string{"--channel-id", "12345"}, required, "CHANNEL_ID"},
		{"username channel", []string{"--channel-id", "@chan"}, required, "ChannelID"},
		{"missing explicit env file", []string{"--env-file", "nope.env"}, required, "env file"},
		{"secret flag rejected", []string{"--bot-token", "x"}, required, "bot-token"},
		{"bad log level", []string{"--log-level", "loud"}, required, "LogLevel"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(tt.args, tt.environ)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want mention of %q", err, tt.want)
			}
		})
	}
}

func TestEmptyRequired(t *testing.T) {
	t.Chdir(t.TempDir())
	if _, err := Load(nil, []string{"API_ID=1", "API_HASH=", "BOT_TOKEN=t", "CHANNEL_ID=-1001"}); err == nil ||
		!strings.Contains(err.Error(), "API_HASH") {
		t.Fatalf("empty API_HASH must fail, got %v", err)
	}
}

func TestLastTagFlag(t *testing.T) {
	t.Chdir(t.TempDir())
	cfg, err := Load([]string{"--last-tag", "20221113"}, required)
	if err != nil || cfg.LastTag != "20221113" {
		t.Fatalf("cfg=%+v err=%v", cfg, err)
	}
}

func TestVersion(t *testing.T) {
	if _, err := Load([]string{"--version"}, nil); !errors.Is(err, ErrVersion) {
		t.Fatalf("err = %v", err)
	}
}
