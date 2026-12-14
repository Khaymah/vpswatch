package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

const DefaultAPI = "https://api.github.com/repos/Khaymah/vpswatch/releases?per_page=50"

type Asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

type Release struct {
	Tag        string  `json:"tag_name"`
	Draft      bool    `json:"draft"`
	Prerelease bool    `json:"prerelease"`
	Assets     []Asset `json:"assets"`
}

func (r Release) Asset(name string) (Asset, bool) {
	for _, a := range r.Assets {
		if a.Name == name {
			return a, true
		}
	}
	return Asset{}, false
}

func FetchReleases(ctx context.Context, c *http.Client, url string) ([]Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "vpswatch-updater")
	resp, err := c.Do(req)
	if err != nil {
		return nil, fmt.Errorf("update: list releases: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("update: list releases: HTTP %d", resp.StatusCode)
	}
	var out []Release
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&out); err != nil {
		return nil, fmt.Errorf("update: decode releases: %w", err)
	}
	return out, nil
}

func Pick(releases []Release, current Version, channel string) (Release, Version, bool) {
	var best Release
	var bestV Version
	found := false
	for _, r := range releases {
		if r.Draft {
			continue
		}
		v, ok := ParseVersion(r.Tag)
		if !ok || v.Channel() != channel || v.IsRC() != r.Prerelease {
			continue
		}
		if !current.Less(v) {
			continue
		}
		if !found || bestV.Less(v) {
			best, bestV, found = r, v, true
		}
	}
	return best, bestV, found
}

func ResolveChannel(configured string, current Version) string {
	switch configured {
	case ChannelStable, ChannelRC, ChannelOff:
		return configured
	}
	return current.Channel()
}
