package handler

import (
	"context"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"staffmange-api/internal/middleware"
	"staffmange-api/internal/service"
)

// ═══ 🎚️ شاشة «الصوت» بكمال (ع 12-18) ═══
// «رقيلي السمع والصوت»: المالك يختار أذن كمال وماتركس (المزوّد الأساسي لتحويل الصوت لنص)،
// وصوتهم من مكتبة ElevenLabs العربية ويسمع العينة. الكل للمالك بس (OwnerOnly).

type KamalVoiceHandler struct {
	settings *service.VoiceSettings
	ears     *service.Ears
	lib      *service.ElevenVoices
	// الموديلات الشغّالة فعلاً (بعد أي نزول) — للعرض بس
	replyModel, longModel, earModel func() string
	// speak المزوّدات الجاهزة للكلام (elevenlabs/gemini)
	speak func() map[string]bool
}

// SetSpeakStatus حالة مزوّدات الكلام للعرض.
func (h *KamalVoiceHandler) SetSpeakStatus(f func() map[string]bool) { h.speak = f }

func NewKamalVoiceHandler(s *service.VoiceSettings, ears *service.Ears, lib *service.ElevenVoices,
	replyModel, longModel, earModel func() string) *KamalVoiceHandler {
	return &KamalVoiceHandler{settings: s, ears: ears, lib: lib, replyModel: replyModel, longModel: longModel, earModel: earModel}
}

func callOr(f func() string) string {
	if f == nil {
		return ""
	}
	return f()
}

// GET /api/secretary/voice-settings
func (h *KamalVoiceHandler) Get(w http.ResponseWriter, r *http.Request) {
	ears := []map[string]any{}
	for _, p := range h.ears.All() {
		ears = append(ears, map[string]any{"name": p.Name})
	}
	chosenID, chosenName := h.settings.Chosen()
	voice := map[string]any{"source": "none", "id": "", "name": ""}
	switch {
	case chosenID != "":
		voice = map[string]any{"source": "library", "id": chosenID, "name": chosenName}
	case h.settings.EnvVoice():
		ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
		name := h.lib.Name(ctx, h.settings.VoiceID())
		cancel()
		voice = map[string]any{"source": "server", "id": "", "name": name}
	}
	speak := map[string]bool{"elevenlabs": false, "gemini": false}
	if h.speak != nil {
		speak = h.speak()
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"elevenlabs": h.lib != nil,
		"ear":        map[string]any{"current": h.ears.Primary(), "chosen": h.settings.Ear(), "options": ears},
		"voice":      voice,
		"models":     map[string]string{"reply": callOr(h.replyModel), "long": callOr(h.longModel), "ear": callOr(h.earModel)},
		"speak":      speak,
	})
}

// PUT /api/secretary/voice-settings
// {ear?: ""|اسم} و/أو {voice?: {id, ownerId, name}} أو {resetVoice: true}
func (h *KamalVoiceHandler) Set(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Ear   *string `json:"ear"`
		Voice *struct {
			ID      string `json:"id"`
			OwnerID string `json:"ownerId"`
			Name    string `json:"name"`
		} `json:"voice"`
		ResetVoice bool `json:"resetVoice"`
	}
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, http.StatusBadRequest, "طلب غير صالح")
		return
	}
	by := middleware.EmployeeIDFromContext(r)
	if in.Ear != nil {
		ear := strings.TrimSpace(*in.Ear)
		if ear != "" && !h.ears.Has(ear) {
			WriteError(w, http.StatusBadRequest, "هذه الأذن غير مربوطة على الخادم")
			return
		}
		if err := h.settings.SetEar(ear, by); err != nil {
			WriteError(w, http.StatusInternalServerError, "تعذر الحفظ")
			return
		}
	}
	switch {
	case in.ResetVoice:
		if err := h.settings.SetVoice("", "", by); err != nil {
			WriteError(w, http.StatusInternalServerError, "تعذر الحفظ")
			return
		}
	case in.Voice != nil:
		if h.lib == nil {
			WriteError(w, http.StatusServiceUnavailable, "صوت ElevenLabs غير مربوط على الخادم")
			return
		}
		if !service.ValidVoiceID(in.Voice.ID) || !service.ValidVoiceOwner(in.Voice.OwnerID) {
			WriteError(w, http.StatusBadRequest, "معرّف الصوت غير صحيح")
			return
		}
		name := strings.TrimSpace(in.Voice.Name)
		if r := []rune(name); len(r) > 60 {
			name = string(r[:60])
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		id, err := h.lib.Add(ctx, in.Voice.OwnerID, in.Voice.ID, name)
		cancel()
		if err != nil {
			// ممكن مضاف من قبل — نستعمل معرّف المكتبة نفسه
			log.Printf("[kamal-voice] إضافة الصوت للحساب: %v", err)
			id = in.Voice.ID
		}
		if err := h.settings.SetVoice(id, name, by); err != nil {
			WriteError(w, http.StatusInternalServerError, "تعذر الحفظ")
			return
		}
	}
	h.Get(w, r)
}

// GET /api/secretary/voices?gender=&accent=&q=&page=
func (h *KamalVoiceHandler) Library(w http.ResponseWriter, r *http.Request) {
	if h.lib == nil {
		WriteError(w, http.StatusServiceUnavailable, "صوت ElevenLabs غير مربوط على الخادم")
		return
	}
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	list, more, err := h.lib.Search(ctx, service.VoiceQuery{Gender: q.Get("gender"), Accent: q.Get("accent"), Search: q.Get("q"), Page: page})
	if err != nil {
		log.Printf("[kamal-voice] المكتبة: %v", err)
		WriteError(w, http.StatusBadGateway, "تعذّر جلب مكتبة الأصوات الآن — حاول بعد قليل")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"voices": list, "hasMore": more})
}

// GET /api/secretary/voices/{id}/preview — عينة الصوت (mp3)
func (h *KamalVoiceHandler) Preview(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if h.lib == nil || !service.ValidVoiceID(id) {
		WriteError(w, http.StatusNotFound, "لا توجد عينة")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	b, ct, err := h.lib.Preview(ctx, id)
	if err != nil {
		WriteError(w, http.StatusNotFound, "لا توجد عينة لهذا الصوت — حدّث القائمة")
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	_, _ = w.Write(b)
}
