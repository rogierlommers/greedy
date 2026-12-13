package common

import (
	"fmt"
	"html"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/emicklei/go-selfdiagnose"
)

// selfdiagnose's HtmlReporter writes a string Reason as raw HTML, so every
// value below is escaped before it is reported.

type ReportBuildAndDate struct {
	CommitHash string
	Date       string
}

func (r ReportBuildAndDate) Run(ctx *selfdiagnose.Context, result *selfdiagnose.Result) {
	result.Passed = true
	result.Reason = html.EscapeString(fmt.Sprintf("builddate: %s, commithash: %s", r.Date, r.CommitHash))
}

func (r ReportBuildAndDate) Comment() string { return "build information" }

func (r ReportBuildAndDate) Timeout() time.Duration { return 0 }

// SetupSelfdiagnose registers the diagnose reports. Serve them with HandleSelfdiagnose.
func SetupSelfdiagnose() {
	selfdiagnose.Register(ArgumentList(os.Args))
	selfdiagnose.Register(ReportHttpRequest{})
	selfdiagnose.Register(ReportHostname{})
	selfdiagnose.Register(ReportBuildAndDate{Date: BuildDate, CommitHash: CommitHash})
}

// HandleSelfdiagnose writes the diagnose report as HTML.
func HandleSelfdiagnose(w http.ResponseWriter, r *http.Request) {
	ctx := selfdiagnose.NewContext()
	ctx.Variables["http.request"] = r
	selfdiagnose.DefaultRegistry.RunWithContext(selfdiagnose.HtmlReporter{Writer: w}, ctx)
}

type ArgumentList []string

func (r ArgumentList) Run(ctx *selfdiagnose.Context, result *selfdiagnose.Result) {
	result.Passed = true
	escaped := make([]string, len(r))
	for i, element := range r {
		escaped[i] = html.EscapeString(element)
	}
	result.Reason = strings.Join(escaped, "<br/>")
}

func (r ArgumentList) Comment() string { return "commandline args" }

func (r ArgumentList) Timeout() time.Duration { return 0 }

type ReportHttpRequest struct{}

// redactedHeaders are never echoed back in the report.
var redactedHeaders = map[string]bool{"Authorization": true, "Cookie": true, "Proxy-Authorization": true}

func (r ReportHttpRequest) Run(ctx *selfdiagnose.Context, result *selfdiagnose.Result) {
	req, ok := ctx.Variables["http.request"].(*http.Request)
	if !ok {
		result.Passed = false
		result.Reason = "missing variable 'http.request'"
		return
	}

	keys := make([]string, 0, len(req.Header))
	for k := range req.Header {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var b strings.Builder
	for _, k := range keys {
		value := fmt.Sprint(req.Header[k])
		if redactedHeaders[k] {
			value = "[redacted]"
		}
		b.WriteString(html.EscapeString(fmt.Sprintf("%s = %s", k, value)))
		b.WriteString("<br/>")
	}
	result.Passed = true
	result.Reason = b.String()
}

func (r ReportHttpRequest) Comment() string { return "headers of this Http request" }

func (r ReportHttpRequest) Timeout() time.Duration { return 0 }

type ReportHostname struct{}

func (r ReportHostname) Comment() string { return "hostname as reported by the os" }

func (r ReportHostname) Timeout() time.Duration { return 0 }

func (r ReportHostname) Run(ctx *selfdiagnose.Context, result *selfdiagnose.Result) {
	h, err := os.Hostname()
	result.Passed = err == nil
	result.Reason = html.EscapeString(h)
}
