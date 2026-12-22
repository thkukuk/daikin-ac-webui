package web

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/thkukuk/daikin-ac-webui/internal/auth"
	"github.com/thkukuk/daikin-ac-webui/internal/devicepool"
)

type loginData struct {
	Error string
}

func (h *Handlers) loginPage(w http.ResponseWriter, r *http.Request) {
	h.renderLogin(w, http.StatusOK, "")
}

func (h *Handlers) renderLogin(w http.ResponseWriter, status int, errMsg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := h.tmpl.ExecuteTemplate(w, "login.html", loginData{Error: errMsg}); err != nil {
		slog.Error("rendering login template", "error", err)
	}
}

func (h *Handlers) login(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		h.renderLogin(w, http.StatusBadRequest, "bad request")
		return
	}
	username := r.FormValue("username")
	password := r.FormValue("password")

	if err := h.auth.CheckLogin(r, username, password); err != nil {
		h.renderLogin(w, http.StatusUnauthorized, err.Error())
		return
	}

	token, err := h.auth.NewSession()
	if err != nil {
		slog.Error("creating session", "error", err)
		h.renderLogin(w, http.StatusInternalServerError, "internal error, please try again")
		return
	}
	csrfToken, err := auth.NewCSRFToken()
	if err != nil {
		slog.Error("creating csrf token", "error", err)
		h.renderLogin(w, http.StatusInternalServerError, "internal error, please try again")
		return
	}

	auth.SetSessionCookie(w, token, h.basePath)
	auth.SetCSRFCookie(w, csrfToken, h.basePath)
	http.Redirect(w, r, h.url("/"), http.StatusSeeOther)
}

func (h *Handlers) logout(w http.ResponseWriter, r *http.Request) {
	h.auth.DeleteSession(auth.SessionToken(r))
	auth.ClearSessionCookie(w, h.basePath)
	auth.ClearCSRFCookie(w, h.basePath)
	w.Header().Set("HX-Redirect", h.url("/login"))
}

type pageData struct {
	CSRFToken string
	Devices   []devicepool.Snapshot
}

func (h *Handlers) index(w http.ResponseWriter, r *http.Request) {
	data := pageData{
		CSRFToken: auth.CurrentCSRFToken(r),
		Devices:   h.pool.List(),
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := h.tmpl.ExecuteTemplate(w, "index.html", data); err != nil {
		slog.Error("rendering index template", "error", err)
	}
}

func (h *Handlers) deviceFragment(w http.ResponseWriter, r *http.Request) {
	snap, ok := h.pool.Get(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	h.renderCard(w, snap)
}

func (h *Handlers) setPower(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	on := r.FormValue("state") == "on"

	snap, err := h.pool.SetPower(id, on)
	if errors.Is(err, devicepool.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		slog.Warn("setting power failed", "device", id, "error", err)
	}
	h.renderCard(w, snap)
}

func (h *Handlers) setControl(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	c := devicepool.Control{
		Temperature: r.FormValue("temperature"),
		Mode:        r.FormValue("mode"),
		Fan:         r.FormValue("fan"),
	}

	snap, err := h.pool.SetControl(id, c)
	if errors.Is(err, devicepool.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		slog.Warn("setting control failed", "device", id, "error", err)
	}
	h.renderCard(w, snap)
}

func (h *Handlers) renderCard(w http.ResponseWriter, snap devicepool.Snapshot) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := h.tmpl.ExecuteTemplate(w, "device_card", snap); err != nil {
		slog.Error("rendering device card", "error", err)
	}
}
