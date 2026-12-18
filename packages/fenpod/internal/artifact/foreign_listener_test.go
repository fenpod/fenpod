package artifact

import (
	"bufio"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestHelperListener is not a real test: run as a child process it holds a port.
func TestHelperListener(t *testing.T) {
	if os.Getenv("FENPOD_TEST_HELPER_LISTEN") != "1" {
		t.Skip("helper process only")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		os.Exit(3)
	}
	os.Stdout.WriteString(strconv.Itoa(ln.Addr().(*net.TCPAddr).Port) + "\n")
	time.Sleep(30 * time.Second)
}

func TestForeignListenerIsNeverSignalled(t *testing.T) {
	if _, err := exec.LookPath("lsof"); err != nil {
		t.Skip("lsof not installed")
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperListener$")
	cmd.Env = append(os.Environ(), "FENPOD_TEST_HELPER_LISTEN=1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	port, _ := strconv.Atoi(strings.TrimSpace(line))

	err = killForeignListeners(port)
	if err == nil || !strings.Contains(err.Error(), "used by another process") {
		t.Fatalf("want a clear port-in-use error, got %v", err)
	}
	time.Sleep(200 * time.Millisecond)
	if !processAlive(cmd.Process.Pid) {
		t.Fatal("foreign listener was killed; another Fenpod run would have been interrupted")
	}
}
