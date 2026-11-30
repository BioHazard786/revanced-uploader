// Command revanced-bot posts the APKs of new GitHub releases to a Telegram channel.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/BioHazard786/revanced-uploader/internal/config"
	"github.com/BioHazard786/revanced-uploader/internal/github"
	"github.com/BioHazard786/revanced-uploader/internal/pipeline"
	"github.com/BioHazard786/revanced-uploader/internal/state"
	"github.com/BioHazard786/revanced-uploader/internal/telegram"
)

var version = "dev"

func main() { os.Exit(run()) }

func run() int {
	cfg, err := config.Load(os.Args[1:], os.Environ())
	switch {
	case errors.Is(err, config.ErrVersion):
		fmt.Println(version)
		return 0
	case errors.Is(err, flag.ErrHelp):
		return 0
	case err != nil:
		fmt.Fprintln(os.Stderr, "config:", err)
		return 2
	}

	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))
	log.Info("config_loaded", "version", version, "channel", cfg.ChannelID, "repo", cfg.GitHubRepo,
		"poll_interval", cfg.PollSeconds, "workers", cfg.NumWorkers)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := state.Open(cfg.StateFile)
	if err != nil {
		log.Error("state_load_failed", "err", err)
		return 1
	}
	if cfg.LastTag != "" {
		seeded, err := st.Seed(cfg.LastTag)
		if err != nil {
			log.Error("state_save_failed", "err", err)
			return 1
		}
		log.Info("last_tag_flag", "tag", cfg.LastTag, "applied", seeded, "state_last_tag", st.LastTag())
	}
	gh := github.New(cfg.GitHubRepo, cfg.GitHubToken)

	err = telegram.Run(ctx, cfg, log, func(ctx context.Context, tg *telegram.Service) error {
		return (&pipeline.Pipeline{
			Releases: gh,
			Uploader: tg,
			State:    st,
			Interval: time.Duration(cfg.PollSeconds) * time.Second,
			Workers:  cfg.NumWorkers,
			Log:      log,
		}).Run(ctx)
	})
	if err != nil && ctx.Err() == nil {
		log.Error("fatal", "err", err)
		return 1
	}
	log.Info("shutdown_complete")
	return 0
}
