package webui

import (
	_ "embed"
	"html/template"
	"log"
	"net/http"

	"github.com/yutat23/usagebat/internal/render"
)

//go:embed page.html
var pageHTML string

//go:embed app.js
var appJS string

// pageTemplate is parsed once. A failure here is a bug in the shipped
// template, not something a user can cause, so it panics at startup rather
// than failing the first time somebody opens the settings.
var pageTemplate = template.Must(template.New("page").Parse(pageHTML))

// Mascot returns renderer-owned artwork in both browser themes.
func Mascot(label string) template.HTML {
	light := render.Mascot(label, false).SVG
	dark := render.Mascot(label, true).SVG
	return template.HTML(`<span class="only-light">` + light + `</span><span class="only-dark">` + dark + `</span>`)
}

// htmlHeaders are sent with everything served as HTML.
func htmlHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// The page is built from local state and never embeds anything remote. The
	// only script it may run is the one this server serves: no inline handlers,
	// nothing from anywhere else.
	w.Header().Set("Content-Security-Policy",
		"default-src 'none'; script-src 'self'; connect-src 'self'; "+
			"style-src 'unsafe-inline'; img-src 'self' data:; form-action 'self'")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
}

// renderChart sends one enlarged chart, as the figure the script puts in
// its dialog.
func (s *Server) renderChart(w http.ResponseWriter, row Row) {
	htmlHeaders(w)
	if err := pageTemplate.ExecuteTemplate(w, "zoomed", row); err != nil {
		log.Printf("settings chart: %v", err)
	}
}

func (s *Server) renderPage(w http.ResponseWriter, render func() Page) {
	page := Page{}
	if render != nil {
		page = render()
	}
	if page.Lang == "" {
		page.Lang = "en"
	}
	htmlHeaders(w)

	if err := pageTemplate.Execute(w, page); err != nil {
		// The response is already partly written by now, so there is nothing
		// useful to send; record it and let the browser show what arrived.
		log.Printf("settings page: %v", err)
	}
}
