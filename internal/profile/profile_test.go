package profile

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestBook_PutSaveLoadResolve(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "servers.json")
	var b Book
	if err := b.Put(Server{Name: "mail", Host: "mail.example.com", User: "sab", Port: 2222}); err != nil {
		t.Fatal(err)
	}
	if err := b.Put(Server{Name: "blog", Host: "203.0.113.7", User: "root"}); err != nil {
		t.Fatal(err)
	}
	if b.Default != "mail" {
		t.Errorf("first server should become default, got %q", b.Default)
	}
	if err := b.Save(path); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil || !reflect.DeepEqual(got, b) {
		t.Fatalf("round trip %+v %v", got, err)
	}
	s, ok := got.Resolve("")
	if !ok || s.Target() != "sab@mail.example.com" || !reflect.DeepEqual(s.SSHArgs(), []string{"-p", "2222"}) {
		t.Errorf("default %+v", s)
	}
	if s, ok := got.Resolve("blog"); !ok || s.SSHArgs() != nil {
		t.Errorf("blog %+v", s)
	}
	if _, ok := got.Resolve("root@203.0.113.7"); ok {
		t.Error("a user@host argument must not resolve to a profile")
	}
	if err := got.Remove("mail"); err != nil || got.Default != "blog" {
		t.Errorf("remove default: %v, default %q", err, got.Default)
	}
	if !errors.Is(got.Remove("nope"), ErrNoSuc) || !errors.Is(got.SetDefault("nope"), ErrNoSuc) {
		t.Error("missing server errors")
	}
	if empty, err := Load(filepath.Join(t.TempDir(), "none.json")); err != nil || len(empty.Servers) != 0 {
		t.Errorf("missing file: %+v %v", empty, err)
	}
}

func TestServer_ValidateRejectsShellInput(t *testing.T) {
	bad := []Server{
		{Name: "a b", Host: "h", User: "u"},
		{Name: "a", Host: "h; rm -rf /", User: "u"},
		{Name: "a", Host: "-oProxyCommand=x", User: "u"},
		{Name: "a", Host: "h", User: "u$(id)"},
		{Name: "a", Host: "h", User: "-l"},
		{Name: "a", Host: "h", User: "u", Port: 70000},
	}
	for _, s := range bad {
		if err := s.Validate(); err == nil {
			t.Errorf("accepted %+v", s)
		}
	}
	for _, s := range []Server{{Name: "a", Host: "2001:db8::1", User: "root"}, {Name: "mail-1", Host: "mail.example.com", User: "deploy_user"}} {
		if err := s.Validate(); err != nil {
			t.Errorf("rejected %+v: %v", s, err)
		}
	}
}

func TestNameFor(t *testing.T) {
	cases := map[string]string{"mail.example.com": "mail", "203.0.113.7": "203.0.113.7", "[2001:db8::1]": "2001-db8--1", "future": "future"}
	for in, want := range cases {
		if got := NameFor(in); got != want {
			t.Errorf("%s: %q", in, got)
		}
	}
}

func TestLoad_RefusesTamperedEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "servers.json")
	raw := `{"default":"x","servers":[{"name":"x","host":"example.com","user":"-oProxyCommand=id"}]}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	if b, err := Load(path); err == nil || len(b.Servers) != 0 {
		t.Errorf("tampered profile loaded: %+v %v", b, err)
	}
}

func TestServer_CostValidation(t *testing.T) {
	ok := Server{Name: "a", Host: "a.example.com", User: "root", MonthlyCost: 12.5, Currency: "USD"}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []Server{{Name: "a", Host: "h", User: "root", MonthlyCost: -1}, {Name: "a", Host: "h", User: "root", Currency: "<b>"}, {Name: "a", Host: "h", User: "root", Currency: "DOLLARS"}} {
		if bad.Validate() == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestBook_AutoUpdateDefaultsOn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "servers.json")
	if err := os.WriteFile(path, []byte(`{"default":"","servers":[],"auto_update":false}`), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if b.AutoUpdateOn() {
		t.Error("auto_update: false was ignored")
	}
	if !(Book{}).AutoUpdateOn() {
		t.Error("auto update is off by default")
	}
}
