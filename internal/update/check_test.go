package update

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestStartupCheckCachesLatestRelease(t *testing.T) {
	repo, requests := testRepository(t, newRelease, nil, [32]byte{})
	dir := t.TempDir()
	now := time.Now()
	for _, tt := range []struct {
		at      time.Time
		current string
		want    string
		count   int32
	}{
		{now, oldRelease, newRelease, 1},
		{now.Add(time.Hour), oldRelease, newRelease, 1},
		{now.Add(time.Hour), newRelease, "", 1},
		{now.Add(25 * time.Hour), oldRelease, newRelease, 2},
	} {
		if got := repo.available(t.Context(), tt.current, dir, tt.at); got != tt.want {
			t.Errorf("checked %v with %s: tag %q, want %q", tt.at, tt.current, got, tt.want)
		}
		if got := requests.Load(); got != tt.count {
			t.Errorf("requests = %d, want %d", got, tt.count)
		}
	}
}

func TestStartupCheckCachesUnavailableRelease(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer server.Close()
	repo := repository{client: server.Client(), latestURL: server.URL}
	dir := t.TempDir()
	now := time.Now()
	for range 2 {
		if got := repo.available(t.Context(), oldRelease, dir, now); got != "" {
			t.Errorf("unavailable update returned %q", got)
		}
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("failed checks made %d requests, want 1", got)
	}
}
