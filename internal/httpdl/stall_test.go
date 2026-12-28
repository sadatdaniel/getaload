package httpdl

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// A server that stops sending without closing the connection: the download asks again instead of waiting forever.
func TestStalledConnectionIsRetried(t *testing.T) {
	data := payload(300 << 10)
	var n atomic.Int64
	quit := make(chan struct{})
	good := newServer(t, data, "", nil)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") == "bytes=0-0" || n.Add(1) > 1 {
			good.Config.Handler.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes 0-%d/%d", len(data)-1, len(data)))
		w.WriteHeader(http.StatusPartialContent)
		w.Write(data[:100<<10])
		w.(http.Flusher).Flush()
		<-quit // silent, but still connected
	}))
	defer srv.Close()
	defer close(quit)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	st, err := Probe(ctx, http.DefaultClient, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "f.part")
	d := New(st, file, Options{Client: http.DefaultClient, Connections: 1, StallTimeout: 300 * time.Millisecond})
	if err := d.Run(ctx); err != nil {
		t.Fatalf("stalled download never recovered: %v", err)
	}
	same(t, file, data)
}

// The partial file was deleted or truncated while the job was paused: what the state calls done is gone, so it is
// downloaded again. Trusting the state would hand over a file full of zeros.
func TestLostPartialFileStartsOver(t *testing.T) {
	data := payload(400 << 10)
	srv := newServer(t, data, `"v"`, nil)
	st, _ := Probe(context.Background(), http.DefaultClient, srv.URL, nil)
	st.Segments = []Segment{{0, 200 << 10, 200 << 10}, {200 << 10, 400 << 10, 0}}
	file, _, err := get(t, srv.URL, 2, &st)
	if err != nil {
		t.Fatal(err)
	}
	same(t, file, data)
}

// A broken server or cache that answers with another part of the file must not corrupt the download.
func TestWrongRangeIsRefused(t *testing.T) {
	data := payload(200 << 10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") == "bytes=0-0" {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes 0-0/%d", len(data)))
			w.WriteHeader(http.StatusPartialContent)
			w.Write(data[:1])
			return
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes 0-%d/%d", len(data)-1, len(data))) // always the start
		w.WriteHeader(http.StatusPartialContent)
		w.Write(data)
	}))
	defer srv.Close()
	file, _, err := get(t, srv.URL, 2, nil)
	if err == nil {
		if got, _ := os.ReadFile(file); string(got) != string(data) {
			t.Fatal("the download finished with the wrong content and no error")
		}
	}
}
