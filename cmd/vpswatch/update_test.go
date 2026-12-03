package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewerVersion(t *testing.T) {
	cases := []struct {
		latest, current string
		want            bool
	}{
		{"v0.2.0", "v0.1.9", true},
		{"v0.1.0", "v0.1.0", false},
		{"v0.1.0", "v0.2.0", false},
		{"v1.0.0", "dev", true},
		{"v1.0.0", "3abec3a-dirty", true},
		{"garbage", "v0.1.0", false},
		{"v0.10.0", "v0.9.0", true},
	}
	for _, c := range cases {
		if got := newerVersion(c.latest, c.current); got != c.want {
			t.Errorf("newerVersion(%q, %q) = %v", c.latest, c.current, got)
		}
	}
}

func TestLatestRelease(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"tag_name":"v0.3.1"}`))
	}))
	defer srv.Close()
	got, err := latestRelease(context.Background(), srv.Client(), srv.URL)
	if err != nil || got != "v0.3.1" {
		t.Errorf("got %q %v", got, err)
	}
}
