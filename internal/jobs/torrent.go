package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sadatdaniel/getaload/internal/engine"
	"github.com/sadatdaniel/getaload/internal/extract"
	"github.com/sadatdaniel/getaload/internal/store"
)

// torrentOf returns the running torrent of a job.
func (m *Manager) torrentOf(id string) (engine.Torrent, error) {
	if _, err := m.get(id); err != nil {
		return nil, err
	}
	m.mu.Lock()
	r := m.run[id]
	m.mu.Unlock()
	if r == nil {
		return nil, ErrNotRunning
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.tor == nil {
		return nil, ErrNotRunning
	}
	return r.tor, nil
}

func (m *Manager) Peers(id string) ([]engine.Peer, error) {
	t, err := m.torrentOf(id)
	if err != nil {
		return nil, err
	}
	return t.Peers(), nil
}

type PieceView struct {
	engine.Swarm
	Runs []engine.PieceRun `json:"runs"`
	Hint string            `json:"hint"`
}

func (m *Manager) Pieces(id string) (PieceView, error) {
	t, err := m.torrentOf(id)
	if err != nil {
		return PieceView{}, err
	}
	sw := t.Swarm()
	return PieceView{Swarm: sw, Runs: t.Pieces(), Hint: m.hint(sw, t.Stats())}, nil
}

// hint explains in plain words why a torrent is slow or stalled (scope §5.9).
func (m *Manager) hint(sw engine.Swarm, st engine.Stats) string {
	switch {
	case sw.Pieces == 0:
		return "Fetching metadata: waiting for a peer to send the torrent's file list."
	case st.Total > 0 && st.Completed >= st.Total:
		return "Complete."
	case sw.Peers == 0:
		return "No peers connected. The trackers may be down or the torrent may have no seeders; with DHT off, trackers are the only source of peers."
	case sw.Seeders == 0 && sw.Availability < 1:
		return fmt.Sprintf("No complete copy among connected peers (availability %.2f). It can only finish if a seeder appears.", sw.Availability)
	}
	if m.o.Limiter != nil && float64(m.o.Limiter.Limit()) > 0 && st.DownRate >= 0.9*float64(m.o.Limiter.Limit()) {
		return "Limited by your download speed limit."
	}
	if st.DownRate < 10<<10 {
		return fmt.Sprintf("Connected to %d peers (%d seeders), but they are sending little data. They may be busy or choking us; an open incoming port usually helps.", sw.Peers, sw.Seeders)
	}
	return ""
}

func (m *Manager) Trackers(id string) ([][]string, error) {
	t, err := m.torrentOf(id)
	if err != nil {
		return nil, err
	}
	return t.Trackers(), nil
}

// SetTrackers replaces the tracker list now and remembers it for restarts.
func (m *Manager) SetTrackers(id string, tiers [][]string) error {
	t, err := m.torrentOf(id)
	if err != nil {
		return err
	}
	t.SetTrackers(tiers)
	j, err := m.get(id)
	if err != nil {
		return err
	}
	var meta torMeta
	json.Unmarshal(j.Meta, &meta)
	meta.Trackers = tiers
	b, _ := json.Marshal(meta)
	return store.SetJob(m.o.DB, id, map[string]any{"meta": json.RawMessage(b)})
}

// Recheck verifies the data on disk in the background.
func (m *Manager) Recheck(id string) error {
	t, err := m.torrentOf(id)
	if err != nil {
		return err
	}
	store.SetJob(m.o.DB, id, map[string]any{"state": "checking"})
	go func() {
		err := t.Recheck(context.Background())
		f := map[string]any{"state": "downloading"}
		if err != nil {
			f["error"] = "recheck: " + err.Error()
		}
		store.SetJob(m.o.DB, id, f)
	}()
	return nil
}

// Files lists a torrent's files. One that is not running is read from its .torrent file: what it has of each is then
// known only when it is done (-1 otherwise).
func (m *Manager) Files(id string) ([]engine.File, error) {
	j, err := m.get(id)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	eng := m.eng
	m.mu.Unlock()
	if eng != nil { // also while paused
		if t, ok := eng.Get(j.InfoHash); ok && t.Files() != nil {
			return t.Files(), nil
		}
	}
	var meta torMeta
	json.Unmarshal(j.Meta, &meta)
	if len(meta.Torrent) == 0 {
		if _, err := m.torrentOf(id); err != nil { // a magnet link: its files are known only while it runs
			return nil, err
		}
		return nil, errors.New("metadata not available yet")
	}
	_, files, err := engine.Inspect(meta.Torrent)
	for i := range files {
		if p := meta.Files[i]; p != "" {
			files[i].Priority = p
		}
		switch {
		case j.State != "done":
			files[i].Completed = -1
		case files[i].Priority != "skip":
			files[i].Completed = files[i].Length
		}
	}
	return files, err
}

// wanted is the size of what is not skipped.
func wanted(files []engine.File) (n int64) {
	for _, f := range files {
		if f.Priority != "skip" {
			n += f.Length
		}
	}
	return n
}

var errNothingLeft = errors.New("at least one file has to stay")

// SetFilePriority sets skip, normal or high for one file, now and after restarts.
func (m *Manager) SetFilePriority(id string, index int, prio string) error {
	p, ok := filePriority[prio]
	if !ok {
		return fmt.Errorf("priority must be skip, normal or high")
	}
	files, err := m.Files(id)
	if err != nil {
		return err
	}
	if index < 0 || index >= len(files) {
		return fmt.Errorf("file index %d out of range", index)
	}
	files[index].Priority = prio
	total := wanted(files)
	if total == 0 && prio == "skip" {
		return errNothingLeft
	}
	j, err := m.get(id)
	if err != nil {
		return err
	}
	// ponytail: a finished torrent stays as it is; let it run again for a file that was left out when people ask.
	if j.State == "done" {
		return errors.New("this download is finished; add it again to choose other files")
	}
	m.mu.Lock()
	eng := m.eng
	m.mu.Unlock()
	if eng != nil {
		if t, ok := eng.Get(j.InfoHash); ok && t.Files() != nil {
			t.SetFilePriority(index, p)
		}
	}
	var meta torMeta
	json.Unmarshal(j.Meta, &meta)
	if meta.Files == nil {
		meta.Files = map[int]string{}
	}
	meta.Files[index] = prio
	b, _ := json.Marshal(meta)
	return store.SetJob(m.o.DB, id, map[string]any{"meta": json.RawMessage(b), "total": total})
}

// postProcess runs the post-completion steps on finished files (paths relative to the download
// folder) and returns archives to delete later plus a note for the job's error field. Failures here
// never fail the download itself.
func (m *Manager) postProcess(ctx context.Context, r *runner, id string, override *Post, paths []string) (archives []string) {
	p := m.post(override)
	if !p.Extract {
		return nil
	}
	var notes []string
	for _, rel := range paths {
		if !extract.IsArchive(rel) {
			continue
		}
		store.SetJob(m.o.DB, id, map[string]any{"state": "extracting"})
		free, _ := m.o.FreeSpace(m.o.Downloads)
		res, err := extract.Extract(ctx, filepath.Join(m.o.Downloads, rel), extract.Limits{MaxBytes: max(free-m.o.DiskReserve, 1)})
		if err != nil {
			notes = append(notes, fmt.Sprintf("%s: %v", filepath.Base(rel), err))
			continue
		}
		if p.DeleteArchive {
			archives = append(archives, rel)
		}
		_ = res
	}
	if len(notes) > 0 {
		r.mu.Lock()
		r.reason = "unpack: " + strings.Join(notes, "; ")
		r.mu.Unlock()
	}
	return archives
}

func (m *Manager) removeFiles(rels []string) {
	root, err := os.OpenRoot(m.o.Downloads)
	if err != nil {
		return
	}
	defer root.Close()
	for _, rel := range rels {
		root.Remove(rel)
	}
}

// publicTrackers keeps plain announce URLs only. Anything with a query, credentials or a long
// path token may carry a private passkey and is never stored.
func publicTrackers(tiers [][]string) []string {
	var out []string
	seen := map[string]bool{}
	for _, tier := range tiers {
		for _, s := range tier {
			u, err := url.Parse(s)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "udp") ||
				u.RawQuery != "" || u.User != nil || len(s) > 120 {
				continue
			}
			ok := true
			for _, seg := range strings.Split(u.Path, "/") {
				if len(seg) >= 20 { // passkey-like path segment, e.g. /a1b2c3.../announce
					ok = false
				}
			}
			if ok && !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
	}
	return out
}

// addLearnedTrackers appends the best remembered trackers, one tier each, to a public torrent.
func (m *Manager) addLearnedTrackers(t engine.Torrent) {
	top, err := store.TopTrackers(m.o.DB, 10)
	if err != nil || len(top) == 0 {
		return
	}
	tiers := t.Trackers()
	have := map[string]bool{}
	for _, tier := range tiers {
		for _, u := range tier {
			have[u] = true
		}
	}
	added := false
	for _, lt := range top {
		if !have[lt.URL] {
			tiers = append(tiers, []string{lt.URL})
			added = true
		}
	}
	if added {
		t.SetTrackers(tiers)
	}
}

// largest is the biggest file that is not skipped (the video), -1 without any.
func largest(files []engine.File) int {
	best := -1
	for i, f := range files {
		if f.Priority != "skip" && (best < 0 || f.Length > files[best].Length) {
			best = i
		}
	}
	return best
}

// TorrentStatus reports the torrent engine's listening port and peers. running is false until the first torrent
// job starts the engine (it starts lazily, so a server without torrents never opens the port).
func (m *Manager) TorrentStatus() (port int, running bool, peers, incoming int, lastIncoming time.Time) {
	m.mu.Lock()
	e := m.eng
	m.mu.Unlock()
	if e == nil {
		return 0, false, 0, 0, time.Time{}
	}
	peers, incoming, lastIncoming = e.PeerCounts()
	return e.Port(), true, peers, incoming, lastIncoming
}
