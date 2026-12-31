package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sadatdaniel/getaload/internal/store"
)

// Deleting keeps a file for a while, for its owner only.
func TestTrashRoutes(t *testing.T) {
	srv, cfgPath := newTestServer(t)
	dir := filepath.Dir(cfgPath)
	call(t, srv, "POST", "/v1/users", "admin-tok", `{"name":"Maya","pin":"1111"}`)
	call(t, srv, "POST", "/v1/users", "admin-tok", `{"name":"Sam","pin":"2222"}`)
	maya, id := login(t, srv, "Maya", "1111", "laptop")
	sam, _ := login(t, srv, "Sam", "2222", "phone")
	home := filepath.Join(dir, "dl", "users", id)
	call(t, srv, "GET", "/v1/fs", maya, "") // creates her folder
	write := func(name string) { os.WriteFile(filepath.Join(home, name), []byte("0123456789"), 0o644) }
	remove := func(query string) string {
		t.Helper()
		code, b := call(t, srv, "DELETE", "/v1/fs?path="+query, maya, "")
		var out trashID
		if json.Unmarshal([]byte(b), &out); code != 200 {
			t.Fatalf("delete %s: %d %s", query, code, b)
		}
		return out.Trash
	}

	write("film.mkv")
	gone := remove("/film.mkv")
	if gone == "" {
		t.Fatal("not in the trash")
	}
	if _, b := call(t, srv, "GET", "/v1/fs", maya, ""); strings.Contains(b, "film") || strings.Contains(b, "trash") {
		t.Fatalf("still listed: %s", b)
	}
	if _, b := call(t, srv, "GET", "/v1/trash", maya, ""); !strings.Contains(b, `"path":"/film.mkv"`) || !strings.Contains(b, `"days":7`) {
		t.Fatalf("trash: %s", b)
	}
	if _, b := call(t, srv, "GET", "/v1/fs/usage", maya, ""); !strings.Contains(b, `"trash":10`) {
		t.Fatalf("usage: %s", b)
	}
	// Somebody else sees none of it and can't touch it.
	if _, b := call(t, srv, "GET", "/v1/trash", sam, ""); strings.Contains(b, "film") {
		t.Fatalf("Sam sees Maya's trash: %s", b)
	}
	if code, _ := call(t, srv, "POST", "/v1/trash/restore", sam, `{"id":"`+gone+`"}`); code != 404 {
		t.Fatalf("Sam restored Maya's file: %d", code)
	}
	if code, _ := call(t, srv, "DELETE", "/v1/trash?id="+gone, sam, ""); code != 404 {
		t.Fatalf("Sam emptied Maya's trash: %d", code)
	}
	call(t, srv, "DELETE", "/v1/trash", sam, "")

	write("film.mkv") // another one took its place
	if code, b := call(t, srv, "POST", "/v1/trash/restore", maya, `{"id":"`+gone+`"}`); code != 200 || !strings.Contains(b, `"/film (1).mkv"`) {
		t.Fatalf("restore: %d %s", code, b)
	}
	if id := remove("/film.mkv&forever=true"); id != "" {
		t.Fatalf("deleted for good, but %q is in the trash", id)
	}
	one := remove("/film%20(1).mkv")
	if code, b := call(t, srv, "DELETE", "/v1/trash?id="+one, maya, ""); code != 204 {
		t.Fatalf("empty one: %d %s", code, b)
	}
	if _, b := call(t, srv, "GET", "/v1/trash", maya, ""); !strings.Contains(b, `"items":[]`) {
		t.Fatalf("not empty: %s", b)
	}
}

// Removing a finished download with its files can be taken back; what is left of an unfinished one can't be used.
func TestRemovedDownloadGoesToTheTrash(t *testing.T) {
	srv, cfgPath := newTestServer(t)
	dir := filepath.Dir(cfgPath)
	db, err := store.Open(filepath.Join(dir, "getaload.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Now().Unix()
	for id, state := range map[string]string{"done": "done", "half": "paused", "lost": "done"} {
		store.InsertJob(db, store.Job{ID: id, Kind: "web", Want: "paused", State: state, Path: id + ".bin", Created: now, Updated: now})
	}
	os.WriteFile(filepath.Join(dir, "dl", "done.bin"), []byte("all of it"), 0o644)
	os.WriteFile(filepath.Join(dir, "dl", "half.bin.part"), []byte("half"), 0o644)
	for _, id := range []string{"done", "half", "lost"} { // the file of "lost" was deleted before
		if code, b := call(t, srv, "DELETE", "/v1/jobs/"+id+"?deleteFiles=true", "write-tok", ""); code != 204 {
			t.Fatalf("remove %s: %d %s", id, code, b)
		}
	}
	if _, b := call(t, srv, "GET", "/v1/trash", "read-tok", ""); !strings.Contains(b, `"/done.bin"`) || strings.Contains(b, "half") {
		t.Fatalf("trash: %s", b)
	}
	if es, _ := os.ReadDir(filepath.Join(dir, "dl")); len(es) != 2 { // the video of every test, and the trash
		t.Fatalf("left behind: %v", es)
	}
}
