package update

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/emmyfong/snow/internal/private"
)

const checkInterval = 24 * time.Hour

type checkResult struct {
	Checked time.Time `json:"checked"`
	Tag     string    `json:"tag"`
}

// Available returns the latest stable tag if it is newer than the eligible
// running build. Startup checks fail quietly and share a daily local cache.
func Available(ctx context.Context, current string) string {
	if _, err := executable(current); err != nil {
		return ""
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	return github().available(ctx, current, filepath.Join(cache, "snow", "updates"), time.Now())
}

func (r repository) available(ctx context.Context, current, dir string, now time.Time) string {
	if err := private.Dir(dir); err != nil {
		return ""
	}
	path := filepath.Join(dir, "release.json")
	if tag, ok := cachedTag(path, now); ok {
		if newer(tag, current) {
			return tag
		}
		return ""
	}

	lock, err := openLock(filepath.Join(dir, "cache.lock"))
	if err != nil {
		return ""
	}
	defer func() { _ = lock.Close() }()
	tag, ok := cachedTag(path, now)
	if !ok && ctx.Err() == nil {
		tag, err = r.latest(ctx)
		if errors.Is(ctx.Err(), context.Canceled) {
			return ""
		}
		if err != nil {
			tag = ""
		}
		data, marshalErr := json.Marshal(checkResult{Checked: now, Tag: tag})
		if marshalErr == nil {
			// Losing the cache does not make an available release disappear.
			_ = private.WriteAtomic(path, private.Bytes(data))
		}
	}
	if newer(tag, current) {
		return tag
	}
	return ""
}

func cachedTag(path string, now time.Time) (string, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	var saved checkResult
	if json.Unmarshal(data, &saved) != nil {
		return "", false
	}
	age := now.Sub(saved.Checked)
	return saved.Tag, age >= 0 && age < checkInterval
}
