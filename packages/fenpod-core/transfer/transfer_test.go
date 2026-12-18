package transfer_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-core/transfer"
)

func TestHexSHA256AndNormalize(t *testing.T) {
	got := transfer.HexSHA256([]byte("payload"))
	if len(got) != 64 {
		t.Fatalf("digest len=%d", len(got))
	}
	if transfer.NormalizeSHA(got) != got {
		t.Fatal("normalize failed")
	}
	if transfer.NormalizeSHA("not-a-hash") != "" {
		t.Fatal("expected empty")
	}
}

func TestDigestFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f.bin")
	if err := os.WriteFile(p, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	sum, err := transfer.DigestFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if sum != transfer.HexSHA256([]byte("hello")) {
		t.Fatalf("got %s", sum)
	}
}

func TestSidecarRoundTrip(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "z.zip")
	if err := os.WriteFile(p, []byte("z"), 0o644); err != nil {
		t.Fatal(err)
	}
	sum := transfer.HexSHA256([]byte("z"))
	if err := transfer.WriteSidecar(p, sum); err != nil {
		t.Fatal(err)
	}
	if transfer.ReadSidecar(p) != sum {
		t.Fatal("sidecar mismatch")
	}
}

func TestErrorMessageIncludesContext(t *testing.T) {
	err := transfer.WrapEOF("download", "http://h/x", "/tmp/x", 2, 10, 100, io.ErrUnexpectedEOF)
	s := err.Error()
	for _, want := range []string{"download", "short_body", "url=", "attempt=2/3", "bytes=10/100"} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q in %q", want, s)
		}
	}
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal("unwrap")
	}
}

func TestIsTransient(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"eof", transfer.WrapEOF("d", "u", "", 1, 0, 0, io.ErrUnexpectedEOF), true},
		{"short_body", transfer.WrapEOF("d", "u", "", 1, 10, 100, io.ErrUnexpectedEOF), true},
		{"checksum", transfer.WrapChecksum("d", "u", "", 1, "a", "b", 1, 1), true},
		{"timeout", transfer.WrapTimeout("d", "u", "", 1, errors.New("i/o timeout")), true},
		{"http404", transfer.WrapHTTP("d", "u", "", 1, 404, "nope"), false},
		{"http500", transfer.WrapHTTP("d", "u", "", 1, 500, "boom"), false},
		{"connection_reset", errors.New("connection reset by peer"), true},
		{"unexpected_eof_string", errors.New("extract: unexpected EOF"), true},
		{"broken_pipe", errors.New("write: broken pipe"), true},
		{"disk_full", errors.New("no space left on device"), false},
		{"nil", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := transfer.IsTransient(tc.err); got != tc.want {
				t.Fatalf("got %v want %v for %v", got, tc.want, tc.err)
			}
		})
	}
}

func TestTestingZeroBackoff(t *testing.T) {
	transfer.TestingZeroBackoff(t)
	if transfer.Backoff(1) != 0 || transfer.Backoff(3) != 0 {
		t.Fatal("expected zero backoff under test hook")
	}
}

func TestBackoff(t *testing.T) {
	if transfer.Backoff(1) != 2*time.Second || transfer.Backoff(2) != 4*time.Second {
		t.Fatalf("backoff=%s %s", transfer.Backoff(1), transfer.Backoff(2))
	}
}

func TestDoRetriesTransientThenOK(t *testing.T) {
	transfer.TestingZeroBackoff(t)
	var n atomic.Int32
	err := transfer.Do(context.Background(), func(attempt int) error {
		if n.Add(1) < 3 {
			return transfer.WrapEOF("download", "u", "", attempt, 0, 1, io.ErrUnexpectedEOF)
		}
		return nil
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n.Load() != 3 {
		t.Fatalf("attempts=%d", n.Load())
	}
}

func TestDoStopsOnHTTP(t *testing.T) {
	transfer.TestingZeroBackoff(t)
	var n atomic.Int32
	err := transfer.Do(context.Background(), func(attempt int) error {
		n.Add(1)
		return transfer.WrapHTTP("download", "u", "", attempt, 404, "nope")
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "http") {
		t.Fatalf("err=%v", err)
	}
	if n.Load() != 1 {
		t.Fatalf("attempts=%d want 1", n.Load())
	}
}

func TestBodyContainsAnyFrag(t *testing.T) {
	if transfer.BodyContainsAnyFrag("SHA256 mismatch", []string{"sha256"}) != true {
		t.Fatal("expected match")
	}
	if transfer.BodyContainsAnyFrag("short write", []string{"sha256"}) {
		t.Fatal("expected no match")
	}
	if transfer.BodyContainsAnyFrag("x", nil) {
		t.Fatal("empty frags")
	}
}

func TestEscapePathSegments(t *testing.T) {
	if got := transfer.EscapePathSegments(`a\b c`); got != "a/b%20c" {
		t.Fatalf("%q", got)
	}
}
