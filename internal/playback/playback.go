// Package playback repackages videos for browsers, which play few containers and no Dolby or DTS sound: ffmpeg turns
// the file into a fragmented MP4 while it is watched. The picture is copied whenever the browser can decode it (cheap);
// converting it to H.264 is the expensive last resort. One ffmpeg per viewer, started at the asked position and killed
// when the viewer leaves: no temporary files, nothing to clean up. The apps play the originals with mpv.
package playback

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Only plain media containers, and only this one file: a "video" that is really a playlist (HLS, DASH, concat) could
// make ffmpeg open other files of the server or web addresses.
var inputOnly = []string{"-protocol_whitelist", "file",
	"-format_whitelist", "matroska,webm,mov,mp4,m4a,3gp,3g2,mj2,avi,mpegts,flv,asf,ogg,mpeg,mpegvideo"}

// The open file is handed over as descriptor 3, so ffmpeg reads exactly what os.Root resolved, whatever its name.
const input = "/proc/self/fd/3"

type Info struct {
	Container string   `json:"container" doc:"mkv (also webm), mp4 (also mov) or other"`
	Duration  float64  `json:"duration" doc:"seconds"`
	Video     *Picture `json:"video,omitempty"`
	Audio     []Sound  `json:"audio"`
}

type Picture struct {
	Codec  string `json:"codec" doc:"ffmpeg's name, e.g. h264, hevc, av1, vp9, mpeg4"`
	Mime   string `json:"mime,omitempty" doc:"RFC 6381 name to ask the browser about, e.g. avc1.640028; empty: no browser plays it"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type Sound struct {
	Codec    string `json:"codec"`
	Copy     bool   `json:"copy" doc:"browsers play this sound as it is"`
	Channels int    `json:"channels"`
	Language string `json:"language,omitempty"`
	Title    string `json:"title,omitempty"`
	Default  bool   `json:"default,omitempty"`
}

// Sound every current browser plays inside MP4. (MP3 is missing in Chrome.)
var copyAudio = []string{"aac", "opus", "flac"}

// Probe says what is inside a video.
func Probe(ctx context.Context, ffprobe string, f *os.File) (Info, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	args := append(slices.Clone(inputOnly), "-v", "error", "-of", "json", "-show_entries",
		"format=format_name,duration:stream=codec_type,codec_name,profile,level,width,height,pix_fmt,channels:"+
			"stream_tags=language,title:stream_disposition=default,attached_pic", input)
	cmd := exec.CommandContext(ctx, ffprobe, args...)
	cmd.ExtraFiles = []*os.File{f}
	var stderr tail
	cmd.Stderr = &stderr
	b, err := cmd.Output()
	if err != nil {
		return Info{}, fmt.Errorf("not a video the server can read: %s", stderr.last(err))
	}
	return parse(b)
}

func parse(b []byte) (Info, error) {
	var p struct {
		Format struct {
			Name     string `json:"format_name"`
			Duration string
		}
		Streams []struct {
			Type     string `json:"codec_type"`
			Codec    string `json:"codec_name"`
			Profile  string
			Level    int
			Width    int
			Height   int
			PixFmt   string `json:"pix_fmt"`
			Channels int
			Tags     struct{ Language, Title string }
			Disp     struct {
				Default  int
				Attached int `json:"attached_pic"`
			} `json:"disposition"`
		}
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return Info{}, err
	}
	out := Info{Container: "other", Audio: []Sound{}}
	switch {
	case strings.HasPrefix(p.Format.Name, "matroska"):
		out.Container = "mkv"
	case strings.HasPrefix(p.Format.Name, "mov"):
		out.Container = "mp4"
	}
	out.Duration, _ = strconv.ParseFloat(p.Format.Duration, 64)
	for _, s := range p.Streams {
		switch {
		case s.Type == "video" && s.Disp.Attached == 0 && out.Video == nil: // attached: a cover picture
			out.Video = &Picture{Codec: s.Codec, Mime: mime(s.Codec, s.Profile, s.PixFmt, s.Level), Width: s.Width, Height: s.Height}
		case s.Type == "audio":
			out.Audio = append(out.Audio, Sound{Codec: s.Codec, Copy: slices.Contains(copyAudio, s.Codec), Channels: s.Channels,
				Language: s.Tags.Language, Title: s.Tags.Title, Default: s.Disp.Default == 1})
		}
	}
	return out, nil
}

// mime builds the codec name browsers want (RFC 6381). They check the family, profile and bit depth; the rest is
// close enough.
func mime(codec, profile, pix string, level int) string {
	ten := strings.Contains(pix, "10")
	switch codec {
	case "h264":
		idc, ok := map[string]string{"Constrained Baseline": "42E0", "Baseline": "4200", "Main": "4D00", "High": "6400", "High 10": "6E00"}[profile]
		if !ok || level <= 0 {
			return ""
		}
		return fmt.Sprintf("avc1.%s%02X", idc, level)
	case "hevc":
		if ten {
			return fmt.Sprintf("hvc1.2.4.L%d.B0", max(level, 93))
		}
		return fmt.Sprintf("hvc1.1.6.L%d.B0", max(level, 93))
	case "av1":
		if ten {
			return fmt.Sprintf("av01.0.%02dM.10", max(level, 0))
		}
		return fmt.Sprintf("av01.0.%02dM.08", max(level, 0))
	case "vp9":
		if ten {
			return "vp09.02.40.10"
		}
		return "vp09.00.40.08"
	}
	return ""
}

type Options struct {
	Start   float64 // seconds; the stream begins at the full picture before it
	Audio   int     // which sound track, counted from 0
	Convert bool    // the picture too (H.264): the browser cannot decode it
	Info    Info
}

// ErrBusy: this machine already converts as many pictures as it can keep up with.
var ErrBusy = errors.New("the server is converting another video; try again when that one has stopped")

var (
	copying    = make(chan struct{}, 8)
	converting = make(chan struct{}, max(1, runtime.NumCPU()/2))
)

// Stream writes the file from Start on as fragmented MP4 whose times are those of the original, until its end, an error
// or the viewer leaves (ctx).
func Stream(ctx context.Context, ffmpeg string, f *os.File, w io.Writer, o Options) error {
	slots := copying
	if o.Convert {
		slots = converting
	}
	select {
	case slots <- struct{}{}:
	case <-time.After(5 * time.Second): // a seek starts the new one a moment before the old one has gone
		return ErrBusy
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-slots }()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffmpeg, args(o)...)
	cmd.ExtraFiles = []*os.File{f}
	cmd.WaitDelay = 5 * time.Second
	var stderr tail
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	syscall.Setpriority(syscall.PRIO_PROCESS, cmd.Process.Pid, 10) // the server itself and its downloads come first
	if _, err := io.Copy(w, out); err != nil {
		cancel()
		cmd.Wait()
		return err
	}
	if err := cmd.Wait(); err != nil { // messages alone are no failure: it carries on after a damaged spot
		return errors.New(stderr.last(err))
	}
	return nil
}

func args(o Options) []string {
	start := o.Start
	if o.Info.Container == "other" {
		start = max(0, start-10) // no index of full pictures (TS): ffmpeg would begin at the one after
	}
	a := append([]string{"-nostdin", "-hide_banner", "-loglevel", "error"}, inputOnly...)
	a = append(a, "-ss", strconv.FormatFloat(start, 'f', 3, 64), "-noaccurate_seek", "-i", input,
		"-copyts", "-start_at_zero", "-map", "0:v:0", "-map", fmt.Sprintf("0:a:%d?", o.Audio), "-map_metadata", "-1", "-map_chapters", "-1")
	switch {
	case o.Convert:
		// ponytail: HDR is not tone-mapped (that is slower than real time on small servers), so its colours look pale.
		a = append(a, "-c:v", "libx264", "-preset", "ultrafast", "-crf", "23", "-maxrate", "6M", "-bufsize", "12M",
			"-vf", fmt.Sprintf("scale=-2:'min(%d,ih)'", height()), "-pix_fmt", "yuv420p", "-force_key_frames", "expr:gte(t,n_forced*2)")
	case o.Info.Video != nil && o.Info.Video.Codec == "hevc":
		a = append(a, "-c:v", "copy", "-tag:v", "hvc1")
	default:
		a = append(a, "-c:v", "copy")
	}
	// TS and AVI pack sound in ways MP4 doesn't take, so there it is always converted.
	if o.Info.Container != "other" && o.Audio < len(o.Info.Audio) && o.Info.Audio[o.Audio].Copy {
		a = append(a, "-c:a", "copy")
	} else {
		a = append(a, "-c:a", "aac", "-ac", "2", "-b:a", "192k") // ponytail: stereo; surround when someone has the speakers
	}
	return append(a, "-avoid_negative_ts", "disabled", "-max_muxing_queue_size", "1024",
		"-movflags", "+frag_keyframe+empty_moov+default_base_moof+frag_discont+negative_cts_offsets", "-f", "mp4", "pipe:1")
}

// height of a converted picture: what the machine can convert faster than it is watched.
func height() int {
	if runtime.NumCPU() <= 2 {
		return 720
	}
	return 1080
}

// tail keeps the end of ffmpeg's messages.
type tail struct{ buf bytes.Buffer }

func (t *tail) Write(b []byte) (int, error) {
	if t.buf.Len() > 8<<10 {
		t.buf.Reset()
	}
	return t.buf.Write(b)
}

func (t *tail) last(err error) string {
	ls := strings.Split(strings.TrimSpace(t.buf.String()), "\n")
	if s := ls[len(ls)-1]; s != "" {
		return strings.ReplaceAll(s, input+": ", "")
	}
	return fmt.Sprint(err)
}
