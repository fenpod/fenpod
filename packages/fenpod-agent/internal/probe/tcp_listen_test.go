package probe

import (
	"net"
	"testing"
)

func TestEvalTCPListen(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	open := ln.Addr().(*net.TCPAddr).Port

	if ok, detail := evalTCPListen([]int{open}); !ok || detail != "1/1 listening" {
		t.Fatalf("open port: ok=%v detail=%q", ok, detail)
	}

	// Grab and release a port so it is (almost certainly) closed.
	tmp, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed := tmp.Addr().(*net.TCPAddr).Port
	tmp.Close()
	if ok, _ := evalTCPListen([]int{open, closed}); ok {
		t.Fatalf("closed port must fail the check")
	}
	if ok, _ := evalTCPListen(nil); ok {
		t.Fatalf("empty port list must fail")
	}
}
