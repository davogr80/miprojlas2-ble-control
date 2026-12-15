package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// State protected by daemon.mu. A successful check is single use and bound
// to the same BLE generation. Network waits never block the monitor.
type adbGuard struct {
	busy                             bool
	generation                       uint64
	readyUntil, retryAt, reloadAfter time.Time
}

func relayReady(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := haADBShell(ctx, "getprop sys.boot_completed")
	return err == nil && strings.TrimSpace(string(out)) == "1"
}

func guardPost(ctx context.Context, path string, payload map[string]string) (string, bool) {
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, haADB.base+path, bytes.NewReader(body))
	if err != nil {
		return "", false
	}
	req.Header.Set("Authorization", "Bearer "+haADB.token)
	req.Header.Set("Content-Type", "application/json")
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", false
	}
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, 1024))
	return strings.TrimSpace(string(b)), err == nil && r.StatusCode == 200
}

var entryPattern = regexp.MustCompile(`^([0-9A-Za-z]{26}|[0-9a-f]{32})$`)

func reloadAndroidTV(ctx context.Context) bool {
	entity, _ := json.Marshal(haADB.entity)
	id, ok := guardPost(ctx, "/template", map[string]string{"template": "{{ config_entry_id(" + string(entity) + ") }}"})
	if !ok || !entryPattern.MatchString(id) {
		return false
	}
	_, ok = guardPost(ctx, "/services/homeassistant/reload_config_entry", map[string]string{"entry_id": id})
	return ok
}

func (d *daemon) checkRelay(gen uint64, allowReload bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ok := relayReady(ctx)
	if !ok && allowReload {
		d.mu.Lock()
		g := &d.relayGuard
		now := time.Now()
		reload := now.After(g.reloadAfter) && d.autoRebond && !d.commissioning && !d.report.subscribed.Load() && d.obs.snapshot().generation == gen
		if reload {
			g.reloadAfter = now.Add(5 * time.Minute)
		}
		d.mu.Unlock()
		if reload {
			fmt.Printf("HOGPD_ADB_RELOAD accepted=%t\n", reloadAndroidTV(ctx))
			for i := 0; i < 5 && !ok && ctx.Err() == nil; i++ {
				select {
				case <-ctx.Done():
				case <-time.After(2 * time.Second):
					ok = relayReady(ctx)
				}
			}
		}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	g := &d.relayGuard
	g.busy = false
	if ok {
		g.generation = gen
		g.readyUntil = time.Now().Add(3 * time.Second)
	} else {
		g.retryAt = time.Now().Add(30 * time.Second)
	}
	fmt.Printf("HOGPD_ADB_PREFLIGHT ready=%t\n", ok)
}

// Called under d.mu only after the watchdog's eligibility checks. The next
// tick refreshes BlueZ and re-evaluates eligibility before consuming a pass.
func (d *daemon) relayReadyLocked(allowReload bool) bool {
	if haADB.entity == "" {
		return true
	} // native ADB has no HA integration to reload
	g := &d.relayGuard
	now := time.Now()
	gen := d.obs.snapshot().generation
	if g.busy || now.Before(g.retryAt) || d.bluezStale || d.report.subscribed.Load() {
		return false
	}
	if now.Before(g.readyUntil) && gen == g.generation {
		g.readyUntil = time.Time{}
		return true
	}
	g.readyUntil = time.Time{}
	g.busy = true
	go d.checkRelay(gen, allowReload)
	return false
}
