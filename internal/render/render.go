package render

import (
	"html/template"
	"net/http"

	"github.com/rogierlommers/greedy/static"
	log "github.com/sirupsen/logrus"
)

// page is parsed once at startup; a broken template stops the binary from starting.
var page = template.Must(template.ParseFS(static.Templates, "index.tmpl"))

// StaticHandler serves the embedded stylesheets under /static/.
func StaticHandler() http.Handler {
	return http.StripPrefix("/static/", http.FileServer(http.FS(static.CSS)))
}

// DisplayPage renders the page template with the given data.
func DisplayPage(w http.ResponseWriter, r *http.Request, dynamicData interface{}) {
	displayPage(w, http.StatusOK, dynamicData)
}

// DisplayError renders the error variant of the page with the given status code.
func DisplayError(w http.ResponseWriter, r *http.Request, status int, message string) {
	displayPage(w, status, map[string]interface{}{
		"IsErrorPage":  true,
		"errorMessage": message,
	})
}

func displayPage(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := page.Execute(w, data); err != nil {
		log.Errorf("render error: %s", err)
	}
}
