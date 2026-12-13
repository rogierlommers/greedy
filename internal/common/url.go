package common

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// ParseWebURL parses raw and accepts it only if it is an absolute http(s) URL with a host.
func ParseWebURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("url is empty")
	}

	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid url: %w", err)
	}

	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, errors.New("only http and https urls can be saved")
	}

	if u.Hostname() == "" {
		return nil, errors.New("url has no host")
	}

	// net/url accepts these in a host name, but no real host contains them
	if strings.ContainsAny(u.Host, "<>\"'`") {
		return nil, errors.New("url host contains invalid characters")
	}

	return u, nil
}
