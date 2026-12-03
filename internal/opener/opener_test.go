package opener

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestTunnelArgs_ForwardsUnixSocket(t *testing.T) {
	o := Options{Target: "root@vps", SSHArgs: []string{"-p", "2222"}}
	o.defaults()
	got := TunnelArgs(o, 41000)
	want := []string{"-p", "2222", "-T", "-o", "ExitOnForwardFailure=yes", "-L", "127.0.0.1:41000:/run/vpswatch/web.sock", "root@vps", "vpswatch", "launch", "--port", "41000"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestReadToken_Valid(t *testing.T) {
	tok, err := ReadToken(strings.NewReader("token 0123456789abcdef0123456789abcdef\n"), time.Second)
	if err != nil || tok != "0123456789abcdef0123456789abcdef" {
		t.Errorf("got %q %v", tok, err)
	}
}

func TestReadToken_ErrorsAreNoToken(t *testing.T) {
	for _, in := range []string{"", "error bad request\n", "token short\n"} {
		if _, err := ReadToken(strings.NewReader(in), time.Second); !errors.Is(err, ErrNoToken) {
			t.Errorf("%q: got %v", in, err)
		}
	}
}
