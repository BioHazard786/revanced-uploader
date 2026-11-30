package github

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newTest(t *testing.T, h http.HandlerFunc) (*Client, *httptest.Server) {
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c := New("o/r", "secret")
	c.api = srv.URL
	return c, srv
}

func TestLatest(t *testing.T) {
	c, _ := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/o/r/releases/latest" || r.Header.Get("Authorization") != "Bearer secret" {
			t.Errorf("path=%s auth=%q", r.URL.Path, r.Header.Get("Authorization"))
		}
		io.WriteString(w, `{"tag_name":"20221131","html_url":"u","extra":1,"assets":[
			{"name":"a-v1-all.apk","size":3,"browser_download_url":"x"},
			{"name":"a-module.zip","size":9,"browser_download_url":"y"}]}`)
	})
	r, err := c.Latest(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	apks := r.APKs()
	if r.Tag != "20221131" || len(r.Assets) != 2 || len(apks) != 1 || apks[0] != (Asset{"a-v1-all.apk", 3, "x"}) {
		t.Fatalf("got %+v, apks %+v", r, apks)
	}
}

func TestLatestErrors(t *testing.T) {
	c, _ := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("limited") {
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.Header().Set("X-RateLimit-Reset", "1700000000")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
	if _, err := c.Latest(t.Context()); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("err = %v", err)
	}
	c.repo += "?limited=1"
	if _, err := c.Latest(t.Context()); err == nil || !strings.Contains(err.Error(), "rate limited") {
		t.Errorf("err = %v", err)
	}
}

func TestOpen(t *testing.T) {
	c, srv := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("token leaked to download")
		}
		switch r.URL.Path {
		case "/ok":
			io.WriteString(w, "hello")
		case "/truncated":
			w.Header().Set("Content-Length", "100")
			io.WriteString(w, "short")
			conn, _, _ := w.(http.Hijacker).Hijack()
			conn.Close()
		case "/stalled":
			w.Header().Set("Content-Length", "100")
			io.WriteString(w, "start")
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	c.stall = 100 * time.Millisecond
	read := func(path string) (string, error) {
		body, err := c.Open(t.Context(), Asset{Name: path, URL: srv.URL + path})
		if err != nil {
			return "", err
		}
		defer body.Close()
		b, err := io.ReadAll(body)
		return string(b), err
	}

	if got, err := read("/ok"); got != "hello" || err != nil {
		t.Errorf("ok: %q %v", got, err)
	}
	if _, err := read("/missing"); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("missing: %v", err)
	}
	if _, err := read("/truncated"); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("truncated: %v", err)
	}
	if got, err := read("/stalled"); !errors.Is(err, ErrStalled) || got != "start" {
		t.Errorf("stalled: %q %v", got, err)
	}
}
