package progress

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func testdata(t *testing.T, name string) []byte {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	path := filepath.Join(filepath.Dir(file), "..", "testdata", "progress", name)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return raw
}

func TestContractProgressEventRoundTrip(t *testing.T) {
	raw := testdata(t, "guest-event.json")
	ev, err := ParseEvent(raw)
	if err != nil {
		t.Fatal(err)
	}
	if ev.Schema != SchemaVersion || ev.Seq != 2 || ev.Status != StatusOK {
		t.Fatalf("parsed %+v", ev)
	}
	if ev.PackageID != "pkg" || ev.Provider != "winget" || ev.RunID != "r1" {
		t.Fatalf("fields %+v", ev)
	}
	out, err := json.Marshal(ev)
	if err != nil {
		t.Fatal(err)
	}
	again, err := ParseEvent(out)
	if err != nil {
		t.Fatal(err)
	}
	if again != ev {
		t.Fatalf("round-trip %+v vs %+v", again, ev)
	}
}

func TestContractParseEventRequiresSeq(t *testing.T) {
	_, err := ParseEvent([]byte(`{"schema":1,"run_id":"r","status":"ok"}`))
	if err == nil {
		t.Fatal("expected missing seq")
	}
}

func TestContractEventValidateStatus(t *testing.T) {
	ev, err := ParseEvent([]byte(`{"schema":1,"seq":1,"run_id":"r","status":"bogus"}`))
	if err != nil {
		t.Fatal(err)
	}
	if ev.Validate() == nil {
		t.Fatal("expected invalid status")
	}
}

func TestContractStatusFromProvider(t *testing.T) {
	if StatusFromProvider("ok") != StatusOK {
		t.Fatal("ok")
	}
	if StatusFromProvider("unknown") != StatusRunning {
		t.Fatal("unknown")
	}
}
