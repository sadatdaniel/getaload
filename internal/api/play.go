package api

import (
	"context"
	"net/http"
	"strconv"

	"github.com/danielgtaylor/huma/v2"

	"github.com/sadatdaniel/getaload/internal/config"
	"github.com/sadatdaniel/getaload/internal/playback"
	"github.com/sadatdaniel/getaload/internal/tools"
)

func (s *server) playRoutes(api huma.API) {
	s.convert.Store(s.Cfg.Playback.Convert)
	type videoContents struct {
		playback.Info
		Convert bool `json:"convert" doc:"the server may convert the picture for browsers that can't decode it"`
	}
	huma.Register(api, op("fs-video", "GET", "/v1/fs/video", "read",
		"What is inside a video, so a browser can choose between the file itself (/v1/raw) and a repackaged stream (/v1/play)"),
		func(ctx context.Context, in *pathIn) (*struct{ Body videoContents }, error) {
			f, err := s.fs(ctx)
			if err != nil {
				return nil, err
			}
			file, err := f.Open(in.Path)
			if err != nil {
				return nil, fsErr(err)
			}
			defer file.Close()
			bin, ok := s.ffmpeg("ffprobe")
			if !ok {
				return nil, huma.Error503ServiceUnavailable(noFFmpeg)
			}
			i, err := playback.Probe(ctx, bin, file)
			if err != nil {
				return nil, huma.Error422UnprocessableEntity(err.Error())
			}
			return body(videoContents{i, s.convert.Load()}), nil
		})
	type playbackSettings struct {
		Convert bool `json:"convert" doc:"convert pictures this browser can't decode (HEVC in Firefox, old AVI files): needs a lot of processor"`
	}
	huma.Register(api, op("playback-settings", "GET", "/v1/playback", "read", "Settings for watching in a browser"),
		func(context.Context, *struct{}) (*struct{ Body playbackSettings }, error) {
			return body(playbackSettings{s.convert.Load()}), nil
		})
	huma.Register(api, op("playback-set", "PUT", "/v1/playback", "admin", "Change the settings for watching in a browser"),
		func(_ context.Context, in *struct{ Body playbackSettings }) (*struct{}, error) {
			if err := config.Set(s.CfgPath, "playback.convert", in.Body.Convert); err != nil {
				return nil, err
			}
			s.convert.Store(in.Body.Convert)
			return nil, nil
		})
}

const noFFmpeg = "ffmpeg is not installed on the server (sudo apt-get install ffmpeg)"

func (s *server) ffmpeg(name string) (string, bool) { return tools.Find(name, s.Cfg.Paths.Data) }

// play streams a video as fragmented MP4: GET /v1/play/{path}?t=seconds&a=track&convert=1, with a token or the signed
// link of /v1/raw (it gives access to the same file). Players use the file itself whenever they can.
func (s *server) play(w http.ResponseWriter, r *http.Request) {
	p := r.PathValue("path")
	f, _, ok := s.access(w, r, p)
	if !ok {
		return
	}
	q := r.URL.Query()
	o := playback.Options{Convert: q.Get("convert") == "1"}
	var err1, err2 error
	if v := q.Get("t"); v != "" {
		o.Start, err1 = strconv.ParseFloat(v, 64)
	}
	if v := q.Get("a"); v != "" {
		o.Audio, err2 = strconv.Atoi(v)
	}
	if err1 != nil || err2 != nil || !(o.Start >= 0 && o.Start < 1e7) || o.Audio < 0 || o.Audio > 99 {
		http.Error(w, "t must be seconds and a a track number", http.StatusBadRequest)
		return
	}
	if o.Convert && !s.convert.Load() {
		http.Error(w, "converting pictures is switched off on this server", http.StatusForbidden)
		return
	}
	file, err := f.Open(p)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	defer file.Close()
	bin, ok1 := s.ffmpeg("ffmpeg")
	probe, ok2 := s.ffmpeg("ffprobe")
	if !ok1 || !ok2 {
		http.Error(w, noFFmpeg, http.StatusServiceUnavailable)
		return
	}
	if o.Info, err = playback.Probe(r.Context(), probe, file); err != nil || o.Info.Video == nil {
		http.Error(w, "not a video the server can read", http.StatusUnprocessableEntity)
		return
	}
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Cache-Control", "no-store")
	fw := &firstWrite{ResponseWriter: w}
	if err := playback.Stream(r.Context(), bin, file, fw, o); err != nil && r.Context().Err() == nil {
		if !fw.wrote {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		panic(http.ErrAbortHandler) // cut the answer short, so the browser doesn't take it for the end of the film
	}
}

type firstWrite struct {
	http.ResponseWriter
	wrote bool
}

func (f *firstWrite) Write(b []byte) (int, error) { f.wrote = true; return f.ResponseWriter.Write(b) }
