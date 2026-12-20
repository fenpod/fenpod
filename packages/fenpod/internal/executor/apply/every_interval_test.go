package apply

import (
	"testing"
	"time"
)

func TestEveryIntervalDoesNotNeedExactMultiples(t *testing.T) {
	due := everyInterval(30 * time.Second)
	var printed []int
	for _, sec := range []int{0, 5, 29, 31, 36, 59, 61, 100, 119, 121} {
		if due(time.Duration(sec) * time.Second) {
			printed = append(printed, sec)
		}
	}
	want := []int{31, 61, 100, 121}
	if len(printed) != len(want) {
		t.Fatalf("printed at %v, want %v", printed, want)
	}
	for i := range want {
		if printed[i] != want[i] {
			t.Fatalf("printed at %v, want %v", printed, want)
		}
	}
}
