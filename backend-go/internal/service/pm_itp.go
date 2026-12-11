package service

// ═══ ✅ مركز القيادة ← قوائم فحص الجودة (ITP) لكل اختصاص (الموجة الثانية، الوحدة ١٨) ═══
// القالب (PmChecklist) برمز QC-NNN واختصاص، وبنوده (PmChecklistItem) كل بند ممكن يكون «نقطة توقف»
// (لازم ينفحص فعلاً، ما يقبل «لا ينطبق»). ربط قالب بطلب فحص بسجل الموقع ياخذ نسخة من بنوده
// (PmInspectionCheck)، فتعديل القالب بعدين ما يغيّر فحصاً سابقاً.
// الطلب ما يتسكر «مقبول» إلا وكل بنوده مفحوصة وماكو غير مطابق، والمرفوض يفتح عدم مطابقة بالبنود
// غير المطابقة (CloseSiteItem). ماكو حذف: إيقاف القالب أو البند بسبب. مكتبة بداية جاهزة تنستورد بطلب.

import (
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

type PmChecklistItem struct {
	ID        string  `db:"id" json:"id"`
	ListID    string  `db:"checklistId" json:"-"`
	Seq       int     `db:"seq" json:"seq"`
	Text      string  `db:"text" json:"text"`
	HoldPoint bool    `db:"holdPoint" json:"holdPoint"`
	Fails     int     `db:"fails" json:"fails"` // كم مرة طلع غير مطابق بكل المشاريع
	Checked   int     `db:"checked" json:"checked"`
	Retired   bool    `db:"retired" json:"retired"`
	Reason    *string `db:"retireReason" json:"retireReason"`
}

type PmChecklist struct {
	ID        string            `db:"id" json:"id"`
	Code      string            `db:"code" json:"code"`
	Trade     string            `db:"trade" json:"trade"`
	Title     string            `db:"title" json:"title"`
	Note      *string           `db:"note" json:"note"`
	RetiredAt *time.Time        `db:"retiredAt" json:"retiredAt"`
	Reason    *string           `db:"retireReason" json:"retireReason"`
	Uses      int               `db:"uses" json:"uses"`     // طلبات فحص ربطته
	Passed    int               `db:"passed" json:"passed"` // منها مسكّرة مقبولة
	Failed    int               `db:"failed" json:"failed"` // ومرفوضة
	Items     []PmChecklistItem `db:"-" json:"items"`
}

type PmChecklistInput struct {
	Trade string  `json:"trade"`
	Title string  `json:"title"`
	Note  *string `json:"note"`
}

type PmChecklistItemInput struct {
	Text      string `json:"text"`
	HoldPoint bool   `json:"holdPoint"`
}

type PmChecklistNew struct {
	PmChecklistInput
	Items []PmChecklistItemInput `json:"items"`
}

func (in *PmChecklistInput) check() error {
	in.Title, in.Note = strings.TrimSpace(in.Title), trim(in.Note)
	switch {
	case !oneOf(in.Trade, pmTrades...):
		return PmUserErr("الاختصاص")
	case runes(in.Title) < 3 || runes(in.Title) > 160:
		return PmUserErr("عنوان القائمة من 3 إلى 160 حرفاً")
	}
	return nil
}

func (in *PmChecklistItemInput) check() error {
	in.Text = strings.TrimSpace(in.Text)
	if runes(in.Text) < 3 || runes(in.Text) > 300 {
		return PmUserErr("نص البند من 3 إلى 300 حرف")
	}
	return nil
}

// Checklists كل القوائم: الفعّالة أولاً، ويا بنودها وكم مرة انستعملت وكم بند طلع غير مطابق.
func (s *PmService) Checklists() ([]PmChecklist, error) {
	out := []PmChecklist{}
	if err := s.db.Select(&out, `SELECT c.id, c.code, c.trade, c.title, c.note, c."retiredAt", c."retireReason",
		(SELECT count(DISTINCT k."siteItemId") FROM "PmInspectionCheck" k WHERE k."checklistId"=c.id)::int AS uses,
		(SELECT count(DISTINCT k."siteItemId") FROM "PmInspectionCheck" k JOIN "PmSiteItem" si ON si.id=k."siteItemId" WHERE k."checklistId"=c.id AND si.status='closed' AND si.result='pass')::int AS passed,
		(SELECT count(DISTINCT k."siteItemId") FROM "PmInspectionCheck" k JOIN "PmSiteItem" si ON si.id=k."siteItemId" WHERE k."checklistId"=c.id AND si.status='closed' AND si.result='fail')::int AS failed
		FROM "PmChecklist" c ORDER BY c."retiredAt" IS NOT NULL, c.trade, c.code`); err != nil {
		return nil, err
	}
	items := []PmChecklistItem{}
	if err := s.db.Select(&items, `SELECT i.id, i."checklistId", i.seq, i.text, i."holdPoint", i."retiredAt" IS NOT NULL AS retired, i."retireReason",
		(SELECT count(*) FROM "PmInspectionCheck" k WHERE k."checklistItemId"=i.id AND k.result='fail')::int AS fails,
		(SELECT count(*) FROM "PmInspectionCheck" k WHERE k."checklistItemId"=i.id AND k.result IS NOT NULL)::int AS checked
		FROM "PmChecklistItem" i ORDER BY i."checklistId", i."retiredAt" IS NOT NULL, i.seq`); err != nil {
		return nil, err
	}
	at := map[string]int{}
	for i := range out {
		out[i].Items = []PmChecklistItem{}
		at[out[i].ID] = i
	}
	for _, it := range items {
		if i, ok := at[it.ListID]; ok {
			out[i].Items = append(out[i].Items, it)
		}
	}
	return out, nil
}

// insertChecklist يكتب القالب برمز QC-NNN التالي وبنوده — داخل معاملة فيها القفل الاستشاري.
func insertChecklist(tx *sqlx.Tx, actor string, in PmChecklistNew) (string, error) {
	var id string
	if err := tx.Get(&id, `INSERT INTO "PmChecklist" (code, trade, title, note, "createdById")
		VALUES ('QC-' || lpad(((SELECT COALESCE(MAX(substring(code from 4)::int), 0) FROM "PmChecklist" WHERE code ~ '^QC-[0-9]+$') + 1)::text, 3, '0'),
		$1,$2,$3,$4) RETURNING id`, in.Trade, in.Title, in.Note, actor); err != nil {
		return "", dupErr(err, "توجد قائمة فعّالة بنفس العنوان في هذا الاختصاص")
	}
	for i, it := range in.Items {
		if _, err := tx.Exec(`INSERT INTO "PmChecklistItem" ("checklistId", seq, text, "holdPoint") VALUES ($1,$2,$3,$4)`, id, i+1, it.Text, it.HoldPoint); err != nil {
			return "", err
		}
	}
	return id, nil
}

func lockChecklistCodes(tx *sqlx.Tx) error {
	_, err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtext('PmChecklist.code'))`)
	return err
}

// AddChecklist يسجّل قائمة فحص جديدة ببنودها (بند واحد على الأقل، و80 بالأكثر).
func (s *PmService) AddChecklist(actor string, in PmChecklistNew) (string, error) {
	if err := in.PmChecklistInput.check(); err != nil {
		return "", err
	}
	if len(in.Items) == 0 || len(in.Items) > 80 {
		return "", PmUserErr("القائمة من بند واحد إلى 80 بنداً")
	}
	for i := range in.Items {
		if err := in.Items[i].check(); err != nil {
			return "", PmUserErr(fmt.Sprintf("البند %d: %s", i+1, err.Error()))
		}
	}
	tx, err := s.db.Beginx()
	if err != nil {
		return "", err
	}
	defer tx.Rollback() //nolint:errcheck
	if err := lockChecklistCodes(tx); err != nil {
		return "", err
	}
	id, err := insertChecklist(tx, actor, in)
	if err != nil {
		return "", err
	}
	return id, tx.Commit()
}

// UpdateChecklist يعدّل رأس القائمة (الاختصاص والعنوان والملاحظة).
func (s *PmService) UpdateChecklist(actor, id string, in PmChecklistInput) error {
	if err := in.check(); err != nil {
		return err
	}
	r, err := s.db.Exec(`UPDATE "PmChecklist" SET trade=$2, title=$3, note=$4, "updatedAt"=now() WHERE id=$1 AND "retiredAt" IS NULL`, id, in.Trade, in.Title, in.Note)
	if err != nil {
		return dupErr(err, "توجد قائمة فعّالة بنفس العنوان في هذا الاختصاص")
	}
	return mustOne(r)
}

// RetireChecklist يوقف القائمة بسبب. الفحوص اللي استعملتها تبقى بنسختها.
func (s *PmService) RetireChecklist(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإيقاف")
	}
	r, err := s.db.Exec(`UPDATE "PmChecklist" SET "retiredAt"=now(), "retiredById"=$2, "retireReason"=$3, "updatedAt"=now() WHERE id=$1 AND "retiredAt" IS NULL`, id, actor, reason)
	if err != nil {
		return err
	}
	return mustOne(r)
}

// AddChecklistItem يضيف بنداً بآخر القائمة (الرقم التالي، تحت قفل القائمة).
func (s *PmService) AddChecklistItem(actor, checklistID string, in PmChecklistItemInput) (string, error) {
	if err := in.check(); err != nil {
		return "", err
	}
	tx, err := s.db.Beginx()
	if err != nil {
		return "", err
	}
	defer tx.Rollback() //nolint:errcheck
	var retired bool
	if err := tx.Get(&retired, `SELECT "retiredAt" IS NOT NULL FROM "PmChecklist" WHERE id=$1 FOR UPDATE`, checklistID); err != nil {
		return "", ErrPmNotFound
	}
	if retired {
		return "", PmUserErr("القائمة موقوفة")
	}
	var id string
	if err := tx.Get(&id, `INSERT INTO "PmChecklistItem" ("checklistId", seq, text, "holdPoint")
		VALUES ($1, (SELECT COALESCE(MAX(seq), 0) + 1 FROM "PmChecklistItem" WHERE "checklistId"=$1), $2, $3) RETURNING id`, checklistID, in.Text, in.HoldPoint); err != nil {
		return "", err
	}
	if _, err := tx.Exec(`UPDATE "PmChecklist" SET "updatedAt"=now() WHERE id=$1`, checklistID); err != nil {
		return "", err
	}
	return id, tx.Commit()
}

// UpdateChecklistItem يعدّل نص البند أو كونه نقطة توقف. يسري على الفحوص القادمة فقط.
func (s *PmService) UpdateChecklistItem(actor, id string, in PmChecklistItemInput) error {
	if err := in.check(); err != nil {
		return err
	}
	r, err := s.db.Exec(`UPDATE "PmChecklistItem" i SET text=$2, "holdPoint"=$3 FROM "PmChecklist" c
		WHERE i.id=$1 AND c.id=i."checklistId" AND i."retiredAt" IS NULL AND c."retiredAt" IS NULL`, id, in.Text, in.HoldPoint)
	if err != nil {
		return err
	}
	return mustOne(r)
}

// RetireChecklistItem يوقف بنداً بسبب. آخر بند فعّال ما يتوقف (القائمة بلا بنود ما إلها معنى).
func (s *PmService) RetireChecklistItem(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب إيقاف البند")
	}
	tx, err := s.db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	var listID string
	if err := tx.Get(&listID, `SELECT "checklistId" FROM "PmChecklistItem" WHERE id=$1`, id); err != nil {
		return ErrPmNotFound
	}
	var active int
	if err := tx.Get(&active, `SELECT count(*) FROM "PmChecklistItem" WHERE "checklistId"=(SELECT id FROM "PmChecklist" WHERE id=$1 FOR UPDATE) AND "retiredAt" IS NULL`, listID); err != nil {
		return err
	}
	if active <= 1 {
		return PmUserErr("هذا آخر بند فعّال بالقائمة — أوقف القائمة نفسها بدلاً منه")
	}
	r, err := tx.Exec(`UPDATE "PmChecklistItem" SET "retiredAt"=now(), "retiredById"=$2, "retireReason"=$3 WHERE id=$1 AND "retiredAt" IS NULL`, id, actor, reason)
	if err != nil {
		return err
	}
	if err := mustOne(r); err != nil {
		return err
	}
	return tx.Commit()
}

// ImportStarterChecklists يستورد مكتبة البداية: كل قائمة ما موجود عنوانها الفعّال بنفس الاختصاص. يرجع كم انضافت.
func (s *PmService) ImportStarterChecklists(actor string) (int, error) {
	tx, err := s.db.Beginx()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback() //nolint:errcheck
	if err := lockChecklistCodes(tx); err != nil {
		return 0, err
	}
	n := 0
	for _, c := range pmStarterChecklists {
		var exists bool
		if err := tx.Get(&exists, `SELECT EXISTS (SELECT 1 FROM "PmChecklist" WHERE trade=$1 AND title=$2 AND "retiredAt" IS NULL)`, c.Trade, c.Title); err != nil {
			return 0, err
		}
		if exists {
			continue
		}
		if _, err := insertChecklist(tx, actor, c); err != nil {
			return 0, err
		}
		n++
	}
	return n, tx.Commit()
}

// ═══ الفحص الفعلي على طلب الفحص ═══

type PmInspectionCheck struct {
	ID          string     `db:"id" json:"id"`
	ChecklistID string     `db:"checklistId" json:"checklistId"`
	ListCode    string     `db:"listCode" json:"listCode"`
	ListTitle   string     `db:"listTitle" json:"listTitle"`
	Trade       string     `db:"trade" json:"trade"`
	Seq         int        `db:"seq" json:"seq"`
	Text        string     `db:"text" json:"text"`
	HoldPoint   bool       `db:"holdPoint" json:"holdPoint"`
	Result      *string    `db:"result" json:"result"`
	Note        *string    `db:"note" json:"note"`
	CheckedBy   *string    `db:"checkedByName" json:"checkedByName"`
	CheckedAt   *time.Time `db:"checkedAt" json:"checkedAt"`
}

// InspectionChecks بنود الفحص المربوطة بطلب فحص، بترتيبها.
func (s *PmService) InspectionChecks(siteItemID string) ([]PmInspectionCheck, error) {
	var ok bool
	if err := s.db.Get(&ok, `SELECT true FROM "PmSiteItem" si JOIN "PmProject" p ON p.id=si."projectId" WHERE si.id=$1 AND p."archivedAt" IS NULL`, siteItemID); err != nil {
		return nil, ErrPmNotFound
	}
	out := []PmInspectionCheck{}
	err := s.db.Select(&out, `SELECT k.id, k."checklistId", c.code AS "listCode", c.title AS "listTitle", c.trade, k.seq, k.text, k."holdPoint",
		k.result, k.note, e.name AS "checkedByName", k."checkedAt"
		FROM "PmInspectionCheck" k JOIN "PmChecklist" c ON c.id=k."checklistId" LEFT JOIN "Employee" e ON e.id=k."checkedById"
		WHERE k."siteItemId"=$1 ORDER BY k.seq`, siteItemID)
	return out, err
}

type pmOpenInspection struct {
	Kind   string `db:"kind"`
	Status string `db:"status"`
	Code   string `db:"code"`
}

// lockOpenInspection يقفل طلب الفحص ويتأكد إنه فحص ومفتوح.
func lockOpenInspection(tx *sqlx.Tx, id string) (pmOpenInspection, error) {
	var it pmOpenInspection
	if err := tx.Get(&it, `SELECT kind, status, `+pmSiteCode(`"PmSiteItem"`)+` AS code FROM "PmSiteItem" WHERE id=$1 FOR UPDATE`, id); err != nil {
		return it, ErrPmNotFound
	}
	if it.Kind != "inspection" {
		return it, PmUserErr("قوائم الفحص لطلبات الفحص فقط")
	}
	if it.Status != "open" && it.Status != "in_progress" {
		return it, PmUserErr("طلب الفحص مغلق")
	}
	return it, nil
}

// applyChecklist ينسخ بنود القالب الفعّالة لطلب الفحص (بعد آخر بند موجود). يرجع رمز القالب.
func applyChecklist(tx *sqlx.Tx, siteItemID, checklistID string) (string, error) {
	var c struct {
		Code    string `db:"code"`
		Title   string `db:"title"`
		Retired bool   `db:"retired"`
	}
	if err := tx.Get(&c, `SELECT code, title, "retiredAt" IS NOT NULL AS retired FROM "PmChecklist" WHERE id=$1`, checklistID); err != nil {
		return "", PmUserErr("قائمة الفحص غير موجودة")
	}
	if c.Retired {
		return "", PmUserErr("قائمة الفحص موقوفة")
	}
	var used bool
	if err := tx.Get(&used, `SELECT EXISTS (SELECT 1 FROM "PmInspectionCheck" WHERE "siteItemId"=$1 AND "checklistId"=$2)`, siteItemID, checklistID); err != nil {
		return "", err
	}
	if used {
		return "", PmUserErr("هذه القائمة مربوطة بالطلب مسبقاً")
	}
	r, err := tx.Exec(`INSERT INTO "PmInspectionCheck" ("siteItemId", "checklistId", "checklistItemId", seq, text, "holdPoint")
		SELECT $1, i."checklistId", i.id, (SELECT COALESCE(MAX(seq), 0) FROM "PmInspectionCheck" WHERE "siteItemId"=$1) + row_number() OVER (ORDER BY i.seq), i.text, i."holdPoint"
		FROM "PmChecklistItem" i WHERE i."checklistId"=$2 AND i."retiredAt" IS NULL`, siteItemID, checklistID)
	if err != nil {
		return "", err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return "", PmUserErr("القائمة بلا بنود فعّالة")
	}
	return c.Code + " " + c.Title, nil
}

// ApplyChecklist يربط قائمة فحص بطلب فحص مفتوح.
func (s *PmService) ApplyChecklist(actor, siteItemID, checklistID string) error {
	pid, err := s.projectOf("PmSiteItem", siteItemID)
	if err != nil {
		return err
	}
	var d struct {
		Code string `db:"code"`
		List string `db:"list"`
	}
	if err := s.db.Get(&d, `SELECT `+pmSiteCode("si")+` AS code, COALESCE((SELECT code || ' ' || title FROM "PmChecklist" WHERE id=$2), '') AS list
		FROM "PmSiteItem" si WHERE si.id=$1`, siteItemID, checklistID); err != nil {
		return ErrPmNotFound
	}
	return s.tx(pid, actor, "site.itp", d.Code+" ← "+d.List, func(tx *sqlx.Tx) error {
		if _, err := lockOpenInspection(tx, siteItemID); err != nil {
			return err
		}
		_, err := applyChecklist(tx, siteItemID, checklistID)
		return err
	})
}

type PmCheckMark struct {
	ID     string  `json:"id"`
	Result *string `json:"result"` // pass / fail / na — أو null يرجّعه بلا نتيجة
	Note   *string `json:"note"`
}

type PmCheckMarks struct {
	Checks []PmCheckMark `json:"checks"`
}

// SaveChecks يحفظ نتائج بنود الفحص دفعة وحدة (حدث واحد بسجل المشروع).
func (s *PmService) SaveChecks(actor, siteItemID string, in PmCheckMarks) error {
	if len(in.Checks) == 0 || len(in.Checks) > 300 {
		return PmUserErr("لا توجد نتائج للحفظ")
	}
	for i := range in.Checks {
		c := &in.Checks[i]
		c.Result, c.Note = trim(c.Result), trim(c.Note)
		if c.Result != nil && !oneOf(*c.Result, "pass", "fail", "na") {
			return PmUserErr("نتيجة البند: مطابق أو غير مطابق أو لا ينطبق")
		}
		if c.Result != nil && *c.Result == "fail" && (c.Note == nil || runes(*c.Note) < 3) {
			return PmUserErr("اكتب ملاحظة لكل بند غير مطابق")
		}
	}
	pid, err := s.projectOf("PmSiteItem", siteItemID)
	if err != nil {
		return err
	}
	var code string
	if err := s.db.Get(&code, `SELECT `+pmSiteCode(`"PmSiteItem"`)+` FROM "PmSiteItem" WHERE id=$1`, siteItemID); err != nil {
		return ErrPmNotFound
	}
	n := map[string]int{}
	for _, c := range in.Checks {
		if c.Result != nil {
			n[*c.Result]++
		}
	}
	detail := fmt.Sprintf("%s: %d مطابق، %d غير مطابق، %d لا ينطبق", code, n["pass"], n["fail"], n["na"])
	return s.tx(pid, actor, "site.check", detail, func(tx *sqlx.Tx) error {
		if _, err := lockOpenInspection(tx, siteItemID); err != nil {
			return err
		}
		for _, c := range in.Checks {
			var hold bool
			if err := tx.Get(&hold, `SELECT "holdPoint" FROM "PmInspectionCheck" WHERE id=$1 AND "siteItemId"=$2`, c.ID, siteItemID); err != nil {
				return PmUserErr("بند ليس من هذا الطلب")
			}
			if hold && c.Result != nil && *c.Result == "na" {
				return PmUserErr("نقطة التوقف لازم تُفحص — «لا ينطبق» غير مقبول لها")
			}
			var by any
			if c.Result != nil {
				by = actor
			}
			if _, err := tx.Exec(`UPDATE "PmInspectionCheck" SET result=$2, note=$3, "checkedById"=$4,
				"checkedAt"=CASE WHEN $2::text IS NULL THEN NULL ELSE now() END WHERE id=$1`, c.ID, c.Result, c.Note, by); err != nil {
				return err
			}
		}
		_, err := tx.Exec(`UPDATE "PmSiteItem" SET status=CASE WHEN status='open' THEN 'in_progress' ELSE status END, "updatedAt"=now() WHERE id=$1`, siteItemID)
		return err
	})
}

type pmCheckTally struct {
	Total int `db:"total"`
	Open  int `db:"open"`
	Fail  int `db:"fail"`
}

// inspectionGate قاعدة التسكير: «مقبول» يحتاج كل البنود مفحوصة وماكو غير مطابق.
// يرجع نص البنود غير المطابقة (لوصف عدم المطابقة لو انرفض).
func inspectionGate(tx *sqlx.Tx, id string, pass bool) (string, error) {
	var t pmCheckTally
	if err := tx.Get(&t, `SELECT count(*) AS total, count(*) FILTER (WHERE result IS NULL) AS open, count(*) FILTER (WHERE result='fail') AS fail
		FROM "PmInspectionCheck" WHERE "siteItemId"=$1`, id); err != nil {
		return "", err
	}
	if pass && t.Open > 0 {
		return "", PmUserErr(fmt.Sprintf("بقي %d بند بقائمة الفحص بلا نتيجة", t.Open))
	}
	if pass && t.Fail > 0 {
		return "", PmUserErr(fmt.Sprintf("بقائمة الفحص %d بند غير مطابق — لا يُقبل الفحص", t.Fail))
	}
	if t.Fail == 0 {
		return "", nil
	}
	var lines []string
	if err := tx.Select(&lines, `SELECT seq || '. ' || text || ' — ' || note FROM "PmInspectionCheck" WHERE "siteItemId"=$1 AND result='fail' ORDER BY seq`, id); err != nil {
		return "", err
	}
	return "البنود غير المطابقة:\n" + strings.Join(lines, "\n"), nil
}

// ═══ لوحة الجودة بالمشروع ═══

type PmQualityTrade struct {
	Trade  string `db:"trade" json:"trade"` // اختصاص القائمة، أو none لطلب بلا قائمة
	Total  int    `db:"total" json:"total"`
	Open   int    `db:"open" json:"open"`
	Passed int    `db:"passed" json:"passed"`
	Failed int    `db:"failed" json:"failed"`
}

type PmQualityFail struct {
	Text  string `db:"text" json:"text"`
	List  string `db:"list" json:"list"`
	Count int    `db:"count" json:"count"`
	Last  string `db:"last" json:"last"`
}

type PmQuality struct {
	Trades  []PmQualityTrade `json:"trades"`
	TopFail []PmQualityFail  `json:"topFail"`
	NcrOpen int              `json:"ncrOpen"`
}

// Quality نسبة قبول الفحوص لكل اختصاص، وأكثر البنود رفضاً بالمشروع.
func (s *PmService) Quality(projectID string) (*PmQuality, error) {
	var ok bool
	if err := s.db.Get(&ok, `SELECT true FROM "PmProject" WHERE id=$1 AND "archivedAt" IS NULL`, projectID); err != nil {
		return nil, ErrPmNotFound
	}
	q := &PmQuality{Trades: []PmQualityTrade{}, TopFail: []PmQualityFail{}}
	if err := s.db.Select(&q.Trades, `WITH insp AS (
			SELECT si.id, si.status, si.result,
			COALESCE((SELECT c.trade FROM "PmInspectionCheck" k JOIN "PmChecklist" c ON c.id=k."checklistId" WHERE k."siteItemId"=si.id ORDER BY k.seq LIMIT 1), 'none') AS trade
			FROM "PmSiteItem" si WHERE si."projectId"=$1 AND si.kind='inspection' AND si.status<>'cancelled')
		SELECT trade, count(*)::int AS total, count(*) FILTER (WHERE status IN ('open','in_progress'))::int AS open,
		count(*) FILTER (WHERE result='pass')::int AS passed, count(*) FILTER (WHERE result='fail')::int AS failed
		FROM insp GROUP BY trade ORDER BY count(*) DESC, trade`, projectID); err != nil {
		return nil, err
	}
	if err := s.db.Select(&q.TopFail, `SELECT k.text, c.code || ' ' || c.title AS list, count(*)::int AS count,
		to_char(max(k."checkedAt") AT TIME ZONE 'Asia/Baghdad', 'YYYY-MM-DD') AS last
		FROM "PmInspectionCheck" k JOIN "PmSiteItem" si ON si.id=k."siteItemId" JOIN "PmChecklist" c ON c.id=k."checklistId"
		WHERE si."projectId"=$1 AND k.result='fail'
		GROUP BY k.text, c.code, c.title ORDER BY count(*) DESC, max(k."checkedAt") DESC LIMIT 10`, projectID); err != nil {
		return nil, err
	}
	if err := s.db.Get(&q.NcrOpen, `SELECT count(*) FROM "PmSiteItem" WHERE "projectId"=$1 AND kind='ncr' AND status IN ('open','in_progress')`, projectID); err != nil {
		return nil, err
	}
	return q, nil
}
