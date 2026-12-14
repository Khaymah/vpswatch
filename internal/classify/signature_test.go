package classify

import (
	"strings"
	"testing"
)

func TestLoadRejectsUnknownFields(t *testing.T) {
	if _, err := Load(strings.NewReader("signatures:\n  - kind: x\n    match:\n      binary: [x]\n")); err == nil {
		t.Fatal("want error for unknown field")
	}
}

func TestNewValidates(t *testing.T) {
	tests := []struct {
		name string
		yaml string
	}{
		{"empty kind", "signatures:\n  - match:\n      comm: [x]\n"},
		{"empty match", "signatures:\n  - kind: x\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sigs, err := Load(strings.NewReader(tt.yaml))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := New(sigs); err == nil {
				t.Fatal("want validation error")
			}
		})
	}
}

func TestGlobs(t *testing.T) {
	tests := []struct {
		pattern, in string
		want        bool
	}{
		{"*/nginx", "/usr/sbin/nginx", true},
		{"*/nginx", "/usr/sbin/nginx-debug", false},
		{"postgresql*.service", "postgresql@16-main.service", true},
		{"php?-fpm*", "php8-fpm: pool www", true},
		{"a.b", "axb", false},
		{"PM2 v*God Daemon*", "PM2 v5.3.0: God Daemon (/root/.pm2)", true},
	}
	for _, tt := range tests {
		if got := anyMatch(globs([]string{tt.pattern}), tt.in); got != tt.want {
			t.Errorf("%q vs %q = %v, want %v", tt.pattern, tt.in, got, tt.want)
		}
	}
	if anyMatch(globs([]string{"*"}), "") {
		t.Error("empty input must never match")
	}
}

func TestDefaultSignaturesCompile(t *testing.T) {
	c, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	if len(c.sigs) < 10 {
		t.Fatalf("only %d signatures", len(c.sigs))
	}
}
