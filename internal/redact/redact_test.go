package redact

import (
	"slices"
	"strings"
	"testing"
)

func TestCmdline(t *testing.T) {
	tests := []struct {
		name string
		in   []string
		want []string
	}{
		{"nothing secret", []string{"/usr/sbin/nginx", "-g", "daemon off;"}, []string{"/usr/sbin/nginx", "-g", "daemon off;"}},
		{"flag with equals", []string{"app", "--password=hunter2", "--port=80"}, []string{"app", "--password=" + Mask, "--port=80"}},
		{"flag then value", []string{"app", "--api-key", "abc123", "--verbose"}, []string{"app", "--api-key", Mask, "--verbose"}},
		{"token flag single dash", []string{"app", "-token", "abc"}, []string{"app", "-token", Mask}},
		{"mysql attached password", []string{"/usr/bin/mysql", "-uroot", "-psecret", "db"}, []string{"/usr/bin/mysql", "-uroot", "-p" + Mask, "db"}},
		{"mysql prompt flag kept", []string{"mysqldump", "-p", "db"}, []string{"mysqldump", "-p", "db"}},
		{"non mysql -p kept", []string{"docker-proxy", "-p8080"}, []string{"docker-proxy", "-p8080"}},
		{"env style arg", []string{"env", "DB_PASSWORD=x", "AWS_SECRET_ACCESS_KEY=y", "PORT=3000", "node"}, []string{"env", "DB_PASSWORD=" + Mask, "AWS_SECRET_ACCESS_KEY=" + Mask, "PORT=3000", "node"}},
		{"url userinfo", []string{"app", "--db", "postgres://app:s3cr3t@localhost:5432/app"}, []string{"app", "--db", "postgres://app:" + Mask + "@localhost:5432/app"}},
		{"url inside flag", []string{"app", "--upstream=https://u:p@example.com/x"}, []string{"app", "--upstream=https://u:" + Mask + "@example.com/x"}},
		{"curl user", []string{"curl", "-u", "admin:pw", "https://x"}, []string{"curl", "-u", Mask, "https://x"}},
		{"curl auth header", []string{"curl", "-H", "Authorization: Bearer eyJhbGc", "https://x"}, []string{"curl", "-H", "Authorization: " + Mask, "https://x"}},
		{"api key header", []string{"curl", "--header", "X-Api-Key: abc", "u"}, []string{"curl", "--header", "X-Api-Key: " + Mask, "u"}},
		{"header in equals flag", []string{"wget", "--header=Authorization: Basic Zm9v"}, []string{"wget", "--header=Authorization: " + Mask}},
		{"curl attached user", []string{"curl", "-uadmin:pw", "https://x"}, []string{"curl", "-u" + Mask, "https://x"}},
		{"curl user with equals", []string{"curl", "--user=admin:pw"}, []string{"curl", "--user=" + Mask}},
		{"sshpass password", []string{"sshpass", "-p", "pw", "ssh", "h"}, []string{"sshpass", "-p", Mask, "ssh", "h"}},
		{"redis-cli password", []string{"/usr/bin/redis-cli", "-a", "pw", "ping"}, []string{"/usr/bin/redis-cli", "-a", Mask, "ping"}},
		{"secret pair inside flag value", []string{"app", "--env=DB_PASS=x", "--from-literal=password=y"}, []string{"app", "--env=DB_PASS=" + Mask, "--from-literal=password=" + Mask}},
		{"plain flag value kept", []string{"app", "--config=/etc/app.yml"}, []string{"app", "--config=/etc/app.yml"}},
		{"url password with slash", []string{"app", "postgres://u:p/ss@h/db"}, []string{"app", "postgres://u:" + Mask + "@h/db"}},
		{"jwt", []string{"app", "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.c2lnbmF0dXJl"}, []string{"app", Mask}},
		{"negated secret flag is boolean", []string{"app", "--no-password-prompt", "--verbose", "x"}, []string{"app", "--no-password-prompt", "--verbose", "x"}},
		{"secret flag before long flag", []string{"app", "--password", "--verbose"}, []string{"app", "--password", "--verbose"}},
		{"known token prefix", []string{"git", "clone", "https://ghp_abcdefghijklmnop@github.com/x"}, []string{"git", "clone", "https://" + Mask + "@github.com/x"}},
		{"openai style key", []string{"worker", "sk-proj1234567890abc"}, []string{"worker", Mask}},
		{"key suffix only on word boundary", []string{"app", "--monkey", "kept", "--key", "k"}, []string{"app", "--monkey", "kept", "--key", Mask}},
		{"empty", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Cmdline(tt.in); !slices.Equal(got, tt.want) {
				t.Fatalf("\n got %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestCmdlineDoesNotModifyInput(t *testing.T) {
	in := []string{"app", "--token=abc"}
	Cmdline(in)
	if in[1] != "--token=abc" {
		t.Fatalf("input changed: %q", in)
	}
}

func TestEnv(t *testing.T) {
	in := []string{"PATH=/usr/bin", "GITHUB_TOKEN=x", "DATABASE_URL=postgres://u:p@h/db", "SESSION_KEY=k", "HOME=/root"}
	want := []string{"PATH=/usr/bin", "GITHUB_TOKEN=" + Mask, "DATABASE_URL=postgres://u:" + Mask + "@h/db", "SESSION_KEY=" + Mask, "HOME=/root"}
	if got := Env(in); !slices.Equal(got, want) {
		t.Fatalf("\n got %q\nwant %q", got, want)
	}
}

func TestNoSecretSurvives(t *testing.T) {
	secret := "Zx9-SECRET-VALUE"
	cases := [][]string{
		{"app", "--password=" + secret},
		{"app", "--client-secret", secret},
		{"mysql", "-p" + secret},
		{"env", "STRIPE_KEY=" + secret},
		{"app", "--key", secret},
		{"app", "redis://:" + secret + "@cache:6379"},
		{"curl", "-H", "Cookie: sid=" + secret},
		{"curl", "-uadmin:" + secret},
		{"sshpass", "-p" + secret, "ssh"},
		{"app", "--env=API_TOKEN=" + secret},
		{"app", "AIza" + secret + "abcdefgh"},
		{"app", "sk_test_" + secret},
		{"app", "npm_" + secret},
		{"app", "hf_" + secret},
	}
	for _, c := range cases {
		if got := strings.Join(Cmdline(c), " "); strings.Contains(got, secret) {
			t.Errorf("leak in %q", got)
		}
	}
}
