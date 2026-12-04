// Package update checks Snow's published releases and replaces a standalone
// executable with a verified release for the current platform.
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	releaseAPI = "https://api.github.com/repos/emmyfong/snow/releases/latest"
	downloads  = "https://github.com/emmyfong/snow/releases/download/"
)

type repository struct {
	client    *http.Client
	latestURL string
	assetsURL string
}

func github() repository {
	return repository{
		client: &http.Client{
			Timeout: 2 * time.Minute,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 || req.URL.Scheme != "https" || req.URL.User != nil {
					return fmt.Errorf("refused release redirect")
				}
				switch req.URL.Host {
				case "api.github.com", "github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com":
					return nil
				}
				return fmt.Errorf("refused release redirect to %s", req.URL.Host)
			},
		},
		latestURL: releaseAPI,
		assetsURL: downloads,
	}
}

func (r repository) latest(ctx context.Context) (string, error) {
	var release struct {
		Tag        string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
	}
	if err := r.read(ctx, r.latestURL, "application/vnd.github+json", func(body io.Reader) error {
		return json.NewDecoder(io.LimitReader(body, 1<<20)).Decode(&release)
	}); err != nil {
		return "", fmt.Errorf("check for a release: %w", err)
	}
	if _, ok := parseVersion(release.Tag); !ok || release.Draft || release.Prerelease {
		return "", fmt.Errorf("GitHub returned an invalid stable Snow release")
	}
	return release.Tag, nil
}

func (r repository) read(ctx context.Context, url, accept string, use func(io.Reader) error) (err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "snow")
	resp, err := r.client.Do(req)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := resp.Body.Close(); err == nil && closeErr != nil {
			err = closeErr
		}
	}()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub returned HTTP %d", resp.StatusCode)
	}
	return use(resp.Body)
}
