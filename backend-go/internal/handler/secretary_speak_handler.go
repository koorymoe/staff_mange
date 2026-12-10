package handler

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"staffmange-api/internal/middleware"
	"staffmange-api/internal/service"
)

// SecretarySpeakHandler 🔊 كمال يحچي (دازاي 11-17): POST /api/secretary/speak {text} ← صوت.
// (12-07) ElevenLabs أول (mp3)، وإذا مو مربوط أو فشل Gemini (wav). ولا واحد مربوط = 404،
// وكلهم فشلوا = 502 — والمتصفح يحچي بصوته هو بالحالتين.
type SecretarySpeakHandler struct{ tts *service.TTSChain }

func NewSecretarySpeakHandler(tts *service.TTSChain) *SecretarySpeakHandler {
	return &SecretarySpeakHandler{tts: tts}
}

func (h *SecretarySpeakHandler) Speak(w http.ResponseWriter, r *http.Request) {
	if !h.tts.Enabled() {
		WriteError(w, http.StatusNotFound, service.ErrTTSOff.Error())
		return
	}
	var in struct {
		Text string `json:"text"`
	}
	if err := DecodeJSON(r, &in); err != nil || service.SpeakText(in.Text) == "" {
		WriteError(w, http.StatusBadRequest, "لا يوجد كلام ليُقال")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 50*time.Second)
	defer cancel()
	a, err := h.tts.Speak(ctx, in.Text)
	if err != nil {
		if errors.Is(err, service.ErrTTSOff) {
			WriteError(w, http.StatusNotFound, err.Error())
			return
		}
		log.Printf("[secretary speak] %v", err) // بلا مفاتيح ولا صوت
		WriteError(w, http.StatusBadGateway, "تعذّر تحويل الرد لصوت")
		return
	}
	w.Header().Set("Content-Type", a.ContentType)
	w.Header().Set("X-TTS-Provider", a.Provider)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(a.Data)
}

// VoiceMode 🗣️ (12-07) GET /api/secretary/voice-mode — وضع الصوت + شنو مربوط من مزوّدات الصوت.
func (h *SecretaryHandler) VoiceMode(w http.ResponseWriter, r *http.Request) {
	me := middleware.EmployeeIDFromContext(r)
	WriteJSON(w, http.StatusOK, map[string]any{"voiceMode": h.repo.VoiceMode(me), "tts": h.tts.Status()})
}

// SetVoiceMode PUT /api/secretary/voice-mode {on} — زر «🗣️ يرد بالصوت».
func (h *SecretaryHandler) SetVoiceMode(w http.ResponseWriter, r *http.Request) {
	me := middleware.EmployeeIDFromContext(r)
	var in struct {
		On *bool `json:"on"`
	}
	if err := DecodeJSON(r, &in); err != nil || in.On == nil {
		WriteError(w, http.StatusBadRequest, "لازم on")
		return
	}
	if err := h.repo.SetVoiceMode(me, *in.On); err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذّر حفظ وضع الصوت")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"voiceMode": *in.On})
}
