package common

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseWebURL(t *testing.T) {
	tests := []struct {
		raw     string
		wantErr bool
	}{
		{"https://example.com/page?x=1", false},
		{"  http://example.com  ", false},
		{"HTTP://example.com", false},
		{"", true},
		{"about:blank", true},
		{"javascript:alert(1)", true},
		{"file:///etc/passwd", true},
		{"%zz", true},
		{"http://[::1", true},
		{"http:///nohost", true},
		{"http://<b>hi</b>x", true},
	}
	for _, tt := range tests {
		_, err := ParseWebURL(tt.raw)
		if (err != nil) != tt.wantErr {
			t.Errorf("ParseWebURL(%q) error = %v, wantErr %v", tt.raw, err, tt.wantErr)
		}
	}
}

func TestBasicAuth(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	isPublic := func(r *http.Request) bool { return r.URL.Path == "/rss" }
	h := BasicAuth("me", "secret", isPublic)(ok)

	tests := []struct {
		name, path, user, pass string
		setAuth                bool
		want                   int
	}{
		{"no credentials", "/", "", "", false, http.StatusUnauthorized},
		{"wrong password", "/", "me", "nope", true, http.StatusUnauthorized},
		{"wrong user", "/", "you", "secret", true, http.StatusUnauthorized},
		{"right credentials", "/", "me", "secret", true, http.StatusOK},
		{"public path", "/rss", "", "", false, http.StatusOK},
	}
	for _, tt := range tests {
		req := httptest.NewRequest(http.MethodGet, tt.path, nil)
		if tt.setAuth {
			req.SetBasicAuth(tt.user, tt.pass)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tt.want {
			t.Errorf("%s: status %d, want %d", tt.name, rec.Code, tt.want)
		}
	}

	open := BasicAuth("", "", nil)(ok)
	rec := httptest.NewRecorder()
	open.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("auth disabled: status %d, want 200", rec.Code)
	}
}

func TestRequireNavigation(t *testing.T) {
	h := RequireNavigation(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	for dest, want := range map[string]int{"": 200, "document": 200, "image": 403, "iframe": 403, "empty": 403} {
		req := httptest.NewRequest(http.MethodGet, "/add", nil)
		if dest != "" {
			req.Header.Set("Sec-Fetch-Dest", dest)
		}
		rec := httptest.NewRecorder()
		h(rec, req)
		if rec.Code != want {
			t.Errorf("Sec-Fetch-Dest %q: status %d, want %d", dest, rec.Code, want)
		}
	}
}
