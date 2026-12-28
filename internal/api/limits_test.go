package api

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sadatdaniel/getaload/internal/engine"
	"github.com/sadatdaniel/getaload/internal/store"
)

// Torrents with many pieces have .torrent files of several MB.
func TestLargeTorrentFileIsAccepted(t *testing.T) {
	srv, _ := newTestServer(t)
	f := filepath.Join(t.TempDir(), "big.bin")
	os.WriteFile(f, []byte("x"), 0o644)
	tb, err := engine.Create(f, []string{"http://tracker.invalid/" + strings.Repeat("a", 2<<20)})
	if err != nil {
		t.Fatal(err)
	}
	code, b := call(t, srv, "POST", "/v1/jobs", "write-tok", `{"torrent":"`+base64.StdEncoding.EncodeToString(tb)+`"}`)
	if code != 201 {
		t.Fatalf("a %d MB .torrent: %d %.200s", len(tb)>>20, code, b)
	}
}

// Cleaning up leftovers must not delete what a running video download is writing, nor a finished file that happens
// to be called .part.
func TestCleanupKeepsFilesInUse(t *testing.T) {
	srv, cfgPath := newTestServer(t)
	dir := filepath.Dir(cfgPath)
	db, err := store.Open(filepath.Join(dir, "getaload.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Now().Unix()
	store.InsertJob(db, store.Job{ID: "v", Kind: "video", Want: "running", State: "downloading", Created: now, Updated: now})
	store.InsertJob(db, store.Job{ID: "w", Kind: "web", Want: "running", State: "done", Path: "book.part", Created: now, Updated: now})
	video, book := filepath.Join(dir, "dl", "Clip [abc].mp4.part"), filepath.Join(dir, "dl", "book.part")
	os.WriteFile(video, []byte("half a video"), 0o644)
	os.WriteFile(book, []byte("finished"), 0o644)
	call(t, srv, "POST", "/v1/cleanup", "write-tok", "")
	for _, f := range []string{video, book} {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("cleanup deleted %s", filepath.Base(f))
		}
	}
}
