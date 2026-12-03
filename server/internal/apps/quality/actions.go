package quality

import (
	"context"
	"database/sql"
	"time"

	"alamani/internal/apps/org"
	"alamani/internal/apps/profile"
	"alamani/internal/apps/settings"
	"alamani/internal/core"
)

const noUnit = "الشكاوى للشركة كلها — مو مربوطة بوحدة الموظف"

var (
	// ٥.١ أي موظف يسجل شكوى زبون، ويتابع اللي سجّلها هو.
	ActReport   = core.Define(core.ActionDef{Code: "quality.report", LabelAr: "يسجل شكوى زبون (أي موظف) ويتابع اللي سجّلها", Kinds: []core.Kind{core.Staff}, SelfOnly: true})
	ActView     = core.Define(core.ActionDef{Code: "quality.view", LabelAr: "يشوف كل الشكاوى وفلاترها والمتأخر", Unscoped: noUnit})
	ActHandle   = core.Define(core.ActionDef{Code: "quality.handle", LabelAr: "يعالج الشكاوى المكلّف بيها: اتصال، ملاحظة، تمت المعالجة، الإغلاق، ربط الموظف المسبّب", Unscoped: noUnit})
	ActReassign = core.Define(core.ActionDef{Code: "quality.reassign", LabelAr: "يبدّل المكلّف بالشكوى (بسبب) — رئيس الجودة", Unscoped: noUnit})
	ActSettings = core.Define(core.ActionDef{Code: "quality.manage_settings", LabelAr: "يحدد وحدة الجودة ومهل الشكاوى والمتابعة", Unscoped: noUnit})
)

func init() {
	settings.RegisterList(settings.List{Kind: "complaint_types", App: "quality", LabelAr: "أنواع مشاكل الشكاوى"})
	profile.RegisterMenu(profile.MenuItem{Key: "complaints", LabelAr: "الشكاوى اللي سجلتها", Icon: "flag", Path: "/me/complaints", Order: 35, Action: ActReport})
}

// مراجعة 12-04: تفعيل هيكل جديد ينقل وحدة الجودة لنفس الوحدة بالجديد (چان التكليف التلقائي والتبليغ يوقفون)
func init() {
	org.ActivateHooks = append(org.ActivateHooks, func(ctx context.Context, tx *sql.Tx, from, to string, _ time.Time) error {
		_, err := tx.ExecContext(ctx, `UPDATE quality_settings q SET unit_id = nu.id FROM org_units nu WHERE nu.predecessor_id = q.unit_id AND nu.version_id = $1`, to)
		return err
	})
}
