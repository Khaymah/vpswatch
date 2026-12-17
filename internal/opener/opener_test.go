package opener

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestTunnelArgs_ForwardsUnixSocket(t *testing.T) {
	o := Options{Target: "root@vps", SSHArgs: []string{"-p", "2222"}}
	o.defaults()
	got := TunnelArgs(o, 41000, 42000)
	want := []string{"-p", "2222", "-T", "-o", "ExitOnForwardFailure=yes", "-L", "127.0.0.1:41000:/run/vpswatch/web.sock", "--", "root@vps", "vpswatch", "launch", "--port", "42000"}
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

func TestProbeTunnel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) }))
	defer srv.Close()
	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)
	if err := ProbeTunnel(port, time.Second); err != nil {
		t.Errorf("healthy tunnel: %v", err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	_, portStr, _ = net.SplitHostPort(ln.Addr().String())
	port, _ = strconv.Atoi(portStr)
	if err := ProbeTunnel(port, 700*time.Millisecond); err == nil {
		t.Error("broken forward (closed connections) passed the probe")
	}
}
