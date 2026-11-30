// Package config merges flags, the environment and a .env file into a validated Config.
package config

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"strings"

	"github.com/caarlos0/env/v11"
	"github.com/gotd/td/constant"
	"github.com/joho/godotenv"
)

// Config is the bot configuration. Secrets come only from the environment or .env.
type Config struct {
	APIID       int        `env:"API_ID,required"`
	APIHash     string     `env:"API_HASH,required"`
	BotToken    string     `env:"BOT_TOKEN,required"`
	ChannelID   int64      `env:"CHANNEL_ID,required"`
	GitHubToken string     `env:"GITHUB_TOKEN"`
	GitHubRepo  string     `env:"GITHUB_REPO" envDefault:"j-hc/revanced-magisk-module"`
	PollSeconds int        `env:"POLL_INTERVAL" envDefault:"600"`
	NumWorkers  int        `env:"NUM_WORKERS" envDefault:"2"`
	StateFile   string     `env:"STATE_FILE" envDefault:"data/state.json"`
	SessionFile string     `env:"SESSION_FILE" envDefault:"data/session.json"`
	LogLevel    slog.Level `env:"LOG_LEVEL" envDefault:"info"`
	LastTag     string     `env:"LAST_TAG"` // seeds an empty state, e.g. after data/ was lost
}

// ErrVersion is returned by Load when --version was given.
var ErrVersion = errors.New("version requested")

// flagEnv maps each non-secret flag to the variable it overrides.
var flagEnv = map[string]string{
	"channel-id":    "CHANNEL_ID",
	"github-repo":   "GITHUB_REPO",
	"poll-interval": "POLL_INTERVAL",
	"num-workers":   "NUM_WORKERS",
	"state-file":    "STATE_FILE",
	"session-file":  "SESSION_FILE",
	"log-level":     "LOG_LEVEL",
	"last-tag":      "LAST_TAG",
}

// Load builds the Config. Precedence: flag > environ > .env file > default.
// Empty values count as unset.
func Load(args, environ []string) (Config, error) {
	fset := flag.NewFlagSet("revanced-bot", flag.ContinueOnError)
	envFile := fset.String("env-file", ".env", "dotenv file to read")
	version := fset.Bool("version", false, "print version and exit")
	for name, key := range flagEnv {
		fset.String(name, "", "overrides "+key)
	}
	if err := fset.Parse(args); err != nil {
		return Config{}, err
	}
	if *version {
		return Config{}, ErrVersion
	}

	vars := map[string]string{}
	set := func(k, v string) {
		if v != "" {
			vars[k] = v
		}
	}

	explicitEnvFile := false
	fset.Visit(func(f *flag.Flag) { explicitEnvFile = explicitEnvFile || f.Name == "env-file" })
	dotenv, err := godotenv.Read(*envFile)
	if err != nil && (explicitEnvFile || !errors.Is(err, fs.ErrNotExist)) {
		return Config{}, fmt.Errorf("read env file: %w", err)
	}
	for k, v := range dotenv {
		set(k, v)
	}
	for _, kv := range environ {
		k, v, _ := strings.Cut(kv, "=")
		set(k, v)
	}
	fset.Visit(func(f *flag.Flag) {
		if key, ok := flagEnv[f.Name]; ok {
			set(key, f.Value.String())
		}
	})

	cfg, err := env.ParseAsWithOptions[Config](env.Options{Environment: vars})
	if err != nil {
		return Config{}, err
	}
	switch {
	case cfg.APIID <= 0:
		return Config{}, errors.New("API_ID must be > 0")
	case cfg.PollSeconds <= 0:
		return Config{}, errors.New("POLL_INTERVAL must be > 0")
	case cfg.NumWorkers <= 0:
		return Config{}, errors.New("NUM_WORKERS must be > 0")
	case !constant.TDLibPeerID(cfg.ChannelID).IsChannel():
		return Config{}, fmt.Errorf("CHANNEL_ID %d is not a channel ID (expected -100…)", cfg.ChannelID)
	}
	return cfg, nil
}
