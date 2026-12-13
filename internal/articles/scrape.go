package articles

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"syscall"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

const (
	scrapeTimeout = 10 * time.Second // whole request, including reading the body
	maxBodyBytes  = 2 << 20          // read at most 2 MiB of a page
	maxRedirects  = 5
	userAgent     = "greedy (+https://github.com/rogierlommers/greedy)"
)

var (
	errBlockedAddress = errors.New("refusing to fetch a local or private address")
	cgnat             = netip.MustParsePrefix("100.64.0.0/10")
	scrapeClient      = newScrapeClient(false)
)

// ConfigureScraper sets whether the scraper may fetch addresses on local and private networks.
func ConfigureScraper(allowPrivate bool) {
	scrapeClient = newScrapeClient(allowPrivate)
}

// isBlockedIP reports whether ip is on a loopback, private, link-local or
// otherwise non-public network.
func isBlockedIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	return !ip.IsValid() ||
		ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified() ||
		cgnat.Contains(ip)
}

// newScrapeClient returns an HTTP client with timeouts. Unless allowPrivate
// is set, it refuses to connect to non-public addresses. The check runs on
// the resolved address of every connection, so redirects and DNS names that
// point at internal hosts are covered too.
func newScrapeClient(allowPrivate bool) *http.Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	if !allowPrivate {
		dialer.Control = func(network, address string, _ syscall.RawConn) error {
			addrPort, err := netip.ParseAddrPort(address)
			if err != nil {
				return err
			}
			if isBlockedIP(addrPort.Addr()) {
				return fmt.Errorf("%w: %s", errBlockedAddress, addrPort.Addr())
			}
			return nil
		}
	}

	transport := &http.Transport{
		Proxy:                 nil, // a proxy would hide the real destination from the check above
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 5 * time.Second,
		MaxIdleConns:          10,
		IdleConnTimeout:       30 * time.Second,
	}

	return &http.Client{
		Timeout:   scrapeTimeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return fmt.Errorf("stopped after %d redirects", maxRedirects)
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return fmt.Errorf("refusing redirect to scheme %q", req.URL.Scheme)
			}
			return nil
		},
	}
}

type pageMeta struct {
	Title       string
	Description string
}

// fetchMeta downloads rawURL and extracts its title and description.
func fetchMeta(ctx context.Context, client *http.Client, rawURL string) (pageMeta, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return pageMeta{}, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.1")

	resp, err := client.Do(req)
	if err != nil {
		return pageMeta{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return pageMeta{}, fmt.Errorf("server answered %s", resp.Status)
	}

	contentType := resp.Header.Get("Content-Type")
	if contentType != "" && !strings.Contains(strings.ToLower(contentType), "html") {
		return pageMeta{}, fmt.Errorf("not an html page (%s)", contentType)
	}

	body, err := charset.NewReader(io.LimitReader(resp.Body, maxBodyBytes), contentType)
	if err != nil {
		return pageMeta{}, err
	}
	return parseMeta(body), nil
}

// parseMeta extracts the title and description from an HTML document,
// preferring the Open Graph values over <title> and <meta name="description">.
func parseMeta(r io.Reader) pageMeta {
	var title, ogTitle, description, ogDescription strings.Builder
	inTitle := false

	z := html.NewTokenizer(r)
tokens:
	for {
		switch z.Next() {
		case html.ErrorToken:
			break tokens

		case html.StartTagToken, html.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			switch string(name) {
			case "title":
				inTitle = title.Len() == 0
			case "meta":
				var key, content string
				for hasAttr {
					var k, v []byte
					k, v, hasAttr = z.TagAttr()
					switch string(k) {
					case "name", "property":
						key = strings.ToLower(string(v))
					case "content":
						content = string(v)
					}
				}
				switch key {
				case "og:title":
					setOnce(&ogTitle, content)
				case "description":
					setOnce(&description, content)
				case "og:description":
					setOnce(&ogDescription, content)
				}
			}

		case html.TextToken:
			if inTitle {
				title.Write(z.Text())
			}

		case html.EndTagToken:
			if name, _ := z.TagName(); string(name) == "title" {
				inTitle = false
			}
		}
	}

	return pageMeta{
		Title:       firstNonEmpty(ogTitle.String(), title.String()),
		Description: firstNonEmpty(ogDescription.String(), description.String()),
	}
}

func setOnce(b *strings.Builder, value string) {
	if b.Len() == 0 {
		b.WriteString(value)
	}
}

// firstNonEmpty returns the first value that is not blank, with its whitespace collapsed.
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v = strings.Join(strings.Fields(v), " "); v != "" {
			return v
		}
	}
	return ""
}
