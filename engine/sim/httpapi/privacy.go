package httpapi

import (
	"bytes"
	"html/template"
	"log"
	"net/http"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

// privacy.go — LLM-1036. GET /privacy, the village's privacy policy, for everybody and without a
// login. It is made from the setting privacy_policy at each request, so a change shows at once.
// llm-memory-api has the same page for its own policy (package privacy there).

// privacyMarkdown is CommonMark with GitHub's tables. By default goldmark leaves HTML out and
// drops links like javascript:, so the text cannot bring a script into the page. Never add
// html.WithUnsafe().
var privacyMarkdown = goldmark.New(goldmark.WithExtensions(extension.GFM))

var privacyPage = template.Must(template.New("privacy").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Privacy Policy</title>
<style>
:root { color-scheme: light dark; --text: #1d1d1f; --line: #d9d9de; --bg: #fff; --link: #0b57d0; }
@media (prefers-color-scheme: dark) { :root { --text: #e8e8ea; --line: #3a3a40; --bg: #141416; --link: #8ab4f8; } }
body { margin: 0; background: var(--bg); color: var(--text); font: 16px/1.6 system-ui, -apple-system, "Segoe UI", Roboto, sans-serif; }
main { max-width: 46rem; margin: 0 auto; padding: 2rem 1rem 4rem; }
h1, h2, h3 { line-height: 1.25; }
h2 { margin-top: 2rem; }
a { color: var(--link); }
table { border-collapse: collapse; width: 100%; margin: 1rem 0; display: block; overflow-x: auto; }
th, td { border: 1px solid var(--line); padding: .45rem .6rem; text-align: left; vertical-align: top; }
</style>
</head>
<body>
<main>
{{if .}}{{.}}{{else}}<h1>Privacy Policy</h1>
<p>The owner of this village has not published a privacy policy yet. Ask the person who gave you your account.</p>{{end}}
</main>
</body>
</html>
`))

func (s *Server) handlePrivacy(w http.ResponseWriter, _ *http.Request) {
	var body, page bytes.Buffer
	err := privacyMarkdown.Convert([]byte(strings.TrimSpace(s.world.PrivacyPolicy())), &body)
	if err == nil {
		// goldmark has escaped the text and left HTML out.
		err = privacyPage.Execute(&page, template.HTML(body.String()))
	}
	if err != nil {
		log.Printf("httpapi: the privacy policy cannot be shown: %v", err)
		writeError(w, http.StatusInternalServerError, "the privacy policy cannot be shown now")
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	// It needs nothing but its own style. nginx adds the other security headers, as on each page.
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	h.Set("Cache-Control", "no-cache")
	_, _ = w.Write(page.Bytes())
}
