package service

import (
	"sync"
	"sync/atomic"
	"time"
)

// ═══ وقائع التقييم المشتركة (ك 12-01 — شاشات التقييم چانت ترجّع 504) ═══
// بند الفلوس واستغلال الدوام ينحسبون للشركة كلها، وچانوا ينحسبون من جديد لكل موظف ولكل شهر.
// هسه ينحسبون مرة وحدة وينحفظون boardTTL (نفس مدة اللوحة)، والطلبات الي تجي سوة تنتظر نفس الحساب.
// InvalidateBoard يزيد scoreGen، فالمحفوظ القديم ما ينقري بعد أي تغيير.

var scoreGen atomic.Uint64

type memoEntry[V any] struct {
	mu  sync.Mutex
	at  time.Time
	gen uint64
	val V
	ok  bool
}

type scoreMemo[V any] struct {
	mu      sync.Mutex
	entries map[string]*memoEntry[V]
}

// get يرجّع المحفوظ أو يحسبه. keep=false (خطأ أو فاضي) ما ينحفظ.
func (m *scoreMemo[V]) get(key string, calc func() (v V, keep bool, err error)) (V, error) {
	m.mu.Lock()
	if m.entries == nil {
		m.entries = map[string]*memoEntry[V]{}
	}
	e := m.entries[key]
	if e == nil {
		if len(m.entries) >= 200 { // فترات تغيير الأدوار مفاتيحها كثيرة — ما نخليها تكبر بلا حد
			m.entries = map[string]*memoEntry[V]{}
		}
		e = &memoEntry[V]{}
		m.entries[key] = e
	}
	m.mu.Unlock()

	e.mu.Lock()
	defer e.mu.Unlock()
	gen := scoreGen.Load()
	if e.ok && e.gen == gen && time.Since(e.at) < boardTTL {
		return e.val, nil
	}
	e.ok = false
	v, keep, err := calc()
	if err == nil && keep {
		// gen من قبل الحساب: إذا انمسح المحفوظ بنص الحساب، هالنتيجة ما تنقري بعدها
		e.val, e.at, e.gen, e.ok = v, time.Now(), gen, true
	}
	return v, err
}
