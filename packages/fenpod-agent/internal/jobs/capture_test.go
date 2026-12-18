package jobs

import "testing"

func TestCappedBufferTruncates(t *testing.T) {
	buf := newCappedBuffer(8)
	if _, err := buf.Write([]byte("1234567890")); err != nil {
		t.Fatal(err)
	}
	if !buf.truncated {
		t.Fatal("expected truncated")
	}
	if got := buf.String(); got != "12345678\n(output truncated)" {
		t.Fatalf("got %q", got)
	}
}
