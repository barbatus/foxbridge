package cdp

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestServerTokenAuth(t *testing.T) {
	s := NewServer(0, nil, nil)
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	handler := s.withAuth(ok)

	cases := []struct {
		name, token, header, url string
		want                     int
	}{
		{"no token configured", "", "", "/json/version", http.StatusOK},
		{"bearer header", "secret", "Bearer secret", "/json/version", http.StatusOK},
		{"query parameter", "secret", "", "/devtools/browser/foxbridge?token=secret", http.StatusOK},
		{"missing", "secret", "", "/json/version", http.StatusUnauthorized},
		{"wrong", "secret", "Bearer nope", "/json/version", http.StatusUnauthorized},
		{"wrong query", "secret", "", "/json/version?token=nope", http.StatusUnauthorized},
	}
	for _, c := range cases {
		s.SetToken(c.token)
		req := httptest.NewRequest(http.MethodGet, c.url, nil)
		if c.header != "" {
			req.Header.Set("Authorization", c.header)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s: status %d, want %d", c.name, rec.Code, c.want)
		}
	}
}
