package api

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/creativeprojects/go-selfupdate"

	"github.com/sadatdaniel/getaload/internal/config"
	"github.com/sadatdaniel/getaload/internal/update"
)

var testUpdates *Updates // the update state newTestServer uses; nil in every other test

// noGitHub is a release source that is away: an install that gets this far fails.
type noGitHub struct{}

func (noGitHub) ListReleases(context.Context, selfupdate.Repository) ([]selfupdate.SourceRelease, error) {
	return nil, errors.New("offline")
}
func (noGitHub) DownloadReleaseAsset(context.Context, *selfupdate.Release, int64) (io.ReadCloser, error) {
	return nil, errors.New("offline")
}

// Opening the web client installs a waiting release, but only when that bothers nobody and makes sense.
func TestUpdateWhenTheWebClientOpens(t *testing.T) {
	dir := t.TempDir()
	busy := false
	u := &Updates{Version: "0.2.0", Updater: update.Updater{Repo: "x/y", DataDir: dir, Exe: filepath.Join(dir, "exe"), Source: noGitHub{}},
		Idle: func() bool { return !busy }}
	testUpdates = u
	defer func() { testUpdates = nil }()
	srv, cfgPath := newTestServer(t)
	u.last, u.at = update.Check{Current: "0.2.0", Latest: "0.3.0", Available: true}, time.Now()
	open := func(want string) {
		t.Helper()
		if code, b := call(t, srv, "POST", "/v1/update/now", "read-tok", ""); code != 200 || !strings.Contains(b, `"updating":`+want) {
			t.Fatalf("open: %d %s, want updating %s", code, b, want)
		}
	}
	open("false") // switched off

	if code, _ := call(t, srv, "PUT", "/v1/update/auto", "write-tok", `{"auto":true}`); code != 403 {
		t.Fatalf("only server control may switch it: %d", code)
	}
	if code, _ := call(t, srv, "PUT", "/v1/update/auto", "admin-tok", `{"auto":true}`); code != 204 {
		t.Fatalf("switch on: %d", code)
	}
	if _, c, _ := config.Load(cfgPath, nil); c.Updates.Server != "auto" {
		t.Fatalf("not saved: %q", c.Updates.Server)
	}
	busy = true
	open("false") // a download runs
	busy = false
	u.Streams.Store(1)
	open("false") // someone is watching
	u.Streams.Store(0)
	os.WriteFile(filepath.Join(dir, "update-failed"), []byte("0.3.0"), 0o600)
	open("false") // this release was rolled back before
	os.Remove(filepath.Join(dir, "update-failed"))
	u.Version = "dev"
	open("false") // a development build never replaces itself
	u.Version = "0.2.0"

	open("true")
	for end := time.Now().Add(5 * time.Second); u.wants(u.last) && time.Now().Before(end); {
		time.Sleep(10 * time.Millisecond)
	}
	open("false") // the install failed: not again on every page load
}
