package ear_test

import (
	"context"
	"net/url"
	"testing"

	"alamani/internal/apps/ear"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

func TestEar(t *testing.T) {
	var s *ear.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		s = ear.New(e.DB)
		ear.Mount(rt, s)
	})
	if err := s.Seed(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := s.Seed(context.Background()); err != nil { // مرتين = نفس الشي
		t.Fatal("TestRule_Ear_SeedTwice: ", err)
	}
	_, tok := e.Staff("ali", "علي")
	e.Expect(tok, 404, "GET", "/api/v1/ear", nil, "TestRule_Ear_GlobalOnly")

	l := e.Must(e.Owner, 200, "GET", "/api/v1/ear", nil)
	if l["total"].(float64) < 100 || len(l["fixes"].([]any)) < 10 {
		t.Errorf("TestRule_Ear_Seeded: %v كلمة", l["total"])
	}
	e.Must(e.Owner, 200, "POST", "/api/v1/ear/terms", map[string]string{"term": "سويچ بو إي", "meaning": "سويچ يغذي الكاميرات", "heardAs": "سوتش بوي"})
	e.Expect(e.Owner, 400, "POST", "/api/v1/ear/terms", map[string]string{"term": "x"}, "TestRule_Ear_TermLength")
	e.Expect(e.Owner, 400, "POST", "/api/v1/ear/terms", map[string]string{"term": "راوتر", "heardAs": "راوتر"}, "TestRule_Ear_FixNotSame")
	e.Expect(e.Owner, 400, "POST", "/api/v1/ear/terms", map[string]any{"term": "راوتر", "extra": 1}, "TestRule_Ear_StrictJSON")

	l = e.Must(e.Owner, 200, "GET", "/api/v1/ear?q="+url.QueryEscape("بو إي")+"&source=OWNER", nil)
	terms := l["terms"].([]any)
	if len(terms) != 1 {
		t.Fatalf("TestRule_Ear_Learned: %v", terms)
	}
	id := terms[0].(map[string]any)["id"].(string)
	e.Expect(e.Owner, 400, "POST", "/api/v1/ear/terms/stop", map[string]string{"id": id}, "TestRule_Ear_StopNeedsReason")
	e.Must(e.Owner, 200, "POST", "/api/v1/ear/terms/stop", map[string]string{"id": id, "reason": "انكتبت غلط"})
	e.Expect(e.Owner, 404, "POST", "/api/v1/ear/terms/stop", map[string]string{"id": id, "reason": "مرة ثانية"}, "TestRule_Ear_StopOnce")
	var active bool
	e.DB.QueryRow(`SELECT active FROM voice_terms WHERE id = $1`, id).Scan(&active)
	if active {
		t.Error("TestRule_Ear_NoDelete: ما انشالت")
	}
	// الإعادة ترجّعها
	e.Must(e.Owner, 200, "POST", "/api/v1/ear/terms", map[string]string{"term": "سويچ بو إي"})
	e.DB.QueryRow(`SELECT active FROM voice_terms WHERE id = $1`, id).Scan(&active)
	if !active {
		t.Error("TestRule_Ear_Relearn: ما رجعت")
	}
	var n int
	e.DB.QueryRow(`SELECT count(*) FROM audit_log WHERE target_type = 'voice_term'`).Scan(&n)
	if n != 3 {
		t.Errorf("TestRule_Ear_Audited: %d", n)
	}
}
