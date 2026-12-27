package api

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sadatdaniel/getaload/internal/config"
)

func TestGuessTitle(t *testing.T) {
	for in, want := range map[string]titleGuess{
		"/Movies/Test Film (2008).mp4":                {Name: "Test Film", Year: "2008"},
		"Other.Clip.2010.1080p.WEB-DL.x264-GRP.mkv":   {Name: "Other Clip", Year: "2010"},
		"Some.Show.S01E02.Title.720p.mkv":             {Name: "Some Show", Season: 1, Episode: 2},
		"Some Show 2019 - 1x02.avi":                   {Name: "Some Show", Year: "2019", Season: 1, Episode: 2},
		"[Group] Some Show S02 E11 [1080p].mkv":       {Name: "Some Show", Season: 2, Episode: 11},
		"Future.City.2049.2017.2160p.BluRay.HEVC.mkv": {Name: "Future City 2049", Year: "2017"},
		"2001.A.Test.1968.mkv":                        {Name: "2001 A Test", Year: "1968"},
		"No.Year.Here.1080p.WEBRip.mkv":               {Name: "No Year Here"},
		"dr. no":                                      {Name: "dr no"},
		"1917.mkv":                                    {Name: "1917"},
	} {
		if got := guessTitle(in); got != want {
			t.Errorf("%q: %+v, want %+v", in, got, want)
		}
	}
}

func TestSubtitles(t *testing.T) {
	src := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/manifest.json":
			w.Write([]byte(`{"id":"org.test","version":"1.0.0","name":"Test subs","types":["movie","series"],"resources":["catalog","meta","subtitles"],
			  "catalogs":[{"type":"movie","id":"top","extra":[{"name":"search"}]},{"type":"series","id":"top","extra":[{"name":"search"}]}]}`))
		case strings.HasPrefix(r.URL.Path, "/catalog/movie/top/search=Test"):
			w.Write([]byte(`{"metas":[{"id":"tt9","name":"Test Film Returns","releaseInfo":"2008"},{"id":"tt8","name":"Test Film","releaseInfo":"1950"},{"id":"tt1","name":"Test Film","releaseInfo":2008}]}`))
		case strings.HasPrefix(r.URL.Path, "/catalog/series/top/search=Test"):
			w.Write([]byte(`{"metas":[{"id":"tt5","name":"Test Film","releaseInfo":"2015-2019"}]}`))
		case strings.HasPrefix(r.URL.Path, "/catalog/movie/top/search=Missing"):
			w.Write([]byte(`{"metas":[{"id":"tt3","name":"Something Else","releaseInfo":"2010"}]}`))
		case r.URL.Path == "/meta/movie/tt1234567.json":
			w.Write([]byte(`{"meta":{"id":"tt1234567","type":"movie","name":"Missing Film","releaseInfo":"2010"}}`))
		case strings.HasPrefix(r.URL.Path, "/subtitles/series/tt5:1:2/"):
			w.Write([]byte(`{"subtitles":[{"id":"1","url":"http://` + r.Host + `/sub.srt","lang":"eng"}]}`))
		case r.URL.Path == "/sub.srt":
			w.Write([]byte("1\n00:00:01,000 --> 00:00:02,000\nHello\n"))
		case r.URL.Path == "/bin.srt":
			w.Write([]byte("PK\x03\x04\x00\x00"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer src.Close()
	old := subtitleSources
	subtitleSources = []string{src.URL}
	defer func() { subtitleSources = old }()
	srv, cfgPath := newTestServer(t) // add-ons are off: subtitle search has its own switch
	dl := filepath.Join(filepath.Dir(cfgPath), "dl")
	do := func(method, path, tok, in string, want int, has string) {
		t.Helper()
		if code, b := call(t, srv, method, path, tok, in); code != want || !strings.Contains(b, has) {
			t.Fatalf("%s %s: %d %s, want %d with %q", method, path, code, b, want, has)
		}
	}

	do("GET", "/v1/subtitles/titles?q=Test.Film.2008.1080p.mkv", "read-tok", "", 200, `"titles":[{"type":"movie","id":"tt1"`)
	do("GET", "/v1/subtitles/titles?q=Test.Film.S01E02.mkv", "read-tok", "", 200, `"titles":[{"type":"series","id":"tt5"`)
	do("GET", "/v1/subtitles/titles?q=Test.Film.2008.1080p.mkv", "read-tok", "", 200, `"exact":true`)
	do("GET", "/v1/subtitles/titles?q=Missing.Film.2010.mkv", "read-tok", "", 200, `"exact":false`) // never picked by itself
	do("GET", "/v1/subtitles/titles?q=https://www.imdb.com/title/tt1234567/?ref=x", "read-tok", "", 200, `"titles":[{"type":"movie","id":"tt1234567"`)
	do("GET", "/v1/subtitles?type=series&id=tt5:1:2&filename=a+b.mkv", "read-tok", "", 200, "/sub.srt")

	save := `{"url":"` + src.URL + `/sub.srt","video":"/video.mp4","lang":"eng"}`
	do("POST", "/v1/subtitles/save", "read-tok", save, 403, "")
	do("POST", "/v1/subtitles/save", "write-tok", save, 200, `"/video.eng.srt"`)
	do("POST", "/v1/subtitles/save", "write-tok", save, 200, `"/video.eng.2.srt"`) // never overwrites
	if got, _ := os.ReadFile(filepath.Join(dl, "video.eng.srt")); !strings.Contains(string(got), "Hello") {
		t.Fatalf("saved subtitle: %q", got)
	}
	do("POST", "/v1/subtitles/save", "write-tok", `{"url":"`+src.URL+`/bin.srt","video":"/video.mp4"}`, 400, "not a text subtitle")

	up := func(name, data, rest string) string {
		return `{"name":"` + name + `","data":"` + base64.StdEncoding.EncodeToString([]byte(data)) + `"` + rest + `}`
	}
	do("POST", "/v1/subtitles/upload", "read-tok", up("a.srt", "x", ""), 403, "")
	do("POST", "/v1/subtitles/upload", "write-tok", up("whatever.de.srt", "x", `,"video":"/video.mp4"`), 200, `"/video.de.srt"`)
	do("POST", "/v1/subtitles/upload", "write-tok", up("../../own name.srt", "x", `,"dir":"/"`), 200, `"/own name.srt"`)
	do("POST", "/v1/subtitles/upload", "write-tok", up("a.srt", "x", `,"dir":"../../.."`), 200, `"/a.srt"`)
	do("POST", "/v1/subtitles/upload", "write-tok", up("a.srt", "x", `,"dir":"/nope"`), 404, "")
	do("POST", "/v1/subtitles/upload", "write-tok", up("film.mkv", "x", ""), 400, "only subtitle files")
	do("POST", "/v1/subtitles/upload", "write-tok", up("a.srt", "a\x00b", ""), 400, "not a text subtitle")
	do("POST", "/v1/subtitles/upload", "write-tok", up("big.srt", strings.Repeat("x", 2<<20), ""), 200, "/big.srt")
	do("POST", "/v1/subtitles/upload", "write-tok", up("big.srt", strings.Repeat("x", maxSubtitle+1), ""), 400, "")

	do("PUT", "/v1/subtitles/settings", "write-tok", `{"search":false}`, 403, "")
	do("PUT", "/v1/subtitles/settings", "admin-tok", `{"search":false}`, 204, "")
	do("GET", "/v1/subtitles/titles?q=x", "read-tok", "", 403, "switched off")
	do("GET", "/v1/subtitles/settings", "read-tok", "", 200, `"search":false`)
	if _, c, _ := config.Load(cfgPath, nil); !c.Subtitles.Off {
		t.Fatal("switch not saved")
	}
	do("POST", "/v1/subtitles/upload", "write-tok", up("b.srt", "x", ""), 200, "") // a person's own file still works
}
