package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestGuardBeforeUnpair(t *testing.T) {
	for _, mode := range []string{"healthy", "offline", "reload", "subscribed", "booting"} {
		t.Run(mode, func(t *testing.T) {
			var reloads atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]string
				json.NewDecoder(r.Body).Decode(&body)
				const id = "01234567890123456789012345"
				switch r.URL.Path {
				case "/template":
					fmt.Fprint(w, id)
				case "/services/homeassistant/reload_config_entry":
					if body["entry_id"] != id || len(body) != 1 {
						t.Error("wrong entry")
					}
					reloads.Add(1)
					fmt.Fprint(w, "[]")
				case "/services/androidtv/adb_command":
					if body["command"] != "getprop sys.boot_completed" {
						t.Error("bad probe")
					}
					if mode == "offline" || mode == "reload" && reloads.Load() == 0 {
						w.WriteHeader(500)
						return
					}
					resp := "1"
					if mode == "booting" {
						resp = "0"
					}
					fmt.Fprintf(w, `{"service_response":{"media_player.x":{"adb_response":"%s"}}}`, resp)
				default:
					t.Error(r.URL.Path)
					w.WriteHeader(404)
				}
			}))
			defer srv.Close()
			old := haADB
			defer func() { haADB = old }()
			haADB.entity = "media_player.x"
			haADB.base = srv.URL
			d := newTestDaemon(t, &linkObserver{})
			d.bonded = true
			d.connected = true
			d.autoRebond = true
			d.adbTarget = "test"
			d.unsubLinkedSince = time.Now().Add(-time.Minute)
			rm := stubRemoveDevice(t, nil)
			start := stubFreshCommission(t)
			d.maybeRecoverUnsubscribed(time.Now())
			if *rm != 0 {
				t.Fatal("premature removal")
			}
			for {
				d.mu.Lock()
				busy := d.relayGuard.busy
				d.mu.Unlock()
				if !busy {
					break
				}
				time.Sleep(time.Millisecond * 10)
			}
			if mode == "subscribed" {
				d.report.subscribed.Store(true)
			}
			d.maybeRecoverUnsubscribed(time.Now())
			want := 0
			if mode == "healthy" || mode == "reload" {
				want = 1
			}
			if *rm != want || *start != want {
				t.Fatalf("remove=%d start=%d", *rm, *start)
			}
			if reloads.Load() > 1 || mode == "healthy" && reloads.Load() != 0 || mode == "reload" && reloads.Load() != 1 {
				t.Fatal(reloads.Load())
			}
		})
	}
}
