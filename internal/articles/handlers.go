package articles

import (
	"bytes"
	"encoding/csv"
	"net/http"
	"strings"
	"time"

	"github.com/dustin/go-humanize"
	"github.com/rogierlommers/greedy/internal/common"
	"github.com/rogierlommers/greedy/internal/render"
	log "github.com/sirupsen/logrus"
)

// AddArticle stores new article into database
func AddArticle(w http.ResponseWriter, r *http.Request) {
	u, err := common.ParseWebURL(r.FormValue("url"))
	if err != nil {
		render.DisplayError(w, r, http.StatusBadRequest, "unable to save this page: "+err.Error())
		return
	}

	newArticle := Article{
		URL:   u.String(),
		Added: time.Now(),
	}

	if err := newArticle.Save(r.Context()); err != nil {
		log.Errorf("error saving article [hostname: %s]: %s", u.Host, err)
		render.DisplayError(w, r, http.StatusInternalServerError, "unable to save this page")
		return
	}

	render.DisplayPage(w, r, map[string]interface{}{
		"IsConfirmation": true,
		"hostname":       u.Host,
	})
}

// recentArticle is one row of the list on the index page.
type recentArticle struct {
	Site  string
	Added string
}

// IndexPage writes IndexPage to ResponseWriter
func IndexPage(w http.ResponseWriter, r *http.Request) {
	recent := make([]recentArticle, 0, numberOnIndex)
	for _, a := range getArticles(numberOnIndex) {
		recent = append(recent, recentArticle{
			Site:  getHostnameFromUrl(a.URL),
			Added: humanize.Time(a.Added),
		})
	}

	lastCrawled, lastCrawler, crawlCount := s.snapshot()
	lastCrawlTimestamp := "never"
	if !lastCrawled.IsZero() {
		lastCrawlTimestamp = humanize.Time(lastCrawled)
	}

	render.DisplayPage(w, r, map[string]interface{}{
		"IsLandingPage":      true,
		"serverLocation":     serverLocation(r), // needed to build bookmarklet
		"buildversion":       common.BuildDate,
		"recent":             recent,
		"amount":             count(),
		"LastCrawlTimestamp": lastCrawlTimestamp,
		"CrawlCount":         crawlCount,
		"LastCrawler":        lastCrawler,
	})
}

// serverLocation returns the scheme and host the browser used to reach this
// server, honouring X-Forwarded-Proto from a TLS-terminating proxy.
func serverLocation(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

// ExportCSV sends csv file to ResponseWriter
func ExportCSV(w http.ResponseWriter, r *http.Request) {
	b := &bytes.Buffer{}
	wr := csv.NewWriter(b)
	for _, a := range getArticles(-1) {
		wr.Write([]string{a.URL})
	}
	wr.Flush()

	if err := wr.Error(); err != nil {
		log.Errorf("error writing csv: %s", err)
		http.Error(w, "could not export articles", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", "attachment;filename=go-read-articles.csv")
	w.Write(b.Bytes())
}
