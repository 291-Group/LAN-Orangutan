package scanner

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

func TestAnswersTCP(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port, ip := ln.Addr().(*net.TCPAddr).Port, net.IPv4(127, 0, 0, 1)
	if !answersTCP(ctx, ip, port) {
		t.Error("an accepted connection is an answer")
	}
	ln.Close()
	if !answersTCP(ctx, ip, port) {
		t.Error("a refused connection is an answer too")
	}
	cancel()
	if answersTCP(ctx, ip, port) {
		t.Error("a connection given up on is no answer")
	}
}

func TestAnswering(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if !Answering(ctx, "127.0.0.1") {
		t.Error("this machine should answer itself")
	}
	if Answering(ctx, "not an address") {
		t.Error("nonsense cannot answer")
	}
}

func TestOnePing(t *testing.T) {
	for _, c := range []struct{ goos, ip, want string }{
		{"linux", "192.168.1.2", "ping -c 1 -W 1 192.168.1.2"},
		{"linux", "fd00::1", "ping -c 1 -W 1 fd00::1"},
		{"darwin", "192.168.1.2", "ping -c 1 -W 1000 192.168.1.2"},
		{"darwin", "fd00::1", "ping6 -c 1 fd00::1"},
		{"windows", "192.168.1.2", "ping -n 1 -w 1000 192.168.1.2"},
		{"windows", "fd00::1", ""},
	} {
		name, args := onePing(c.goos, net.ParseIP(c.ip))
		if got := strings.TrimSpace(name + " " + strings.Join(args, " ")); got != c.want {
			t.Errorf("%s %s: got %q, want %q", c.goos, c.ip, got, c.want)
		}
	}
	// Windows ends well even when its own router says nobody is there.
	if pingAnswered("windows", []byte("Reply from 192.168.1.5: Destination host unreachable.")) {
		t.Error("an unreachable device did not answer")
	}
	if !pingAnswered("windows", []byte("Antwort von 192.168.1.2: Bytes=32 Zeit=1ms TTL=64")) {
		t.Error("a German answer is an answer")
	}
}
