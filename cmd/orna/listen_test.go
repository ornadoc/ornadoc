package main

import (
	"net"
	"strconv"
	"strings"
	"testing"
)

func TestListenPortRange(t *testing.T) {
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	port := busy.Addr().(*net.TCPAddr).Port
	next := strconv.Itoa(port + 1)

	// the busy port is skipped
	ln, err := listen("127.0.0.1:" + strconv.Itoa(port) + "-" + next)
	if err != nil {
		t.Skipf("port %s also taken: %v", next, err)
	}
	if got := ln.Addr().(*net.TCPAddr).Port; got != port+1 {
		t.Errorf("listened on %d, want %d", got, port+1)
	}
	ln.Close()

	tests := []struct{ addr, wantErr string }{
		{"127.0.0.1:" + strconv.Itoa(port), "address already in use"}, // one port means exactly that port
		{"127.0.0.1:" + strconv.Itoa(port) + "-" + strconv.Itoa(port), "no free port"},
		{"127.0.0.1:5000-4000", "bad port range"},
		{"127.0.0.1:0-10", "bad port range"},
		{"127.0.0.1:1-70000", "bad port range"},
		{"127.0.0.1:a-b", "bad port range"},
		{"no-port", "missing port"},
	}
	for _, tt := range tests {
		if ln, err := listen(tt.addr); err == nil || !strings.Contains(err.Error(), tt.wantErr) {
			if ln != nil {
				ln.Close()
			}
			t.Errorf("listen(%q) err = %v, want %q", tt.addr, err, tt.wantErr)
		}
	}
}

func TestPreviewAddr(t *testing.T) {
	t.Setenv("ORNA_PREVIEW_PORTS", "")
	if got := previewAddr(); got != "127.0.0.1:4321-4340" {
		t.Errorf("default = %q", got)
	}
	t.Setenv("ORNA_PREVIEW_PORTS", "9000-9009")
	if got := previewAddr(); got != "127.0.0.1:9000-9009" {
		t.Errorf("from ORNA_PREVIEW_PORTS = %q", got)
	}
}
