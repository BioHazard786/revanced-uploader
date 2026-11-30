package state

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestPythonFormatLoads(t *testing.T) {
	p := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(p, []byte("{\n  \"last_tag\": \"20221066\"\n}"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	if s.LastTag() != "20221066" || s.Uploaded("20221066") != nil {
		t.Fatalf("got %+v", s.d)
	}
}

func TestMissingFile(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "nope", "state.json"))
	if err != nil || s.LastTag() != "" {
		t.Fatalf("s=%+v err=%v", s, err)
	}
}

func TestCorruptFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "state.json")
	os.WriteFile(p, []byte("{"), 0o644)
	if _, err := Open(p); err == nil {
		t.Fatal("want error")
	}
}

func TestRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "state.json")
	s, _ := Open(p)
	must(t, s.MarkUploaded("t1", "a.apk"))
	must(t, s.MarkUploaded("t1", "b.apk"))

	s2, err := Open(p)
	must(t, err)
	if got := s2.Uploaded("t1"); !slices.Equal(got, []string{"a.apk", "b.apk"}) {
		t.Fatalf("uploaded = %v", got)
	}
	if s2.Uploaded("t2") != nil {
		t.Fatal("other tag must have nothing uploaded")
	}

	must(t, s2.MarkUploaded("t2", "c.apk")) // a newer release replaces the pending one
	if got := s2.Uploaded("t2"); !slices.Equal(got, []string{"c.apk"}) {
		t.Fatalf("uploaded = %v", got)
	}

	must(t, s2.Finish("t2"))
	s3, _ := Open(p)
	if s3.LastTag() != "t2" || s3.Uploaded("t2") != nil {
		t.Fatalf("after finish: %+v", s3.d)
	}
	if entries, _ := os.ReadDir(filepath.Dir(p)); len(entries) != 1 {
		t.Fatalf("temp files left behind: %v", entries)
	}
}

func TestSeed(t *testing.T) {
	p := filepath.Join(t.TempDir(), "state.json")
	s, _ := Open(p)
	if ok, err := s.Seed("t1"); !ok || err != nil || s.LastTag() != "t1" {
		t.Fatalf("empty state: ok=%v err=%v tag=%q", ok, err, s.LastTag())
	}
	if s2, _ := Open(p); s2.LastTag() != "t1" {
		t.Fatal("seed not saved")
	}
	if ok, _ := s.Seed("t0"); ok || s.LastTag() != "t1" {
		t.Fatal("seed must not overwrite an existing tag")
	}

	pending, _ := Open(filepath.Join(t.TempDir(), "state.json"))
	must(t, pending.MarkUploaded("t2", "a.apk"))
	if ok, _ := pending.Seed("t1"); ok || len(pending.Uploaded("t2")) != 1 {
		t.Fatal("seed must not wipe a release in progress")
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
