package reminders

import (
	"strings"
	"testing"
	"time"
)

func TestBuildMessageNoHeaderInjection(t *testing.T) {
	msg := string(buildMessage("from@example.com", "to@example.com",
		"hello\r\nBcc: victim@example.com\r\n\r\nfake body", time.Unix(0, 0)))

	headers, body, found := strings.Cut(msg, "\r\n\r\n")
	if !found {
		t.Fatal("no header/body separator")
	}
	for _, line := range strings.Split(headers, "\r\n") {
		if strings.HasPrefix(strings.ToLower(line), "bcc:") {
			t.Fatalf("injected header line: %q", line)
		}
	}
	if !strings.Contains(body, "fake body") {
		t.Error("content should still be in the body")
	}
	if strings.Contains(strings.ReplaceAll(msg, "\r\n", ""), "\n") || strings.Contains(strings.ReplaceAll(msg, "\r\n", ""), "\r") {
		t.Error("message contains bare CR or LF")
	}
}

func TestBuildMessageLongSubject(t *testing.T) {
	msg := string(buildMessage("f@example.com", "t@example.com", strings.Repeat("a", 1000), time.Unix(0, 0)))
	subject := ""
	for _, line := range strings.Split(msg, "\r\n") {
		if strings.HasPrefix(line, "Subject:") {
			subject = line
		}
	}
	if subject == "" || strings.Count(subject, "a") > maxSubjectRunes {
		t.Fatalf("subject not truncated: %d chars", len(subject))
	}
}

func TestSendReminderUnconfigured(t *testing.T) {
	cfg = &Reminder{}
	if err := sendReminder("x"); err != errUnconfigured {
		t.Fatalf("got %v", err)
	}
}
