package agents

import (
	"net/http"
	"strconv"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// Mount مسارات «🧠 الذكاء» — كلها للمالك بس (OwnerOnly): غيره 404.
func Mount(rt *core.Router, s *Service) {
	actor := func(r *http.Request) core.Actor { return core.ActorFrom(r.Context()) }
	reply := func(w http.ResponseWriter, err error, status int, v any) {
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, status, v)
	}
	decode := func(w http.ResponseWriter, r *http.Request, dst any) bool {
		if err := httpx.Decode(r, dst); err != nil {
			httpx.Error(w, 400, err.Error())
			return false
		}
		return true
	}
	ok := map[string]bool{"ok": true}
	list := func(v any) map[string]any { return map[string]any{"list": v} }

	// اللوحة: الإعدادات والصرف، الوكلاء ودرجاتهم، آخر الأفعال، اللي ينتظرك، والفريق الناقص
	rt.Handle("GET /api/v1/agents/overview", ActView, func(w http.ResponseWriter, r *http.Request) {
		cfg, err := s.Config(r.Context())
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		ags, err := s.Agents(r.Context())
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		acts, err := s.Actions(r.Context(), "", 30)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		pending := 0
		have := map[string]bool{}
		for _, a := range ags {
			pending += a.PendingReqs
			have[a.Code] = true
		}
		missing := []Member{}
		for _, m := range Team {
			if !have[m.Code] {
				missing = append(missing, m)
			}
		}
		kinds := []map[string]any{}
		for _, k := range Kinds {
			kinds = append(kinds, map[string]any{"code": k.Code, "labelAr": k.LabelAr, "action": k.Action, "agents": k.Agents, "forbidden": k.Forbidden(), "forbiddenAr": forbiddenArOr(k.Forbidden())})
		}
		httpx.JSON(w, 200, map[string]any{"config": cfg, "agents": ags, "actions": acts, "pending": pending, "missing": missing, "kinds": kinds,
			"provider": s.providerName(), "levels": LevelAr})
	})
	rt.Handle("POST /api/v1/agents/team", ActManage, func(w http.ResponseWriter, r *http.Request) {
		n, err := s.EnsureTeam(r.Context(), actor(r))
		reply(w, err, 200, map[string]int{"made": n})
	})
	rt.Handle("PUT /api/v1/agents/config", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in ConfigIn
		if decode(w, r, &in) {
			reply(w, s.SetConfig(r.Context(), actor(r), in), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/agents/stop-all", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Stop   bool   `json:"stop"`
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.Stop(r.Context(), actor(r), "", in.Stop, in.Reason), 200, ok)
		}
	})
	rt.Handle("PUT /api/v1/agents/agent/{id}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in Edit
		if decode(w, r, &in) {
			reply(w, s.Update(r.Context(), actor(r), r.PathValue("id"), in), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/agents/agent/{id}/stop", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Stop   bool   `json:"stop"`
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.Stop(r.Context(), actor(r), r.PathValue("id"), in.Stop, in.Reason), 200, ok)
		}
	})

	// السلّم
	rt.Handle("GET /api/v1/agents/agent/{id}/levels", ActView, func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if _, err := s.agentExists(r.Context(), id); err != nil {
			httpx.Fail(w, err)
			return
		}
		lv, err := s.Levels(r.Context(), id)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		h, err := s.History(r.Context(), id)
		reply(w, err, 200, map[string]any{"levels": lv, "history": h})
	})
	rt.Handle("POST /api/v1/agents/agent/{id}/levels/{kind}", ActPromote, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Level  string `json:"level"`
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.SetLevel(r.Context(), actor(r), r.PathValue("id"), r.PathValue("kind"), in.Level, in.Reason), 200, ok)
		}
	})

	// الأفعال
	rt.Handle("GET /api/v1/agents/actions", ActView, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Actions(r.Context(), r.URL.Query().Get("agent"), 200)
		reply(w, err, 200, list(v))
	})
	rt.Handle("POST /api/v1/agents/actions/{id}/undo", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.Undo(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})

	// الذاكرة
	rt.Handle("GET /api/v1/agents/memory", ActView, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.MemoryList(r.Context(), r.URL.Query().Get("agent"), r.URL.Query().Get("status"))
		reply(w, err, 200, list(v))
	})
	rt.Handle("POST /api/v1/agents/memory", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in MemoryIn
		if decode(w, r, &in) {
			id, err := s.AddMemory(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("POST /api/v1/agents/memory/{id}/decide", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Accept bool   `json:"accept"`
			Note   string `json:"note"`
		}
		if decode(w, r, &in) {
			reply(w, s.DecideMemory(r.Context(), actor(r), r.PathValue("id"), in.Accept, in.Note), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/agents/memory/{id}/retire", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.RetireMemory(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})

	// «طلبات تحديث الوكلاء»
	rt.Handle("GET /api/v1/agents/requests", ActView, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Requests(r.Context(), r.URL.Query().Get("status"))
		reply(w, err, 200, list(v))
	})
	rt.Handle("POST /api/v1/agents/requests/{id}/decide", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Accept bool   `json:"accept"`
			Note   string `json:"note"`
		}
		if decode(w, r, &in) {
			reply(w, s.DecideRequest(r.Context(), actor(r), r.PathValue("id"), in.Accept, in.Note), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/agents/requests/{id}/done", ActManage, func(w http.ResponseWriter, r *http.Request) {
		reply(w, s.MarkDone(r.Context(), actor(r), r.PathValue("id")), 200, ok)
	})

	// الصرف
	rt.Handle("GET /api/v1/agents/spend", ActView, func(w http.ResponseWriter, r *http.Request) {
		days, _ := strconv.Atoi(r.URL.Query().Get("days"))
		v, err := s.Spend(r.Context(), days)
		reply(w, err, 200, list(v))
	})

	// ═══ كمال (السكرتير) — صاحب agents.kamal_chat، وكل واحد محادثاته هو ═══
	rt.Handle("GET /api/v1/kamal/today", ActKamal, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.KamalSnapshot(r.Context(), actor(r))
		reply(w, err, 200, v)
	})
	rt.Handle("GET /api/v1/kamal/conversations", ActKamal, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.KamalConversations(r.Context(), actor(r))
		reply(w, err, 200, list(v))
	})
	rt.Handle("POST /api/v1/kamal/conversations", ActKamal, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Title string `json:"title"`
		}
		if decode(w, r, &in) {
			v, err := s.KamalNewConversation(r.Context(), actor(r), in.Title)
			reply(w, err, 201, v)
		}
	})
	rt.Handle("PATCH /api/v1/kamal/conversations/{id}", ActKamal, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Title string `json:"title"`
		}
		if decode(w, r, &in) {
			reply(w, s.KamalRename(r.Context(), actor(r), r.PathValue("id"), in.Title), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/kamal/conversations/{id}/close", ActKamal, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.KamalClose(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("GET /api/v1/kamal/conversations/{id}/messages", ActKamal, func(w http.ResponseWriter, r *http.Request) {
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		v, err := s.KamalHistory(r.Context(), actor(r), r.PathValue("id"), limit)
		reply(w, err, 200, list(v))
	})
	rt.Handle("POST /api/v1/kamal/message", ActKamal, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Text           string `json:"text"`
			ConversationID string `json:"conversationId"`
		}
		if decode(w, r, &in) {
			v, err := s.KamalMessage(r.Context(), actor(r), in.ConversationID, in.Text)
			reply(w, err, 200, v)
		}
	})
}

func forbiddenArOr(why string) string {
	if why == "" {
		return ""
	}
	return forbiddenAr(why)
}

func (s *Service) providerName() string {
	if s.Provider == nil {
		return "off"
	}
	return s.Provider.Name()
}
