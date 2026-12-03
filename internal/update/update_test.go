package update

import (
	"os"
	"testing"
)

func TestParseVersion(t *testing.T) {
	cases := map[string]bool{"v1.2.3": true, "v0.1.0-rc.3": true, "v0.1.0-rc.10": true, "1.2.3": false, "v1.2": false, "v1.2.3-beta.1": false, "v01.2.3": false, "dev": false, "3abec3a-dirty": false}
	for in, ok := range cases {
		if _, got := ParseVersion(in); got != ok {
			t.Errorf("%s: %v", in, got)
		}
	}
}

func TestVersionOrderAndChannel(t *testing.T) {
	order := []string{"v0.1.0-rc.2", "v0.1.0-rc.10", "v0.1.0", "v0.1.1-rc.1", "v0.1.1", "v0.2.0"}
	for i := 1; i < len(order); i++ {
		a, _ := ParseVersion(order[i-1])
		b, _ := ParseVersion(order[i])
		if !a.Less(b) || b.Less(a) {
			t.Errorf("%s should sort before %s", order[i-1], order[i])
		}
	}
	rc, _ := ParseVersion("v0.1.0-rc.3")
	st, _ := ParseVersion("v0.1.0")
	if rc.Channel() != ChannelRC || st.Channel() != ChannelStable || rc.String() != "v0.1.0-rc.3" {
		t.Error("channel or string")
	}
}

func readFile(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestVerifySSHSig(t *testing.T) {
	keys, err := ParseTrustedKeys([]string{string(readFile(t, "testdata/trusted.pub"))})
	if err != nil {
		t.Fatal(err)
	}
	msg := readFile(t, "testdata/checksums.txt")
	if err := VerifySSHSig(readFile(t, "testdata/good.sig"), msg, keys); err != nil {
		t.Fatalf("good signature: %v", err)
	}
	if err := VerifySSHSig(readFile(t, "testdata/good.sig"), append(msg, 'x'), keys); err == nil {
		t.Error("tampered message accepted")
	}
	if err := VerifySSHSig(readFile(t, "testdata/wrongns.sig"), msg, keys); err == nil {
		t.Error("wrong namespace accepted")
	}
	if err := VerifySSHSig(readFile(t, "testdata/untrusted.sig"), msg, keys); err == nil {
		t.Error("untrusted key accepted")
	}
	if err := VerifySSHSig(readFile(t, "testdata/good.sig"), msg, nil); err == nil {
		t.Error("no trusted keys accepted")
	}
}

func TestPick_ChannelsStaySeparate(t *testing.T) {
	rels := []Release{
		{Tag: "v0.1.0-rc.4", Prerelease: true},
		{Tag: "v0.1.0-rc.10", Prerelease: true},
		{Tag: "v0.1.0"},
		{Tag: "v0.2.0", Draft: true},
		{Tag: "v0.1.1"},
		{Tag: "v0.1.2-rc.1", Prerelease: false},
		{Tag: "junk"},
	}
	rc, _ := ParseVersion("v0.1.0-rc.3")
	if r, _, ok := Pick(rels, rc, ChannelRC); !ok || r.Tag != "v0.1.0-rc.10" {
		t.Errorf("rc channel picked %+v %v", r, ok)
	}
	st, _ := ParseVersion("v0.1.0")
	if r, _, ok := Pick(rels, st, ChannelStable); !ok || r.Tag != "v0.1.1" {
		t.Errorf("stable channel picked %+v %v", r, ok)
	}
	top, _ := ParseVersion("v0.1.1")
	if _, _, ok := Pick(rels, top, ChannelStable); ok {
		t.Error("picked an older or equal release")
	}
	if ResolveChannel("auto", rc) != ChannelRC || ResolveChannel("", st) != ChannelStable || ResolveChannel("off", rc) != ChannelOff {
		t.Error("resolve channel")
	}
}

func TestTrustedKeys_Parse(t *testing.T) {
	keys, err := ParseTrustedKeys(TrustedKeys)
	if err != nil || len(keys) != 1 || keys[0].Type() != "ssh-ed25519" {
		t.Fatalf("compiled-in release key: %v %v", keys, err)
	}
}
