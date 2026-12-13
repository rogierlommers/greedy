package articles

import (
	"sync"
	"time"
)

// Stats holds information about feed readers fetching the RSS feed.
type Stats struct {
	mu          sync.Mutex
	LastCrawled time.Time
	LastCrawler string
	CrawlCount  int
}

// recordCrawl registers one fetch of the feed by the given user agent.
func (s *Stats) recordCrawl(userAgent string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.LastCrawler = userAgent
	s.LastCrawled = time.Now()
	s.CrawlCount++
}

// snapshot returns a copy of the current values.
func (s *Stats) snapshot() (lastCrawled time.Time, lastCrawler string, crawlCount int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.LastCrawled, s.LastCrawler, s.CrawlCount
}
