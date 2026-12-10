package handler

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
	"staffmange-api/internal/middleware"
	"staffmange-api/internal/repository"
	"staffmange-api/internal/service"
)

// (12-08 لوفي) «يكمل سماع البصمة، يگلي انقطع الاتصال بعد كذا ثانية» — السيرفر بنفس
// مهل main.go (ReadTimeout/WriteTimeout) بس مصغّرة: ١٥ث→٥٠٠م.ث، ٣٠ث→١ث.
// والـSTT الوهمي ياخذ أطول من الـWriteTimeout، مثل Gemini/Whisper بالبصمة الطويلة.
// يحتاج TEST_DATABASE_URL (avgtest_voice2).

const (
	tsReadTimeout  = 500 * time.Millisecond
	tsWriteTimeout = time.Second
	tsProxyIdle    = 800 * time.Millisecond // proxy_read_timeout 60s مصغّرة
	slowSTT        = 1600 * time.Millisecond
)

type sleepSTT struct {
	d    time.Duration
	text string
	err  error
}

func (s sleepSTT) Transcribe(ctx context.Context, _ []byte, _ string) (string, error) {
	select {
	case <-time.After(s.d):
	case <-ctx.Done():
		return "", ctx.Err()
	}
	return s.text, s.err
}

type streamBrain struct {
	think time.Duration
	mu    sync.Mutex
	got   []string
}

func (b *streamBrain) Reply(ctx context.Context, t service.SecretaryTurn) (*service.SecretaryResult, error) {
	b.mu.Lock()
	b.got = append(b.got, t.Text)
	b.mu.Unlock()
	if t.Emit != nil {
		t.Emit(service.AgentEvent{Type: "thinking", Text: "دا أفكر"})
	}
	if b.think > 0 {
		select {
		case <-time.After(b.think):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if t.Emit != nil {
		t.Emit(service.AgentEvent{Type: "text", Text: "تدلل"})
	}
	return &service.SecretaryResult{Reply: "تدلل سيدنا: " + t.Text}, nil
}

// wrapWriter مثل statusWriter بالميدل وير — حتى نتأكد ResponseController يعبره بـUnwrap.
type wrapWriter struct{ http.ResponseWriter }

func (w *wrapWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

type voiceStreamEnv struct {
	db    *sqlx.DB
	repo  *repository.SecretaryRepository
	h     *SecretaryHandler
	brain *streamBrain
	srv   *httptest.Server
	me    string
}

func newVoiceStreamEnv(t *testing.T, stt sleepSTT) *voiceStreamEnv {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL (avgtest_voice2)")
	}
	db := sqlx.MustConnect("postgres", url)
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	const me = "svs-owner"
	clean := func() { db.Exec(`DELETE FROM "Employee" WHERE id = $1`, me) }
	clean()
	t.Cleanup(clean)
	db.MustExec(`INSERT INTO "Employee" (id, name, role, status) VALUES ($1, 'مالك تجربة البث', 'OWNER', 'ACTIVE')`, me)

	repo := repository.NewSecretaryRepository(db)
	h := NewSecretaryHandler(repo, repository.NewEmployeeRepository(db), nil, nil, nil)
	brain := &streamBrain{}
	h.SetBrain(brain)
	h.SetSTT(stt)
	h.SetVoiceProviders("slow", []service.NamedSTT{{Name: "slow", P: stt, Timeout: 30 * time.Second}}, nil)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/secretary/message", h.Message)
	mux.HandleFunc("POST /api/voice/compare/{id}", h.CompareVoice)
	auth := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.WithContext(context.WithValue(r.Context(), middleware.ContextEmployeeID, me))
		mux.ServeHTTP(&wrapWriter{w}, r)
	})
	srv := httptest.NewUnstartedServer(auth)
	// نفس main.go بالضبط بس مصغّرة
	srv.Config.ReadTimeout = tsReadTimeout
	srv.Config.ReadHeaderTimeout = tsReadTimeout
	srv.Config.WriteTimeout = tsWriteTimeout
	srv.Config.IdleTimeout = 2 * time.Second
	srv.Start()
	t.Cleanup(srv.Close)
	return &voiceStreamEnv{db: db, repo: repo, h: h, brain: brain, srv: srv, me: me}
}

func fakeWav() []byte { return append([]byte("RIFF\x24\x00\x00\x00WAVEfmt "), make([]byte, 2048)...) }

func voiceBody(t *testing.T, convID string) (*bytes.Buffer, string) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	if convID != "" {
		_ = mw.WriteField("conversationId", convID)
	}
	fw, _ := mw.CreateFormFile("file", "voice")
	_, _ = fw.Write(fakeWav())
	_ = mw.Close()
	return &body, mw.FormDataContentType()
}

type sseLog struct {
	events []map[string]any
	pings  int
	err    error
}

func (l sseLog) types() []string {
	out := make([]string, 0, len(l.events))
	for _, e := range l.events {
		s, _ := e["type"].(string)
		out = append(out, s)
	}
	return out
}

func (l sseLog) find(typ string) map[string]any {
	for _, e := range l.events {
		if e["type"] == typ {
			return e
		}
	}
	return nil
}

// readSSE يقرا البث كله لحد ما يسكر (أو ينقطع) — مثل readAIStream بالواجهة.
func readSSE(t *testing.T, res *http.Response) sseLog {
	t.Helper()
	defer res.Body.Close()
	var out sseLog
	sc := bufio.NewScanner(res.Body)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, ": ping"):
			out.pings++
		case strings.HasPrefix(line, "data: "):
			var ev map[string]any
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &ev); err != nil {
				t.Fatalf("حدث مو JSON: %q", line)
			}
			out.events = append(out.events, ev)
		}
	}
	out.err = sc.Err()
	return out
}

// idleConn مثل proxy_read_timeout بـnginx (افتراضي ٦٠ث): إذا ما وصل ولا بايت من
// السيرفر خلال المهلة — قبل الترويسات أو بين قطعتين — الاتصال ينقطع.
type idleConn struct {
	net.Conn
	idle time.Duration
}

func (c *idleConn) Read(p []byte) (int, error) {
	_ = c.Conn.SetReadDeadline(time.Now().Add(c.idle))
	return c.Conn.Read(p)
}

// nginxClient عميل يمر «كأنه» من nginx: ٦٠ث مصغّرة لـ٨٠٠م.ث.
func nginxClient() *http.Client {
	var d net.Dialer
	return &http.Client{Transport: &http.Transport{DisableKeepAlives: true,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			c, err := d.DialContext(ctx, network, addr)
			if err != nil {
				return nil, err
			}
			return &idleConn{Conn: c, idle: tsProxyIdle}, nil
		}}}
}

func post(t *testing.T, url, ct string, body io.Reader) *http.Response {
	t.Helper()
	return postWith(t, http.DefaultClient, url, ct, body)
}

func postWith(t *testing.T, c *http.Client, url, ct string, body io.Reader) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, url, body)
	req.Header.Set("Content-Type", ct)
	res, err := c.Do(req)
	if err != nil {
		t.Fatalf("الطلب فشل: %v", err)
	}
	return res
}

// البصمة الي تحويلها ياخذ أطول من WriteTimeout: لازم توصل status ثم ping ثم transcript ثم done.
func TestSecretaryVoiceStreamSurvivesTimeouts_Live(t *testing.T) {
	secretaryHeartbeat = 200 * time.Millisecond
	t.Cleanup(func() { secretaryHeartbeat = 10 * time.Second })
	env := newVoiceStreamEnv(t, sleepSTT{d: slowSTT, text: "شنو صار بحجز الكرادة"})
	env.brain.think = 1200 * time.Millisecond // تفكير ساكت أطول من مهلة الوسيط، والكل أطول من WriteTimeout

	body, ct := voiceBody(t, "")
	res := postWith(t, nginxClient(), env.srv.URL+"/api/secretary/message?stream=1", ct, body)
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("لازم بث: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	log := readSSE(t, res)
	types := log.types()
	if len(types) == 0 || types[0] != "status" {
		t.Fatalf("أول حدث لازم status (وصلت البصمة): %v (err=%v)", types, log.err)
	}
	if s, _ := log.events[0]["text"].(string); !strings.Contains(s, "وصلت البصمة") {
		t.Fatalf("نص الحالة: %q", s)
	}
	if log.pings < 2 {
		t.Fatalf("لازم نبض أثناء التحويل والتفكير: %d (%v)", log.pings, types)
	}
	tr := log.find("transcript")
	if tr == nil || tr["text"] != "شنو صار بحجز الكرادة" {
		t.Fatalf("لازم transcript: %v", types)
	}
	done := log.find("done")
	if done == nil {
		t.Fatalf("البث انقطع قبل done: %v (err=%v)", types, log.err)
	}
	msg, _ := done["message"].(map[string]any)
	if msg["reply"] != "تدلل سيدنا: شنو صار بحجز الكرادة" || msg["transcript"] != "شنو صار بحجز الكرادة" {
		t.Fatalf("done: %v", msg)
	}
	// الترتيب: status قبل transcript قبل done
	idx := map[string]int{}
	for i, s := range types {
		if _, ok := idx[s]; !ok {
			idx[s] = i
		}
	}
	if !(idx["status"] < idx["transcript"] && idx["transcript"] < idx["done"]) {
		t.Fatalf("ترتيب الأحداث: %v", types)
	}
}

// الرفع البطيء (أبطأ من ReadTimeout) لازم يوصل — مو «البصمة أطول من المسموح».
func TestSecretaryVoiceSlowUpload_Live(t *testing.T) {
	env := newVoiceStreamEnv(t, sleepSTT{text: "رفع بطيء"})
	body, ct := voiceBody(t, "")
	raw := body.Bytes()
	pr, pw := io.Pipe()
	go func() {
		// نص البصمة هسه والباقي بعد أطول من ReadTimeout (موبايل ضعيف)
		_, _ = pw.Write(raw[:len(raw)/2])
		time.Sleep(tsReadTimeout + 400*time.Millisecond)
		_, _ = pw.Write(raw[len(raw)/2:])
		_ = pw.Close()
	}()
	res := post(t, env.srv.URL+"/api/secretary/message", ct, pr)
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || !strings.Contains(string(b), "رفع بطيء") {
		t.Fatalf("الرفع البطيء: %d %s", res.StatusCode, b)
	}
}

// بعد ما ينفتح البث، الفشل ينرسل حدث error بنفس رسالة اليوم.
func TestSecretaryVoiceStreamErrorAfterOpen_Live(t *testing.T) {
	env := newVoiceStreamEnv(t, sleepSTT{d: 50 * time.Millisecond, err: errors.New("stt down")})
	body, ct := voiceBody(t, "")
	log := readSSE(t, post(t, env.srv.URL+"/api/secretary/message?stream=1", ct, body))
	if types := log.types(); len(types) != 2 || types[0] != "status" || types[1] != "error" {
		t.Fatalf("فشل التحويل بعد الفتح: %v", types)
	}
	if e := log.find("error"); e["text"] != "ما گدرت أفهم البصمة — عيدها أو اكتب" {
		t.Fatalf("رسالة الخطأ: %v", e)
	}

	// محادثة مو موجودة (بصمة) → error بعد status
	env2 := newVoiceStreamEnv(t, sleepSTT{text: "هلو"})
	body, ct = voiceBody(t, "00000000-0000-0000-0000-000000000000")
	log = readSSE(t, post(t, env2.srv.URL+"/api/secretary/message?stream=1", ct, body))
	if e := log.find("error"); e == nil || e["text"] != "المحادثة غير موجودة" || log.find("done") != nil {
		t.Fatalf("محادثة مو موجودة: %v", log.events)
	}
	// نص بمحادثة مو موجودة بالبث → error event
	log = readSSE(t, post(t, env2.srv.URL+"/api/secretary/message?stream=1", "application/json",
		strings.NewReader(`{"text":"هلا","conversationId":"00000000-0000-0000-0000-000000000000"}`)))
	if e := log.find("error"); e == nil || e["text"] != "المحادثة غير موجودة" {
		t.Fatalf("نص بمحادثة مو موجودة: %v", log.events)
	}
}

// وضع JSON (بلا stream) نفس الأكواد والرسائل.
func TestSecretaryMessageJSONUnchanged_Live(t *testing.T) {
	env := newVoiceStreamEnv(t, sleepSTT{text: "بصمة عادية"})
	call := func(ct string, body io.Reader) (int, map[string]any) {
		t.Helper()
		res := post(t, env.srv.URL+"/api/secretary/message", ct, body)
		defer res.Body.Close()
		if !strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") {
			t.Fatalf("لازم JSON: %s", res.Header.Get("Content-Type"))
		}
		var out map[string]any
		_ = json.NewDecoder(res.Body).Decode(&out)
		return res.StatusCode, out
	}
	if code, out := call("application/json", strings.NewReader(`{"text":"شكو ماكو"}`)); code != 200 || out["reply"] != "تدلل سيدنا: شكو ماكو" || out["messageId"] == nil {
		t.Fatalf("نص: %d %v", code, out)
	}
	if code, out := call("application/json", strings.NewReader(`{"text":"  "}`)); code != 400 || out["error"] != "الرسالة فارغة" {
		t.Fatalf("فاضي: %d %v", code, out)
	}
	if code, out := call("application/json", strings.NewReader(`{bad`)); code != 400 || out["error"] != "طلب غير صالح" {
		t.Fatalf("مو JSON: %d %v", code, out)
	}
	if code, out := call("application/json", strings.NewReader(`{"text":"هلا","conversationId":"00000000-0000-0000-0000-000000000000"}`)); code != 404 || out["error"] != "المحادثة غير موجودة" {
		t.Fatalf("محادثة: %d %v", code, out)
	}
	body, ct := voiceBody(t, "")
	if code, out := call(ct, body); code != 200 || out["transcript"] != "بصمة عادية" {
		t.Fatalf("بصمة: %d %v", code, out)
	}
	// فشل التحويل بلا بث = 502 مثل اليوم
	env.h.SetVoiceProviders("bad", []service.NamedSTT{{Name: "bad", P: sleepSTT{err: errors.New("x")}}}, nil)
	body, ct = voiceBody(t, "")
	if code, out := call(ct, body); code != 502 || out["error"] != "ما گدرت أفهم البصمة — عيدها أو اكتب" {
		t.Fatalf("فشل تحويل: %d %v", code, out)
	}
}

// رسالة الخطأ صادقة: الكبيرة «أطول من المسموح»، والمقطوعة «ما وصلت كاملة».
func TestSecretaryVoiceUploadErrorsHonest(t *testing.T) {
	h := NewSecretaryHandler(nil, nil, nil, nil, nil)
	h.SetSTT(sleepSTT{text: "x"})
	call := func(body []byte, ct string) (int, string) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/api/secretary/message", bytes.NewReader(body))
		r.Header.Set("Content-Type", ct)
		h.Message(w, r)
		var out map[string]string
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out["error"]
	}
	// كبيرة
	var big bytes.Buffer
	mw := multipart.NewWriter(&big)
	fw, _ := mw.CreateFormFile("file", "voice")
	_, _ = fw.Write(make([]byte, maxVoiceBytes+128<<10))
	_ = mw.Close()
	if code, msg := call(big.Bytes(), mw.FormDataContentType()); code != 400 || msg != "البصمة أطول من المسموح (٣ دقايق)" {
		t.Fatalf("كبيرة: %d %q", code, msg)
	}
	// مقطوعة بالنص (النت انقطع)
	body, ct := voiceBody(t, "")
	cut := body.Bytes()[:body.Len()/2]
	if code, msg := call(cut, ct); code != 400 || msg != "البصمة ما وصلت كاملة — النت ضعيف، عيد الإرسال" {
		t.Fatalf("مقطوعة: %d %q", code, msg)
	}
}

// «قارن» نفس النمط: مزوّدات أبطأ من WriteTimeout/ReadTimeout لازم ترجع نتيجة.
func TestSecretaryCompareVoiceSlow_Live(t *testing.T) {
	env := newVoiceStreamEnv(t, sleepSTT{d: slowSTT, text: "قارن"})
	conv, err := env.repo.LatestConversation(env.me)
	if err != nil {
		t.Fatal(err)
	}
	id, err := env.repo.SaveMessageIn(&conv.ID, env.me, "user", "بصمة", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	env.repo.SaveAudio(id, "audio/wav", fakeWav())
	res := post(t, env.srv.URL+"/api/voice/compare/"+id, "application/json", nil)
	defer res.Body.Close()
	var out struct {
		Results []service.STTResult `json:"results"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil || res.StatusCode != 200 {
		t.Fatalf("قارن: %d %v", res.StatusCode, err)
	}
	if len(out.Results) != 1 || out.Results[0].Text != "قارن" || out.Results[0].Error != "" {
		t.Fatalf("نتيجة قارن: %+v", out.Results)
	}
}

// (12-08 مراجعة) المهل الطويلة لمسار الرسالة بس: نفس الاتصال (keep-alive) بعد رسالة كمال
// يرجع لمهل السيرفر العامة بالطلب الجاي، والمسارات الثانية تضل محمية (slow-loris).
func TestSecretaryDeadlinesStayPerRoute_Live(t *testing.T) {
	env := newVoiceStreamEnv(t, sleepSTT{text: "x"})
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/secretary/message", env.h.Message)
	mux.HandleFunc("GET /api/other/slow", func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(tsWriteTimeout + 300*time.Millisecond)
		_, _ = w.Write([]byte("late"))
	})
	mux.HandleFunc("POST /api/other/echo", func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "read", http.StatusBadRequest)
			return
		}
		_, _ = w.Write(b)
	})
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.WithContext(context.WithValue(r.Context(), middleware.ContextEmployeeID, env.me))
		mux.ServeHTTP(&wrapWriter{w}, r)
	}))
	srv.Config.ReadTimeout = tsReadTimeout
	srv.Config.ReadHeaderTimeout = tsReadTimeout
	srv.Config.WriteTimeout = tsWriteTimeout
	srv.Config.IdleTimeout = 5 * time.Second
	srv.Start()
	t.Cleanup(srv.Close)
	client := &http.Client{Transport: &http.Transport{MaxConnsPerHost: 1, MaxIdleConnsPerHost: 1}}

	res := postWith(t, client, srv.URL+"/api/secretary/message", "application/json", strings.NewReader(`{"text":"هلو"}`))
	_, _ = io.Copy(io.Discard, res.Body)
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("الرسالة: %d", res.StatusCode)
	}
	var reused bool
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/other/slow", nil)
	req = req.WithContext(httptrace.WithClientTrace(req.Context(), &httptrace.ClientTrace{
		GotConn: func(i httptrace.GotConnInfo) { reused = reused || i.Reused }})) // GET يتعاد على اتصال جديد بعد EOF
	if res, err := client.Do(req); err == nil {
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if string(b) == "late" {
			t.Fatalf("مسار ثاني عبر WriteTimeout (المهلة الطويلة تسربت؟) reused=%v", reused)
		}
	}
	if !reused {
		t.Fatalf("لازم نفس الاتصال حتى نثبت إن المهلة ترجع للعامة")
	}

	// رفع بطيء لمسار ثاني: ReadTimeout العامة تقطعه
	pr, pw := io.Pipe()
	go func() {
		_, _ = pw.Write([]byte("نص"))
		time.Sleep(tsReadTimeout + 400*time.Millisecond)
		_, _ = pw.Write([]byte("الباقي"))
		_ = pw.Close()
	}()
	req, _ = http.NewRequest(http.MethodPost, srv.URL+"/api/other/echo", pr)
	if res, err := http.DefaultClient.Do(req); err == nil {
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode == 200 && string(b) == "نصالباقي" {
			t.Fatalf("مسار ثاني قبل رفع أبطأ من ReadTimeout")
		}
	}
}
