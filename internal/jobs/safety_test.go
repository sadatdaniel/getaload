package jobs

// What a job may delete, read and write: only its own files, inside its user's folder.

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"

	"github.com/sadatdaniel/getaload/internal/store"
)

// Removing a cloud copy must never touch the local file it uploads.
func TestCancelCopyKeepsTheOriginal(t *testing.T) {
	dir := t.TempDir()
	db, _ := store.Open(filepath.Join(dir, "j.db"))
	defer db.Close()
	m := New(Options{DB: db, Downloads: dir}) // not running: the copy stays queued
	film := filepath.Join(dir, "film.mkv")
	os.WriteFile(film, []byte("the only copy"), 0o644)
	os.WriteFile(film+".part", []byte("another download"), 0o644)
	j, err := m.AddCopy(CopyRequest{Path: "film.mkv"})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Cancel(j.ID, true); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{film, film + ".part"} {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("removing the copy job deleted %s", filepath.Base(f))
		}
	}
}

// seedNamed seeds content under a torrent whose info.name is chosen by the attacker, for user u.
func seedNamed(t *testing.T, name string, data []byte) []byte {
	t.Helper()
	sdir := t.TempDir()
	os.WriteFile(filepath.Join(sdir, "x"), data, 0o644)
	info := metainfo.Info{PieceLength: 64 << 10}
	info.BuildFromFilePath(filepath.Join(sdir, "x"))
	info.Name = name
	ib, _ := bencode.Marshal(info)
	cfg := torrent.NewDefaultClientConfig()
	cfg.DataDir, cfg.NoDHT, cfg.DisablePEX, cfg.Seed, cfg.ListenPort = sdir, true, true, true, 0
	cfg.ListenHost = func(string) string { return "127.0.0.1" }
	cfg.DisableIPv6 = true
	seeder, err := torrent.NewClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { seeder.Close() })
	tracker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peer := append(net.ParseIP("127.0.0.1").To4(), 0, 0)
		binary.BigEndian.PutUint16(peer[4:], uint16(seeder.LocalPort()))
		b, _ := bencode.Marshal(map[string]any{"interval": 60, "peers": string(peer)})
		w.Write(b)
	}))
	t.Cleanup(tracker.Close)
	mi := &metainfo.MetaInfo{InfoBytes: ib, Announce: tracker.URL + "/announce"}
	if !strings.Contains(name, "..") && name != "." {
		os.Rename(filepath.Join(sdir, "x"), filepath.Join(sdir, name))
		st, err := seeder.AddTorrent(mi)
		if err != nil {
			t.Fatal(err)
		}
		st.VerifyDataContext(context.Background())
	}
	var buf bytes.Buffer
	mi.Write(&buf)
	return buf.Bytes()
}

// A torrent's own name decides its folder: one called ".." must not point the job at everybody's files.
func TestTorrentNameCannotLeaveTheUsersFolder(t *testing.T) {
	for _, name := range []string{"..", ".", "../bbbb", "a/../../bbbb", "../../outside"} {
		dir := t.TempDir()
		dl := filepath.Join(dir, "dl")
		victim := filepath.Join(dl, "users", "bbbb", "private.txt")
		os.MkdirAll(filepath.Dir(victim), 0o755)
		os.WriteFile(victim, []byte("private"), 0o644)
		mine := filepath.Join(dl, "users", "aaaa", "other.txt")
		os.MkdirAll(filepath.Dir(mine), 0o755)
		os.WriteFile(mine, []byte("mine"), 0o644)
		e := start(t, filepath.Join(dir, "j.db"), dl)
		j, _, err := e.m.Add(AddRequest{Torrent: seedNamed(t, name, payload(70<<10, 1)), User: "aaaa"})
		if err != nil {
			e.stop()
			continue // refused up front is fine too
		}
		for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
			if g, _ := e.m.Get(j.ID); g.Path != "" || g.State == "failed" {
				break
			}
		}
		g, _ := e.m.Get(j.ID)
		if g.Path != "" && (!strings.HasPrefix(g.Path, "users/aaaa/") || g.Path == "users/aaaa/") {
			t.Errorf("name %q: the job points at %q", name, g.Path)
		}
		e.m.Cancel(j.ID, true)
		for _, f := range []string{victim, mine} {
			if _, err := os.Stat(f); err != nil {
				t.Errorf("name %q: removing the torrent deleted %s", name, strings.TrimPrefix(f, dl))
			}
		}
		e.stop()
	}
}

// Unpacking after a torrent happens in the user's own folder.
func TestTorrentUnpacksInTheUsersFolder(t *testing.T) {
	var z bytes.Buffer
	zw := zip.NewWriter(&z)
	w, _ := zw.Create("readme.txt")
	w.Write([]byte("unpacked"))
	zw.Close()
	dir := t.TempDir()
	dl := filepath.Join(dir, "dl")
	os.MkdirAll(dl, 0o755)
	e := start(t, filepath.Join(dir, "j.db"), dl)
	j, _, err := e.m.Add(AddRequest{Torrent: seedNamed(t, "pack.zip", z.Bytes()), User: "aaaa", Post: &Post{Extract: true, DeleteArchive: true}})
	if err != nil {
		t.Fatal(err)
	}
	j = waitState(t, e.m, j.ID, "done", 20*time.Second)
	if b, err := os.ReadFile(filepath.Join(dl, "users", "aaaa", "pack", "readme.txt")); err != nil || string(b) != "unpacked" {
		t.Fatalf("not unpacked: %v (job note %q)", err, j.Error)
	}
	if _, err := os.Stat(filepath.Join(dl, "users", "aaaa", "pack.zip")); !os.IsNotExist(err) {
		t.Fatal("archive kept although it should be deleted")
	}
}
