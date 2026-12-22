// Package web implements daikin-ac-webui's htmx-based dashboard: templates,
// static assets and HTTP handlers.
package web

import (
	"embed"
	"html/template"
	"io/fs"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/thkukuk/daikin-ac-webui/internal/auth"
	"github.com/thkukuk/daikin-ac-webui/internal/devicepool"
	daikin "github.com/thkukuk/daikin-gomod/api"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static
var staticFS embed.FS

func baseFuncs(basePath string) template.FuncMap {
	return template.FuncMap{
		// url prefixes an absolute application path with the configured
		// base path, e.g. {{url "/static/style.css"}}.
		"url": func(p string) string { return basePath + p },
	}
}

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
// the authenticator, the parsed templates and the URL path prefix the
// application is served below.
type Handlers struct {
	pool     *devicepool.Pool
	auth     *auth.Authenticator
	tmpl     *template.Template
	basePath string
}

// New builds Handlers for pool and a (both non-nil). basePath is the
// normalized URL path prefix (see config.NormalizeBasePath) the application
// is reachable under via a reverse proxy, or "" if served at the root. It is
// used for every URL handed back to the browser and for the cookie path.
func New(pool *devicepool.Pool, a *auth.Authenticator, basePath string) (*Handlers, error) {
	tmpl, err := template.New("").Funcs(funcMap).Funcs(baseFuncs(basePath)).ParseFS(templateFS, "templates/*.html")
	if err != nil {
		return nil, err
	}
	return &Handlers{pool: pool, auth: a, tmpl: tmpl, basePath: basePath}, nil
}

// url prefixes an absolute application path with the base path.
func (h *Handlers) url(p string) string {
	return h.basePath + p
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

	mux.Handle("/", auth.RequireAuth(h.auth, h.url("/login"))(protected))

	return mux
}

// Handler returns the complete HTTP handler: Mux, accepting request paths
// both with and without the base path prefix. That way it works behind a
// reverse proxy that forwards the full path (/daikin/login) as well as one
// that strips the prefix first (/login, e.g. mws with stripprefix: true).
func (h *Handlers) Handler() http.Handler {
	return stripBasePath(h.basePath, h.Mux())
}

func stripBasePath(basePath string, next http.Handler) http.Handler {
	if basePath == "" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == basePath {
			http.Redirect(w, r, basePath+"/", http.StatusMovedPermanently)
			return
		}
		rest, ok := strings.CutPrefix(r.URL.Path, basePath+"/")
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		r2 := new(http.Request)
		*r2 = *r
		r2.URL = new(url.URL)
		*r2.URL = *r.URL
		r2.URL.Path = "/" + rest
		if r.URL.RawPath != "" {
			if rawRest, ok := strings.CutPrefix(r.URL.RawPath, basePath+"/"); ok {
				r2.URL.RawPath = "/" + rawRest
			} else {
				r2.URL.RawPath = ""
			}
		}
		next.ServeHTTP(w, r2)
	})
}
