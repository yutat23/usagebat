// Package webui serves usagebat's settings screen to the user's browser.
//
// The tray menu can only hold flat rows of text, and a native window would
// mean writing and maintaining one for each platform. A page served over the
// loopback interface is a single implementation that looks the same on macOS
// and Windows.
//
// Nothing here is reachable from outside the machine: the listener binds to
// 127.0.0.1, it only starts when the user asks for the settings screen, it
// stops again once the screen goes unused, and every request has to carry a
// token minted for that one session.
package webui

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Kind is how a row behaves.
type Kind int

const (
	// KindToggle is an independent on/off setting.
	KindToggle Kind = iota
	// KindRadio is one of a set where picking one clears the others.
	KindRadio
	// KindAction does something instead of holding a value.
	KindAction
	// KindText is explanatory copy.
	KindText
	// KindChart is a rendered chart, inlined as SVG.
	KindChart
	// KindInput edits a number, path, short label or color.
	KindInput
	// KindSelect chooses one value from a compact list.
	KindSelect
	// KindColor edits a #RRGGBB colour with a picker and its hex value.
	KindColor
	// KindStatus is a reading rather than a setting: a service's state, with
	// Warn set when something needs the user's attention.
	KindStatus
	// KindPreview is a rendered image: Image is its data: URL, Label its
	// description and Group the theme ("light" or "dark") it is shown on.
	KindPreview
	// KindSegment picks one of its Options, drawn as a segmented control.
	// Each option's Value is the row id it posts; Checked marks the current.
	KindSegment
	// KindChips switches each of its Options on or off independently.
	KindChips
	// KindButtons is a set of actions side by side; each option's Value is
	// the id it posts.
	KindButtons
	// KindTile is one account's reading on the overview: Big is the headline
	// figure, Meters its periods, Lines anything else worth saying.
	KindTile
)

// Option is one choice in a KindSelect row, or one button of a segmented,
// chip or button row.
type Option struct {
	Value string
	Label string
	// Optional examples rendered for the browser's light and dark themes.
	Image, DarkImage template.URL
	// The rest apply to buttons: whether this one is the current choice,
	// whether it can be used, what to ask before posting it, what to say
	// afterwards, and whether it is destructive.
	Checked  bool
	Disabled bool
	Confirm  string
	Done     string
	Danger   bool
	// AriaLabel names an option whose label is only a symbol, such as ↑.
	AriaLabel string
}

// Meter is one period on an overview tile.
type Meter struct {
	Label string
	// Percent is what is left, 0–100; Known is false when nothing is.
	Percent float64
	Known   bool
	Text    string
	// Level is good, warn, critical or unknown: the same bands the battery
	// uses, carried in words as well as colour.
	Level     string
	LevelText string
	Note      string
}

// Row is one setting.
type Row struct {
	// ID is handed back to Activate. It is the same identifier the tray menu
	// uses, so a setting has one implementation rather than two.
	ID      string
	Label   string
	Detail  string
	Kind    Kind
	Checked bool
	// Group ties radios together; rows sharing a group are mutually exclusive.
	Group string
	// Href makes an action open a link rather than post back.
	Href string
	// Indent nests a row under the one above it.
	Indent int
	// SVG is the chart markup for a KindChart row. It is inlined rather than
	// escaped, so it must come from the renderer and never from user input.
	SVG template.HTML
	// Hover is JSON naming the point under the cursor. Empty means the chart
	// has nothing to read out. It is written into an HTML attribute, not as
	// markup, so quotes in a label cannot break the page.
	Hover string
	// Value and the remaining fields describe editable form controls.
	Value       string
	InputType   string
	Min         string
	Max         string
	Step        string
	Placeholder string
	SubmitLabel string
	Options     []Option
	// Done is what the page says once the row has been applied. Empty means
	// the page's generic "saved".
	Done string
	// Confirm asks before applying the row, for actions that cannot be undone.
	Confirm string
	// Heavy rows change what the charts show, so the page redraws them after
	// applying the row instead of keeping the ones it has.
	Heavy bool
	// Disabled shows the row without letting it be used; Detail should say why.
	Disabled bool
	// Warn marks a KindStatus row that needs attention.
	Warn bool
	// Lines are a KindStatus row's readings, one per line, under its label.
	Lines []string
	// Image is a KindPreview row's picture. It must come from the renderer:
	// as a template.URL it is trusted and not filtered.
	Image template.URL
	// Button puts the row's action on a button at its right, with Label and
	// Detail beside it, instead of making the whole row the action. On an
	// input row it means the value is only sent when the button is pressed.
	Button string
	// Danger marks an action that removes something.
	Danger bool
	// Unit follows a number field: "seconds".
	Unit string
	// Big, Meters and Accent describe a KindTile.
	Big    string
	Meters []Meter
	// AccentLight and AccentDark are the service's colour in each theme, as
	// #RRGGBB from the user's palette.
	AccentLight string
	AccentDark  string
	// Zoom names a chart's enlarged version, which RenderChart draws when the
	// chart is clicked; ZoomLabel says so to anyone who cannot see the chart.
	Zoom      string
	ZoomLabel string
}

// Section is a titled block of rows.
type Section struct {
	Title string
	Rows  []Row
	// Aside marks the section as settings content rather than overview content.
	Aside bool
	// Category groups settings into one navigable panel.
	CategoryID    string
	CategoryTitle string
	// Note explains the section under its title.
	Note string
	// Tools sit at the right of the section's title: a refresh button, or
	// the controls that choose what the charts below show.
	Tools []Row
	// Half lets the section share a line with the next half section, for
	// pairs such as the light and dark palettes.
	Half bool
	// Grid flows the rows as tiles rather than a list, which is what lets
	// several charts share a row instead of each taking the full width.
	Grid bool
}

// NavItem is one entry in the sidebar.
type NavItem struct {
	ID    string
	Title string
	// Group heads a run of entries; an entry repeating the previous entry's
	// group starts no new heading.
	Group    string
	Subtitle string
	// Dot is a state shown beside the entry: ok, warn, off, or empty for
	// none. DotLabel says it in words for anyone who cannot see the colour.
	Dot      string
	DotLabel string
}

// NavGroup is a headed run of sidebar entries.
type NavGroup struct {
	Title string
	Items []NavItem
}

// NavGroups splits the sidebar at each change of group.
func (p Page) NavGroups() []NavGroup {
	nav := p.Nav
	if len(nav) == 0 {
		// A page built without a sidebar still gets one: the overview, then
		// each settings panel in the order it was built.
		nav = []NavItem{{ID: "overview", Title: p.OverviewLabel}}
		for _, group := range p.SettingsGroups() {
			nav = append(nav, NavItem{ID: group.ID, Title: group.Title})
		}
	}
	var out []NavGroup
	for i, item := range nav {
		if i > 0 && item.Group == nav[i-1].Group {
			out[len(out)-1].Items = append(out[len(out)-1].Items, item)
			continue
		}
		out = append(out, NavGroup{Title: item.Group, Items: []NavItem{item}})
	}
	return out
}

// OverviewItem is the sidebar entry of the overview panel.
func (p Page) OverviewItem() NavItem {
	for _, item := range p.Nav {
		if item.ID == "overview" {
			return item
		}
	}
	return NavItem{ID: "overview", Title: p.OverviewLabel}
}

// Page is the screen. Overview charts and categorized settings are separate
// tabs on the same local page.
type Page struct {
	// Nav lists the panels in sidebar order. The overview comes first and
	// holds the sections that are not Aside; the rest are settings panels
	// keyed by their sections' CategoryID.
	Nav            []NavItem
	Title          string
	Version        string
	OverviewLabel  string
	SettingsLabel  string
	SavedLabel     string
	SaveErrorLabel string
	// SessionEndedLabel explains a page whose server has gone away.
	SessionEndedLabel string
	// CloseLabel names the button that closes an enlarged chart.
	CloseLabel string
	// Lang is the page's language, for the html element.
	Lang     string
	Sections []Section
	// ChartsDeferred marks a page rendered without its charts. The script asks
	// for one after every change and keeps the charts it already has, which is
	// what keeps a checkbox from re-reading the history file.
	ChartsDeferred bool
	// Footer is a closing line, typically the project link.
	Footer     string
	FooterHref string
	// Mascot is the app's icon, drawn large beside the title. It is decoration
	// with an opinion, not a reading: the batteries below say the same thing
	// precisely.
	Mascot template.HTML
}

// SettingsGroup is one panel of related settings sections.
type SettingsGroup struct {
	ID       string
	Title    string
	Subtitle string
	Sections []Section
}

// Main returns the sections that fill the wide column.
func (p Page) Main() []Section { return p.column(false) }

// Aside returns all settings sections, before category grouping.
func (p Page) Aside() []Section { return p.column(true) }

// SettingsGroups returns setting sections grouped in their declared order.
func (p Page) SettingsGroups() []SettingsGroup {
	var groups []SettingsGroup
	indexes := map[string]int{}
	for _, section := range p.Sections {
		if !section.Aside {
			continue
		}
		id := section.CategoryID
		if id == "" {
			id = "general"
		}
		index, ok := indexes[id]
		if !ok {
			index = len(groups)
			indexes[id] = index
			groups = append(groups, SettingsGroup{ID: id, Title: section.CategoryTitle})
		}
		groups[index].Sections = append(groups[index].Sections, section)
	}
	// The sidebar decides the order, so the panels follow it whatever order
	// the sections were built in.
	var ordered []SettingsGroup
	used := map[string]bool{}
	for _, item := range p.Nav {
		for _, group := range groups {
			if group.ID == item.ID {
				if group.Title == "" {
					group.Title = item.Title
				}
				group.Subtitle = item.Subtitle
				ordered = append(ordered, group)
				used[item.ID] = true
			}
		}
	}
	for _, group := range groups {
		if !used[group.ID] {
			ordered = append(ordered, group)
		}
	}
	return ordered
}

func (p Page) column(aside bool) []Section {
	var out []Section
	for _, section := range p.Sections {
		if section.Aside == aside {
			out = append(out, section)
		}
	}
	return out
}

// Server owns the loopback listener and the pages it serves.
type Server struct {
	// Panel serves the planner views and their data under the same session.
	Panel http.Handler
	// Render produces the page. It runs per request, so the screen can never
	// show a value the config no longer holds.
	Render func() Page
	// RenderLight produces the page without the expensive parts (the charts).
	// The script asks for it after a change; nil falls back to Render.
	RenderLight func() Page
	// Activate applies the row the user clicked and returns once the change is
	// saved, so the redirect that follows renders the new state.
	Activate func(id, value string) error
	// RenderChart draws one chart large, by the Zoom of its row. Nil, or no
	// such chart, means charts cannot be enlarged. The row's Group names the
	// kind of chart, which the dialog may size differently.
	RenderChart func(id string) (Row, bool)
	// IdleTimeout stops the listener after this long with no requests. Zero
	// picks a sensible default.
	IdleTimeout time.Duration

	mu       sync.Mutex
	listener net.Listener
	token    string
	lastSeen time.Time
	stop     chan struct{}
}

const defaultIdleTimeout = 15 * time.Minute

// Open starts the server if it is not already running and returns the URL to
// point a browser at.
func (s *Server) Open() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener == nil {
		if err := s.startLocked(); err != nil {
			return "", err
		}
	}
	s.lastSeen = time.Now()
	// The token rides in the query only on this first hop; the page swaps it
	// for a cookie and redirects, so it never lingers in the address bar or
	// leaks through a Referer header.
	return fmt.Sprintf("http://%s/?t=%s", s.listener.Addr().String(), s.token), nil
}

func (s *Server) startLocked() error {
	// Port zero: the operating system hands back a free one, so usagebat can
	// never collide with whatever else the user is running.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	token, err := newToken()
	if err != nil {
		listener.Close()
		return err
	}
	s.listener, s.token, s.stop = listener, token, make(chan struct{})

	server := &http.Server{
		Handler:           s.handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() { _ = server.Serve(listener) }()
	go s.watchIdle(server, s.stop)
	return nil
}

// Close stops serving. It is safe to call when nothing is running.
func (s *Server) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closeLocked()
}

func (s *Server) closeLocked() error {
	if s.listener == nil {
		return nil
	}
	close(s.stop)
	err := s.listener.Close()
	s.listener, s.token, s.stop = nil, "", nil
	return err
}

// Running reports whether the listener is up.
func (s *Server) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.listener != nil
}

// Addr is the listening address, empty when stopped. Tests use it; callers
// should use the URL from Open.
func (s *Server) Addr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener == nil {
		return ""
	}
	return s.listener.Addr().String()
}

func (s *Server) idleTimeout() time.Duration {
	if s.IdleTimeout > 0 {
		return s.IdleTimeout
	}
	return defaultIdleTimeout
}

// watchIdle closes the listener once the screen has gone unused. A tray app
// runs for weeks; holding a port open for all of it would be rude, and it is
// the kind of thing that shows up in someone's netstat and worries them.
func (s *Server) watchIdle(server *http.Server, stop <-chan struct{}) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			_ = server.Close()
			return
		case <-ticker.C:
			s.mu.Lock()
			idle := time.Since(s.lastSeen) > s.idleTimeout()
			if idle {
				_ = s.closeLocked()
			}
			s.mu.Unlock()
			if idle {
				_ = server.Close()
				return
			}
		}
	}
}

func newToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

const cookieName = "usagebat_session"

var errUnauthorized = errors.New("unauthorized")

// authorize enforces everything that keeps this listener private, and reports
// whether the caller has already handled the response.
func (s *Server) authorize(w http.ResponseWriter, r *http.Request) bool {
	s.mu.Lock()
	token, addr := s.token, ""
	if s.listener != nil {
		addr = s.listener.Addr().String()
	}
	s.lastSeen = time.Now()
	s.mu.Unlock()

	if token == "" || addr == "" {
		http.Error(w, "closed", http.StatusServiceUnavailable)
		return false
	}
	// A page on the internet can point its own hostname at 127.0.0.1 and have
	// the browser reach this port. The browser still sends that hostname as
	// Host, so rejecting anything but our own address stops it.
	if r.Host != addr {
		http.Error(w, errUnauthorized.Error(), http.StatusForbidden)
		return false
	}
	if cookie, err := r.Cookie(cookieName); err == nil && subtleEqual(cookie.Value, token) && r.URL.Query().Get("t") == "" {
		return true
	}
	// First arrival: trade the token in the query for a cookie, then send the
	// browser to the same path without it.
	if subtleEqual(r.URL.Query().Get("t"), token) {
		http.SetCookie(w, &http.Cookie{
			Name: cookieName, Value: token, Path: "/",
			HttpOnly: true, SameSite: http.SameSiteStrictMode,
		})
		http.Redirect(w, r, r.URL.Path, http.StatusSeeOther)
		return false
	}
	http.Error(w, errUnauthorized.Error(), http.StatusForbidden)
	return false
}

// subtleEqual compares in constant time so a caller cannot learn the token one
// character at a time.
func subtleEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var diff byte
	for i := 0; i < len(a); i++ {
		diff |= a[i] ^ b[i]
	}
	return diff == 0
}

func (s *Server) handler() http.Handler {
	mux := http.NewServeMux()
	if s.Panel != nil {
		mux.HandleFunc("/planner/", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Frame-Options", "DENY")
			if !s.authorize(w, r) {
				return
			}
			s.Panel.ServeHTTP(w, r)
		})
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if !s.authorize(w, r) {
			return
		}
		// The pattern "/" also matches everything below it.
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		render := s.Render
		if r.Header.Get("X-Partial") == "light" && s.RenderLight != nil {
			render = s.RenderLight
		}
		s.renderPage(w, render)
	})
	mux.HandleFunc("/app.js", func(w http.ResponseWriter, r *http.Request) {
		if !s.authorize(w, r) {
			return
		}
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		io.WriteString(w, appJS)
	})
	mux.HandleFunc("/chart", func(w http.ResponseWriter, r *http.Request) {
		if !s.authorize(w, r) {
			return
		}
		if s.RenderChart == nil {
			http.NotFound(w, r)
			return
		}
		row, ok := s.RenderChart(r.URL.Query().Get("id"))
		if !ok {
			http.NotFound(w, r)
			return
		}
		s.renderChart(w, row)
	})
	mux.HandleFunc("/apply", func(w http.ResponseWriter, r *http.Request) {
		if !s.authorize(w, r) {
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "post only", http.StatusMethodNotAllowed)
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		if id := strings.TrimSpace(r.PostForm.Get("id")); id != "" && s.Activate != nil {
			// Activate returns once the change is saved, so whichever answer
			// goes back below renders the new state rather than the old one.
			if err := s.Activate(id, r.PostForm.Get("value")); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
		}
		if r.Header.Get("X-Requested-With") == "fetch" {
			// The script fetches the page itself afterwards; sending it a
			// redirect here would just make it fetch twice.
			w.WriteHeader(http.StatusNoContent)
			return
		}
		// Post-redirect-get: reloading after a change must not repeat it. The
		// target is fixed rather than taken from the request, so a crafted
		// post cannot turn this into a way to send the browser elsewhere.
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
	return mux
}
