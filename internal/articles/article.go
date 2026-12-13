package articles

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gorilla/feeds"
	"github.com/rogierlommers/greedy/internal/common"
	log "github.com/sirupsen/logrus"
	bolt "go.etcd.io/bbolt"
)

const (
	bucketName      = "articles"
	keep            = 100            // amount of records to keep on disk
	numberInRSS     = 25             // amount of records to display in feed
	numberOnIndex   = 100            // amount of records listed on the index page
	cleanupInterval = 24 * time.Hour // time between two cleanups
)

var (
	db *bolt.DB
	s  Stats
)

// Article holds information about saved URL
type Article struct {
	ID          int
	URL         string
	Title       string
	Description string
	Added       time.Time
}

// Open opens (and if needed creates) the database at path.
func Open(path string) error {
	var err error
	db, err = bolt.Open(path, 0600, &bolt.Options{Timeout: 1 * time.Second})
	if err != nil {
		return fmt.Errorf("open bolt database %q: %w", path, err)
	}

	err = db.Update(func(tx *bolt.Tx) error {
		_, err := tx.CreateBucketIfNotExists([]byte(bucketName))
		return err
	})
	if err != nil {
		db.Close()
		db = nil
		return fmt.Errorf("create bucket: %w", err)
	}

	log.Infof("bucket initialized with %d records", count())
	return nil
}

// Close closes the database.
func Close() {
	if db == nil {
		return
	}
	if err := db.Close(); err != nil {
		log.Errorf("error closing database: %s", err)
	}
	db = nil
}

// getArticles returns up to amount articles, newest first. A negative amount returns all of them.
func getArticles(amount int) []Article {
	articleList := make([]Article, 0)

	err := db.View(func(tx *bolt.Tx) error {
		c := tx.Bucket([]byte(bucketName)).Cursor()
		for k, v := c.Last(); k != nil && (amount < 0 || len(articleList) < amount); k, v = c.Prev() {
			a, err := decode(v)
			if err != nil {
				log.Errorf("skipping undecodable record %x: %s", k, err)
				continue
			}
			articleList = append(articleList, *a)
		}
		return nil
	})
	if err != nil {
		log.Errorf("error reading articles: %s", err)
	}
	return articleList
}

// DisplayRSS generates the Atom feed and writes it to the ResponseWriter.
func DisplayRSS(w http.ResponseWriter, r *http.Request) {
	feed := &feeds.Feed{
		Title:       "your greedy's personal rss feed",
		Link:        &feeds.Link{Href: common.FeedsLink},
		Description: "Saved pages, all in one RSS feed",
		Author: &feeds.Author{
			Name:  common.FeedsAuthorName,
			Email: common.FeedsAuthorEmail,
		},
		Created: time.Now(),
	}

	for _, a := range getArticles(numberInRSS) {
		feed.Add(&feeds.Item{
			Title:       a.Title,
			Link:        &feeds.Link{Href: a.URL},
			Description: a.Description,
			Created:     a.Added,
			Id:          strconv.Itoa(a.ID),
		})
	}

	atom, err := feed.ToAtom()
	if err != nil {
		log.Errorf("error while generating RSS feed: %s", err)
		http.Error(w, "could not generate feed", http.StatusInternalServerError)
		return
	}

	s.recordCrawl(r.UserAgent())
	w.Header().Set("Content-Type", "application/atom+xml; charset=utf-8")
	w.Write([]byte(atom))
}

func count() (amount int) {
	db.View(func(tx *bolt.Tx) error {
		amount = tx.Bucket([]byte(bucketName)).Stats().KeyN
		return nil
	})
	return amount
}

func decode(data []byte) (*Article, error) {
	var a Article
	if err := json.Unmarshal(data, &a); err != nil {
		return nil, err
	}
	return &a, nil
}

// Scrape fetches the article's page and fills in its title and description.
// When the page cannot be fetched, a placeholder title is set instead.
func (a *Article) Scrape(ctx context.Context) {
	start := time.Now()
	log.Infof("start scraping article [url: %s]", a.URL)

	meta, err := fetchMeta(ctx, scrapeClient, a.URL)
	switch {
	case err != nil:
		a.Title = fmt.Sprintf("[Greedy] scrape failed: %q", a.URL)
		a.Description = fmt.Sprintf("Scraping failed for url %q", a.URL)
		log.Errorf("scrape error [url: %s]: %s", a.URL, err)
	case meta.Title == "":
		a.Title = fmt.Sprintf("[Greedy] %s", getHostnameFromUrl(a.URL))
		a.Description = meta.Description
	default:
		a.Title = fmt.Sprintf("[Greedy] %s", meta.Title)
		a.Description = meta.Description
	}

	log.Infof("scraping done [title: %q] [elapsed: %s]", a.Title, time.Since(start))
}

func (a *Article) encode() ([]byte, error) {
	return json.Marshal(a)
}

// Save scrapes the article and stores it as a new record. The page is
// fetched before the write transaction starts, so a slow site never holds
// the database lock.
func (a *Article) Save(ctx context.Context) error {
	if db == nil {
		return errors.New("db must be opened before saving")
	}

	a.Scrape(ctx)

	return db.Update(func(tx *bolt.Tx) error {
		articles := tx.Bucket([]byte(bucketName))

		id, err := articles.NextSequence()
		if err != nil {
			return fmt.Errorf("could not generate id: %w", err)
		}
		a.ID = int(id)

		enc, err := a.encode()
		if err != nil {
			return fmt.Errorf("could not encode article: %w", err)
		}

		log.Infof("saving article [id: %d] [url: %s]", a.ID, a.URL)
		return articles.Put(itob(a.ID), enc)
	})
}

// cleanUp deletes all but the newest numberToKeep records and returns how many it deleted.
func cleanUp(numberToKeep int) int {
	deleted := 0

	err := db.Update(func(tx *bolt.Tx) error {
		bucket := tx.Bucket([]byte(bucketName))

		// collect first, delete afterwards: deleting while a cursor walks the bucket can skip records
		var old [][]byte
		seen := 0
		c := bucket.Cursor()
		for k, _ := c.Last(); k != nil; k, _ = c.Prev() {
			seen++
			if seen > numberToKeep {
				old = append(old, append([]byte(nil), k...))
			}
		}

		for _, k := range old {
			if err := bucket.Delete(k); err != nil {
				return fmt.Errorf("delete record %x: %w", k, err)
			}
			deleted++
		}
		return nil
	})
	if err != nil {
		log.Errorf("error during cleanup: %s", err)
		return 0
	}
	return deleted
}

// ScheduleCleanup removes old records now and then once per interval, until ctx is cancelled.
func ScheduleCleanup(ctx context.Context) {
	go func() {
		log.Infof("scheduled cleanup every %s, keeping the newest %d records", cleanupInterval, keep)
		ticker := time.NewTicker(cleanupInterval)
		defer ticker.Stop()

		for {
			log.Infof("deleted %d records from database", cleanUp(keep))
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}
