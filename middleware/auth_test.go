package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBasicAuth(t *testing.T) {
	tests := []struct {
		name       string
		setAuth    func(*http.Request)
		wantStatus int
		wantCalled bool
	}{
		{"valid credentials", func(r *http.Request) { r.SetBasicAuth("admin", "secret") }, http.StatusTeapot, true},
		{"no header", func(*http.Request) {}, http.StatusUnauthorized, false},
		{"wrong username", func(r *http.Request) { r.SetBasicAuth("root", "secret") }, http.StatusUnauthorized, false},
		{"wrong password", func(r *http.Request) { r.SetBasicAuth("admin", "wrong") }, http.StatusUnauthorized, false},
		{"password prefix", func(r *http.Request) { r.SetBasicAuth("admin", "sec") }, http.StatusUnauthorized, false},
		{"empty credentials", func(r *http.Request) { r.SetBasicAuth("", "") }, http.StatusUnauthorized, false},
		{"other scheme", func(r *http.Request) { r.Header.Set("Authorization", "Bearer secret") }, http.StatusUnauthorized, false},
		{"malformed header", func(r *http.Request) { r.Header.Set("Authorization", "Basic !!!") }, http.StatusUnauthorized, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				called = true
				w.WriteHeader(http.StatusTeapot)
			})
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			tt.setAuth(req)
			w := httptest.NewRecorder()

			BasicAuth(next, "admin", "secret").ServeHTTP(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", w.Code, tt.wantStatus)
			}
			if called != tt.wantCalled {
				t.Errorf("next called = %v, want %v", called, tt.wantCalled)
			}
			wantChallenge := ""
			if !tt.wantCalled {
				wantChallenge = `Basic realm="restricted"`
			}
			if got := w.Header().Get("WWW-Authenticate"); got != wantChallenge {
				t.Errorf("WWW-Authenticate = %q, want %q", got, wantChallenge)
			}
		})
	}
}
