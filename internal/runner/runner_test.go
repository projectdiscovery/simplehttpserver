package runner

import (
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	return addr
}

func ask(t *testing.T, addr, msg string) string {
	t.Helper()
	conn, err := net.DialTimeout("tcp4", addr, 2*time.Second)
	if err != nil {
		// the server may not be listening yet
		return ""
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := conn.Write([]byte(msg)); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 128)
	n, _ := conn.Read(buf)
	return string(buf[:n])
}

func writeRules(t *testing.T, path, response string) {
	t.Helper()
	content := "rules:\n  - match-contains: ping\n    response: " + response + "\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// the rules file must keep being watched after New returns
func TestTCPRulesAreReloadedWhenFileChanges(t *testing.T) {
	rules := filepath.Join(t.TempDir(), "rules.yaml")
	writeRules(t, rules, "pong1")
	addr := freeAddr(t)

	r, err := New(&Options{EnableTCP: true, ListenAddress: addr, RulesFile: rules})
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = r.Run() }()
	defer func() { _ = r.Close() }()

	deadline := time.Now().Add(2 * time.Second)
	for ask(t, addr, "ping") != "pong1" {
		if time.Now().After(deadline) {
			t.Fatal("server did not answer with the initial rule")
		}
		time.Sleep(50 * time.Millisecond)
	}

	writeRules(t, rules, "pong2")
	deadline = time.Now().Add(3 * time.Second)
	for {
		if got := ask(t, addr, "ping"); got == "pong2" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("rules were not reloaded after the file changed")
		}
		time.Sleep(100 * time.Millisecond)
	}
}
