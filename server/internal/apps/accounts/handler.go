package accounts

import (
	"errors"
	"mime"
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
	rt.Handle("PUT /api/v1/accounts/{id}/contact", ActContact, h.editContact)
	rt.Handle("PUT /api/v1/me/email", ActOwnEmail, h.ownEmail)
}

func fail(w http.ResponseWriter, err error) { httpx.Fail(w, err) }

func secure(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}

// crossSiteLogin مراجعة الهجوم L24: الدخول بلا كوكي فما عليه حماية X-Requested-With —
// فورم من موقع ثاني (text/plain) چان يدخّل متصفح الضحية بحساب المهاجم. JSON بس، ومو من موقع ثاني.
// الجولة الثانية: fetch بـBlob بلا نوع يطلع بلا Content-Type وبلا preflight، فمتصفح ما يرسل Sec-Fetch-Site
// (سفاري القديم) چان يعبر. المتصفح يرسل Origin ويا كل POST — بلا نوع ويا Origin = مرفوض
// (واجهتنا ترسل JSON دايماً؛ بلا نوع وبلا Origin = برنامج مو متصفح، ما عنده كوكي ضحية).
func crossSiteLogin(r *http.Request) bool {
	ct := r.Header.Get("Content-Type")
	if ct == "" {
		if r.Header.Get("Origin") != "" {
			return true
		}
	} else if mt, _, err := mime.ParseMediaType(ct); err != nil || mt != "application/json" {
		return true
	}
	switch r.Header.Get("Sec-Fetch-Site") {
	case "cross-site", "same-site":
		return true
	}
	return false
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	if crossSiteLogin(r) {
		httpx.Error(w, http.StatusForbidden, "طلب مرفوض (CSRF)")
		return
	}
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

func (h *Handler) editContact(w http.ResponseWriter, r *http.Request) {
	var in Contact
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	acc, err := h.svc.EditContact(r.Context(), core.ActorFrom(r.Context()), r.PathValue("id"), in, audit.ClientIP(r))
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, acc)
}

func (h *Handler) ownEmail(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	acc, err := h.svc.SetOwnEmail(r.Context(), core.ActorFrom(r.Context()), in.Email, audit.ClientIP(r))
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, acc)
}
