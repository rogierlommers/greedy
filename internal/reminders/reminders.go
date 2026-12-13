package reminders

import (
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/smtp"
	"strings"
	"time"

	"github.com/rogierlommers/greedy/internal/common"
	"github.com/rogierlommers/greedy/internal/render"
	"github.com/sirupsen/logrus"
)

const (
	smtpPort          = 587
	maxSubjectRunes   = 150
	errNotConfigured  = "reminders are not configured (set GREEDY_SMTP_HOST and GREEDY_TO_EMAIL)"
	errReminderFailed = "unable to send reminder"
)

var cfg = &Reminder{}

type Reminder struct {
	ToEmail      string
	FromEmail    string
	SMTPHost     string
	SMTPUser     string
	SMTPPassword string
}

func NewClient() {
	cfg = &Reminder{
		ToEmail:      common.ToEmail,
		FromEmail:    common.FromEmail,
		SMTPHost:     common.SMTPHost,
		SMTPUser:     common.SMTPUser,
		SMTPPassword: common.SMTPPassword,
	}

	if cfg.SMTPHost == "" || cfg.ToEmail == "" {
		logrus.Warn(errNotConfigured)
		return
	}
	logrus.Infof("reminders initialized for %s", cfg.ToEmail)
}

// AddReminderByURL emails a reminder containing the given url.
func AddReminderByURL(w http.ResponseWriter, r *http.Request) {
	u, err := common.ParseWebURL(r.FormValue("url"))
	if err != nil {
		render.DisplayError(w, r, http.StatusBadRequest, "unable to remind this page: "+err.Error())
		return
	}
	remind(w, r, u.String())
}

// AddReminderByText emails a reminder containing the given text.
func AddReminderByText(w http.ResponseWriter, r *http.Request) {
	text := strings.TrimSpace(r.FormValue("text"))
	if text == "" {
		render.DisplayError(w, r, http.StatusBadRequest, "unable to remind empty text")
		return
	}
	remind(w, r, text)
}

func remind(w http.ResponseWriter, r *http.Request, content string) {
	if err := sendReminder(content); err != nil {
		logrus.Errorf("error sending reminder: %s", err)
		message := errReminderFailed
		if errors.Is(err, errUnconfigured) {
			message = errNotConfigured
		}
		render.DisplayError(w, r, http.StatusInternalServerError, message)
		return
	}

	render.DisplayPage(w, r, map[string]interface{}{
		"IsConfirmation": true,
		"hostname":       content,
	})
}

var errUnconfigured = errors.New(errNotConfigured)

func sendReminder(content string) error {
	if cfg.SMTPHost == "" || cfg.ToEmail == "" {
		return errUnconfigured
	}

	from := cfg.FromEmail
	if from == "" {
		from = cfg.ToEmail
	}

	var auth smtp.Auth
	if cfg.SMTPUser != "" {
		auth = smtp.PlainAuth("", cfg.SMTPUser, cfg.SMTPPassword, cfg.SMTPHost)
	}

	msg := buildMessage(from, cfg.ToEmail, content, time.Now())
	hostPort := fmt.Sprintf("%s:%d", cfg.SMTPHost, smtpPort)
	return smtp.SendMail(hostPort, auth, from, []string{cfg.ToEmail}, msg)
}

// buildMessage builds the email. The user-supplied content goes into the
// subject only as one encoded line, so it can never add header lines.
func buildMessage(from, to, content string, now time.Time) []byte {
	subject := strings.Join(strings.Fields(content), " ")
	if runes := []rune(subject); len(runes) > maxSubjectRunes {
		subject = string(runes[:maxSubjectRunes]) + "…"
	}

	body := strings.ReplaceAll(content, "\r\n", "\n")
	body = strings.ReplaceAll(body, "\r", "\n")
	body = strings.ReplaceAll(body, "\n", "\r\n")

	var b strings.Builder
	fmt.Fprintf(&b, "From: <%s>\r\n", from)
	fmt.Fprintf(&b, "To: <%s>\r\n", to)
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", "Reminder: "+subject))
	fmt.Fprintf(&b, "Date: %s\r\n", now.Format(time.RFC1123Z))
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=utf-8\r\n")
	b.WriteString("Content-Transfer-Encoding: 8bit\r\n")
	b.WriteString("\r\n")
	b.WriteString("Reminder\r\n")
	b.WriteString(body)
	b.WriteString("\r\n")
	return []byte(b.String())
}
