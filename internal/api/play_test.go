package api

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlayInABrowser(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	srv, cfgPath := newTestServer(t)
	clip := filepath.Join(filepath.Dir(cfgPath), "dl", "old film.avi")
	if b, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=s=320x180:r=24:d=4", "-f", "lavfi", "-i", "sine=d=4",
		"-c:v", "mpeg4", "-c:a", "mp3", clip).CombinedOutput(); err != nil {
		t.Skipf("this ffmpeg cannot make the clip: %s", b)
	}
	code, b := call(t, srv, "GET", "/v1/fs/video?path=old+film.avi", "read-tok", "")
	if code != 200 || !strings.Contains(b, `"codec":"mpeg4"`) || !strings.Contains(b, `"convert":false`) {
		t.Fatalf("%d %s", code, b)
	}
	if code, _ := call(t, srv, "GET", "/v1/fs/video?path=../getaload.db", "read-tok", ""); code/100 != 4 {
		t.Errorf("outside the folder: %d", code)
	}
	_, b = call(t, srv, "POST", "/v1/fs/sign", "read-tok", `{"path":"old film.avi"}`)
	var out struct{ URL string }
	json.Unmarshal([]byte(b), &out)
	link := strings.Replace(strings.ReplaceAll(out.URL, " ", "%20"), "/v1/raw/", "/v1/play/", 1)
	get := func(u string) (int, string) {
		r, err := http.Get(srv.URL + u)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, string(b)
	}
	for u, want := range map[string]int{
		link: 200, link + "&t=2": 200, link + "&t=-1": 400, link + "&t=NaN": 400, link + "&a=x": 400,
		link + "&convert=1":                       403, // off unless the owner switches it on
		strings.Replace(link, "sig=", "sig=x", 1): 403, "/v1/play/old%20film.avi": 401,
	} {
		if code, b := get(u); code != want || (want == 200 && !strings.Contains(b[:min(len(b), 64)], "ftyp")) {
			t.Errorf("%s: %d (want %d), %d bytes", u, code, want, len(b))
		}
	}
	if code, _ := call(t, srv, "PUT", "/v1/playback", "write-tok", `{"convert":true}`); code != 403 {
		t.Errorf("only the owner may switch converting on: %d", code)
	}
	if code, b := call(t, srv, "PUT", "/v1/playback", "admin-tok", `{"convert":true}`); code != 204 {
		t.Fatalf("%d %s", code, b)
	}
	if code, b := get(link + "&convert=1"); code != 200 || !strings.Contains(b, "avc1") {
		t.Errorf("converted: %d, %d bytes", code, len(b))
	}
	if b, _ := os.ReadFile(cfgPath); !strings.Contains(string(b), "convert: true") {
		t.Error("the setting was not saved")
	}
}
