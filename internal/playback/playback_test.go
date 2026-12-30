package playback

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestMime(t *testing.T) {
	for _, c := range []struct{ codec, profile, pix, want string }{
		{"h264", "High", "yuv420p", "avc1.640028"}, {"h264", "High 10", "yuv420p10le", "avc1.6E0028"},
		{"h264", "High 4:4:4 Predictive", "yuv444p", ""}, {"hevc", "Main 10", "yuv420p10le", "hvc1.2.4.L93.B0"},
		{"av1", "Main", "yuv420p", "av01.0.40M.08"}, {"mpeg4", "", "yuv420p", ""},
	} {
		if got := mime(c.codec, c.profile, c.pix, 40); got != c.want {
			t.Errorf("%s %s: %q, want %q", c.codec, c.profile, got, c.want)
		}
	}
}

func need(t *testing.T) {
	for _, b := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(b); err != nil {
			t.Skip(b + " is not installed")
		}
	}
}

func make1(t *testing.T, name string, a ...string) *os.File {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	a = append([]string{"-v", "error", "-f", "lavfi", "-i", "testsrc2=s=320x180:r=24:d=30", "-f", "lavfi", "-i", "sine=d=30"}, append(a, p)...)
	if b, err := exec.Command("ffmpeg", a...).CombinedOutput(); err != nil {
		t.Skipf("this ffmpeg cannot make the clip: %s", b)
	}
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

// first returns the codecs of a stream and the time its picture starts at.
func first(t *testing.T, b []byte) (string, float64) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "o.mp4")
	os.WriteFile(p, b, 0o600)
	c, _ := exec.Command("ffprobe", "-v", "error", "-show_entries", "stream=codec_name", "-of", "csv=p=0", p).Output()
	s, _ := exec.Command("ffprobe", "-v", "error", "-select_streams", "v", "-read_intervals", "%+#1", "-show_entries", "packet=pts_time", "-of", "csv=p=0", p).Output()
	at, _ := strconv.ParseFloat(strings.Trim(strings.TrimSpace(string(s)), ","), 64)
	return strings.Join(strings.Fields(string(c)), "+"), at
}

func TestStreamKeepsTheTimeline(t *testing.T) {
	need(t)
	x264 := []string{"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-g", "96"}
	mkv := make1(t, "dolby.mkv", append(x264, "-c:a", "ac3")...)
	ts := make1(t, "tv.ts", append(x264, "-c:a", "aac")...)
	avi := make1(t, "old.avi", "-c:v", "mpeg4", "-c:a", "mp3")
	for _, c := range []struct {
		f        *os.File
		start    float64
		convert  bool
		codecs   string
		from, to float64 // where the picture may begin: at a full picture at or before start
	}{
		{mkv, 0, false, "h264+aac", 0, 0.2}, {mkv, 17, false, "h264+aac", 16, 16.2}, {mkv, 17, true, "h264+aac", 16, 17.1},
		{ts, 17, false, "h264+aac", 4, 17}, {avi, 17, true, "h264+aac", 4, 17.1},
	} {
		i, err := Probe(context.Background(), "ffprobe", c.f)
		if err != nil || i.Video == nil || len(i.Audio) != 1 || i.Duration < 29 {
			t.Fatalf("%s: %+v %v", c.f.Name(), i, err)
		}
		var b bytes.Buffer
		if err := Stream(context.Background(), "ffmpeg", c.f, &b, Options{Start: c.start, Convert: c.convert, Info: i}); err != nil {
			t.Fatalf("%s: %v", c.f.Name(), err)
		}
		if codecs, at := first(t, b.Bytes()); codecs != c.codecs || at < c.from || at > c.to {
			t.Errorf("%s from %v: %s starting at %v, want %s in %v..%v", filepath.Base(c.f.Name()), c.start, codecs, at, c.codecs, c.from, c.to)
		}
	}
}

// A file that is really a playlist must not make ffmpeg open what it names.
func TestPlaylistsAreRefused(t *testing.T) {
	need(t)
	dir := t.TempDir()
	secret := make1(t, "secret.mkv", "-c:v", "mpeg4", "-c:a", "aac")
	for name, text := range map[string]string{
		"a.mkv": "ffconcat version 1.0\nfile '" + secret.Name() + "'\n",
		"b.mkv": "#EXTM3U\n#EXT-X-TARGETDURATION:9\n#EXTINF:9,\nfile://" + secret.Name() + "\n#EXT-X-ENDLIST\n",
	} {
		p := filepath.Join(dir, name)
		os.WriteFile(p, []byte(text), 0o600)
		f, _ := os.Open(p)
		defer f.Close()
		if i, err := Probe(context.Background(), "ffprobe", f); err == nil {
			t.Errorf("%s was read: %+v", name, i)
		}
		var b bytes.Buffer
		if err := Stream(context.Background(), "ffmpeg", f, &b, Options{}); err == nil || b.Len() > 0 {
			t.Errorf("%s was streamed (%d bytes, %v)", name, b.Len(), err)
		}
	}
}

type slow struct{ n int }

func (s *slow) Write(b []byte) (int, error) {
	s.n += len(b)
	time.Sleep(20 * time.Millisecond)
	return len(b), nil
}

func TestLeavingStopsTheWork(t *testing.T) {
	need(t)
	f := make1(t, "a.mkv", "-c:v", "libx264", "-preset", "ultrafast", "-c:a", "ac3")
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	began := time.Now()
	Stream(ctx, "ffmpeg", f, &slow{}, Options{Info: Info{Container: "mkv"}})
	if d := time.Since(began); d > 3*time.Second {
		t.Errorf("still working %v after the viewer left", d)
	}
	if len(copying) != 0 {
		t.Error("the slot was not given back")
	}
}
