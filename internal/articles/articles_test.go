package articles

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
	"time"

	bolt "go.etcd.io/bbolt"
)

func openTestDB(t *testing.T) {
	t.Helper()
	if err := Open(filepath.Join(t.TempDir(), "test.bolt")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(Close)
}

// putRaw stores an article without scraping, as older versions might have.
func putRaw(t *testing.T, a Article) {
	t.Helper()
	err := db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte(bucketName))
		id, _ := b.NextSequence()
		a.ID = int(id)
		enc, err := a.encode()
		if err != nil {
			return err
		}
		return b.Put(itob(a.ID), enc)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestGetHostnameFromUrlInvalid(t *testing.T) {
	for _, raw := range []string{"%zz", "http://[::1"} {
		if got := getHostnameFromUrl(raw); got != "" {
			t.Errorf("getHostnameFromUrl(%q) = %q, want empty", raw, got)
		}
	}
	if got := getHostnameFromUrl("https://example.com/x"); got != "example.com" {
		t.Errorf("got %q", got)
	}
}

func TestIndexSurvivesBadStoredURLAndEscapesHost(t *testing.T) {
	openTestDB(t)
	putRaw(t, Article{URL: "%zz", Added: time.Now()})
	putRaw(t, Article{URL: "http://<b>injected</b>x", Added: time.Now()})

	rec := httptest.NewRecorder()
	IndexPage(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "<b>injected") {
		t.Error("stored host was rendered as raw HTML")
	}
	if !strings.Contains(body, "&lt;b&gt;injected") {
		t.Error("expected the escaped host in the page")
	}
}

func TestAddRejectsInvalidURL(t *testing.T) {
	openTestDB(t)
	for _, raw := range []string{"", "about:blank", "%25zz", "javascript:alert(1)"} {
		rec := httptest.NewRecorder()
		AddArticle(rec, httptest.NewRequest(http.MethodGet, "/add?url="+raw, nil))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("url %q: status %d, want 400", raw, rec.Code)
		}
	}
	if n := count(); n != 0 {
		t.Errorf("%d articles stored, want 0", n)
	}
}

func TestGetArticlesAndCleanup(t *testing.T) {
	openTestDB(t)
	for i := 1; i <= 10; i++ {
		putRaw(t, Article{URL: fmt.Sprintf("https://example.com/%d", i)})
	}

	got := getArticles(3)
	if len(got) != 3 || got[0].URL != "https://example.com/10" || got[2].URL != "https://example.com/8" {
		t.Fatalf("getArticles(3) = %+v", got)
	}
	if all := getArticles(-1); len(all) != 10 {
		t.Fatalf("getArticles(-1) returned %d", len(all))
	}
	if more := getArticles(50); len(more) != 10 {
		t.Fatalf("getArticles(50) returned %d", len(more))
	}

	if deleted := cleanUp(4); deleted != 6 {
		t.Fatalf("cleanUp deleted %d, want 6", deleted)
	}
	left := getArticles(-1)
	if len(left) != 4 || left[3].URL != "https://example.com/7" {
		t.Fatalf("after cleanup: %+v", left)
	}
}

func TestParseMeta(t *testing.T) {
	page := `<html><head>
		<title>  Plain
		title </title>
		<meta name="description" content="plain description">
		<meta property="og:title" content="OG title">
	</head><body><title>not this</title></body></html>`
	m := parseMeta(strings.NewReader(page))
	if m.Title != "OG title" || m.Description != "plain description" {
		t.Errorf("got %+v", m)
	}

	m = parseMeta(strings.NewReader(`<title>Only &amp; title</title>`))
	if m.Title != "Only & title" || m.Description != "" {
		t.Errorf("got %+v", m)
	}
}

func TestIsBlockedIP(t *testing.T) {
	blocked := []string{"127.0.0.1", "10.1.2.3", "192.168.1.1", "172.16.0.1", "169.254.169.254", "100.64.0.1", "0.0.0.0", "::1", "fe80::1", "fc00::1", "::ffff:127.0.0.1"}
	allowed := []string{"93.184.216.34", "2606:2800:220:1:248:1893:25c8:1946"}
	for _, s := range blocked {
		if !isBlockedIP(netip.MustParseAddr(s)) {
			t.Errorf("%s should be blocked", s)
		}
	}
	for _, s := range allowed {
		if isBlockedIP(netip.MustParseAddr(s)) {
			t.Errorf("%s should be allowed", s)
		}
	}
}

func TestScraperBlocksLocalAddresses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "<title>internal</title>")
	}))
	defer srv.Close()

	_, err := fetchMeta(context.Background(), newScrapeClient(false), srv.URL)
	if !errors.Is(err, errBlockedAddress) {
		t.Fatalf("expected blocked address error, got %v", err)
	}

	m, err := fetchMeta(context.Background(), newScrapeClient(true), srv.URL)
	if err != nil || m.Title != "internal" {
		t.Fatalf("with private allowed: %+v, %v", m, err)
	}
}

func TestScraperTimesOut(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := fetchMeta(ctx, newScrapeClient(true), srv.URL); err == nil {
		t.Fatal("expected an error from a hanging server")
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("fetch did not give up in time")
	}
}

func TestSaveDoesNotHoldWriteLockWhileScraping(t *testing.T) {
	openTestDB(t)
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
		fmt.Fprint(w, "<title>slow</title>")
	}))
	defer srv.Close()

	old := scrapeClient
	scrapeClient = newScrapeClient(true)
	defer func() { scrapeClient = old }()

	done := make(chan error, 1)
	go func() {
		a := Article{URL: srv.URL}
		done <- a.Save(context.Background())
	}()

	// while the slow page is still loading, another write must go through
	time.Sleep(100 * time.Millisecond)
	writeDone := make(chan struct{})
	go func() { cleanUp(keep); close(writeDone) }()
	select {
	case <-writeDone:
	case <-time.After(time.Second):
		t.Fatal("write blocked while a page was being scraped")
	}

	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestStatsConcurrent(t *testing.T) {
	var st Stats
	done := make(chan struct{})
	go func() {
		for i := 0; i < 1000; i++ {
			st.recordCrawl("reader")
		}
		close(done)
	}()
	for i := 0; i < 1000; i++ {
		st.snapshot()
	}
	<-done
	if _, _, n := st.snapshot(); n != 1000 {
		t.Errorf("count %d", n)
	}
}
