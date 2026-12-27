package tcpserver

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadTemplateKeepsRulesOnInvalidRule(t *testing.T) {
	rulesFile := filepath.Join(t.TempDir(), "rules.yaml")
	writeRules := func(content string) {
		t.Helper()
		if err := os.WriteFile(rulesFile, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	writeRules(`rules:
  - match: "^PING"
    response: PONG
`)
	srv, err := New(&Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.LoadTemplate(rulesFile); err != nil {
		t.Fatal(err)
	}

	// the first rule is valid, the second one has a broken regex
	writeRules(`rules:
  - match: "^HELLO"
    response: WORLD
  - match: "("
    response: BROKEN
`)
	if err := srv.LoadTemplate(rulesFile); err == nil {
		t.Fatal("expected an error for the invalid rule")
	}

	resp, err := srv.BuildResponse([]byte("PING"))
	if err != nil {
		t.Fatalf("the rules loaded before the failed reload were dropped: %v", err)
	}
	if string(resp) != "PONG" {
		t.Fatalf("got %q, want %q", resp, "PONG")
	}
	if resp, err := srv.BuildResponse([]byte("HELLO")); err == nil {
		t.Fatalf("a rule from the failed reload was loaded: %q", resp)
	}
}
