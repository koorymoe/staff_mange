package service

// ═══ 🔬 مركز القيادة ← سجل الاختبارات والقياسات بالموقع (الموجة الثانية، الوحدة ٣٤) ═══
// كل قياس برقم TST-NNN لكل مشروع: مقاومة العزل، التأريض، جهد وتيار السلاسل الشمسية، زمن فصل قاطع
// التسرب، الاستمرارية، القطبية، مكعبات الخرسانة، الضغط. القراءة تنقارن بالحدود والنتيجة تنحسب منها
// (ما يكتبها الفاحص بيده، والقاعدة تضمن المطابقة)، وجهاز القياس لازم معايرته سارية يوم الفحص.
// تنسجّل دفعة قياسات بنفس الشروط (مثلاً كل سلاسل الإنفرتر). الفاشل يبقى «مفتوحاً» لحد ما ينعاد
// باختبار مربوط بيه. ماكو حذف: إلغاء بسبب. كل حركة بسجل المشروع وبنفس المعاملة.

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/pm"
)

var pmTestKinds = []string{"insulation", "earth", "voc", "isc", "rcd", "continuity", "polarity", "concrete", "pressure", "other"}

var pmTestLabels = map[string]string{
	"insulation": "مقاومة العزل", "earth": "مقاومة التأريض", "voc": "جهد الدائرة المفتوحة", "isc": "تيار القصر",
	"rcd": "زمن فصل قاطع التسرب", "continuity": "الاستمرارية", "polarity": "القطبية", "concrete": "مقاومة مكعبات الخرسانة",
	"pressure": "اختبار الضغط", "other": "اختبار آخر",
}

const (
	pmTestOpenDanger = 7  // فاشل بلا إعادة أكثر من هذا = خطر
	pmTestRecentDays = 30 // صفحة كل المشاريع: آخر 30 يوماً ويا الفاشل المفتوح
	pmTestMaxRows    = 60
)

type PmTest struct {
	ID              string     `db:"id" json:"id"`
	ProjectID       string     `db:"projectId" json:"projectId"`
	ProjectName     string     `db:"projectName" json:"projectName"`
	Code            string     `db:"code" json:"code"`
	Kind            string     `db:"kind" json:"kind"`
	Subject         string     `db:"subject" json:"subject"`
	Unit            *string    `db:"unit" json:"unit"`
	MinValue        *float64   `db:"minValue" json:"minValue"`
	MaxValue        *float64   `db:"maxValue" json:"maxValue"`
	Measured        *float64   `db:"measured" json:"measured"`
	Passed          bool       `db:"passed" json:"passed"`
	TestedOn        string     `db:"testedOn" json:"testedOn"`
	TestedBy        string     `db:"testedBy" json:"testedBy"`
	Witness         *string    `db:"witness" json:"witness"`
	Instrument      *string    `db:"instrument" json:"instrument"`
	CalibratedUntil *string    `db:"calibratedUntil" json:"calibratedUntil"`
	RetestOf        *string    `db:"retestOf" json:"retestOf"`
	RetestOfCode    *string    `db:"retestOfCode" json:"retestOfCode"`
	RetestedBy      *string    `db:"retestedBy" json:"retestedBy"` // رمز الإعادة الفعّالة
	OpenFail        bool       `db:"openFail" json:"openFail"`     // فاشل وما انعاد
	OpenDays        *int       `db:"openDays" json:"openDays"`
	Note            *string    `db:"note" json:"note"`
	CreatedBy       string     `db:"createdByName" json:"createdByName"`
	CreatedAt       time.Time  `db:"createdAt" json:"createdAt"`
	VoidedAt        *time.Time `db:"voidedAt" json:"voidedAt"`
	VoidReason      *string    `db:"voidReason" json:"voidReason"`
}

type PmTestKindStat struct {
	Kind   string `db:"kind" json:"kind"`
	Total  int    `db:"total" json:"total"`
	Failed int    `db:"failed" json:"failed"`
}

type PmTestSummary struct {
	Total      int              `db:"total" json:"total"`
	Passed     int              `db:"passed" json:"passed"`
	Failed     int              `db:"failed" json:"failed"`
	OpenFails  int              `db:"openFails" json:"openFails"`
	OldFails   int              `db:"oldFails" json:"oldFails"` // مفتوحة أكثر من 7 أيام
	LastTested *string          `db:"lastTested" json:"lastTested"`
	ByKind     []PmTestKindStat `db:"-" json:"byKind"`
}

type PmTests struct {
	Tests   []PmTest      `json:"tests"`
	Summary PmTestSummary `json:"summary"`
}

const pmTestCode = `'TST-' || lpad(t.seq::text, 3, '0')`

// pmTestRetest الإعادة الفعّالة (غير الملغاة) للاختبار t.
const pmTestRetest = `(SELECT 'TST-' || lpad(r.seq::text, 3, '0') FROM "PmTest" r WHERE r."retestOf"=t.id AND r."voidedAt" IS NULL LIMIT 1)`

const pmTestOpenCond = `(NOT t.passed AND t."voidedAt" IS NULL AND NOT EXISTS (SELECT 1 FROM "PmTest" r WHERE r."retestOf"=t.id AND r."voidedAt" IS NULL))`

func pmTestSelect(where string) string {
	return `SELECT t.id, t."projectId", pr.name AS "projectName", ` + pmTestCode + ` AS code, t.kind, t.subject, t.unit,
		t."minValue"::float8 AS "minValue", t."maxValue"::float8 AS "maxValue", t.measured::float8 AS measured, t.passed,
		to_char(t."testedOn",'YYYY-MM-DD') AS "testedOn", t."testedBy", t.witness, t.instrument, to_char(t."calibratedUntil",'YYYY-MM-DD') AS "calibratedUntil",
		t."retestOf", 'TST-' || lpad(o.seq::text, 3, '0') AS "retestOfCode", ` + pmTestRetest + ` AS "retestedBy",
		` + pmTestOpenCond + ` AS "openFail", CASE WHEN ` + pmTestOpenCond + ` THEN ($2::date - t."testedOn") END AS "openDays",
		t.note, e.name AS "createdByName", t."createdAt", t."voidedAt", t."voidReason"
		FROM "PmTest" t JOIN "PmProject" pr ON pr.id=t."projectId" JOIN "Employee" e ON e.id=t."createdById" LEFT JOIN "PmTest" o ON o.id=t."retestOf"
		WHERE ` + where
}

// Tests سجل الاختبارات: لمشروع (كله، الملغى بالأخير)، أو "" لكل المشاريع غير المؤرشفة (الفاشل المفتوح
// وآخر 30 يوماً).
func (s *PmService) Tests(projectID string) (*PmTests, error) {
	today := s.Today()
	out := &PmTests{Tests: []PmTest{}}
	var pid any
	if projectID != "" {
		var ok bool
		if err := s.db.Get(&ok, `SELECT true FROM "PmProject" WHERE id=$1 AND "archivedAt" IS NULL`, projectID); err != nil {
			return nil, ErrPmNotFound
		}
		pid = projectID
		if err := s.db.Select(&out.Tests, pmTestSelect(`t."projectId"=$1
			ORDER BY t."voidedAt" IS NOT NULL, `+pmTestOpenCond+` DESC, t."testedOn" DESC, t.seq DESC`), projectID, today); err != nil {
			return nil, err
		}
	} else {
		if err := s.db.Select(&out.Tests, pmTestSelect(`$1::text IS NULL AND pr."archivedAt" IS NULL AND t."voidedAt" IS NULL
			AND (`+pmTestOpenCond+` OR t."testedOn" >= $2::date - $3::int)
			ORDER BY `+pmTestOpenCond+` DESC, t."testedOn" DESC, pr.name, t.seq DESC LIMIT 300`), nil, today, pmTestRecentDays); err != nil {
			return nil, err
		}
	}
	const scope = `FROM "PmTest" t JOIN "PmProject" pr ON pr.id=t."projectId"
		WHERE pr."archivedAt" IS NULL AND t."voidedAt" IS NULL AND ($1::text IS NULL OR t."projectId"=$1)`
	if err := s.db.Get(&out.Summary, `SELECT count(*) AS total, count(*) FILTER (WHERE t.passed) AS passed, count(*) FILTER (WHERE NOT t.passed) AS failed,
		count(*) FILTER (WHERE `+pmTestOpenCond+`) AS "openFails",
		count(*) FILTER (WHERE `+pmTestOpenCond+` AND t."testedOn" < $2::date - $3::int) AS "oldFails",
		to_char(max(t."testedOn"),'YYYY-MM-DD') AS "lastTested" `+scope, pid, today, pmTestOpenDanger); err != nil {
		return nil, err
	}
	out.Summary.ByKind = []PmTestKindStat{}
	if err := s.db.Select(&out.Summary.ByKind, `SELECT t.kind, count(*) AS total, count(*) FILTER (WHERE NOT t.passed) AS failed `+scope+`
		GROUP BY t.kind ORDER BY count(*) DESC`, pid); err != nil {
		return nil, err
	}
	return out, nil
}

// ═══ الكتابة ═══

type PmTestRow struct {
	Subject  string   `json:"subject"`
	Measured *float64 `json:"measured"`
	Passed   *bool    `json:"passed"`   // للاختبار بلا قراءة رقمية (القطبية مثلاً)
	RetestOf *string  `json:"retestOf"` // إعادة لاختبار فاشل
}

type PmTestInput struct {
	Kind            string      `json:"kind"`
	Unit            *string     `json:"unit"`
	MinValue        *float64    `json:"minValue"`
	MaxValue        *float64    `json:"maxValue"`
	TestedOn        string      `json:"testedOn"`
	TestedBy        string      `json:"testedBy"`
	Witness         *string     `json:"witness"`
	Instrument      *string     `json:"instrument"`
	CalibratedUntil *string     `json:"calibratedUntil"`
	Note            *string     `json:"note"`
	Rows            []PmTestRow `json:"rows"`
}

func round3(p *float64) *float64 {
	if p == nil {
		return nil
	}
	v := math.Round(*p*1000) / 1000
	return &v
}

// AddTests يسجّل دفعة قياسات بنفس النوع والحدود والجهاز. يرجّع المعرّفات بترتيب السطور.
func (s *PmService) AddTests(actor, projectID string, in PmTestInput) ([]string, error) {
	in.TestedBy = strings.TrimSpace(in.TestedBy)
	in.Unit, in.Witness, in.Instrument, in.Note = trim(in.Unit), trim(in.Witness), trim(in.Instrument), trim(in.Note)
	in.MinValue, in.MaxValue = round3(in.MinValue), round3(in.MaxValue)
	numeric := in.MinValue != nil || in.MaxValue != nil
	switch {
	case !oneOf(in.Kind, pmTestKinds...):
		return nil, PmUserErr("نوع الاختبار")
	case runes(in.TestedBy) < 2 || runes(in.TestedBy) > 120:
		return nil, PmUserErr("اسم الفاحص من حرفين إلى 120")
	case in.Unit != nil && runes(*in.Unit) > 16:
		return nil, PmUserErr("الوحدة أطول من 16 حرفاً")
	case in.Witness != nil && runes(*in.Witness) > 120, in.Instrument != nil && runes(*in.Instrument) > 120:
		return nil, PmUserErr("اسم الشاهد أو الجهاز أطول من 120 حرفاً")
	case in.Note != nil && runes(*in.Note) > 500:
		return nil, PmUserErr("الملاحظات أطول من 500 حرف")
	case in.MinValue != nil && in.MaxValue != nil && *in.MinValue > *in.MaxValue:
		return nil, PmUserErr("الحد الأدنى أكبر من الحد الأعلى")
	case numeric && in.Unit == nil:
		return nil, PmUserErr("اكتب وحدة القياس")
	case len(in.Rows) == 0:
		return nil, PmUserErr("أضف قياساً واحداً على الأقل")
	case len(in.Rows) > pmTestMaxRows:
		return nil, PmUserErr(fmt.Sprintf("أكثر من %d قياساً بمرة وحدة", pmTestMaxRows))
	}
	tested, err := pdate(&in.TestedOn, "تاريخ الفحص")
	if err != nil {
		return nil, err
	}
	if tested == nil {
		return nil, PmUserErr("تاريخ الفحص مطلوب")
	}
	if tested.After(s.Today()) {
		return nil, PmUserErr("تاريخ الفحص بالمستقبل")
	}
	cal, err := pdate(in.CalibratedUntil, "تاريخ انتهاء المعايرة")
	if err != nil {
		return nil, err
	}
	if cal != nil && cal.Before(*tested) {
		return nil, PmUserErr("معايرة جهاز القياس منتهية يوم الفحص — القراءة ما تنقبل")
	}
	seen := map[string]bool{}
	retests := map[string]bool{}
	failed := 0
	for i := range in.Rows {
		r := &in.Rows[i]
		r.Subject = strings.TrimSpace(r.Subject)
		r.Measured = round3(r.Measured)
		r.RetestOf = trim(r.RetestOf)
		switch {
		case runes(r.Subject) < 2 || runes(r.Subject) > 160:
			return nil, PmUserErr("موضع القياس من حرفين إلى 160 (السطر " + fmt.Sprint(i+1) + ")")
		case seen[r.Subject]:
			return nil, PmUserErr("«" + r.Subject + "» مكرر بنفس الدفعة")
		case numeric && r.Measured == nil:
			return nil, PmUserErr("اكتب القراءة لـ«" + r.Subject + "»")
		case !numeric && r.Measured != nil:
			return nil, PmUserErr("القراءة الرقمية تحتاج حداً أدنى أو أعلى")
		case !numeric && r.Passed == nil:
			return nil, PmUserErr("حدد مطابق أو غير مطابق لـ«" + r.Subject + "»")
		}
		if r.RetestOf != nil {
			if retests[*r.RetestOf] {
				return nil, PmUserErr("نفس الاختبار الفاشل معاد مرتين بالدفعة")
			}
			retests[*r.RetestOf] = true
		}
		seen[r.Subject] = true
		if numeric {
			v := *r.Measured
			ok := (in.MinValue == nil || v >= *in.MinValue) && (in.MaxValue == nil || v <= *in.MaxValue)
			r.Passed = &ok
		}
		if !*r.Passed {
			failed++
		}
	}
	detail := fmt.Sprintf("%s · %d قياس", pmTestLabels[in.Kind], len(in.Rows))
	if failed > 0 {
		detail += fmt.Sprintf(" · %d غير مطابق", failed)
	}
	ids := make([]string, 0, len(in.Rows))
	err = s.tx(projectID, actor, "test.add", detail, func(tx *sqlx.Tx) error {
		var seq int
		if err := tx.Get(&seq, `SELECT COALESCE(max(seq),0) FROM "PmTest" WHERE "projectId"=$1`, projectID); err != nil {
			return err
		}
		for _, r := range in.Rows {
			if r.RetestOf != nil {
				var o struct {
					Project string     `db:"projectId"`
					Kind    string     `db:"kind"`
					Passed  bool       `db:"passed"`
					On      time.Time  `db:"testedOn"`
					Voided  *time.Time `db:"voidedAt"`
					Code    string     `db:"code"`
					Redone  bool       `db:"redone"`
				}
				if err := tx.Get(&o, `SELECT t."projectId", t.kind, t.passed, t."testedOn", t."voidedAt", `+pmTestCode+` AS code,
					EXISTS (SELECT 1 FROM "PmTest" r WHERE r."retestOf"=t.id AND r."voidedAt" IS NULL) AS redone
					FROM "PmTest" t WHERE t.id=$1 FOR UPDATE`, *r.RetestOf); err != nil {
					return PmUserErr("الاختبار المعاد غير موجود")
				}
				switch {
				case o.Project != projectID:
					return PmUserErr("الاختبار المعاد من مشروع ثاني")
				case o.Voided != nil:
					return PmUserErr(o.Code + " ملغى — ما ينعاد")
				case o.Passed:
					return PmUserErr(o.Code + " مطابق — ما يحتاج إعادة")
				case o.Redone:
					return PmUserErr(o.Code + " انعاد مسبقاً")
				case o.Kind != in.Kind:
					return PmUserErr("الإعادة لازم تكون بنفس نوع الاختبار (" + o.Code + ")")
				case tested.Before(o.On):
					return PmUserErr("تاريخ الإعادة قبل تاريخ " + o.Code)
				}
			}
			seq++
			var id string
			if err := tx.Get(&id, `INSERT INTO "PmTest" ("projectId", seq, kind, subject, unit, "minValue", "maxValue", measured, passed,
				"testedOn", "testedBy", witness, instrument, "calibratedUntil", "retestOf", note, "createdById")
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17) RETURNING id`,
				projectID, seq, in.Kind, r.Subject, in.Unit, in.MinValue, in.MaxValue, r.Measured, *r.Passed,
				*tested, in.TestedBy, in.Witness, in.Instrument, cal, r.RetestOf, in.Note, actor); err != nil {
				return err
			}
			ids = append(ids, id)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// VoidTest يلغي قياساً مسجلاً غلط (بسبب). القياس المعاد بإعادة فعّالة ما ينلغى قبل إلغاء إعادته.
func (s *PmService) VoidTest(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإلغاء")
	}
	var t struct {
		Project string `db:"projectId"`
		Code    string `db:"code"`
	}
	if err := s.db.Get(&t, `SELECT t."projectId", `+pmTestCode+` AS code FROM "PmTest" t WHERE t.id=$1`, id); err != nil {
		return ErrPmNotFound
	}
	return s.tx(t.Project, actor, "test.void", t.Code+": "+reason, func(tx *sqlx.Tx) error {
		var redone bool
		if err := tx.Get(&redone, `SELECT EXISTS (SELECT 1 FROM "PmTest" r WHERE r."retestOf"=$1 AND r."voidedAt" IS NULL)`, id); err != nil {
			return err
		}
		if redone {
			return PmUserErr(t.Code + " إله إعادة فعّالة — ألغِ الإعادة أولاً")
		}
		res, err := tx.Exec(`UPDATE "PmTest" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3 WHERE id=$1 AND "voidedAt" IS NULL`, id, actor, reason)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return PmUserErr(t.Code + " ملغى مسبقاً")
		}
		return nil
	})
}

// testAlerts قياسات غير مطابقة ما انعادت.
func testAlerts(q sqlx.Queryer, pid string, today time.Time) ([]pm.Alert, error) {
	var c struct {
		Open int `db:"open"`
		Old  int `db:"old"`
	}
	if err := sqlx.Get(q, &c, `SELECT count(*) AS open, count(*) FILTER (WHERE t."testedOn" < $2::date - $3::int) AS old
		FROM "PmTest" t WHERE t."projectId"=$1 AND `+pmTestOpenCond, pid, today, pmTestOpenDanger); err != nil {
		return nil, err
	}
	if c.Open == 0 {
		return []pm.Alert{}, nil
	}
	lv := "warn"
	if c.Old > 0 {
		lv = "danger"
	}
	return []pm.Alert{{Level: lv, Text: fmt.Sprintf("%d قياس غير مطابق بالاختبارات لم يُعد بعد", c.Open)}}, nil
}
