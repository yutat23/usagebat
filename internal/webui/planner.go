package webui

import (
	_ "embed"
	"html/template"
	"io"
	"net/http"
)

//go:embed planner.html
var plannerHTML string

//go:embed pace.js
var paceJS string

//go:embed planner.js
var plannerJS string

var plannerPage = template.Must(template.New("planner").Parse(plannerHTML))

func PlannerViews(mux *http.ServeMux) {
	for _, name := range []string{"popup", "dashboard", "widget"} {
		mux.HandleFunc("GET /planner/"+name, func(w http.ResponseWriter, r *http.Request) {
			htmlHeaders(w)
			_ = plannerPage.Execute(w, Mascot("usagebat"))
		})
	}
	mux.HandleFunc("GET /planner/app.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		io.WriteString(w, paceJS+"\n"+plannerJS)
	})
}
