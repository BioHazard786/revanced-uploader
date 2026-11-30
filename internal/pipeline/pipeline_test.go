package pipeline

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/BioHazard786/revanced-uploader/internal/github"
	"github.com/BioHazard786/revanced-uploader/internal/state"
)

type fakeReleases struct{ rel github.Release }

func (f *fakeReleases) Latest(context.Context) (github.Release, error) { return f.rel, nil }
func (f *fakeReleases) Open(_ context.Context, a github.Asset) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader(a.Name)), nil
}

type fakeUploader struct {
	mu     sync.Mutex
	failOn map[string]int // asset -> remaining failures
	posted []string
}

func (f *fakeUploader) Upload(ctx context.Context, name string, _ int64, r io.Reader, caption string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failOn[name] > 0 {
		f.failOn[name]--
		return errors.New("boom")
	}
	if b, _ := io.ReadAll(r); string(b) != name || !strings.Contains(caption, "<code>t2</code>") {
		return errors.New("bad body or caption")
	}
	f.posted = append(f.posted, name)
	return nil
}

func (f *fakeUploader) Posted() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Sorted(slices.Values(f.posted))
}

func TestRetryOnlyFailedAsset(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "state.json")
		os.WriteFile(path, []byte(`{"last_tag":"t1"}`), 0o600)
		st, err := state.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		up := &fakeUploader{failOn: map[string]int{"b-v1-all.apk": 1}}
		p := &Pipeline{
			Releases: &fakeReleases{github.Release{Tag: "t2", Assets: []github.Asset{
				{Name: "a-v1-all.apk", Size: 1}, {Name: "b-v1-all.apk", Size: 1}, {Name: "module.zip"},
			}}},
			Uploader: up, State: st, Interval: time.Minute, Workers: 2,
			Log: slog.New(slog.DiscardHandler),
		}
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error)
		go func() { done <- p.Run(ctx) }()

		synctest.Wait() // first poll: b fails
		if got := up.Posted(); !slices.Equal(got, []string{"a-v1-all.apk"}) {
			t.Fatalf("posted after poll 1 = %v", got)
		}
		if st.LastTag() != "t1" {
			t.Fatal("tag saved despite a failed upload")
		}

		time.Sleep(time.Minute)
		synctest.Wait() // second poll: only b
		if got := up.Posted(); !slices.Equal(got, []string{"a-v1-all.apk", "b-v1-all.apk"}) {
			t.Fatalf("posted after poll 2 = %v", got)
		}
		if st.LastTag() != "t2" {
			t.Fatalf("tag = %q, want t2", st.LastTag())
		}

		time.Sleep(time.Minute)
		synctest.Wait() // third poll: nothing new
		if n := len(up.Posted()); n != 2 {
			t.Fatalf("re-posted: %d uploads", n)
		}

		// state on disk survives a restart
		if reopened, _ := state.Open(path); reopened.LastTag() != "t2" {
			t.Fatal("state not persisted")
		}

		cancel()
		synctest.Wait()
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		default:
			t.Fatal("Run did not stop on cancel")
		}
	})
}
