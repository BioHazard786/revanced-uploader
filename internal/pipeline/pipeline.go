// Package pipeline polls for new releases and uploads their APKs.
package pipeline

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"sync/atomic"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/BioHazard786/revanced-uploader/internal/apk"
	"github.com/BioHazard786/revanced-uploader/internal/github"
)

// Releases is the GitHub side.
type Releases interface {
	Latest(context.Context) (github.Release, error)
	Open(context.Context, github.Asset) (io.ReadCloser, error)
}

// Uploader is the Telegram side.
type Uploader interface {
	Upload(ctx context.Context, name string, size int64, r io.Reader, caption string) error
}

// State remembers what was posted.
type State interface {
	LastTag() string
	Uploaded(tag string) []string
	MarkUploaded(tag, name string) error
	Finish(tag string) error
}

// Pipeline polls every Interval and uploads up to Workers APKs at once.
type Pipeline struct {
	Releases Releases
	Uploader Uploader
	State    State
	Interval time.Duration
	Workers  int
	Log      *slog.Logger
}

// Run polls until ctx is done.
func (p *Pipeline) Run(ctx context.Context) error {
	p.Log.Info("poller_started", "interval", p.Interval, "workers", p.Workers)
	for {
		p.poll(ctx)
		select {
		case <-ctx.Done():
			p.Log.Info("poller_stopped")
			return nil
		case <-time.After(p.Interval):
		}
	}
}

// poll uploads the APKs of the latest release that are not posted yet. The tag is saved
// only when all of them are, so a failed APK is retried on the next poll.
func (p *Pipeline) poll(ctx context.Context) {
	rel, err := p.Releases.Latest(ctx)
	if err != nil {
		p.Log.Error("poll_failed", "err", err)
		return
	}
	if rel.Tag == p.State.LastTag() {
		p.Log.Debug("no_new_release", "tag", rel.Tag)
		return
	}
	done := p.State.Uploaded(rel.Tag)
	todo := slices.DeleteFunc(rel.APKs(), func(a github.Asset) bool { return slices.Contains(done, a.Name) })
	p.Log.Info("new_release_found", "tag", rel.Tag, "todo", len(todo), "already_uploaded", len(done))

	var g errgroup.Group // not WithContext: one failure must not cancel the others
	g.SetLimit(p.Workers)
	var failed atomic.Int32
	for _, a := range todo {
		if ctx.Err() != nil {
			break
		}
		g.Go(func() error {
			if err := p.upload(ctx, rel.Tag, a); err != nil {
				failed.Add(1)
				p.Log.Error("upload_failed", "asset", a.Name, "err", err)
			}
			return nil
		})
	}
	g.Wait()

	if failed.Load() > 0 || ctx.Err() != nil {
		p.Log.Warn("release_incomplete", "tag", rel.Tag, "failed", failed.Load())
		return
	}
	if err := p.State.Finish(rel.Tag); err != nil {
		p.Log.Error("state_save_failed", "err", err)
		return
	}
	p.Log.Info("release_fully_uploaded", "tag", rel.Tag)
}

func (p *Pipeline) upload(ctx context.Context, tag string, a github.Asset) error {
	body, err := p.Releases.Open(ctx, a)
	if err != nil {
		return err
	}
	defer body.Close()
	if err := p.Uploader.Upload(ctx, a.Name, a.Size, body, apk.Caption(a.Name, a.Size, tag)); err != nil {
		return err
	}
	return p.State.MarkUploaded(tag, a.Name)
}
