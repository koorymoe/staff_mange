package service

import (
	"os"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
	"staffmange-api/internal/repository"
)

var apTestClosed = map[string]string{}

func init() {
	RegisterApprovalFlow(ApprovalFlow{Code: "aptest.thing", LabelAr: "مسار تجربة", AmountLabel: "دينار",
		OnClose: func(tx *sqlx.Tx, r ApprovalRequest, outcome string) error {
			if r.SubjectID == "boom" {
				return errOnCloseBoom
			}
			apTestClosed[r.SubjectID] = outcome
			return nil
		}})
}

type apErr string

func (e apErr) Error() string { return string(e) }

const errOnCloseBoom = apErr("onclose boom")

// المرحلة ٧ب (12-12): محرّك الموافقات العام — السلسلة بالهيكل، العبور، القرار، والحراس.
func TestApprovalsLive(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود")
	}
	db := sqlx.MustConnect("postgres", dsn)
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	cleanup := func() {
		db.Exec(`ALTER TABLE "ApprovalRequest" DISABLE TRIGGER approval_request_guard`)
		db.Exec(`ALTER TABLE "ApprovalStep" DISABLE TRIGGER approval_step_append_only`)
		db.Exec(`DELETE FROM "ApprovalStep" WHERE "requestId" IN (SELECT id FROM "ApprovalRequest" WHERE flow = 'aptest.thing')`)
		db.Exec(`DELETE FROM "ApprovalRequest" WHERE flow = 'aptest.thing'`)
		db.Exec(`ALTER TABLE "ApprovalRequest" ENABLE TRIGGER approval_request_guard`)
		db.Exec(`ALTER TABLE "ApprovalStep" ENABLE TRIGGER approval_step_append_only`)
		db.Exec(`DELETE FROM "Notification" WHERE "employeeId" LIKE 'ap7_%'`)
		db.Exec(`DELETE FROM "OrgAssignment" WHERE "employeeId" LIKE 'ap7_%'`)
		db.Exec(`DELETE FROM "OrgUnit" WHERE id LIKE 'ap7_%'`)
		db.Exec(`DELETE FROM "OrgDivision" WHERE id LIKE 'ap7_%' AND "parentId" IS NOT NULL`)
		db.Exec(`DELETE FROM "OrgDivision" WHERE id LIKE 'ap7_%'`)
		db.Exec(`DELETE FROM "Employee" WHERE id LIKE 'ap7_%'`)
	}
	cleanup()
	t.Cleanup(func() { cleanup(); db.Close() })

	for _, e := range []struct{ id, role string }{
		{"ap7_member", "SALES"}, {"ap7_uhead", "SALES"}, {"ap7_dhead", "SALES"}, {"ap7_top", "SALES"},
		{"ap7_member2", "SALES"}, {"ap7_loner", "SALES"}, {"ap7_owner", "OWNER"}, {"ap7_acting", "SALES"},
	} {
		db.MustExec(`INSERT INTO "Employee" (id, name, username, password, role, status) VALUES ($1, $1, $1, 'x', $2, 'ACTIVE')`, e.id, e.role)
	}
	db.MustExec(`INSERT INTO "OrgDivision" (id, name) VALUES ('ap7_top', 'ap7 الإدارة العليا')`)
	db.MustExec(`INSERT INTO "OrgDivision" (id, name, "parentId") VALUES ('ap7_div', 'ap7 إدارة المبيعات', 'ap7_top')`)
	db.MustExec(`INSERT INTO "OrgUnit" (id, "divisionId", name) VALUES ('ap7_u', 'ap7_div', 'ap7 وحدة البيع'), ('ap7_u2', 'ap7_div', 'ap7 وحدة شاغرة')`)
	assign := func(emp, div, unit, pos string) {
		var u any
		if unit != "" {
			u = unit
		}
		db.MustExec(`INSERT INTO "OrgAssignment" ("employeeId", "divisionId", "unitId", position) VALUES ($1, $2, $3, $4)`, emp, div, u, pos)
	}
	assign("ap7_member", "ap7_div", "ap7_u", "MEMBER")
	assign("ap7_uhead", "ap7_div", "ap7_u", "DIRECTOR")
	assign("ap7_dhead", "ap7_div", "", "DIRECTOR")
	assign("ap7_top", "ap7_top", "", "DIRECTOR")
	assign("ap7_member2", "ap7_div", "ap7_u2", "MEMBER") // وحدته بلا رئيس

	s := NewApprovalService(db, repository.NewNotificationRepository(db))
	open := func(who, subj string) (string, string) {
		t.Helper()
		tx := db.MustBegin()
		id, st, err := s.Open(tx, who, ApprovalStart{Flow: "aptest.thing", SubjectType: "Thing", SubjectID: subj, Title: "طلب " + subj, Amount: ptrI64(5000)})
		if err != nil {
			tx.Rollback()
			t.Fatalf("Open %s: %v", subj, err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		return id, st
	}
	chairOf := func(id string) string {
		var d, u *string
		db.QueryRow(`SELECT "stepDivisionId", "stepUnitId" FROM "ApprovalRequest" WHERE id = $1`, id).Scan(&d, &u)
		switch {
		case d == nil && u == nil:
			return "owner"
		case u != nil:
			return *u
		default:
			return *d
		}
	}
	events := func(id string) string {
		var ev []string
		db.Select(&ev, `SELECT event FROM "ApprovalStep" WHERE "requestId" = $1 ORDER BY at, id`, id)
		return strings.Join(ev, ",")
	}
	tasksOf := func(who string, owner bool) int {
		rows, err := s.Tasks(who, owner)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, r := range rows {
			if r.Flow == "aptest.thing" {
				n++
			}
		}
		return n
	}

	// ١) عضو الوحدة ← رئيس وحدته، ويرفعها لمدير الإدارة، ومدير الإدارة يرفعها للأعلى، والعليا للمالك.
	a, st := open("ap7_member", "a")
	if st != "pending" || chairOf(a) != "ap7_u" {
		t.Fatalf("١ أول كرسي لعضو الوحدة = رئيسها، طلع %s/%s", st, chairOf(a))
	}
	if tasksOf("ap7_uhead", false) != 1 || tasksOf("ap7_dhead", false) != 0 {
		t.Error("١ مهام: الطلب عند رئيس الوحدة بس")
	}
	var nNotif int
	db.Get(&nNotif, `SELECT count(*) FROM "Notification" WHERE "employeeId" = 'ap7_uhead' AND type = 'APPROVAL'`)
	if nNotif != 1 {
		t.Errorf("١ رئيس الوحدة ينبلّغ مرة، طلع %d", nNotif)
	}
	if err := s.Decide("ap7_dhead", false, a, "approve", ""); err != ErrApprovalNotYours {
		t.Errorf("١ مدير الإدارة ما يقرر على كرسي غيره: %v", err)
	}
	if err := s.Decide("ap7_member", false, a, "approve", ""); err == nil {
		t.Error("١ صاحب الطلب ما يقرر على طلبه")
	}
	if err := s.Decide("ap7_uhead", false, a, "raise", "يحتاج المدير"); err != nil {
		t.Fatal(err)
	}
	if chairOf(a) != "ap7_div" {
		t.Errorf("١ بعد الرفع = مدير الإدارة، طلع %s", chairOf(a))
	}
	if err := s.Decide("ap7_dhead", false, a, "raise", ""); err != nil {
		t.Fatal(err)
	}
	if chairOf(a) != "ap7_top" {
		t.Errorf("١ الإدارة الأم بعدها، طلع %s", chairOf(a))
	}
	if err := s.Decide("ap7_top", false, a, "raise", ""); err != nil {
		t.Fatal(err)
	}
	if chairOf(a) != "owner" || tasksOf("ap7_owner", true) < 1 {
		t.Errorf("١ آخر السلسلة المالك، طلع %s", chairOf(a))
	}
	if err := s.Decide("ap7_owner", true, a, "raise", ""); err == nil {
		t.Error("١ ماكو أعلى من المالك")
	}
	if err := s.Decide("ap7_owner", true, a, "approve", "تمام"); err != nil {
		t.Fatal(err)
	}
	if apTestClosed["a"] != "approved" {
		t.Errorf("١ النتيجة ترجع للتطبيق: %q", apTestClosed["a"])
	}
	if got := events(a); got != "opened,assigned,raised,assigned,raised,assigned,raised,assigned,approved" {
		t.Errorf("١ السجل: %s", got)
	}
	if err := s.Decide("ap7_owner", true, a, "approve", ""); err != ErrApprovalClosed {
		t.Errorf("١ طلب مسكّر ما ينقرر مرتين: %v", err)
	}
	db.Get(&nNotif, `SELECT count(*) FROM "Notification" WHERE "employeeId" = 'ap7_member' AND message LIKE '%قُبل%'`)
	if nNotif != 1 {
		t.Errorf("١ صاحب الطلب ينبلّغ بالقبول، طلع %d", nNotif)
	}

	// ٢) وحدة شاغرة ← تنعبر لمدير الإدارة، والسبب ينسجل.
	b, _ := open("ap7_member2", "b")
	if chairOf(b) != "ap7_div" || events(b) != "opened,skipped,assigned" {
		t.Errorf("٢ الكرسي الشاغر ينعبر: %s / %s", chairOf(b), events(b))
	}
	var reason string
	db.Get(&reason, `SELECT note FROM "ApprovalStep" WHERE "requestId" = $1 AND event = 'skipped'`, b)
	if reason != "الكرسي شاغر" {
		t.Errorf("٢ سبب العبور: %q", reason)
	}
	// الرفض بلا سبب ممنوع، وبسبب يوصل لصاحبه.
	if err := s.Decide("ap7_dhead", false, b, "reject", "لا"); err == nil {
		t.Error("٢ الرفض يحتاج سبب (٣ أحرف فأكثر)")
	}
	if err := s.Decide("ap7_dhead", false, b, "reject", "المبلغ أكبر من الميزانية"); err != nil {
		t.Fatal(err)
	}
	if apTestClosed["b"] != "rejected" {
		t.Error("٢ الرفض يرجع للتطبيق")
	}

	// ٣) رئيس الوحدة يطلب ← يروح لمدير الإدارة (مو لنفسه)؛ ومدير الإدارة يطلب ← الإدارة الأم.
	c, _ := open("ap7_uhead", "c")
	if chairOf(c) != "ap7_div" {
		t.Errorf("٣ رئيس الوحدة ← مدير الإدارة، طلع %s", chairOf(c))
	}
	d, _ := open("ap7_dhead", "d")
	if chairOf(d) != "ap7_top" {
		t.Errorf("٣ مدير الإدارة ← الإدارة الأم، طلع %s", chairOf(d))
	}
	// وكيل ساري على كرسي الإدارة العليا يقرر؛ ويسحب صاحب الطلب طلبه.
	db.MustExec(`INSERT INTO "OrgAssignment" ("employeeId", "divisionId", position, acting, "actingUntil")
		VALUES ('ap7_acting', 'ap7_top', 'DIRECTOR', true, now() + interval '3 days')`)
	if tasksOf("ap7_acting", false) != 1 {
		t.Error("٣ الوكيل الساري يشوف مهام الكرسي")
	}
	if err := s.Withdraw("ap7_member", d, ""); err != ErrApprovalNotFound {
		t.Errorf("٣ غير صاحب الطلب ما يسحبه: %v", err)
	}
	if err := s.Withdraw("ap7_dhead", d, "تغيّر الطلب"); err != nil {
		t.Fatal(err)
	}
	if apTestClosed["d"] != "withdrawn" {
		t.Error("٣ السحب يرجع للتطبيق")
	}

	// ٤) صاحب الطلب ماسك الكرسي (رئيس إدارة عليا بلا أم) ← المالك؛ وبلا منصب ← المالك.
	e, _ := open("ap7_top", "e")
	if chairOf(e) != "owner" {
		t.Errorf("٤ الإدارة العليا ← المالك، طلع %s", chairOf(e))
	}
	f, _ := open("ap7_loner", "f")
	if chairOf(f) != "owner" {
		t.Errorf("٤ بلا منصب ← المالك، طلع %s", chairOf(f))
	}
	// صاحب الطلب ماسك الكرسي: الوكيل يطلب على كرسي هو وكيله — ينعبر بسبب.
	// الوكيل (الماسك الوحيد للإدارة العليا بعد ما خلص صاحبها) عضو بوحدة شاغرة، ومدير الإدارة خلص:
	// الوحدة شاغرة ← الإدارة شاغرة ← الإدارة العليا كرسيه هو ← المالك.
	db.MustExec(`UPDATE "OrgAssignment" SET "endedAt" = now() WHERE "employeeId" IN ('ap7_top', 'ap7_dhead')`)
	assign("ap7_acting", "ap7_div", "ap7_u2", "MEMBER")
	g, _ := open("ap7_acting", "g")
	var reasons []string
	db.Select(&reasons, `SELECT note FROM "ApprovalStep" WHERE "requestId" = $1 AND event = 'skipped' ORDER BY at, id`, g)
	if chairOf(g) != "owner" || strings.Join(reasons, "|") != "الكرسي شاغر|الكرسي شاغر|صاحب الطلب هو ماسك الكرسي" {
		t.Errorf("٤ العبور: %s / %q", chairOf(g), reasons)
	}

	// ٥) طلب مفتوح واحد لنفس السجل؛ وطلب المالك ينقبل فوراً.
	tx := db.MustBegin()
	if _, _, err := s.Open(tx, "ap7_loner", ApprovalStart{Flow: "aptest.thing", SubjectType: "Thing", SubjectID: "f", Title: "مكرر"}); err == nil {
		t.Error("٥ طلبان مفتوحان لنفس السجل")
	}
	tx.Rollback()
	if _, st := open("ap7_owner", "h"); st != "approved" || apTestClosed["h"] != "approved" {
		t.Errorf("٥ طلب المالك ينقبل فوراً: %s", st)
	}
	// خطأ من التطبيق (OnClose) يرجّع القرار كله.
	boom, _ := open("ap7_loner", "boom")
	if err := s.Decide("ap7_owner", true, boom, "approve", ""); err == nil {
		t.Error("٥ خطأ OnClose لازم يرجّع القرار")
	}
	var bst string
	db.Get(&bst, `SELECT status FROM "ApprovalRequest" WHERE id = $1`, boom)
	if bst != "pending" {
		t.Errorf("٥ القرار رجع؟ الحالة %s", bst)
	}

	// ٦) الحراس بالقاعدة: ماكو حذف، المسكّر ما يتغير، والسجل للإضافة بس.
	if _, err := db.Exec(`DELETE FROM "ApprovalRequest" WHERE id = $1`, f); err == nil {
		t.Error("٦ حذف طلب موافقة")
	}
	if _, err := db.Exec(`UPDATE "ApprovalRequest" SET status = 'pending', "decidedAt" = NULL WHERE id = $1`, a); err == nil {
		t.Error("٦ طلب مسكّر رجع مفتوح")
	}
	if _, err := db.Exec(`UPDATE "ApprovalRequest" SET amount = 1 WHERE id = $1`, f); err == nil {
		t.Error("٦ تفاصيل الطلب تغيّرت")
	}
	if _, err := db.Exec(`UPDATE "ApprovalStep" SET note = 'x' WHERE "requestId" = $1`, a); err == nil {
		t.Error("٦ السجل تعدّل")
	}
	if _, err := db.Exec(`DELETE FROM "ApprovalStep" WHERE "requestId" = $1`, a); err == nil {
		t.Error("٦ السجل انحذف")
	}

	// ٧) القراءة: طلباتي بسلسلتها والكرسي بالاسم.
	mine, err := s.Mine("ap7_member")
	if err != nil || len(mine) != 1 || len(mine[0].Steps) != 9 || mine[0].FlowLabel != "مسار تجربة" {
		t.Fatalf("٧ طلباتي: %v %+v", err, mine)
	}
	if mine[0].Steps[1].Chair != "رئيس ap7 وحدة البيع" || mine[0].Chair != "المالك" {
		t.Errorf("٧ أسماء الكراسي: %q / %q", mine[0].Steps[1].Chair, mine[0].Chair)
	}
	if all, err := s.All("pending"); err != nil || len(all) < 3 {
		t.Errorf("٧ الكل: %v %d", err, len(all))
	}
}

func ptrI64(v int64) *int64 { return &v }
