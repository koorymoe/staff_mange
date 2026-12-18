package service

import (
	"errors"
	"net"
	"regexp"
	"strings"
	"sync"
	"time"
)

// ═══ 🩺 صحة الأذن (ع 12-18 «ليش من ندز بصمه لكمال ميفهمها؟») ═══
// لما كل المزوّدات تفشل، كمال يگول «ما گدرت أفهم البصمة» بس — والسبب يضيع بسجل الخادم.
// هنا كل مزوّد يحفظ آخر نجاح وآخر فشل ونوعه (مفتاح مرفوض، رصيد خالص، مهلة، ما فهم…)،
// وشاشة «الصوت» بكمال تعرضها للمالك حتى يعرف شنو يصلّح بلا ما يفتح السجلات.

// EarStat حالة مزوّد واحد.
type EarStat struct {
	LastOK   *time.Time `json:"lastOk,omitempty"`
	LastFail *time.Time `json:"lastFail,omitempty"`
	// Kind نوع آخر فشل: key | quota | timeout | empty | model | network | other
	Kind   string `json:"kind,omitempty"`
	Detail string `json:"detail,omitempty"`
	OK     int    `json:"ok"`
	Fails  int    `json:"fails"`
}

var earHealth = struct {
	mu sync.Mutex
	m  map[string]*EarStat
}{m: map[string]*EarStat{}}

var earCodeRe = regexp.MustCompile(`\b(\d{3})\b`)

// EarFailKind يصنّف خطأ المزوّد.
func EarFailKind(err error) string {
	if err == nil {
		return ""
	}
	var ne net.Error
	if errors.As(err, &ne) && !ne.Timeout() {
		return "network"
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "تجاوز المهلة") || strings.Contains(msg, "deadline exceeded") || strings.Contains(msg, "Timeout"):
		return "timeout"
	case strings.Contains(msg, "ما فهم") || strings.Contains(msg, "فارغ"):
		return "empty"
	}
	if m := earCodeRe.FindStringSubmatch(msg); m != nil {
		switch m[1] {
		case "401", "403":
			return "key"
		case "402", "429":
			return "quota"
		case "400", "404", "415", "422":
			return "model"
		}
		if m[1][0] == '5' {
			return "network"
		}
	}
	if strings.Contains(msg, "no such host") || strings.Contains(msg, "connection") || strings.Contains(msg, "EOF") {
		return "network"
	}
	return "other"
}

func recordEar(name string, err error) {
	now := time.Now()
	earHealth.mu.Lock()
	defer earHealth.mu.Unlock()
	s := earHealth.m[name]
	if s == nil {
		s = &EarStat{}
		earHealth.m[name] = s
	}
	if err == nil {
		s.LastOK = &now
		s.OK++
		return
	}
	s.LastFail = &now
	s.Fails++
	s.Kind = EarFailKind(err)
	s.Detail = short([]byte(err.Error()))
}

// EarHealth نسخة من حالة كل المزوّدات.
func EarHealth() map[string]EarStat {
	earHealth.mu.Lock()
	defer earHealth.mu.Unlock()
	out := make(map[string]EarStat, len(earHealth.m))
	for k, v := range earHealth.m {
		out[k] = *v
	}
	return out
}
