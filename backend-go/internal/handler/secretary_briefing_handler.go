package handler

import (
	"context"
	"errors"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"staffmange-api/internal/middleware"
	"staffmange-api/internal/repository"
	"staffmange-api/internal/service"
)

// ═══ 🎧 ملخصات كمال الطويلة والقراءة بصوت (ع 12-18) ═══
// كلها بحارس السكرتير (المالك ومدير النظام)، وكل ملخص لصاحبه بس.

type SecretaryBriefingHandler struct {
	repo     *repository.SecretaryRepository
	briefs   *service.BriefingService
	narrator *service.NarrationTTS
}

func NewSecretaryBriefingHandler(repo *repository.SecretaryRepository, b *service.BriefingService, n *service.NarrationTTS) *SecretaryBriefingHandler {
	return &SecretaryBriefingHandler{repo: repo, briefs: b, narrator: n}
}

type briefingRow struct {
	*repository.SecretaryBriefing
	Sections   int     `json:"sections"`
	Planned    int     `json:"planned"`
	Running    bool    `json:"running"`
	ListenMins float64 `json:"listenMinutes"`
}

func (h *SecretaryBriefingHandler) row(b *repository.SecretaryBriefing) briefingRow {
	return briefingRow{SecretaryBriefing: b, Sections: len(b.SectionList()), Planned: len(b.OutlineList()),
		Running: h.briefs.Running(b.ID), ListenMins: math.Round(float64(b.Words)/service.BriefingWPM*10) / 10}
}

// List GET /api/secretary/briefings
func (h *SecretaryBriefingHandler) List(w http.ResponseWriter, r *http.Request) {
	me := middleware.EmployeeIDFromContext(r)
	rows, err := h.repo.Briefings(me, 30)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذّر جلب الملخصات")
		return
	}
	out := make([]briefingRow, 0, len(rows))
	for i := range rows {
		out = append(out, h.row(&rows[i]))
	}
	spent, limit, _ := service.AIEffectiveBudget(service.AIAgentIris)
	WriteJSON(w, http.StatusOK, map[string]any{
		"briefings": out, "enabled": h.briefs.Enabled(), "voice": h.narrator.Enabled(),
		"wordsPerMinute": service.BriefingWPM, "spentTodayUSD": spent, "dailyLimitUSD": limit,
	})
}

// Create POST /api/secretary/briefings {topic, minutes, style}
func (h *SecretaryBriefingHandler) Create(w http.ResponseWriter, r *http.Request) {
	me := middleware.EmployeeIDFromContext(r)
	var in struct {
		Topic   string `json:"topic"`
		Minutes int    `json:"minutes"`
		Style   string `json:"style"`
	}
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, http.StatusBadRequest, "طلب غير صالح")
		return
	}
	b, err := h.briefs.Start(me, in.Topic, in.Minutes, in.Style)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, service.ErrSecretaryOff) {
			status = http.StatusServiceUnavailable
		}
		WriteError(w, status, err.Error())
		return
	}
	WriteJSON(w, http.StatusCreated, h.row(b))
}

// Get GET /api/secretary/briefings/{id} — النص كامل ومقاطع الصوت.
func (h *SecretaryBriefingHandler) Get(w http.ResponseWriter, r *http.Request) {
	me := middleware.EmployeeIDFromContext(r)
	b, err := h.repo.Briefing(me, r.PathValue("id"))
	if err != nil {
		WriteError(w, http.StatusNotFound, repository.ErrBriefingNotFound.Error())
		return
	}
	chunks := service.BriefingSpeech(b)
	total := 0.0
	for _, c := range chunks {
		total += c.Seconds
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"briefing": h.row(b), "outline": b.OutlineList(), "sections": b.SectionList(),
		"chunks": chunks, "totalSeconds": math.Round(total),
	})
}

// Resume POST /api/secretary/briefings/{id}/resume — يكمل من نفس القسم.
func (h *SecretaryBriefingHandler) Resume(w http.ResponseWriter, r *http.Request) {
	me := middleware.EmployeeIDFromContext(r)
	b, err := h.briefs.Resume(me, r.PathValue("id"))
	switch {
	case errors.Is(err, repository.ErrBriefingNotFound):
		WriteError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, service.ErrBriefingBusy):
		WriteError(w, http.StatusConflict, err.Error())
	case errors.Is(err, service.ErrSecretaryOff):
		WriteError(w, http.StatusServiceUnavailable, err.Error())
	case err != nil:
		WriteError(w, http.StatusInternalServerError, "تعذّر إكمال الملخص")
	default:
		WriteJSON(w, http.StatusOK, h.row(b))
	}
}

// Delete DELETE /api/secretary/briefings/{id}
func (h *SecretaryBriefingHandler) Delete(w http.ResponseWriter, r *http.Request) {
	me := middleware.EmployeeIDFromContext(r)
	id := r.PathValue("id")
	if h.briefs.Running(id) {
		WriteError(w, http.StatusConflict, "الملخص يُكتب الآن — احذفه بعد ما يخلص أو يوقف")
		return
	}
	if err := h.repo.DeleteBriefing(me, id); err != nil {
		WriteError(w, http.StatusNotFound, repository.ErrBriefingNotFound.Error())
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *SecretaryBriefingHandler) writeAudio(w http.ResponseWriter, a *service.NarrationAudio) {
	w.Header().Set("Content-Type", a.ContentType)
	w.Header().Set("X-TTS-Provider", a.Provider)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = w.Write(a.Data)
}

func (h *SecretaryBriefingHandler) narrateError(w http.ResponseWriter, err error) {
	if errors.Is(err, service.ErrTTSOff) {
		WriteError(w, http.StatusNotFound, err.Error())
		return
	}
	log.Printf("[briefing audio] %v", err)
	WriteError(w, http.StatusBadGateway, "تعذّر تحويل المقطع لصوت — يعيد المحاولة")
}

// Audio GET /api/secretary/briefings/{id}/audio/{n}?p=<مزوّد المقطع السابق>
func (h *SecretaryBriefingHandler) Audio(w http.ResponseWriter, r *http.Request) {
	if !h.narrator.Enabled() {
		WriteError(w, http.StatusNotFound, service.ErrTTSOff.Error())
		return
	}
	me := middleware.EmployeeIDFromContext(r)
	b, err := h.repo.Briefing(me, r.PathValue("id"))
	if err != nil {
		WriteError(w, http.StatusNotFound, repository.ErrBriefingNotFound.Error())
		return
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	chunks := service.BriefingSpeech(b)
	if err != nil || n < 0 || n >= len(chunks) {
		WriteError(w, http.StatusNotFound, "المقطع غير موجود")
		return
	}
	extendDeadlines(w, 15*time.Second, 3*time.Minute)
	prev, next := "", ""
	if n > 0 && chunks[n-1].Section == chunks[n].Section {
		prev = chunks[n-1].Text
	}
	if n+1 < len(chunks) && chunks[n+1].Section == chunks[n].Section {
		next = chunks[n+1].Text
	}
	ctx, cancel := context.WithTimeout(r.Context(), 170*time.Second)
	defer cancel()
	a, err := h.narrator.Narrate(ctx, chunks[n].Text, prev, next, r.URL.Query().Get("p"))
	if err != nil {
		h.narrateError(w, err)
		return
	}
	h.writeAudio(w, a)
}

// Narrate POST /api/secretary/narrate {text, prev, next, prefer} — «استمع» بأعلى جودة لأي رد من كمال.
func (h *SecretaryBriefingHandler) Narrate(w http.ResponseWriter, r *http.Request) {
	if !h.narrator.Enabled() {
		WriteError(w, http.StatusNotFound, service.ErrTTSOff.Error())
		return
	}
	var in struct {
		Text   string `json:"text"`
		Prev   string `json:"prev"`
		Next   string `json:"next"`
		Prefer string `json:"prefer"`
	}
	if err := DecodeJSON(r, &in); err != nil || strings.TrimSpace(service.SpeakText(in.Text)) == "" {
		WriteError(w, http.StatusBadRequest, "لا يوجد كلام ليُقال")
		return
	}
	if len([]rune(in.Text)) > 1200 {
		WriteError(w, http.StatusBadRequest, "المقطع أطول من المسموح — قطّعه")
		return
	}
	extendDeadlines(w, 15*time.Second, 3*time.Minute)
	ctx, cancel := context.WithTimeout(r.Context(), 170*time.Second)
	defer cancel()
	a, err := h.narrator.Narrate(ctx, in.Text, in.Prev, in.Next, in.Prefer)
	if err != nil {
		h.narrateError(w, err)
		return
	}
	h.writeAudio(w, a)
}
