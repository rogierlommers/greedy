package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gorilla/mux"
	"github.com/rogierlommers/greedy/internal/articles"
	"github.com/rogierlommers/greedy/internal/common"
	"github.com/rogierlommers/greedy/internal/reminders"
	"github.com/rogierlommers/greedy/internal/render"
	"github.com/sirupsen/logrus"
)

func main() {
	// read environment vars and set up clients
	common.ReadEnvironment()
	articles.ConfigureScraper(common.AllowPrivateURLs)
	reminders.NewClient()
	common.SetupSelfdiagnose()

	// initialize bolt storage
	if err := articles.Open(common.Databasefile); err != nil {
		logrus.Fatalf("could not open database: %s", err)
	}
	defer articles.Close()

	// http handles
	router := mux.NewRouter()
	router.HandleFunc("/", articles.IndexPage)
	router.HandleFunc("/add", common.RequireNavigation(articles.AddArticle))
	router.HandleFunc("/rss", articles.DisplayRSS)
	router.HandleFunc("/export", articles.ExportCSV)
	router.HandleFunc("/remind-url", common.RequireNavigation(reminders.AddReminderByURL))
	router.HandleFunc("/remind-text", common.RequireNavigation(reminders.AddReminderByText))
	router.HandleFunc("/selfdiagnose", common.HandleSelfdiagnose)
	router.PathPrefix("/static/").Handler(render.StaticHandler())

	// the feed and stylesheets stay public so feed readers keep working without credentials
	isPublic := func(r *http.Request) bool {
		return r.URL.Path == "/rss" || strings.HasPrefix(r.URL.Path, "/static/")
	}
	handler := common.BasicAuth(common.Username, common.Password, isPublic)(router)

	server := &http.Server{
		Addr:              fmt.Sprintf("%s:%d", common.Host, common.Port),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// schedule cleanup routine
	articles.ScheduleCleanup(ctx)

	// start server
	serverErr := make(chan error, 1)
	go func() {
		logrus.Infof("daemon running on host %s and port %d", common.Host, common.Port)
		serverErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			logrus.Errorf("daemon could not bind on interface: %s, port: %d: %s", common.Host, common.Port, err)
		}
	case <-ctx.Done():
		logrus.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			logrus.Errorf("error during shutdown: %s", err)
		}
	}
}
