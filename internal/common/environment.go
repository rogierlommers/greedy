package common

import (
	log "github.com/sirupsen/logrus"
	"github.com/spf13/viper"
)

var (
	BuildDate        string
	CommitHash       string
	Port             int
	Host             string
	Databasefile     string
	Username         string
	Password         string
	AllowPrivateURLs bool
	ToEmail          string
	FromEmail        string
	SMTPHost         string
	SMTPUser         string
	SMTPPassword     string
	FeedsAuthorName  = "Rogier Lommers"
	FeedsAuthorEmail = "rogier@lommers.org"
	FeedsLink        = "http://www.lommers.org"
)

// ReadEnvironment reads properties from the environment. Every setting is
// read from GREEDY_<NAME>, for example GREEDY_PORT=9090. Unset properties
// fall back to their defaults.
func ReadEnvironment() {
	viper.SetEnvPrefix("GREEDY")
	viper.SetDefault("databasefile", "articles.bolt")
	viper.SetDefault("port", 8080)
	viper.SetDefault("host", "0.0.0.0")
	viper.SetDefault("allow_private_urls", false)
	viper.AutomaticEnv()

	Port = viper.GetInt("port")
	Host = viper.GetString("host")
	Databasefile = viper.GetString("databasefile")
	Username = viper.GetString("username")
	Password = viper.GetString("password")
	AllowPrivateURLs = viper.GetBool("allow_private_urls")
	ToEmail = viper.GetString("to_email")
	FromEmail = viper.GetString("from_email")
	SMTPHost = viper.GetString("smtp_host")
	SMTPUser = viper.GetString("smtp_user")
	SMTPPassword = viper.GetString("smtp_password")

	log.Infof("environment loaded [host: %s], [port: %d], [databasefile: %s]", Host, Port, Databasefile)
	log.Infof("greedy info [builddate: %s], [git commit hash: %s]", BuildDate, CommitHash)

	if Username == "" && Password == "" {
		log.Warn("GREEDY_USERNAME and GREEDY_PASSWORD are not set: anyone who can reach this server can add articles and send reminders")
	}
	if AllowPrivateURLs {
		log.Warn("GREEDY_ALLOW_PRIVATE_URLS is set: the scraper will fetch addresses on local and private networks")
	}
}
