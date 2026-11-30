// Package github reads the latest release of a repository and streams its assets.
package github

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	apiTimeout   = 30 * time.Second
	stallTimeout = 120 * time.Second
)

// ErrStalled is returned when a download makes no progress for the stall timeout.
var ErrStalled = errors.New("download stalled")

// Asset is one file of a release.
type Asset struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	URL  string `json:"browser_download_url"`
}

// Release is a GitHub release.
type Release struct {
	Tag    string  `json:"tag_name"`
	URL    string  `json:"html_url"`
	Assets []Asset `json:"assets"`
}

// APKs keeps only .apk assets, dropping Magisk .zip modules.
func (r Release) APKs() []Asset {
	var out []Asset
	for _, a := range r.Assets {
		if strings.HasSuffix(a.Name, ".apk") {
			out = append(out, a)
		}
	}
	return out
}

// Client talks to the GitHub REST API.
type Client struct {
	http  *http.Client
	api   string
	repo  string
	token string
	stall time.Duration
}

// New returns a client for repo ("owner/name"). token may be empty.
func New(repo, token string) *Client {
	return &Client{http: http.DefaultClient, api: "https://api.github.com", repo: repo, token: token, stall: stallTimeout}
}

// Latest fetches the latest release.
func (c *Client) Latest(ctx context.Context) (Release, error) {
	ctx, cancel := context.WithTimeout(ctx, apiTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.api+"/repos/"+c.repo+"/releases/latest", nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		if resp.Header.Get("X-Ratelimit-Remaining") == "0" {
			return Release{}, fmt.Errorf("github rate limited (%s), resets at unix %s", resp.Status, resp.Header.Get("X-Ratelimit-Reset"))
		}
		return Release{}, fmt.Errorf("github latest release: %s", resp.Status)
	}
	var r Release
	if err := json.UnmarshalRead(resp.Body, &r); err != nil {
		return Release{}, fmt.Errorf("decode release: %w", err)
	}
	return r, nil
}

// Open streams an asset. The body fails with ErrStalled if no data arrives for the stall
// timeout; there is no total timeout, so large files on slow links still finish.
func (c *Client) Open(ctx context.Context, a Asset) (io.ReadCloser, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	timer := time.AfterFunc(c.stall, func() { cancel(ErrStalled) })
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.URL, nil) // no token: it belongs to the API only
	if err != nil {
		cancel(err)
		return nil, err
	}
	resp, err := c.http.Do(req)
	timer.Stop()
	if err != nil {
		cancel(err)
		return nil, stallCause(ctx, err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		cancel(nil)
		return nil, fmt.Errorf("download %s: %s", a.Name, resp.Status)
	}
	return &stallReader{ctx: ctx, body: resp.Body, timer: timer, cancel: cancel, stall: c.stall}, nil
}

type stallReader struct {
	ctx    context.Context
	body   io.ReadCloser
	timer  *time.Timer
	cancel context.CancelCauseFunc
	stall  time.Duration
}

func (s *stallReader) Read(p []byte) (int, error) {
	s.timer.Reset(s.stall)
	n, err := s.body.Read(p)
	s.timer.Stop()
	if err != nil && err != io.EOF {
		err = stallCause(s.ctx, err)
	}
	return n, err
}

func (s *stallReader) Close() error {
	s.timer.Stop()
	s.cancel(nil)
	return s.body.Close()
}

func stallCause(ctx context.Context, err error) error {
	if errors.Is(context.Cause(ctx), ErrStalled) {
		return ErrStalled
	}
	return err
}
