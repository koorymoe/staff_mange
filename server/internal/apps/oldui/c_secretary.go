package oldui

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"alamani/internal/apps/agents"
	"alamani/internal/platform/httpx"
)

// ═══ «ايريس» القديمة ← كمال بـv2 (قرار دازاي 12-10: «نبني السكرتير قبل التحويل») ═══
// نفس الشاشة القديمة، والشغل كله بمسارات /api/v1/kamal (البوابة، السقف، الخصوصية، الدروس).
// ما انتقل: البصمة والرد بالصوت (الصوت ما يطلع لأي مزوّد — بوابة الخصوصية)، ومسودات المهام (كمال يقرا بس بـم٢).

type kamalConv struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Messages  int       `json:"messages"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func secCards(lines []string) []map[string]any {
	if len(lines) == 0 {
		return []map[string]any{}
	}
	return []map[string]any{{"kind": "summary", "title": "لقطة اليوم", "status": "", "owner": nil, "updatedAt": nil, "lines": lines, "link": nil}}
}

func (s *Service) mountSecretary() {
	s.handle("GET /api/v1/old/secretary/today", agents.ActKamal, func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			Greeting string   `json:"greeting"`
			Lines    []string `json:"lines"`
		}
		if s.get(w, r, "GET", "/api/v1/kamal/today", nil, &v) {
			httpx.JSON(w, 200, map[string]any{"greeting": v.Greeting, "summary": map[string]any{"lines": v.Lines, "cards": []any{}}, "pending": []any{}})
		}
	})
	s.handle("GET /api/v1/old/secretary/conversations", agents.ActKamal, func(w http.ResponseWriter, r *http.Request) {
		var l []kamalConv
		if s.getList(w, r, "/api/v1/kamal/conversations", &l) {
			httpx.JSON(w, 200, l)
		}
	})
	s.handle("POST /api/v1/old/secretary/conversations", agents.ActKamal, func(w http.ResponseWriter, r *http.Request) {
		s.pass(w, r, "POST", "/api/v1/kamal/conversations", map[string]any{"title": ""})
	})
	s.handle("PATCH /api/v1/old/secretary/conversations/{id}", agents.ActKamal, func(w http.ResponseWriter, r *http.Request) {
		b := readBody(r)
		s.pass(w, r, "PATCH", "/api/v1/kamal/conversations/"+r.PathValue("id"), map[string]any{"title": str(b, "title")})
	})
	// «حذف» بالقديم = تسكير بـv2 (ماكو حذف)
	s.handle("DELETE /api/v1/old/secretary/conversations/{id}", agents.ActKamal, func(w http.ResponseWriter, r *http.Request) {
		s.pass(w, r, "POST", "/api/v1/kamal/conversations/"+r.PathValue("id")+"/close", map[string]any{"reason": "شالها صاحبها من الشاشة"})
	})
	s.handle("GET /api/v1/old/secretary/history", agents.ActKamal, func(w http.ResponseWriter, r *http.Request) {
		conv := r.URL.Query().Get("conversationId")
		if conv == "" {
			var l []kamalConv
			if !s.getList(w, r, "/api/v1/kamal/conversations", &l) {
				return
			}
			if len(l) == 0 {
				httpx.JSON(w, 200, []any{})
				return
			}
			conv = l[0].ID
		}
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		var msgs []struct {
			ID   int64     `json:"id"`
			Role string    `json:"role"`
			Text string    `json:"text"`
			At   time.Time `json:"at"`
		}
		if !s.getList(w, r, "/api/v1/kamal/conversations/"+conv+"/messages?limit="+strconv.Itoa(limit), &msgs) {
			return
		}
		out := []map[string]any{}
		for _, m := range msgs {
			out = append(out, map[string]any{"id": strconv.FormatInt(m.ID, 10), "at": m.At, "role": m.Role, "text": m.Text, "transcript": nil, "cards": []any{}, "hasAudio": false, "action": nil})
		}
		httpx.JSON(w, 200, out)
	})
	s.handle("POST /api/v1/old/secretary/message", agents.ActKamal, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
			httpx.Error(w, 400, "البصمة الصوتية ما تطلع لأي ذكاء خارجي بالنظام الجديد — اكتب السؤال")
			return
		}
		b := readBody(r)
		code, body := s.fwd(r, "POST", "/api/v1/kamal/message", map[string]any{"text": str(b, "text"), "conversationId": str(b, "conversationId")})
		if code != 200 {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(code)
			w.Write(body)
			return
		}
		var v struct {
			ConversationID string   `json:"conversationId"`
			MessageID      int64    `json:"messageId"`
			Reply          string   `json:"reply"`
			Source         string   `json:"source"`
			Lines          []string `json:"lines"`
		}
		if err := json.Unmarshal(body, &v); err != nil {
			httpx.Fail(w, err)
			return
		}
		cards := []map[string]any{}
		if v.Source == "rules" { // الرد بالقواعد هو اللقطة نفسها — نطلعها بطاقة مثل القديم
			cards = secCards(v.Lines)
		}
		msg := map[string]any{"messageId": strconv.FormatInt(v.MessageID, 10), "conversationId": v.ConversationID, "transcript": nil,
			"reply": v.Reply, "cards": cards, "proposal": nil, "speak": false, "voiceMode": false}
		if r.URL.Query().Get("stream") != "1" {
			httpx.JSON(w, 200, msg)
			return
		}
		// الشاشة القديمة تقرا بث (SSE): الرد جاهز كامل، فنرسله حدث «done» واحد
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(200)
		ev, _ := json.Marshal(map[string]any{"type": "done", "message": msg})
		w.Write([]byte("data: " + string(ev) + "\n\n"))
	})
	s.handle("GET /api/v1/old/secretary/voice-mode", agents.ActKamal, func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, 200, map[string]any{"voiceMode": false, "tts": map[string]bool{}}) // ماكو مزوّد صوت بـv2
	})
	s.handle("PUT /api/v1/old/secretary/voice-mode", agents.ActKamal, func(w http.ResponseWriter, r *http.Request) {
		httpx.Error(w, 400, "الرد بالصوت ما ينتقل للنظام الجديد (الصوت ما يطلع لمزوّد خارجي)")
	})
	// تبويبات «ايريس» الثانية (المنبّه، الأجندة، المذكرات) ما إلها مقابل بـv2 للحين — فاضية حتى الشاشة تفتح بلا خطأ
	s.handle("GET /api/v1/old/secretary/reminders", agents.ActKamal, func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, 200, map[string]any{"counts": map[string]int{"meeting": 0, "guest": 0, "delete_request": 0, "leave": 0}, "items": []any{}})
	})
	s.handle("GET /api/v1/old/secretary/agenda", agents.ActKamal, func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, 200, []any{})
	})
	s.handle("GET /api/v1/old/secretary/notes", agents.ActKamal, func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, 200, []any{})
	})
}
