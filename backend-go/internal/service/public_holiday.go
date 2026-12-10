package service

import (
	"errors"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/model"
)

// ═══ المرحلة ٦ب من البناء على v2 (12-11): العطل الرسمية ═══
//
// v2 ATTENDANCE.md ١.٥ (معتمدة من (ع) 12-02): «العطل الرسمية يحددها المالك بالنظام (يوم + اسم).
// باليوم المحدد ماحد ينحسب غايب، واللي يداوم عادي، والكوادر اللي عدهم شغل يسجلون حضور مثل أي يوم.»
//
//   - عطلة واحدة لكل يوم. لا حذف ولا تعديل: الإيقاف بسبب ويبقى بالسجل (trigger بالقاعدة).
//   - ماتركس لا يكتب «غياب» بيوم العطلة (scoreDays)، والانضباط لا يحسب العطلة تأخيراً ولا غياباً.
//   - إضافة عطلة ليوم مضى تُلغي «الغياب» المكتوب بذاك اليوم (بملاحظة تحمل رقم العطلة)،
//     وإيقافها يُرجعه كما كان. بلا أي عطلة مضافة لا يتغيّر شيء في النظام.

// holidayCancelNote ملاحظة إلغاء الغياب — بها يُعرف ما يرجع عند إيقاف العطلة.
func holidayCancelNote(id string) string { return "عطلة رسمية: " + id }

type PublicHolidayService struct{ db *sqlx.DB }

func NewPublicHolidayService(db *sqlx.DB) *PublicHolidayService { return &PublicHolidayService{db: db} }

// List العطل (السارية والموقوفة) لسنة — الأحدث يوماً أولاً.
func (s *PublicHolidayService) List(year int) ([]model.PublicHoliday, error) {
	out := []model.PublicHoliday{}
	err := s.db.Select(&out, `SELECT id, to_char(day, 'YYYY-MM-DD') AS day, name, "createdAt", "createdById",
			"stoppedAt", "stoppedById", "stopReason"
		FROM "PublicHoliday" WHERE extract(year FROM day) = $1 ORDER BY day DESC, "createdAt" DESC`, year)
	return out, err
}

// Add يضيف عطلة ليوم، ويلغي «الغياب» المكتوب بذاك اليوم إن كان قد مضى.
func (s *PublicHolidayService) Add(actorID, day, name string) (*model.PublicHoliday, error) {
	name = strings.TrimSpace(name)
	d, err := time.Parse("2006-01-02", strings.TrimSpace(day))
	if err != nil {
		return nil, errors.New("التاريخ غير صالح — الصيغة YYYY-MM-DD")
	}
	if len([]rune(name)) < 2 || len([]rune(name)) > 80 {
		return nil, errors.New("اسم العطلة بين حرفين و٨٠ حرفاً")
	}
	tx, err := s.db.Beginx()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback() //nolint:errcheck
	var taken int
	if err := tx.Get(&taken, `SELECT count(*) FROM "PublicHoliday" WHERE day = $1 AND "stoppedAt" IS NULL`, d.Format("2006-01-02")); err != nil {
		return nil, err
	}
	if taken > 0 {
		return nil, errors.New("توجد عطلة سارية في هذا اليوم — أوقفها أولاً إذا أردت تغييرها")
	}
	h := model.PublicHoliday{}
	if err := tx.Get(&h, `INSERT INTO "PublicHoliday" (day, name, "createdById") VALUES ($1, $2, NULLIF($3, ''))
		RETURNING id, to_char(day, 'YYYY-MM-DD') AS day, name, "createdAt", "createdById", "stoppedAt", "stoppedById", "stopReason"`,
		d.Format("2006-01-02"), name, actorID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`UPDATE "MatrixScore" SET "cancelledAt" = now(), "cancelledById" = NULLIF($3, ''), "cancelNote" = $2
		WHERE rule = 'ATTENDANCE' AND source = 'DAY' AND "sourceId" = $1 AND points = 0 AND "cancelledAt" IS NULL`,
		h.Day, holidayCancelNote(h.ID), actorID); err != nil {
		return nil, err
	}
	return &h, tx.Commit()
}

// Stop يوقف العطلة بسبب، ويُرجع «الغياب» الذي ألغته.
func (s *PublicHolidayService) Stop(actorID, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if len([]rune(reason)) < 3 {
		return errors.New("اكتب سبب الإيقاف")
	}
	tx, err := s.db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	res, err := tx.Exec(`UPDATE "PublicHoliday" SET "stoppedAt" = now(), "stoppedById" = NULLIF($2, ''), "stopReason" = $3
		WHERE id = $1 AND "stoppedAt" IS NULL`, id, actorID, reason)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("العطلة غير موجودة أو موقوفة من قبل")
	}
	if _, err := tx.Exec(`UPDATE "MatrixScore" SET "cancelledAt" = NULL, "cancelledById" = NULL, "cancelNote" = NULL
		WHERE rule = 'ATTENDANCE' AND "cancelNote" = $1`, holidayCancelNote(id)); err != nil {
		return err
	}
	return tx.Commit()
}

// HolidaySQL شرط «اليوم عطلة رسمية سارية». dayExpr تعبير من نوع date.
func HolidaySQL(dayExpr string) string {
	return `EXISTS (SELECT 1 FROM "PublicHoliday" ph WHERE ph.day = ` + dayExpr + ` AND ph."stoppedAt" IS NULL)`
}
