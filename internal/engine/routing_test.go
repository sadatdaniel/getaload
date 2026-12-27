package engine

// A VPN address or a SOCKS5 proxy must carry everything about a torrent: a single tracker request from the machine's
// normal address tells the tracker who is downloading. Loopback only: 127.0.0.2 stands in for the VPN address.

import (
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"testing"
	"time"
)

// watch records which address (or "") each kind of tracker was contacted from.
type watch struct {
	mu   sync.Mutex
	from map[string][]string
}

func (w *watch) saw(kind, addr string) {
	h, _, _ := net.SplitHostPort(addr)
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.from == nil {
		w.from = map[string][]string{}
	}
	w.from[kind] = append(w.from[kind], h)
}

func (w *watch) get(kind string) []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.from[kind]...)
}

// trackers starts an HTTP, a UDP and a WebTorrent tracker plus a web seed, and returns a magnet that names them all.
func trackers(t *testing.T) (*watch, string) {
	t.Helper()
	w := &watch{}
	h := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { w.saw("http", r.RemoteAddr) }))
	ws := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { w.saw("ws", r.RemoteAddr) }))
	seed := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { w.saw("info", r.RemoteAddr) }))
	u, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { h.Close(); ws.Close(); seed.Close(); u.Close() })
	go func() {
		b := make([]byte, 2048)
		for {
			_, a, err := u.ReadFrom(b)
			if err != nil {
				return
			}
			w.saw("udp", a.String())
		}
	}()
	m := "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567"
	for _, tr := range []string{h.URL + "/announce", "udp://" + u.LocalAddr().String() + "/announce", "ws" + ws.URL[4:] + "/"} {
		m += "&tr=" + url.QueryEscape(tr)
	}
	return w, m + "&xs=" + url.QueryEscape(seed.URL+"/x.torrent")
}

func waitFor(w *watch, kind string, d time.Duration) []string {
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if a := w.get(kind); len(a) > 0 {
			return a
		}
	}
	return nil
}

func TestBoundAddressCarriesEverything(t *testing.T) {
	w, magnet := trackers(t)
	e, err := New(Options{DataDir: t.TempDir(), ListenHost: "127.0.0.2", NoDHT: true, NoPEX: true})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if _, _, err := e.Add([]byte(magnet)); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"http", "udp"} {
		from := waitFor(w, kind, 10*time.Second)
		if len(from) == 0 {
			t.Errorf("%s tracker never contacted", kind)
		}
		for _, a := range from {
			if a != "127.0.0.2" {
				t.Errorf("%s tracker saw %s, want the bound address 127.0.0.2", kind, a)
			}
		}
	}
	if a := append(waitFor(w, "ws", 2*time.Second), w.get("info")...); len(a) > 0 {
		for _, x := range a {
			if x != "127.0.0.2" {
				t.Errorf("a WebTorrent tracker or metadata link was contacted from %s", x)
			}
		}
	}
}

func TestProxyCarriesEverything(t *testing.T) {
	w, magnet := trackers(t)
	addr, used := socksServer(t)
	e, err := New(Options{DataDir: t.TempDir(), ListenHost: "127.0.0.2", Socks5: addr, NoPEX: true})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if _, _, err := e.Add([]byte(magnet)); err != nil {
		t.Fatal(err)
	}
	if waitFor(w, "http", 10*time.Second) == nil || used.Load() == 0 {
		t.Fatalf("the HTTP tracker must be reached through the proxy (proxy used %d times)", used.Load())
	}
	time.Sleep(2 * time.Second)
	if a := w.get("udp"); len(a) > 0 {
		t.Errorf("UDP tracker contacted %d times around the proxy", len(a))
	}
	if n := int64(len(w.get("http")) + len(w.get("ws")) + len(w.get("info"))); n > used.Load() {
		t.Errorf("%d connections arrived but the proxy carried only %d", n, used.Load())
	}
	// Whoever finds the address must not be able to ask it for the torrent.
	if c, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.2", strconv.Itoa(e.Port())), time.Second); err == nil {
		c.Close()
		t.Error("the peer port is open while a proxy should hide this address")
	}
}
