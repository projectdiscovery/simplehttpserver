package httpserver

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestHeaderLayerKeepsRepeatedHeaders(t *testing.T) {
	srv := &HTTPServer{options: &Options{}}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	h := srv.headerlayer(next, []HTTPHeader{
		{Name: "Set-Cookie", Value: "a=1"},
		{Name: "Set-Cookie", Value: "b=2"},
	})

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	got := rec.Header().Values("Set-Cookie")
	if want := []string{"a=1", "b=2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Set-Cookie = %q, want %q", got, want)
	}
}
