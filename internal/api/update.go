package api

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/sadatdaniel/getaload/internal/config"
	"github.com/sadatdaniel/getaload/internal/update"
)

// Updates is the server-update state shared with the daily checker.
type Updates struct {
	Updater update.Updater
	Version string
	Restart func() // exit cleanly so the supervisor starts the new binary

	Idle func() bool // nothing is downloading or uploading; nil = always idle

	// Auto installs new releases by itself at a quiet moment: when someone opens the web client, and once a day.
	Auto    atomic.Bool
	busy    atomic.Bool  // an install is running
	Streams atomic.Int64 // files being played or downloaded right now: a restart would cut them off

	mu       sync.Mutex
	last     update.Check
	at       time.Time     // when last was asked
	failedAt time.Time     // when an install last failed
	now      chan struct{} // look again at once (automatic updates were just switched on)
}

// quiet: nobody would be interrupted by a restart.
func (u *Updates) quiet() bool { return u.Streams.Load() == 0 && (u.Idle == nil || u.Idle()) }

// wants says whether c should be installed without anyone asking: not in a development build, not a release that was
// rolled back before, and not within a day of an install that failed.
func (u *Updates) wants(c update.Check) bool {
	u.mu.Lock()
	recent := time.Since(u.failedAt) < 24*time.Hour
	u.mu.Unlock()
	return u.Auto.Load() && c.Available && u.Version != "dev" && !recent && c.Latest != u.Updater.Failed()
}

// install puts a newer release in place and restarts. Only one at a time.
func (u *Updates) install(ctx context.Context) (string, error) {
	if !u.busy.CompareAndSwap(false, true) {
		return "", errors.New("an update is already being installed")
	}
	defer u.busy.Store(false)
	v, err := u.Updater.Apply(ctx, u.Version)
	if err != nil {
		log.Print("update: ", err)
		u.mu.Lock()
		u.failedAt = time.Now()
		u.mu.Unlock()
	} else if v != u.Version {
		log.Printf("update: installed %s, restarting", v)
		if u.Restart != nil {
			u.Restart()
		}
	}
	return v, err
}

// Run checks once a day (check), and with Auto installs what it finds as soon as nothing is running.
func (u *Updates) Run(ctx context.Context, check bool) {
	u.mu.Lock()
	u.now = make(chan struct{}, 1)
	u.mu.Unlock()
	t := time.NewTimer(5 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-u.now:
		}
		t.Reset(24 * time.Hour)
		if !check && !u.Auto.Load() {
			continue
		}
		c, err := u.Check(ctx)
		switch {
		case err != nil:
			log.Print("update check: ", err)
		case !u.wants(c):
		case !u.quiet():
			t.Reset(30 * time.Minute) // someone is using it: try again soon
		default:
			u.install(ctx)
		}
	}
}

// SetAuto switches automatic updates; switching them on looks for one right away.
func (u *Updates) SetAuto(on bool) {
	u.Auto.Store(on)
	u.mu.Lock()
	defer u.mu.Unlock()
	if on && u.now != nil {
		select {
		case u.now <- struct{}{}:
		default:
		}
	}
}

// counted counts the requests of a handler that streams files.
func (s *server) counted(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.Updates != nil {
			s.Updates.Streams.Add(1)
			defer s.Updates.Streams.Add(-1)
		}
		h(w, r)
	}
}

type updateOut struct {
	update.Check
	Auto bool `json:"auto" doc:"new releases are installed by themselves when nothing is running"`
}

func (u *Updates) Check(ctx context.Context) (update.Check, error) {
	c, err := u.Updater.Check(ctx, u.Version)
	if err == nil {
		u.mu.Lock()
		u.last, u.at = c, time.Now()
		u.mu.Unlock()
	}
	return c, err
}

// Last is the answer of the last check while it is fresh (an hour), else empty: a release published after the
// daily check must show up when someone looks.
func (u *Updates) Last() update.Check {
	u.mu.Lock()
	defer u.mu.Unlock()
	if time.Since(u.at) > time.Hour {
		return update.Check{}
	}
	return u.last
}

func (s *server) updateRoutes(api huma.API) {
	if s.Updates == nil {
		return
	}
	huma.Register(api, op("update-check", "GET", "/v1/update", "read", "Server version and whether a newer signed release exists"),
		func(ctx context.Context, in *struct {
			Refresh bool `query:"refresh" doc:"ask GitHub now instead of using the daily check"`
		}) (*struct{ Body updateOut }, error) {
			if !in.Refresh {
				if c := s.Updates.Last(); c.Current != "" {
					return body(updateOut{c, s.Updates.Auto.Load()}), nil
				}
			}
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			c, err := s.Updates.Check(ctx)
			if err != nil {
				return nil, huma.Error502BadGateway(err.Error())
			}
			return body(updateOut{c, s.Updates.Auto.Load()}), nil
		})
	huma.Register(api, op("update-auto", "PUT", "/v1/update/auto", "admin",
		"Install new releases by themselves when nothing is running (signed; one that fails to start is rolled back)"),
		func(_ context.Context, in *struct {
			Body struct {
				Auto bool `json:"auto"`
			}
		}) (*struct{}, error) {
			if in.Body.Auto && os.Getenv("GETALOAD_IMAGE") != "" {
				return nil, huma.Error409Conflict("running in Docker: the image is updated from outside (docker compose pull)")
			}
			mode := "notify"
			if in.Body.Auto {
				mode = "auto"
			}
			if err := config.Set(s.CfgPath, "updates.server", mode); err != nil {
				return nil, err
			}
			s.Updates.SetAuto(in.Body.Auto)
			return nil, nil
		})
	type nowOut struct {
		Updating bool   `json:"updating" doc:"the server is installing a new version and restarts by itself; wait for /v1/health to show it"`
		To       string `json:"to,omitempty"`
	}
	huma.Register(api, op("update-now", "POST", "/v1/update/now", "read",
		"Called when the web client opens: with automatic updates on, installs a newer release if nothing is running"),
		func(ctx context.Context, _ *struct{}) (*struct{ Body nowOut }, error) {
			u := s.Updates
			if !u.Auto.Load() || os.Getenv("GETALOAD_IMAGE") != "" {
				return body(nowOut{}), nil
			}
			c := u.Last()
			if c.Current == "" {
				ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
				defer cancel()
				var err error
				if c, err = u.Check(ctx); err != nil {
					return body(nowOut{}), nil // GitHub is slow or away: the page opens as usual
				}
			}
			if !u.wants(c) || !u.quiet() {
				return body(nowOut{}), nil
			}
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
				defer cancel()
				u.install(ctx)
			}()
			return body(nowOut{true, c.Latest}), nil
		})
	huma.Register(api, op("update-apply", "POST", "/v1/update/apply", "admin",
		"Install the latest signed release and restart; a release that fails to start is rolled back automatically"),
		func(ctx context.Context, _ *struct{}) (*struct{ Body map[string]string }, error) {
			ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
			defer cancel()
			v, err := s.Updates.Updater.Apply(ctx, s.Updates.Version)
			if err != nil {
				return nil, huma.Error502BadGateway(err.Error())
			}
			if v != s.Updates.Version && s.Updates.Restart != nil {
				go func() { time.Sleep(time.Second); s.Updates.Restart() }() // let this response go out
			}
			return body(map[string]string{"version": v}), nil
		})
}
