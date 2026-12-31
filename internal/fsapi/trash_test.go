package fsapi

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func put(t *testing.T, root, p string, size int) {
	t.Helper()
	os.MkdirAll(filepath.Dir(filepath.Join(root, p)), 0o755)
	if err := os.WriteFile(filepath.Join(root, p), make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTrash(t *testing.T) {
	root := t.TempDir()
	f, err := New(root, []byte("k"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	put(t, root, "Series/S1/one.mkv", 100)
	put(t, root, "Series/S1/two.mkv", 50)
	put(t, root, "Series/S1/two.srt", 7)

	file, err := f.Trash("/Series/S1/one.mkv")
	if err != nil {
		t.Fatal(err)
	}
	dir, err := f.Trash("/Series") // a folder whose only entry is a folder: still /Series, not /Series/S1
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.Trashed()
	if err != nil || len(got) != 2 {
		t.Fatalf("trash: %+v %v", got, err)
	}
	for _, x := range got {
		if x.ID == file && (x.Path != "/Series/S1/one.mkv" || x.Size != 100 || x.Dir) {
			t.Errorf("file: %+v", x)
		}
		if x.ID == dir && (x.Path != "/Series" || x.Name != "Series" || x.Size != 57 || !x.Dir) {
			t.Errorf("folder: %+v", x)
		}
		if time.Since(x.DeletedAt) > time.Minute {
			t.Errorf("deleted at %v", x.DeletedAt)
		}
	}

	// It is in nobody's way: no list, search, media, largest files or ZIP shows it, and no path leads into it.
	if es, _ := f.List("/"); len(es) != 0 {
		t.Errorf("listed: %+v", es)
	}
	if es, _ := f.Media(10); len(es) != 0 {
		t.Errorf("media: %+v", es)
	}
	if es, _ := f.Largest(10); len(es) != 0 {
		t.Errorf("largest: %+v", es)
	}
	var z bytes.Buffer
	if err := f.Zip(&z, "/"); err != nil || strings.Contains(z.String(), "one.mkv") {
		t.Errorf("zip holds the trash (%v)", err)
	}
	inside := trashDir + "/" + file + "/Series/S1/one.mkv"
	for _, p := range []string{trashDir, "/" + inside, "/x/../" + inside} {
		if _, err := f.Stat(p); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Stat(%s): %v", p, err)
		}
		if err := f.Remove(p); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Remove(%s): %v", p, err)
		}
		if _, err := f.Trash(p); err == nil {
			t.Errorf("Trash(%s) worked", p)
		}
	}
	if u, err := f.Usage(); err != nil || u.Trash != 157 {
		t.Errorf("usage: %+v %v", u, err)
	}

	// Back where it was, also when its folder is gone; what took its place stays.
	if p, err := f.Restore(file); err != nil || p != "/Series/S1/one.mkv" {
		t.Fatalf("restore: %q %v", p, err)
	}
	if p, err := f.Restore(dir); err != nil || p != "/Series (1)" {
		t.Fatalf("restore beside another: %q %v", p, err)
	}
	if b, err := os.ReadFile(filepath.Join(root, "Series (1)", "S1", "two.mkv")); err != nil || len(b) != 50 {
		t.Fatalf("restored folder: %v", err)
	}
	if got, _ := f.Trashed(); len(got) != 0 {
		t.Fatalf("left in the trash: %+v", got)
	}

	for _, id := range []string{"", "..", "../Series", "1-1-aaaaaaaa", "1-1-aaaaaaaa/..", file} {
		if _, err := f.Restore(id); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Restore(%q): %v", id, err)
		}
		if id != "" && !errors.Is(f.EmptyTrash(id), fs.ErrNotExist) {
			t.Errorf("EmptyTrash(%q) worked", id)
		}
	}
	if _, err := f.Trash("/"); !errors.Is(err, ErrBadPath) {
		t.Errorf("trashed the root: %v", err)
	}

	a, _ := f.Trash("/Series/S1/one.mkv")
	put(t, root, "b.txt", 5)
	f.Trash("/b.txt")
	if err := f.EmptyTrash(a); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.Trashed(); len(got) != 1 || got[0].Path != "/b.txt" {
		t.Fatalf("after emptying one: %+v", got)
	}
	if err := f.EmptyTrash(""); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.Trashed(); len(got) != 0 {
		t.Fatalf("after emptying all: %+v", got)
	}
}

// Old deletions go by themselves, and the oldest go first when a download needs the room, whoever's they are.
func TestTrashGoes(t *testing.T) {
	root := t.TempDir()
	f, err := New(root, []byte("k"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	at := func(days int, who, name string, size int) {
		when := time.Now().Add(-time.Duration(days)*24*time.Hour - time.Minute).Unix()
		put(t, root, filepath.Join(who, trashDir, fmt.Sprintf("%d-1-%08x", when, days), name), size)
	}
	at(8, "users/maya", "eight.mkv", 10)
	at(6, "users/sam", "six.mkv", 100)
	at(4, "users/maya", "four.mkv", 100)
	at(1, "", "one.mkv", 100)
	put(t, root, trashDir+"/mine/keep.txt", 1000) // put there by hand: not ours to delete
	left := func() string {
		var out []string
		filepath.WalkDir(root, func(p string, d fs.DirEntry, _ error) error {
			if !d.IsDir() {
				out = append(out, d.Name())
			}
			return nil
		})
		return strings.Join(out, " ")
	}

	if err := f.ExpireTrash(time.Now().Add(-TrashKeep)); err != nil {
		t.Fatal(err)
	}
	if l := left(); strings.Contains(l, "eight") || !strings.Contains(l, "six") {
		t.Fatalf("after a week: %s", l)
	}
	if f.MakeRoom(301) {
		t.Fatal("there is not that much")
	}
	if l := left(); !strings.Contains(l, "six") {
		t.Fatalf("deleted although it does not help: %s", l)
	}
	if !f.MakeRoom(101) {
		t.Fatal("no room made")
	}
	if l := left(); strings.Contains(l, "six") || strings.Contains(l, "four") || !strings.Contains(l, "one.mkv") {
		t.Fatalf("not the oldest first: %s", l)
	}
	if f.MakeRoom(1); !strings.Contains(left(), "keep.txt") {
		t.Fatal("deleted something that is not a deletion")
	}
}
