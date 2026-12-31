package fsapi

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// The trash: what people delete is moved here first, so it can come back. It never stands in the way: a download that
// needs the room empties it, oldest first (MakeRoom).
//
// Each deletion has a folder of its own, <when>-<depth>-<random>, with the original path inside. The disk alone says
// what it was, where it belongs and when it goes, so nothing can get out of step with it. depth is the number of names
// in the path: it tells a deleted folder from the one file inside it.
const trashDir = ".getaload-trash"

// TrashKeep is how long deleted files stay.
const TrashKeep = 7 * 24 * time.Hour

var trashName = regexp.MustCompile(`^([0-9]{1,18})-([1-9][0-9]{0,3})-[0-9a-f]{8}$`)

// ErrNoTrash: this can't be kept in the trash (a full disk, or a folder on another one); it can only be deleted for good.
var ErrNoTrash = errors.New("this can't go to the trash")

// Trashed is one deletion: Entry says what it was, and where.
type Trashed struct {
	ID string `json:"id"`
	Entry
	DeletedAt time.Time `json:"deletedAt"`
}

// hidden reports whether a path is the trash itself: it is no folder to look into, and nothing can be put there.
func hidden(c string) bool { return c == trashDir || strings.HasPrefix(c, trashDir+"/") }

// Trash moves a file or folder to the trash and returns what Restore takes.
func (f *FS) Trash(p string) (string, error) {
	c, err := clean(p)
	if err != nil {
		return "", err
	}
	if c == "." {
		return "", ErrBadPath
	}
	if _, err := f.root.Lstat(c); err != nil {
		return "", err
	}
	b := make([]byte, 4)
	rand.Read(b)
	id := fmt.Sprintf("%d-%d-%x", time.Now().Unix(), strings.Count(c, "/")+1, b)
	to := path.Join(trashDir, id, c)
	if err = f.root.MkdirAll(path.Dir(to), 0o755); err == nil {
		err = f.root.Rename(c, to)
	}
	if err == nil {
		return id, nil
	}
	f.root.RemoveAll(path.Join(trashDir, id))
	for _, no := range []error{syscall.EXDEV, syscall.ENOSPC, syscall.EDQUOT} {
		if errors.Is(err, no) {
			return "", fmt.Errorf("%w: %w", ErrNoTrash, err)
		}
	}
	return "", err
}

// original finds what a deletion holds: the path it had. A deletion that was cut off half-way holds nothing.
func (f *FS) original(id string) (string, error) {
	m := trashName.FindStringSubmatch(id)
	if m == nil {
		return "", fs.ErrNotExist
	}
	depth, _ := strconv.Atoi(m[2])
	p := ""
	for range depth {
		des, err := fs.ReadDir(f.root.FS(), path.Join(trashDir, id, p))
		if err != nil {
			return "", err
		}
		if len(des) != 1 {
			return "", fs.ErrNotExist
		}
		p = path.Join(p, des[0].Name())
	}
	return p, nil
}

// Trashed lists the trash, last deleted first.
func (f *FS) Trashed() ([]Trashed, error) {
	des, err := fs.ReadDir(f.root.FS(), trashDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	out := []Trashed{}
	for _, de := range des {
		p, err := f.original(de.Name())
		if err != nil {
			continue
		}
		at := path.Join(trashDir, de.Name(), p)
		fi, err := f.root.Lstat(at)
		if err != nil {
			continue
		}
		e := entry(p, fi)
		if e.Dir {
			e.Size = f.size(at)
		}
		out = append(out, Trashed{ID: de.Name(), Entry: e, DeletedAt: time.Unix(deletedAt(de.Name()), 0)})
	}
	slices.SortStableFunc(out, func(a, b Trashed) int { return b.DeletedAt.Compare(a.DeletedAt) })
	return out, nil
}

// Restore puts a deletion back where it was, as "name (1)" when something else took its place, and returns its path.
func (f *FS) Restore(id string) (string, error) {
	p, err := f.original(id)
	if err != nil {
		return "", err
	}
	if err := f.root.MkdirAll(path.Dir(p), 0o755); err != nil {
		return "", err
	}
	ext := path.Ext(p)
	to := p
	for i := 1; ; i++ {
		if _, err := f.root.Lstat(to); errors.Is(err, fs.ErrNotExist) {
			break
		} else if err != nil {
			return "", err
		}
		to = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(p, ext), i, ext)
	}
	if err := f.root.Rename(path.Join(trashDir, id, p), to); err != nil {
		return "", err
	}
	return "/" + to, f.root.RemoveAll(path.Join(trashDir, id))
}

// EmptyTrash deletes one deletion for good, or with "" all of them.
func (f *FS) EmptyTrash(id string) error {
	if id != "" {
		if _, err := f.original(id); err != nil {
			return err
		}
		return f.root.RemoveAll(path.Join(trashDir, id))
	}
	own, _ := fs.Glob(f.root.FS(), trashDir+"/*")
	return f.drop(own, func(string) bool { return true })
}

func deletedAt(p string) int64 {
	n, _ := strconv.ParseInt(strings.SplitN(path.Base(p), "-", 2)[0], 10, 64)
	return n
}

// deletions finds every person's, oldest first. For the whole download folder only.
func (f *FS) deletions() []string {
	own, _ := fs.Glob(f.root.FS(), trashDir+"/*")
	people, _ := fs.Glob(f.root.FS(), "users/*/"+trashDir+"/*")
	all := slices.DeleteFunc(append(own, people...), func(p string) bool { return !trashName.MatchString(path.Base(p)) })
	slices.SortStableFunc(all, func(a, b string) int { return int(deletedAt(a) - deletedAt(b)) })
	return all
}

// drop deletes those of paths that are deletions and are wanted gone; anything else in the trash folder isn't ours.
func (f *FS) drop(paths []string, want func(p string) bool) error {
	var errs []error
	for _, p := range paths {
		if trashName.MatchString(path.Base(p)) && want(p) {
			errs = append(errs, f.root.RemoveAll(p))
		}
	}
	return errors.Join(errs...)
}

// ExpireTrash deletes for good what was deleted before t, for every person.
func (f *FS) ExpireTrash(t time.Time) error {
	return f.drop(f.deletions(), func(p string) bool { return deletedAt(p) < t.Unix() })
}

// MakeRoom frees at least need bytes by deleting from the trash for good, oldest first, for every person: they share
// the disk. When all of it is not enough it touches nothing and returns false.
func (f *FS) MakeRoom(need int64) bool {
	var oldest []string
	for _, p := range f.deletions() {
		if need <= 0 {
			break
		}
		if n := f.size(p); n > 0 {
			oldest, need = append(oldest, p), need-n
		}
	}
	return need <= 0 && len(oldest) > 0 && f.drop(oldest, func(string) bool { return true }) == nil
}

// size is what the files in a folder take together.
func (f *FS) size(dir string) (n int64) {
	fs.WalkDir(f.root.FS(), dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if fi, err := d.Info(); err == nil {
				n += fi.Size()
			}
		}
		return nil
	})
	return n
}
