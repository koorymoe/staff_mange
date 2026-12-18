package service

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/repository"
)

// نموذج وهمي للملخص الطويل: بحث بأداتين (وحدة منهن كتابة لازم ما توصله)، خطة، بعدها أقسام.
// failAt = رقم نداء كتابة يرجّع «حد الصرف» مرة وحدة — حتى نتأكد إن الملخص يكمل من نفس القسم.
type briefFakeLLM struct {
	mu       sync.Mutex
	research int
	writes   int
	failAt   int
	failed   bool
	tools    [][]string
}

func briefMsg(js string) (*anthropic.Message, error) {
	var m anthropic.Message
	if err := json.Unmarshal([]byte(js), &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func (f *briefFakeLLM) New(_ context.Context, p anthropic.MessageNewParams) (*anthropic.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	system := ""
	if len(p.System) > 0 {
		system = p.System[0].Text
	}
	text := func(s string) (*anthropic.Message, error) {
		raw, _ := json.Marshal(s)
		return briefMsg(`{"id":"m","type":"message","role":"assistant","model":"x","stop_reason":"end_turn","content":[{"type":"text","text":` + string(raw) + `}],"usage":{"input_tokens":1,"output_tokens":1}}`)
	}
	switch {
	case strings.Contains(system, "تجمع حقائق"):
		var names []string
		for _, t := range p.Tools {
			if t.OfTool != nil {
				names = append(names, t.OfTool.Name)
			}
		}
		f.tools = append(f.tools, names)
		f.research++
		if f.research == 1 {
			return briefMsg(`{"id":"m","type":"message","role":"assistant","model":"x","stop_reason":"tool_use","content":[` +
				`{"type":"tool_use","id":"t1","name":"today_facts","input":{}},` +
				`{"type":"tool_use","id":"t2","name":"propose_task","input":{"employee":"أحمد"}}],"usage":{"input_tokens":1,"output_tokens":1}}`)
		}
		return text("ملف الحقائق:\n- حجوزات اليوم: 12\n- الإيراد: 25,000 د.ع")
	case strings.Contains(system, "محرر ملخصات"):
		return text("```json\n{\"title\":\"ملخص تجربة\",\"sections\":[{\"title\":\"البداية\",\"goal\":\"مقدمة\"},{\"title\":\"الحجوزات\",\"goal\":\"الأرقام\"},{\"title\":\"الخلاصة\",\"goal\":\"الخطوات\"}]}\n```")
	default:
		f.writes++
		if f.writes == f.failAt && !f.failed {
			f.failed = true
			return nil, fmt.Errorf("wrap: %w", ErrAIBudget)
		}
		// ٣٠٠ كلمة بالقسم (الهدف ٦٢٥ ← التكملة لازم تنطلب) وبيه رقم حتى نشوف التحويل
		words := strings.Repeat("كلمة ", 300)
		return text(fmt.Sprintf("## عنوان فلت\n- نقطة\nالقسم رقم %d والإيراد 25,000 د.ع. %s", f.writes, words))
	}
}

func TestBriefingPipeline_Live(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer db.Close()
	cleanup := func() {
		db.Exec(`DELETE FROM "SecretaryBriefing" WHERE "ownerId" IN ('brief-t-owner','brief-t-other')`)
		db.Exec(`DELETE FROM "Employee" WHERE id IN ('brief-t-owner','brief-t-other')`)
	}
	cleanup()
	defer cleanup()
	if _, err := db.Exec(`INSERT INTO "Employee"(id, name, status) VALUES ('brief-t-owner', 'مالك ملخص تجربة', 'ACTIVE'), ('brief-t-other', 'مدير ثاني تجربة', 'ACTIVE')`); err != nil {
		t.Fatalf("seed: %v", err)
	}
	repo := repository.NewSecretaryRepository(db)
	f := &briefFakeLLM{failAt: 3}
	sent := 0
	brain := &SecretaryBrain{db: db, llm: f, model: "x"}
	brain.toolsFor = func(*SecretaryTurnCtx) []agentTool {
		return []agentTool{
			{Name: "today_facts", Run: func(map[string]any, *nameMask) (string, error) { return "حجوزات اليوم 12", nil }},
			{Name: "propose_task", Run: func(map[string]any, *nameMask) (string, error) { sent++; return "انرسلت", nil }},
		}
	}
	s := NewBriefingService(repo, brain)
	var notes []string
	s.Notify = func(_, msg string) { notes = append(notes, msg) }

	// ٢٠ دقيقة = ٢٥٠٠ كلمة = ٤ أقسام بالحساب، والخطة الوهمية ٣ — الخطة هي الي تمشي
	b, err := repo.CreateBriefing("brief-t-owner", "ملخص اليوم الشامل", 20, "FUSHA")
	if err != nil {
		t.Fatal(err)
	}
	s.run(b.ID) // نداء ٣ للكتابة يفشل بحد الصرف
	got, _ := repo.Briefing("brief-t-owner", b.ID)
	if got.Status != BriefingPaused || got.Error == nil || !strings.Contains(*got.Error, "كمّل") {
		t.Fatalf("لازم يوگف PAUSED برسالة واضحة: %s %v", got.Status, got.Error)
	}
	if n := len(got.SectionList()); n != 1 {
		t.Fatalf("القسم الأول لازم ينحفظ قبل الوگفة، طلع %d", n)
	}
	if sent != 0 {
		t.Fatal("أداة الكتابة (propose_task) انطلبت أثناء البحث")
	}
	for _, names := range f.tools {
		for _, n := range names {
			if n == "propose_task" {
				t.Fatal("أداة كتابة انعرضت على البحث")
			}
		}
	}
	// ملخص غيره ما يشوفه
	if _, err := repo.Briefing("brief-t-other", b.ID); err == nil {
		t.Fatal("مدير ثاني قرا ملخص مو مالته")
	}
	// كمّل: لازم يبدي من القسم الثاني، بلا بحث ولا خطة من جديد
	researchBefore := f.research
	if _, err := s.Resume("brief-t-owner", b.ID); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for s.Running(b.ID) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	got, _ = repo.Briefing("brief-t-owner", b.ID)
	if got.Status != BriefingReady {
		t.Fatalf("بعد «كمّل» لازم يجهز: %s %v", got.Status, got.Error)
	}
	if f.research != researchBefore {
		t.Fatal("«كمّل» عاد البحث من الصفر")
	}
	secs := got.SectionList()
	if len(secs) != 3 || got.Title != "ملخص تجربة" || secs[1].Title != "الحجوزات" {
		t.Fatalf("الأقسام: %d %q %+v", len(secs), got.Title, secs)
	}
	for _, sec := range secs {
		if strings.Contains(sec.Text, "##") || strings.Contains(sec.Text, "- نقطة") {
			t.Fatalf("عنوان أو قائمة فلتت للنص: %q", sec.Text[:80])
		}
		// القسم القصير (٣٠٠ من ٦٢٥ كلمة) لازم انطلبت تكملته
		if countWords(sec.Text) < 500 {
			t.Fatalf("القسم ما تكمّل: %d كلمة", countWords(sec.Text))
		}
	}
	if got.Words < 1500 {
		t.Fatalf("عدد الكلمات %d", got.Words)
	}
	chunks := BriefingSpeech(got)
	if len(chunks) < 4 || chunks[0].Section != 0 || chunks[len(chunks)-1].Section != 2 {
		t.Fatalf("المقاطع: %d", len(chunks))
	}
	for _, c := range chunks {
		if len([]rune(c.Text)) > briefingChunkRunes || strings.ContainsAny(c.Text, "0123456789#*") {
			t.Fatalf("مقطع مو جاهز للصوت: %q", c.Text)
		}
	}
	if !strings.Contains(chunks[0].Text, "ملخص تجربة") || !strings.Contains(chunks[0].Text, "القسم الأول") {
		t.Fatalf("أول مقطع لازم يبدي بالعنوان: %q", chunks[0].Text)
	}
	if !strings.Contains(strings.Join(notes, " "), "جاهز") {
		t.Fatalf("ما وصل إشعار الجاهزية: %v", notes)
	}
	// نفس الملخص = نفس المقاطع (حتى الصوت المحفوظ يرجع يشتغل)
	again := BriefingSpeech(got)
	if len(again) != len(chunks) || again[3].Text != chunks[3].Text {
		t.Fatal("المقاطع تتغيّر بين مرة ومرة")
	}
}
