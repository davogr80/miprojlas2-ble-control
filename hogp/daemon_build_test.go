package main

import (
	"net/http"
	"testing"
)

func TestBuildIdentityHTTP(t *testing.T) {
	d := newTestDaemon(t, &linkObserver{})
	resp, state := do(t, newAPIHandler(d, "", ""), http.MethodGet, "/state", "", "")
	if resp.StatusCode != 200 || state["build_sha"] != buildSHA || buildSHA == "" || state["version"] != daemonVersion {
		t.Fatalf("expected %s %s; got %v", daemonVersion, buildSHA, state)
	}
	t.Log(daemonVersion, buildSHA)
}
