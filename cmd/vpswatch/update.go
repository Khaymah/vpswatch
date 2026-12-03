package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	releaseAPI = "https://api.github.com/repos/Khaymah/vpswatch/releases/latest"
	installURL = "https://github.com/Khaymah/vpswatch/releases/latest/download/install.sh"
)

func cmdUpdate(ctx context.Context, _ []string) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	latest, err := latestRelease(ctx, http.DefaultClient, releaseAPI)
	if err != nil {
		return fmt.Errorf("update: %w", err)
	}
	if !newerVersion(latest, version) {
		fmt.Printf("vpswatch %s is up to date\n", version)
		return nil
	}
	fmt.Printf("vpswatch %s is available (you have %s).\n\nUpgrade in place, keeping /etc/vpswatch/config.yaml:\n\n  curl -fsSL %s | sudo sh\n\nPackage installs: upgrade with apt or dnf from the release .deb/.rpm. Docker: pull the new image.\n", latest, version, installURL)
	return nil
}

func latestRelease(ctx context.Context, c *http.Client, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := c.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("release lookup: HTTP %d", resp.StatusCode)
	}
	var r struct {
		TagName string `json:"tag_name"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&r); err != nil {
		return "", err
	}
	if r.TagName == "" {
		return "", errors.New("release lookup: no tag")
	}
	return r.TagName, nil
}

func parseSemver(v string) ([3]int, bool) {
	var out [3]int
	v = strings.TrimPrefix(v, "v")
	v, _, _ = strings.Cut(v, "-")
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

func newerVersion(latest, current string) bool {
	l, ok := parseSemver(latest)
	if !ok {
		return false
	}
	c, ok := parseSemver(current)
	if !ok {
		return true
	}
	for i := range l {
		if l[i] != c[i] {
			return l[i] > c[i]
		}
	}
	return false
}
