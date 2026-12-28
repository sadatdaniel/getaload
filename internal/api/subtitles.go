package api

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/sadatdaniel/getaload/internal/addons"
	"github.com/sadatdaniel/getaload/internal/config"
)

// Subtitle search (scope §17): the server recognises the title from a file name, asks the sources below, downloads
// the chosen subtitle and saves it next to the video. It has its own switch, so it works while add-ons are off.
// Subtitle files are also the only thing a client may send (never video or other files).

// subtitleSources answer title searches (Cinemeta) and subtitle lists (OpenSubtitles). Contacted only on a search.
var subtitleSources = []string{"https://v3-cinemeta.strem.io", "https://opensubtitles-v3.strem.io"}

const maxSubtitle = 5 << 20

var (
	videoExt   = regexp.MustCompile(`(?i)\.(mp4|mkv|webm|avi|mov|m4v|ts|m2ts|wmv|flv)$`)
	groupTag   = regexp.MustCompile(`^\[[^\]]*\]\s*`)
	episodeTag = regexp.MustCompile(`(?i)^(.+?)[ -]+(?:s(\d{1,2}) ?e(\d{1,3})|(\d{1,2})x(\d{2,3}))\b`)
	yearTag    = regexp.MustCompile(`^(.+)[ (\[]+((?:19|20)\d{2})\b`)
	releaseTag = regexp.MustCompile(`(?i)[ (\[]+(\d{3,4}p|4k|uhd|web|web-?dl|web-?rip|blu-?ray|b[rd]rip|dvd|dvdrip|hdtv|hdr|remux|[xh] ?26[45]|hevc|av1|proper|extended|unrated)\b.*$`)
	notWord    = regexp.MustCompile(`[^\p{L}\p{N}]+`)
	imdbID     = regexp.MustCompile(`\btt\d{6,10}\b`)
	langSuffix = regexp.MustCompile(`\.([A-Za-z]{2,3}(?:-[A-Za-z]{2,4})?)$`)
)

type titleGuess struct {
	Name    string `json:"name"`
	Year    string `json:"year,omitempty"`
	Season  int    `json:"season,omitempty"`
	Episode int    `json:"episode,omitempty"`
}

// guessTitle reads a title out of a file name ("Some.Show.S01E02.1080p.mkv") or what a person typed ("some show 1x2").
func guessTitle(s string) titleGuess {
	s = videoExt.ReplaceAllString(path.Base(s), "")
	s = strings.Join(strings.Fields(strings.NewReplacer(".", " ", "_", " ").Replace(s)), " ")
	if t := groupTag.ReplaceAllString(s, ""); t != "" {
		s = t
	}
	g := titleGuess{}
	if m := episodeTag.FindStringSubmatch(s); m != nil {
		s = m[1]
		g.Season, _ = strconv.Atoi(m[2] + m[4])
		g.Episode, _ = strconv.Atoi(m[3] + m[5])
	}
	if m := yearTag.FindStringSubmatch(s); m != nil {
		s, g.Year = m[1], m[2]
	}
	g.Name = strings.Trim(releaseTag.ReplaceAllString(s, ""), " -([")
	return g
}

type subtitleTitle struct {
	Type string `json:"type"`
	ID   string `json:"id"`
	Name string `json:"name"`
	Year string `json:"year,omitempty"`
}

type titlesOut struct {
	Guess  titleGuess      `json:"guess"`
	Titles []subtitleTitle `json:"titles" doc:"best match first"`
	Exact  bool            `json:"exact" doc:"the first title has the same name (or was asked by its IMDb id); if not, ask the person"`
}

func newTitle(typ string, m addons.Meta) subtitleTitle {
	t := subtitleTitle{Type: typ, ID: m.ID, Name: m.Name}
	if m.ReleaseInfo != nil {
		t.Year = fmt.Sprint(m.ReleaseInfo)
	}
	return t
}

func sameName(a, b string) bool {
	norm := func(s string) string { return strings.TrimSpace(notWord.ReplaceAllString(strings.ToLower(s), " ")) }
	return norm(a) == norm(b)
}

// rankTitles puts the same name and year first: the catalog's own search is loose.
func rankTitles(g titleGuess, ts []subtitleTitle) []subtitleTitle {
	score := func(t subtitleTitle) (n int) {
		if sameName(t.Name, g.Name) {
			n += 4
		}
		if g.Year != "" && strings.HasPrefix(t.Year, g.Year) {
			n += 2
		}
		if (t.Type == "series") == (g.Episode > 0) {
			n++
		}
		return n
	}
	slices.SortStableFunc(ts, func(a, b subtitleTitle) int { return cmp.Compare(score(b), score(a)) })
	return ts[:min(len(ts), 12)]
}

func (s *server) needSubtitles() error {
	if s.Addons == nil {
		return huma.Error503ServiceUnavailable("subtitle search is not available on this server")
	}
	if s.subtitlesOff.Load() {
		return huma.Error403Forbidden("subtitle search is switched off on this server")
	}
	return nil
}

func isSubtitleExt(ext string) bool {
	return slices.Contains([]string{".srt", ".vtt", ".ass", ".ssa", ".sub"}, ext)
}

// saveSubtitle writes stem+ext, or stem.2+ext and so on: never overwrites. Only text passes.
func (s *server) saveSubtitle(ctx context.Context, stem, ext string, data []byte) (*struct{ Body map[string]string }, error) {
	utf16 := bytes.HasPrefix(data, []byte{0xFF, 0xFE}) || bytes.HasPrefix(data, []byte{0xFE, 0xFF})
	if len(data) == 0 || len(data) > maxSubtitle || (!utf16 && bytes.IndexByte(data, 0) >= 0) {
		return nil, huma.Error400BadRequest("this is not a text subtitle file (at most 5 MiB)")
	}
	f, err := s.fs(ctx)
	if err != nil {
		return nil, err
	}
	for i := 1; i <= 50; i++ {
		p := stem + ext
		if i > 1 {
			p = stem + "." + strconv.Itoa(i) + ext
		}
		err := f.WriteNew(p, data)
		if err == nil {
			return body(map[string]string{"path": p}), nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, fsErr(err)
		}
	}
	return nil, huma.Error409Conflict("no free subtitle file name next to the video")
}

// besideVideo is the file name (without extension) of a subtitle in this language for a video.
func besideVideo(video, lang string) string {
	stem := "/" + strings.TrimPrefix(strings.TrimSuffix(video, path.Ext(video)), "/")
	lang = strings.Trim(regexp.MustCompile(`[^A-Za-z-]`).ReplaceAllString(lang, ""), "-")
	if lang != "" {
		stem += "." + lang
	}
	return stem
}

func (s *server) subtitleRoutes(api huma.API) {
	s.subtitlesOff.Store(s.Cfg.Subtitles.Off)
	type setting struct {
		Search bool `json:"search" doc:"people can search for subtitles; the server contacts Cinemeta and OpenSubtitles only then"`
	}
	huma.Register(api, op("subtitles-settings", "GET", "/v1/subtitles/settings", "read", "Whether subtitle search is on"),
		func(context.Context, *struct{}) (*struct{ Body setting }, error) {
			return body(setting{!s.subtitlesOff.Load()}), nil
		})
	huma.Register(api, op("subtitles-set", "PUT", "/v1/subtitles/settings", "admin", "Switch subtitle search on or off"),
		func(_ context.Context, in *struct{ Body setting }) (*struct{}, error) {
			s.subtitlesOff.Store(!in.Body.Search)
			return nil, config.Set(s.CfgPath, "subtitles.off", !in.Body.Search)
		})

	huma.Register(api, op("subtitles-titles", "GET", "/v1/subtitles/titles", "read",
		"Recognise a film or episode from a file name, typed text or an IMDb link"),
		func(ctx context.Context, in *struct {
			Q string `query:"q" required:"true" minLength:"1" maxLength:"300"`
		}) (*struct{ Body titlesOut }, error) {
			if err := s.needSubtitles(); err != nil {
				return nil, err
			}
			g := guessTitle(in.Q)
			if g.Name == "" {
				return body(titlesOut{Guess: g, Titles: []subtitleTitle{}}), nil
			}
			adds, err := s.subtitleAddons(ctx)
			if err != nil {
				return nil, err
			}
			ts := []subtitleTitle{}
			// The catalog's search misses some films; their IMDb id always works.
			if id := imdbID.FindString(in.Q); id != "" {
				for _, a := range adds {
					for _, typ := range []string{"movie", "series"} {
						if !a.Handles("meta", typ, id) {
							continue
						}
						if m, err := s.Addons.Meta(ctx, a, typ, id); err == nil && m.ID == id && m.Name != "" {
							return body(titlesOut{Guess: g, Titles: append(ts, newTitle(typ, m)), Exact: true}), nil
						}
					}
				}
				return body(titlesOut{Guess: g, Titles: ts}), nil
			}
			for _, row := range s.searchCatalogs(ctx, adds, g.Name) {
				for _, m := range row.Metas {
					t := newTitle(row.Type, m)
					if (t.Type == "movie" || t.Type == "series") && !slices.ContainsFunc(ts, func(o subtitleTitle) bool { return o.ID == t.ID }) {
						ts = append(ts, t)
					}
				}
			}
			ts = rankTitles(g, ts)
			return body(titlesOut{Guess: g, Titles: ts, Exact: len(ts) > 0 && sameName(ts[0].Name, g.Name)}), nil
		})

	huma.Register(api, op("subtitles", "GET", "/v1/subtitles", "read", "Subtitles for a title, in every language"),
		func(ctx context.Context, in *struct {
			Type     string `query:"type" required:"true" enum:"movie,series"`
			ID       string `query:"id" required:"true" doc:"title id, or an episode id such as tt0108778:1:1"`
			Filename string `query:"filename"`
		}) (*struct{ Body []addons.Subtitle }, error) {
			if err := s.needSubtitles(); err != nil {
				return nil, err
			}
			adds, err := s.subtitleAddons(ctx)
			if err != nil {
				return nil, err
			}
			adds = slices.DeleteFunc(adds, func(a addons.Addon) bool { return !a.Handles("subtitles", in.Type, in.ID) })
			var failed error
			lists := make([][]addons.Subtitle, len(adds))
			for i, a := range adds {
				if lists[i], err = s.Addons.Subtitles(ctx, a, in.Type, in.ID, [][2]string{{"filename", in.Filename}}); err != nil {
					failed = err
				}
			}
			out := slices.Concat(lists...)
			if len(out) == 0 && failed != nil {
				return nil, huma.Error502BadGateway("the subtitle service did not answer: " + failed.Error())
			}
			if out == nil {
				out = []addons.Subtitle{}
			}
			return body(out), nil
		})

	huma.Register(api, op("subtitles-save", "POST", "/v1/subtitles/save", "write",
		"Download a found subtitle on the server and save it next to a video (never overwrites)"),
		func(ctx context.Context, in *struct {
			Body struct {
				URL   string `json:"url" minLength:"8"`
				Video string `json:"video" minLength:"1" doc:"the video's path in the download folder"`
				Lang  string `json:"lang,omitempty"`
			}
		}) (*struct{ Body map[string]string }, error) {
			if err := s.needSubtitles(); err != nil {
				return nil, err
			}
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, in.Body.URL, nil)
			if err != nil || (req.URL.Scheme != "https" && req.URL.Scheme != "http") {
				return nil, huma.Error400BadRequest("invalid subtitle URL")
			}
			req.Header.Set("User-Agent", addons.UserAgent)
			resp, err := s.Addons.HTTP.Do(req)
			if err != nil {
				return nil, huma.Error502BadGateway(err.Error())
			}
			defer resp.Body.Close()
			data, err := io.ReadAll(io.LimitReader(resp.Body, maxSubtitle+1))
			if err != nil || resp.StatusCode != http.StatusOK || len(data) == 0 {
				return nil, huma.Error502BadGateway("could not download the subtitle")
			}
			ext := strings.ToLower(path.Ext(req.URL.Path))
			if !isSubtitleExt(ext) {
				ext = ".srt"
			}
			return s.saveSubtitle(ctx, besideVideo(in.Body.Video, in.Body.Lang), ext, data)
		})

	upload := op("subtitles-upload", "POST", "/v1/subtitles/upload", "write",
		"Save a subtitle file from this device (text subtitles only, at most 5 MiB, never overwrites)")
	upload.MaxBodyBytes = maxSubtitle*4/3 + 4096 // base64
	huma.Register(api, upload,
		func(ctx context.Context, in *struct {
			Body struct {
				Name  string `json:"name" minLength:"5" maxLength:"255"`
				Data  []byte `json:"data" doc:"the file, base64"`
				Video string `json:"video,omitempty" doc:"name it after this video, so players find it"`
				Dir   string `json:"dir,omitempty" doc:"without video: keep its name, in this folder"`
			}
		}) (*struct{ Body map[string]string }, error) {
			name := path.Base(strings.ReplaceAll(in.Body.Name, `\`, "/"))
			ext := strings.ToLower(path.Ext(name))
			if !isSubtitleExt(ext) {
				return nil, huma.Error400BadRequest("only subtitle files can be added (srt, vtt, ass, ssa, sub)")
			}
			stem := name[:len(name)-len(ext)]
			if in.Body.Video == "" {
				return s.saveSubtitle(ctx, path.Join("/", in.Body.Dir, stem), ext, in.Body.Data)
			}
			lang := ""
			if m := langSuffix.FindStringSubmatch(stem); m != nil {
				lang = m[1]
			}
			return s.saveSubtitle(ctx, besideVideo(in.Body.Video, lang), ext, in.Body.Data)
		})
}

// subtitleAddons loads the built-in sources; one that is down is skipped.
func (s *server) subtitleAddons(ctx context.Context) ([]addons.Addon, error) {
	out := s.loadAddons(ctx, subtitleSources)
	if len(out) == 0 {
		return nil, huma.Error502BadGateway("the subtitle service did not answer; try again later")
	}
	return out, nil
}
