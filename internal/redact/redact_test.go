package redact

import (
	"reflect"
	"testing"
)

func TestCmdline_Table(t *testing.T) {
	cases := []struct {
		name string
		in   []string
		want []string
	}{
		{"mysql short password", []string{"mysql", "-uroot", "-pS3cret", "db"}, []string{"mysql", "-uroot", "-p***", "db"}},
		{"long flag with equals", []string{"app", "--password=hunter2"}, []string{"app", "--password=***"}},
		{"long flag separate value", []string{"app", "--token", "abc", "--port", "80"}, []string{"app", "--token", "***", "--port", "80"}},
		{"api key flag", []string{"app", "--api-key=xyz"}, []string{"app", "--api-key=***"}},
		{"env style arg", []string{"env", "AWS_SECRET_ACCESS_KEY=abc", "STRIPE_KEY=sk_live", "PORT=80"}, []string{"env", "AWS_SECRET_ACCESS_KEY=***", "STRIPE_KEY=***", "PORT=80"}},
		{"url credentials", []string{"pg_dump", "postgres://app:pw@localhost/db"}, []string{"pg_dump", "postgres://app:***@localhost/db"}},
		{"bearer header", []string{"curl", "-H", "Authorization: Bearer abcdefghijkl"}, []string{"curl", "-H", "Authorization: Bearer ***"}},
		{"untouched", []string{"/usr/sbin/nginx", "-g", "daemon off;"}, []string{"/usr/sbin/nginx", "-g", "daemon off;"}},
		{"port flag untouched", []string{"redis-server", "-p", "6379"}, []string{"redis-server", "-p", "6379"}},
		{"program name kept", []string{"-password-tool"}, []string{"-password-tool"}},
		{"short p flag on other programs", []string{"java", "-platform", "x"}, []string{"java", "-platform", "x"}},
		{"mysqldump path", []string{"/usr/bin/mysqldump", "-pabc"}, []string{"/usr/bin/mysqldump", "-p***"}},
		{"empty", nil, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Cmdline(c.in); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %q want %q", got, c.want)
			}
		})
	}
}

func TestCmdline_DoesNotMutateInput(t *testing.T) {
	in := []string{"app", "--password=x"}
	Cmdline(in)
	if in[1] != "--password=x" {
		t.Error("input mutated")
	}
}

func TestEnv_MasksSecretsOnly(t *testing.T) {
	got := Env([]string{"DB_PASSWORD=x", "HOME=/root", "GITHUB_TOKEN=ghp"})
	want := []string{"DB_PASSWORD=***", "HOME=/root", "GITHUB_TOKEN=***"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
}
