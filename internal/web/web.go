// Package web implements daikin-ac-webui's htmx-based dashboard: templates,
// static assets and HTTP handlers.
package web

import (
	"embed"
	"html/template"
	"io/fs"
	"net/http"
	"strconv"

	daikin "github.com/thkukuk/daikin-gomod/api"
	"github.com/thkukuk/daikin-ac-webui/internal/auth"
	"github.com/thkukuk/daikin-ac-webui/internal/devicepool"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static
var staticFS embed.FS

var funcMap = template.FuncMap{
	"isOn": func(ci *daikin.ControlInfo) bool {
		return ci != nil && ci.Power == daikin.PowerOn
	},
	"modeSelected": func(ci *daikin.ControlInfo, code string) bool {
		if ci == nil {
			return false
		}
		v, err := strconv.Atoi(code)
		if err != nil {
			return false
		}
		return int(ci.Mode) == v
	},
	"fanSelected": func(ci *daikin.ControlInfo, code string) bool {
		return ci != nil && string(ci.Fan) == code
	},
}

// Handlers holds the state daikin-ac-webui's HTTP handlers need: the device pool,
// the authenticator and the parsed templates.
type Handlers struct {
	pool *devicepool.Pool
	auth *auth.Authenticator
	tmpl *template.Template
}

// New builds Handlers for pool and a (both non-nil).
func New(pool *devicepool.Pool, a *auth.Authenticator) (*Handlers, error) {
	tmpl, err := template.New("").Funcs(funcMap).ParseFS(templateFS, "templates/*.html")
	if err != nil {
		return nil, err
	}
	return &Handlers{pool: pool, auth: a, tmpl: tmpl}, nil
}

// Mux builds the complete http.ServeMux for daikin-ac-webui, with authentication
// middleware applied to every route except /login and /static/.
func (h *Handlers) Mux() *http.ServeMux {
	mux := http.NewServeMux()

	staticContent, err := fs.Sub(staticFS, "static")
	if err != nil {
		panic(err) // embedded at build time, cannot fail at runtime
	}
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(staticContent)))

	mux.HandleFunc("GET /login", h.loginPage)
	mux.HandleFunc("POST /login", h.login)

	protected := http.NewServeMux()
	protected.HandleFunc("POST /logout", h.logout)
	protected.HandleFunc("GET /{$}", h.index)
	protected.HandleFunc("GET /devices/{id}/fragment", h.deviceFragment)
	protected.HandleFunc("POST /devices/{id}/power", h.setPower)
	protected.HandleFunc("POST /devices/{id}/control", h.setControl)

	mux.Handle("/", auth.RequireAuth(h.auth)(protected))

	return mux
}
