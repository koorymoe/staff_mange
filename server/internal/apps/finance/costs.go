package finance

import (
	"context"
	"database/sql"
	"time"

	"alamani/internal/platform/clock"
)

// Costs مصاريف فترة من الأموال (الرواتب ٧.١٢ / ٧.١٤) — الدالة الوحيدة. الملغي والمعلّق والمرفوض ما ينحسب أبداً.
type Costs struct {
	Expenses        int64 `json:"expenses"`        // ٣ المصاريف الموافق عليها (بيوم الصرف)
	Vouchers        int64 `json:"vouchers"`        // ٥ السندات الصادرة بلا سندات المشاريع
	ProjectVouchers int64 `json:"projectVouchers"` // ٥.٣ سندات المشاريع الصادرة
	Petty           int64 `json:"petty"`           // ٤ صرف الدوّار المقبول بالتسوية
}

// CostsOf from/to: حدود الفترة (بغداد). الأيام تنقارن كتواريخ (مثل RevenueOf).
func CostsOf(ctx context.Context, x interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, from, to time.Time) (c Costs, err error) {
	err = x.QueryRowContext(ctx, `SELECT
		(SELECT COALESCE(sum(amount), 0) FROM expenses WHERE status = 'approved' AND spent_on >= $3::date AND spent_on < $4::date),
		(SELECT COALESCE(sum(amount), 0) FROM vouchers WHERE status = 'issued' AND project_id IS NULL AND paid_at >= $1 AND paid_at < $2),
		(SELECT COALESCE(sum(amount), 0) FROM vouchers WHERE status = 'issued' AND project_id IS NOT NULL AND paid_at >= $1 AND paid_at < $2),
		(SELECT COALESCE(-sum(amount), 0) FROM petty_moves WHERE kind = 'spend' AND review = 'approved' AND at >= $1 AND at < $2)`,
		from, to, from.In(clock.Baghdad).Format("2006-01-02"), to.In(clock.Baghdad).Format("2006-01-02")).
		Scan(&c.Expenses, &c.Vouchers, &c.ProjectVouchers, &c.Petty)
	return
}
