package workflow

import (
	"context"
	"sync"
	"time"
)

// ═══ النائب وقت إجازة المدير (ATTENDANCE ٦.٣ — دازاي 12-02، اللائحة م1/ف6) ═══
//
// كرسي كل ماسكيه (غير صاحب الطلب) بإجازة معتمدة **يوم كامل** اليوم ← الطلب يروح لنائب الكرسي
// (منصب «نائب مدير إدارة» أو «نائب رئيس وحدة» يرجع لنفس الكرسي بنفس الوحدة) إذا النائب موجود ومو بإجازة،
// وينسجل بالخطوات ليش. ماكو نائب (أو هو صاحب الطلب أو بإجازة هم) = يبقى عند الكرسي مثل قبل.
// الوكالة اليدوية بالهيكل تبقى أقوى: اللي ماسك الكرسي بالوكالة مو بإجازة فالطلب يوصله.

// Querier اللي يقرا منه مصدر الإجازات (المعاملة نفسها أو القاعدة).
type Querier = q

// AwayFunc يرجع منو من هالحسابات بإجازة يوم كامل معتمدة بهاليوم.
type AwayFunc func(ctx context.Context, x Querier, accounts []string, day time.Time) (map[string]bool, error)

var (
	awayMu sync.RWMutex
	awayFn AwayFunc
)

// RegisterAway ينادى من init() بتطبيق الإجازات. مرة وحدة بس.
func RegisterAway(f AwayFunc) {
	awayMu.Lock()
	defer awayMu.Unlock()
	if awayFn != nil {
		panic("workflow: مصدر الإجازات مسجل مرتين")
	}
	awayFn = f
}

// allAway كل الحسابات بإجازة اليوم؟ (قائمة فاضية = لا)
func (s *Service) allAway(ctx context.Context, x q, ids []string) (bool, error) {
	awayMu.RLock()
	f := awayFn
	awayMu.RUnlock()
	if f == nil || len(ids) == 0 {
		return false, nil
	}
	m, err := f(ctx, x, ids, s.today())
	if err != nil {
		return false, err
	}
	for _, id := range ids {
		if !m[id] {
			return false, nil
		}
	}
	return true, nil
}

// deputyOf نائب الكرسي بالهيكل الفعال. nil = ماكو.
func deputyOf(ctx context.Context, x q, p *pos) (*pos, error) {
	return onePos(ctx, x, `p.reports_to = $1 AND p.unit_id = $2 AND p.kind_code IN ('deputy_division_manager', 'unit_deputy')`, p.ID, p.Unit)
}

// coverFor إذا ماسكي الكرسي (avail) كلهم بإجازة اليوم ونائبه موجود وبيه أحد مو بإجازة = النائب. وإلا nil.
func (s *Service) coverFor(ctx context.Context, x q, r row, cand *pos, avail []string) (*pos, error) {
	gone, err := s.allAway(ctx, x, avail)
	if err != nil || !gone {
		return nil, err
	}
	d, err := deputyOf(ctx, x, cand)
	if err != nil || d == nil {
		return nil, err
	}
	hs, err := s.holders(ctx, x, d.ID)
	if err != nil {
		return nil, err
	}
	dav := without(without(hs, r.RequestedBy), r.OpenedBy)
	if len(dav) == 0 {
		return nil, nil
	}
	if gone, err := s.allAway(ctx, x, dav); err != nil || gone {
		return nil, err
	}
	return d, nil
}
