package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// المزوّد الحقيقي: المفتاح بالهيدر، الموديل المختصر يتحوّل لرمزه، والرد والاستهلاك ينقرون صح. بلا شبكة.
func TestClaudeProvider(t *testing.T) {
	var got map[string]any
	var key string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key = r.Header.Get("x-api-key")
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &got)
		w.Write([]byte(`{"content":[{"type":"text","text":"هلا"}],"stop_reason":"end_turn","usage":{"input_tokens":12,"output_tokens":3}}`))
	}))
	defer srv.Close()
	c := &Claude{Key: "k-test", URL: srv.URL}
	res, err := c.Complete(context.Background(), Request{Model: "haiku", System: "س", Messages: []Message{{Role: "user", Text: "شلونك"}}, MaxOut: 100})
	if err != nil || res.Text != "هلا" || res.TokensIn != 12 || res.TokensOut != 3 || key != "k-test" || got["model"] != "claude-haiku-5-5" || got["system"] != "س" {
		t.Fatalf("%v %+v %q %v", err, res, key, got)
	}
	if _, err := c.Complete(context.Background(), Request{Model: "gpt"}); err == nil {
		t.Error("موديل مو معروف انقبل")
	}
	t.Setenv("ANTHROPIC_API_KEY", "")
	if FromEnv().Name() != "off" {
		t.Error("بلا مفتاح لازم Off")
	}
}
