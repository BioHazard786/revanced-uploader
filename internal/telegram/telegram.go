// Package telegram posts files to a channel as a bot over MTProto (no 50 MB Bot API cap).
package telegram

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync/atomic"

	"github.com/gotd/log/logslog"
	"github.com/gotd/td/constant"
	"github.com/gotd/td/session"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/message"
	"github.com/gotd/td/telegram/message/html"
	"github.com/gotd/td/telegram/uploader"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"

	"github.com/BioHazard786/revanced-uploader/internal/config"
)

// Service uploads documents to one channel.
type Service struct {
	api  *tg.Client
	peer tg.InputPeerClass
	log  *slog.Logger
}

// Run connects, signs the bot in if the session is new, resolves the channel and calls f.
// The connection stays up until f returns or ctx is done.
func Run(ctx context.Context, cfg config.Config, log *slog.Logger, f func(context.Context, *Service) error) error {
	if err := os.MkdirAll(filepath.Dir(cfg.SessionFile), 0o700); err != nil {
		return err
	}
	// gotd is chatty below warn, like pyrogram was.
	gotdLog := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})).With("component", "gotd")
	client := telegram.NewClient(cfg.APIID, cfg.APIHash, telegram.Options{
		NoUpdates:      true,
		SessionStorage: &session.FileStorage{Path: cfg.SessionFile},
		Logger:         logslog.New(gotdLog),
	})
	return client.Run(ctx, func(ctx context.Context) error {
		status, err := client.Auth().Status(ctx)
		if err != nil {
			return fmt.Errorf("auth status: %w", err)
		}
		if !status.Authorized {
			if _, err := client.Auth().Bot(ctx, cfg.BotToken); err != nil {
				return fmt.Errorf("bot login: %w", err)
			}
		}
		me, err := client.Self(ctx)
		if err != nil {
			return fmt.Errorf("get self: %w", err)
		}

		api := client.API()
		id := constant.TDLibPeerID(cfg.ChannelID).ToPlain()
		// Bots may use access hash 0 for channels they belong to.
		chats, err := api.ChannelsGetChannels(ctx, []tg.InputChannelClass{&tg.InputChannel{ChannelID: id}})
		if err != nil {
			return fmt.Errorf("resolve channel %d (is the bot an admin?): %w", cfg.ChannelID, err)
		}
		var peer tg.InputPeerClass
		for _, c := range chats.GetChats() {
			if ch, ok := c.(*tg.Channel); ok && ch.ID == id {
				peer = ch.AsInputPeer()
			}
		}
		if peer == nil {
			return fmt.Errorf("channel %d not found", cfg.ChannelID)
		}
		log.Info("telegram_connected", "bot", me.Username, "channel", cfg.ChannelID)
		return f(ctx, &Service{api: api, peer: peer, log: log})
	})
}

// Upload streams size bytes from r to the channel as a file with an HTML caption.
func (s *Service) Upload(ctx context.Context, name string, size int64, r io.Reader, caption string) error {
	s.log.Info("upload_start", "asset", name, "size_mb", fmt.Sprintf("%.1f", float64(size)/(1<<20)))
	counted := &countingReader{r: r}
	var lastPct atomic.Int64 // progress is reported from several upload threads
	lastPct.Store(-25)
	file, err := uploader.NewUploader(s.api).
		WithThreads(4).
		WithProgress(progressFunc(func(_ context.Context, st uploader.ProgressState) error {
			if size > 0 {
				pct, prev := st.Uploaded*100/size, lastPct.Load()
				if pct-prev >= 25 && lastPct.CompareAndSwap(prev, pct) {
					s.log.Debug("upload_progress", "asset", name, "pct", pct)
				}
			}
			return nil
		})).
		Upload(ctx, uploader.NewUpload(name, counted, size))
	if err != nil {
		return fmt.Errorf("upload %s: %w", name, err)
	}
	// gotd treats an early EOF as the last part, so a truncated download would post a broken APK.
	if n := counted.n.Load(); n != size {
		return fmt.Errorf("upload %s: read %d of %d bytes", name, n, size)
	}

	doc := message.UploadedDocument(file, html.String(nil, caption)).
		Filename(name).
		MIME("application/vnd.android.package-archive").
		ForceFile(true)
	sender := message.NewSender(s.api)
	for {
		_, err = sender.To(s.peer).Media(ctx, doc)
		if retry, _ := tgerr.FloodWait(ctx, err); !retry {
			break
		}
		s.log.Warn("flood_wait", "asset", name)
	}
	if err != nil {
		return fmt.Errorf("send %s: %w", name, err)
	}
	s.log.Info("upload_complete", "asset", name)
	return nil
}

type progressFunc func(context.Context, uploader.ProgressState) error

func (f progressFunc) Chunk(ctx context.Context, st uploader.ProgressState) error { return f(ctx, st) }

type countingReader struct {
	r io.Reader
	n atomic.Int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n.Add(int64(n))
	return n, err
}
