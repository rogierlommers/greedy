package common

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
)

// BasicAuth returns middleware that requires the given credentials on every
// request, except those for which isPublic returns true. When both username
// and password are empty, authentication is disabled.
func BasicAuth(username, password string, isPublic func(*http.Request) bool) func(http.Handler) http.Handler {
	if username == "" && password == "" {
		return func(next http.Handler) http.Handler { return next }
	}

	wantUser := sha256.Sum256([]byte(username))
	wantPass := sha256.Sum256([]byte(password))

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isPublic != nil && isPublic(r) {
				next.ServeHTTP(w, r)
				return
			}

			user, pass, ok := r.BasicAuth()
			gotUser := sha256.Sum256([]byte(user))
			gotPass := sha256.Sum256([]byte(pass))

			// compare both, always, so timing does not reveal which one was wrong
			userOK := subtle.ConstantTimeCompare(gotUser[:], wantUser[:])
			passOK := subtle.ConstantTimeCompare(gotPass[:], wantPass[:])
			if ok && userOK&passOK == 1 {
				next.ServeHTTP(w, r)
				return
			}

			w.Header().Set("WWW-Authenticate", `Basic realm="greedy", charset="UTF-8"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
		})
	}
}

// RequireNavigation rejects requests that a browser sent as a sub-resource
// (an <img>, <iframe>, fetch() and so on) instead of a top-level navigation.
// This stops other web pages from silently triggering state-changing GET
// endpoints with the user's cached credentials, while the bookmarklet (which
// navigates) keeps working. Clients that do not send Sec-Fetch-Dest, such as
// curl, are allowed.
func RequireNavigation(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if dest := r.Header.Get("Sec-Fetch-Dest"); dest != "" && dest != "document" {
			http.Error(w, "this endpoint must be opened directly", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}
