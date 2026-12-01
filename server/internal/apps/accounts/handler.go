package accounts

import (
	"errors"
	"log"
	"net/http"
	"time"

	"alamani/internal/apps/audit"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

type Handler struct {
	svc       *Service
	loginRate *limiter
}

func Mount(rt *core.Router, svc *Service) {
	h := &Handler{svc: svc, loginRate: newLimiter(10, time.Minute)}
	rt.Handle("POST /api/v1/auth/login", ActLogin, h.login)
	rt.Handle("POST /api/v1/auth/logout", ActLogout, h.logout)
	rt.Handle("GET /api/v1/me", ActMe, h.me)
	rt.Handle("POST /api/v1/me/password", ActPassword, h.changePassword)
	rt.Handle("GET /api/v1/accounts", ActList, h.list)
	rt.Handle("POST /api/v1/accounts", ActCreate, h.create)
	rt.Handle("POST /api/v1/accounts/{id}/active", ActSetActive, h.setActive)
	rt.Handle("POST /api/v1/accounts/{id}/password", ActReset, h.resetPassword)
}

// fail يرد على الخطأ: رسالة المستخدم كما هي، والداخلي يتسجل وينرد بعبارة عامة.
func fail(w http.ResponseWriter, err error) {
	var ue UserError
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, err.Error())
	case errors.As(err, &ue):
		httpx.Error(w, http.StatusBadRequest, ue.Msg)
	default:
		log.Printf("accounts: %v", err)
		httpx.Error(w, http.StatusInternalServerError, "صار خطأ بالسيرفر")
	}
}

func secure(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	ip := audit.ClientIP(r)
	if !h.loginRate.allow(ip, time.Now()) {
		httpx.Error(w, http.StatusTooManyRequests, "محاولات كثيرة — انتظر دقيقة")
		return
	}
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := h.svc.Login(r.Context(), in.Username, in.Password, ip, r.UserAgent())
	if err != nil {
		if errors.Is(err, ErrLocked) {
			httpx.Error(w, http.StatusTooManyRequests, err.Error())
			return
		}
		if errors.Is(err, ErrBadLogin) {
			httpx.Error(w, http.StatusUnauthorized, err.Error())
			return
		}
		fail(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: res.Token, Path: "/api/", Expires: res.ExpiresAt,
		HttpOnly: true, Secure: secure(r), SameSite: http.SameSiteLaxMode})
	httpx.JSON(w, http.StatusOK, res)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	a := core.ActorFrom(r.Context())
	if err := h.svc.Logout(r.Context(), a, sessionFrom(r.Context()), audit.ClientIP(r)); err != nil {
		fail(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: "", Path: "/api/", MaxAge: -1, HttpOnly: true, Secure: secure(r), SameSite: http.SameSiteLaxMode})
	httpx.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	acc, err := h.svc.Get(r.Context(), core.ActorFrom(r.Context()).ID)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, acc)
}

func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Current string `json:"currentPassword"`
		New     string `json:"newPassword"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.svc.ChangeOwnPassword(r.Context(), core.ActorFrom(r.Context()), sessionFrom(r.Context()), in.Current, in.New, audit.ClientIP(r)); err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListStaff(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in NewStaff
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	acc, err := h.svc.CreateStaff(r.Context(), core.ActorFrom(r.Context()), in, audit.ClientIP(r))
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, acc)
}

func (h *Handler) setActive(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Active bool   `json:"active"`
		Reason string `json:"reason"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	acc, err := h.svc.SetActive(r.Context(), core.ActorFrom(r.Context()), r.PathValue("id"), in.Active, in.Reason, audit.ClientIP(r))
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, acc)
}

func (h *Handler) resetPassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Password string `json:"password"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.svc.ResetPassword(r.Context(), core.ActorFrom(r.Context()), r.PathValue("id"), in.Password, audit.ClientIP(r)); err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}
