package handlers

import (
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"

	"jobhub-ai/backend/internal/jobs"
)

// The site is a single page app, and messengers do not run its scripts. The
// rewrite in vercel.json sends only their link-preview bots here; people get
// the normal page.
var previewPage = template.Must(template.New("preview").Parse(`<!doctype html>
<html lang="ru"><head><meta charset="utf-8">
<title>{{.Title}} · JobHub</title>
<meta name="description" content="{{.Description}}">
<link rel="canonical" href="{{.URL}}">
<meta property="og:type" content="website">
<meta property="og:site_name" content="JobHub">
<meta property="og:title" content="{{.Title}}">
<meta property="og:description" content="{{.Description}}">
<meta property="og:url" content="{{.URL}}">
<meta property="og:image" content="{{.Image}}">
<meta property="og:image:width" content="512">
<meta property="og:image:height" content="512">
<meta name="twitter:card" content="summary">
</head><body><h1>{{.Title}}</h1><p>{{.Description}}</p><a href="{{.URL}}">JobHub</a></body></html>
`))

var markdownMarks = regexp.MustCompile(`(?m)^\s*(?:#{1,6}|[-*•])\s+|\*\*|__`)

// JobPreview answers /jobs/:id with the vacancy's title, company, city and
// salary in Open Graph tags.
func JobPreview(reader jobs.Reader, baseURL string, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		page := struct{ Title, Description, URL, Image string }{
			Title: "Вакансии в Казахстане", Description: "Свежие вакансии компаний Казахстана на JobHub.",
			URL: baseURL + "/jobs", Image: baseURL + "/brand/jobhub-mark.png",
		}
		status := http.StatusOK
		job, err := reader.Get(c.Request.Context(), c.Param("id"))
		switch {
		case err == nil:
			page.Title, page.URL = job.Title, baseURL+"/jobs/"+job.ID
			if job.CompanyName != "" {
				page.Title += " — " + job.CompanyName
			}
			page.Description = previewText(job)
		case errors.Is(err, jobs.ErrNotFound):
			status = http.StatusNotFound
		default:
			logger.Error("job preview failed", "error", err)
			status = http.StatusInternalServerError
		}
		// Same address as the page people open: no cache may mix the two up.
		c.Header("Cache-Control", "private, no-store")
		c.Header("Content-Type", "text/html; charset=utf-8")
		c.Status(status)
		if err := previewPage.Execute(c.Writer, page); err != nil {
			logger.Warn("write job preview", "error", err)
		}
	}
}

func previewText(job jobs.Job) string {
	facts := []string{}
	if job.Location != "" {
		facts = append(facts, job.Location)
	}
	if salary := previewSalary(job); salary != "" {
		facts = append(facts, salary)
	}
	text := strings.Join(strings.Fields(markdownMarks.ReplaceAllString(job.Description, " ")), " ")
	if r := []rune(text); len(r) > 160 {
		text = strings.TrimSpace(string(r[:159])) + "…"
	}
	if text != "" {
		facts = append(facts, text)
	}
	if len(facts) == 0 {
		return "Вакансия на JobHub"
	}
	return strings.Join(facts, " · ")
}

func previewSalary(job jobs.Job) string {
	if !job.SalaryVisible {
		return ""
	}
	if job.SalaryRaw != "" {
		return job.SalaryRaw
	}
	unit := strings.Replace(job.SalaryCurrency, "KZT", "₸", 1)
	switch {
	case job.SalaryMin != nil && job.SalaryMax != nil:
		return fmt.Sprintf("%.0f–%.0f %s", *job.SalaryMin, *job.SalaryMax, unit)
	case job.SalaryMin != nil:
		return fmt.Sprintf("от %.0f %s", *job.SalaryMin, unit)
	case job.SalaryMax != nil:
		return fmt.Sprintf("до %.0f %s", *job.SalaryMax, unit)
	}
	return ""
}
