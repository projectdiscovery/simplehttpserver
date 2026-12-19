package runner

import "testing"

func TestHTTPHeadersSetTrimsNameAndValue(t *testing.T) {
	var h HTTPHeaders
	for _, v := range []string{"X-A : one", "X-B:two", "  X-C:  three  "} {
		if err := h.Set(v); err != nil {
			t.Fatal(err)
		}
	}
	want := [][2]string{{"X-A", "one"}, {"X-B", "two"}, {"X-C", "three"}}
	for i, w := range want {
		if h[i].Name != w[0] || h[i].Value != w[1] {
			t.Fatalf("header %d = %q:%q, want %q:%q", i, h[i].Name, h[i].Value, w[0], w[1])
		}
	}
}

func TestHTTPHeadersSetRejectsEmptyName(t *testing.T) {
	var h HTTPHeaders
	if err := h.Set(": value"); err == nil {
		t.Fatal("expected an error for an empty header name")
	}
}
