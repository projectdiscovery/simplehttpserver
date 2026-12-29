package tcpserver

import (
	"net"
	"strings"
	"testing"
	"time"
)

// startServer runs a TCP server on a free port with the given rules and returns
// its address.
func startServer(t *testing.T, rules ...Rule) string {
	t.Helper()

	srv, err := New(&Options{Listen: "127.0.0.1:0", rules: rules})
	if err != nil {
		t.Fatalf("New: %s", err)
	}
	go func() { _ = srv.ListenAndServe() }()

	deadline := time.Now().Add(2 * time.Second)
	for srv.listener == nil {
		if time.Now().After(deadline) {
			t.Fatal("the server did not start listening")
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Cleanup(func() { _ = srv.Close() })
	return srv.listener.Addr().String()
}

func mustRule(t *testing.T, match, response string) Rule {
	t.Helper()

	rule, err := NewRegexRule(match, response)
	if err != nil {
		t.Fatalf("NewRegexRule: %s", err)
	}
	return *rule
}

// A rule describes a request, and a request is whatever the client sends - not
// whatever arrives in one read. Splitting the same bytes across two reads used
// to mean no rule ever matched, so the answer depended on TCP segmentation
// rather than on the rule.
func TestRuleMatchesARequestSplitAcrossReads(t *testing.T) {
	addr := startServer(t, mustRule(t, `(?s)^HELLO\nWORLD$`, "OK"))

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial: %s", err)
	}
	defer func() { _ = conn.Close() }()

	if _, err := conn.Write([]byte("HELLO\n")); err != nil {
		t.Fatalf("first write: %s", err)
	}
	time.Sleep(50 * time.Millisecond)
	if _, err := conn.Write([]byte("WORLD")); err != nil {
		t.Fatalf("second write: %s", err)
	}

	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 64)
	n, err := conn.Read(buf)
	if err != nil {
		t.Fatalf("no answer to a request sent in two reads: %s", err)
	}
	if got := strings.TrimSpace(string(buf[:n])); got != "OK" {
		t.Fatalf("got %q, want %q", got, "OK")
	}
}

// A request the rules do not answer is still closed, as before: the connection
// ends when the client stops sending rather than after the first read.
func TestUnmatchedRequestStillClosesTheConnection(t *testing.T) {
	addr := startServer(t, mustRule(t, "^PING$", "PONG"))

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial: %s", err)
	}
	defer func() { _ = conn.Close() }()

	if _, err := conn.Write([]byte("nothing matches this")); err != nil {
		t.Fatalf("write: %s", err)
	}

	_ = conn.SetReadDeadline(time.Now().Add(readTimeout*time.Second + 5*time.Second))
	buf := make([]byte, 64)
	if _, err := conn.Read(buf); err == nil {
		t.Fatal("the connection answered a request no rule matched")
	}
}
