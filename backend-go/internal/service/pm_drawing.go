package service

// ═══ 📐 مركز القيادة ← سجل المخططات ومراجعاتها وكتب الإرسال (الموجة الثانية، الوحدة ٣٠) ═══
// لكل مشروع سجل مخططاته التنفيذية برقمها (A-101) واختصاصها. كل مخطط إله مراجعات (A، B، C…) بترتيب
// يزيد، والأحدث غير الملغاة هي المعتمدة بالموقع. كتاب الإرسال (TR-001) يجمع مراجعات لجهة وحدة بغرض
// وتاريخ، ويتسجّل استلامه. السجل يكشف: مراجعة للتنفيذ صدرت وما انرسلت، وإرسالية بلا استلام، وإرسالية
// بيها مراجعة صارت قديمة. يختلف عن «سيت المخططات» (تصاميم البيع). ماكو حذف: سحب أو إلغاء بسبب.

import (
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"staffmange-api/internal/pm"
)

var (
	pmDrawingDisciplines = []string{"architectural", "structural", "electrical", "mechanical", "plumbing", "fire", "low_current", "solar", "civil", "landscape", "shop", "other"}
	pmDrawingPurposes    = []string{"review", "construction", "as_built", "info", "tender"}
)

const (
	pmTransmittalAckDays = 14 // إرسالية بلا استلام أكثر من هذا = إنذار
	pmDrawingUnsentDays  = 7  // مراجعة للتنفيذ ما انرسلت أكثر من هذا = إنذار
)

type PmDrawingRev struct {
	ID         string     `db:"id" json:"id"`
	DrawingID  string     `db:"drawingId" json:"drawingId"`
	Rev        string     `db:"rev" json:"rev"`
	Ord        int        `db:"ord" json:"ord"`
	Purpose    string     `db:"purpose" json:"purpose"`
	IssuedOn   string     `db:"issuedOn" json:"issuedOn"`
	Note       *string    `db:"note" json:"note"`
	CreatedBy  string     `db:"createdByName" json:"createdByName"`
	VoidedAt   *time.Time `db:"voidedAt" json:"voidedAt"`
	VoidReason *string    `db:"voidReason" json:"voidReason"`
	Sent       int        `db:"sent" json:"sent"` // عدد كتب الإرسال الفعّالة اللي بيها
	Latest     bool       `db:"-" json:"latest"`
}

type PmDrawing struct {
	ID           string         `db:"id" json:"id"`
	Number       string         `db:"number" json:"number"`
	Discipline   string         `db:"discipline" json:"discipline"`
	Title        string         `db:"title" json:"title"`
	Scale        *string        `db:"scale" json:"scale"`
	CreatedBy    string         `db:"createdByName" json:"createdByName"`
	CreatedAt    time.Time      `db:"createdAt" json:"createdAt"`
	RetiredAt    *time.Time     `db:"retiredAt" json:"retiredAt"`
	RetireReason *string        `db:"retireReason" json:"retireReason"`
	Revs         []PmDrawingRev `db:"-" json:"revs"`
	Latest       *PmDrawingRev  `db:"-" json:"latest"`
}

type PmTransmittalItem struct {
	TransmittalID string `db:"transmittalId" json:"-"`
	RevisionID    string `db:"revisionId" json:"revisionId"`
	DrawingID     string `db:"drawingId" json:"drawingId"`
	Number        string `db:"number" json:"number"`
	Title         string `db:"title" json:"title"`
	Rev           string `db:"rev" json:"rev"`
	Copies        int    `db:"copies" json:"copies"`
	RevVoided     bool   `db:"revVoided" json:"revVoided"`
	Superseded    bool   `db:"-" json:"superseded"` // صدرت بعدها مراجعة أحدث
}

type PmTransmittal struct {
	ID         string              `db:"id" json:"id"`
	Code       string              `db:"code" json:"code"`
	Recipient  string              `db:"recipient" json:"recipient"`
	Purpose    string              `db:"purpose" json:"purpose"`
	SentOn     string              `db:"sentOn" json:"sentOn"`
	Note       *string             `db:"note" json:"note"`
	AckOn      *string             `db:"ackOn" json:"ackOn"`
	AckBy      *string             `db:"ackBy" json:"ackBy"`
	WaitDays   *int                `db:"waitDays" json:"waitDays"` // بلا استلام: أيام من الإرسال
	CreatedBy  string              `db:"createdByName" json:"createdByName"`
	VoidedAt   *time.Time          `db:"voidedAt" json:"voidedAt"`
	VoidReason *string             `db:"voidReason" json:"voidReason"`
	Items      []PmTransmittalItem `db:"-" json:"items"`
}

type PmDrawingSummary struct {
	Drawings     int `json:"drawings"`     // الفعّالة (غير المسحوبة)
	NoRev        int `json:"noRev"`        // بلا أي مراجعة
	Construction int `json:"construction"` // أحدث مراجعتها للتنفيذ أو كما نُفّذ
	Unsent       int `json:"unsent"`       // أحدث مراجعتها ما انرسلت لأحد
	Transmittals int `json:"transmittals"` // كتب الإرسال الفعّالة
	Unacked      int `json:"unacked"`      // بلا استلام
	Stale        int `json:"stale"`        // كتب بيها مراجعة صارت قديمة
}

type PmDrawings struct {
	Drawings     []PmDrawing      `json:"drawings"`
	Transmittals []PmTransmittal  `json:"transmittals"`
	Summary      PmDrawingSummary `json:"summary"`
}

func pmTransmittalCode(a string) string { return `'TR-' || lpad(` + a + `.seq::text, 3, '0')` }

// Drawings سجل مخططات المشروع ومراجعاتها وكتب إرسالها.
func (s *PmService) Drawings(projectID string) (*PmDrawings, error) {
	var ok bool
	if err := s.db.Get(&ok, `SELECT true FROM "PmProject" WHERE id=$1 AND "archivedAt" IS NULL`, projectID); err != nil {
		return nil, ErrPmNotFound
	}
	out := &PmDrawings{Drawings: []PmDrawing{}, Transmittals: []PmTransmittal{}}
	if err := s.db.Select(&out.Drawings, `SELECT d.id, d.number, d.discipline, d.title, d.scale, e.name AS "createdByName", d."createdAt", d."retiredAt", d."retireReason"
		FROM "PmDrawing" d JOIN "Employee" e ON e.id=d."createdById"
		WHERE d."projectId"=$1 ORDER BY d."retiredAt" IS NOT NULL, d.discipline, d.number`, projectID); err != nil {
		return nil, err
	}
	var revs []PmDrawingRev
	if err := s.db.Select(&revs, `SELECT r.id, r."drawingId", r.rev, r.ord, r.purpose, to_char(r."issuedOn",'YYYY-MM-DD') AS "issuedOn", r.note,
		e.name AS "createdByName", r."voidedAt", r."voidReason",
		(SELECT count(*) FROM "PmTransmittalItem" ti JOIN "PmTransmittal" t ON t.id=ti."transmittalId" WHERE ti."revisionId"=r.id AND t."voidedAt" IS NULL) AS sent
		FROM "PmDrawingRev" r JOIN "PmDrawing" d ON d.id=r."drawingId" JOIN "Employee" e ON e.id=r."createdById"
		WHERE d."projectId"=$1 ORDER BY r.ord DESC`, projectID); err != nil {
		return nil, err
	}
	byDrawing := map[string][]PmDrawingRev{}
	latestRev := map[string]string{} // drawingId → id أحدث مراجعة فعّالة
	for _, r := range revs {
		if r.VoidedAt == nil {
			if _, seen := latestRev[r.DrawingID]; !seen {
				latestRev[r.DrawingID] = r.ID
				r.Latest = true
			}
		}
		byDrawing[r.DrawingID] = append(byDrawing[r.DrawingID], r)
	}
	sm := &out.Summary
	for i := range out.Drawings {
		d := &out.Drawings[i]
		d.Revs = byDrawing[d.ID]
		if d.Revs == nil {
			d.Revs = []PmDrawingRev{}
		}
		for j := range d.Revs {
			if d.Revs[j].Latest {
				l := d.Revs[j]
				d.Latest = &l
			}
		}
		if d.RetiredAt != nil {
			continue
		}
		sm.Drawings++
		switch {
		case d.Latest == nil:
			sm.NoRev++
		default:
			if d.Latest.Purpose == "construction" || d.Latest.Purpose == "as_built" {
				sm.Construction++
			}
			if d.Latest.Sent == 0 {
				sm.Unsent++
			}
		}
	}

	if err := s.db.Select(&out.Transmittals, `SELECT t.id, `+pmTransmittalCode("t")+` AS code, t.recipient, t.purpose, to_char(t."sentOn",'YYYY-MM-DD') AS "sentOn",
		t.note, to_char(t."ackOn",'YYYY-MM-DD') AS "ackOn", t."ackBy",
		CASE WHEN t."ackOn" IS NULL AND t."voidedAt" IS NULL THEN ($2::date - t."sentOn") END AS "waitDays",
		e.name AS "createdByName", t."voidedAt", t."voidReason"
		FROM "PmTransmittal" t JOIN "Employee" e ON e.id=t."createdById"
		WHERE t."projectId"=$1 ORDER BY t."voidedAt" IS NOT NULL, t.seq DESC`, projectID, s.Today()); err != nil {
		return nil, err
	}
	var items []PmTransmittalItem
	if err := s.db.Select(&items, `SELECT ti."transmittalId", ti."revisionId", d.id AS "drawingId", d.number, d.title, r.rev, ti.copies, r."voidedAt" IS NOT NULL AS "revVoided"
		FROM "PmTransmittalItem" ti JOIN "PmTransmittal" t ON t.id=ti."transmittalId" JOIN "PmDrawingRev" r ON r.id=ti."revisionId" JOIN "PmDrawing" d ON d.id=r."drawingId"
		WHERE t."projectId"=$1 ORDER BY d.number`, projectID); err != nil {
		return nil, err
	}
	byT := map[string][]PmTransmittalItem{}
	for _, it := range items {
		if l, ok := latestRev[it.DrawingID]; ok && l != it.RevisionID && !it.RevVoided {
			it.Superseded = true
		}
		byT[it.TransmittalID] = append(byT[it.TransmittalID], it)
	}
	for i := range out.Transmittals {
		t := &out.Transmittals[i]
		t.Items = byT[t.ID]
		if t.Items == nil {
			t.Items = []PmTransmittalItem{}
		}
		if t.VoidedAt != nil {
			continue
		}
		sm.Transmittals++
		if t.AckOn == nil {
			sm.Unacked++
		}
		for _, it := range t.Items {
			if it.Superseded {
				sm.Stale++
				break
			}
		}
	}
	return out, nil
}

type PmDrawingRevInput struct {
	Rev      string  `json:"rev"`
	Purpose  string  `json:"purpose"`
	IssuedOn string  `json:"issuedOn"`
	Note     *string `json:"note"`
}

type PmDrawingInput struct {
	Number     string             `json:"number"`
	Discipline string             `json:"discipline"`
	Title      string             `json:"title"`
	Scale      *string            `json:"scale"`
	First      *PmDrawingRevInput `json:"first"` // المراجعة الأولى (اختياري)
}

func (s *PmService) checkRevInput(in *PmDrawingRevInput) (*time.Time, error) {
	in.Rev, in.Note = strings.ToUpper(strings.TrimSpace(in.Rev)), trim(in.Note)
	d, err := pdate(&in.IssuedOn, "تاريخ الإصدار")
	switch {
	case err != nil:
		return nil, err
	case runes(in.Rev) < 1 || runes(in.Rev) > 6:
		return nil, PmUserErr("رمز المراجعة من حرف إلى 6 أحرف (A، B، 0، 1…)")
	case !oneOf(in.Purpose, pmDrawingPurposes...):
		return nil, PmUserErr("غرض الإصدار")
	case d == nil:
		return nil, PmUserErr("حدّد تاريخ الإصدار")
	case d.After(s.Today()):
		return nil, PmUserErr("تاريخ الإصدار في المستقبل")
	case in.Note != nil && runes(*in.Note) > 500:
		return nil, PmUserErr("وصف التغيير أطول من 500 حرف")
	}
	return d, nil
}

// insertRev يضيف مراجعة لمخطط داخل المعاملة: الرمز ما يتكرر بالفعّالة، والتاريخ ما يرجع لورا.
func insertRev(tx *sqlx.Tx, actor, drawingID string, in PmDrawingRevInput, d *time.Time) error {
	var c struct {
		Taken bool       `db:"taken"`
		Last  *time.Time `db:"last"`
	}
	if err := tx.Get(&c, `SELECT EXISTS (SELECT 1 FROM "PmDrawingRev" WHERE "drawingId"=$1 AND rev=$2 AND "voidedAt" IS NULL) AS taken,
		(SELECT max("issuedOn") FROM "PmDrawingRev" WHERE "drawingId"=$1 AND "voidedAt" IS NULL) AS last`, drawingID, in.Rev); err != nil {
		return err
	}
	switch {
	case c.Taken:
		return PmUserErr("المراجعة " + in.Rev + " موجودة لهذا المخطط")
	case c.Last != nil && d.Before(*c.Last):
		return PmUserErr("تاريخ الإصدار قبل آخر مراجعة (" + c.Last.Format("2006-01-02") + ")")
	}
	_, err := tx.Exec(`INSERT INTO "PmDrawingRev" ("drawingId", rev, ord, purpose, "issuedOn", note, "createdById")
		VALUES ($1, $2, (SELECT COALESCE(MAX(ord), 0) + 1 FROM "PmDrawingRev" WHERE "drawingId"=$1), $3, $4, $5, $6)`,
		drawingID, in.Rev, in.Purpose, d, in.Note, actor)
	return err
}

// AddDrawing يسجّل مخططاً بالمشروع، ومعه مراجعته الأولى إذا انطت.
func (s *PmService) AddDrawing(actor, projectID string, in PmDrawingInput) (string, error) {
	in.Number, in.Title, in.Scale = strings.ToUpper(strings.TrimSpace(in.Number)), strings.TrimSpace(in.Title), trim(in.Scale)
	switch {
	case runes(in.Number) < 1 || runes(in.Number) > 40:
		return "", PmUserErr("رقم المخطط من حرف إلى 40")
	case !oneOf(in.Discipline, pmDrawingDisciplines...):
		return "", PmUserErr("اختصاص المخطط")
	case runes(in.Title) < 3 || runes(in.Title) > 200:
		return "", PmUserErr("عنوان المخطط من 3 إلى 200 حرف")
	case in.Scale != nil && runes(*in.Scale) > 20:
		return "", PmUserErr("المقياس أطول من 20 حرفاً")
	}
	var first *time.Time
	if in.First != nil {
		d, err := s.checkRevInput(in.First)
		if err != nil {
			return "", err
		}
		first = d
	}
	var id string
	err := s.tx(projectID, actor, "drawing.add", in.Number+": "+in.Title, func(tx *sqlx.Tx) error {
		var taken bool
		if err := tx.Get(&taken, `SELECT EXISTS (SELECT 1 FROM "PmDrawing" WHERE "projectId"=$1 AND number=$2)`, projectID, in.Number); err != nil {
			return err
		}
		if taken {
			return PmUserErr("رقم المخطط " + in.Number + " مسجّل بهذا المشروع")
		}
		if err := tx.Get(&id, `INSERT INTO "PmDrawing" ("projectId", number, discipline, title, scale, "createdById")
			VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`, projectID, in.Number, in.Discipline, in.Title, in.Scale, actor); err != nil {
			return err
		}
		if in.First != nil {
			return insertRev(tx, actor, id, *in.First, first)
		}
		return nil
	})
	return id, err
}

type pmDrawingRef struct {
	Project string     `db:"projectId"`
	Number  string     `db:"number"`
	Retired *time.Time `db:"retiredAt"`
}

func (s *PmService) drawingRef(id string) (pmDrawingRef, error) {
	var r pmDrawingRef
	if err := s.db.Get(&r, `SELECT "projectId", number, "retiredAt" FROM "PmDrawing" WHERE id=$1`, id); err != nil {
		return r, ErrPmNotFound
	}
	return r, nil
}

// AddDrawingRev يصدر مراجعة جديدة لمخطط فعّال؛ تصير هي الأحدث.
func (s *PmService) AddDrawingRev(actor, drawingID string, in PmDrawingRevInput) error {
	d, err := s.checkRevInput(&in)
	if err != nil {
		return err
	}
	r, err := s.drawingRef(drawingID)
	if err != nil {
		return err
	}
	if r.Retired != nil {
		return PmUserErr("المخطط مسحوب")
	}
	return s.tx(r.Project, actor, "drawing.rev", r.Number+" مراجعة "+in.Rev, func(tx *sqlx.Tx) error {
		if _, err := tx.Exec(`SELECT 1 FROM "PmDrawing" WHERE id=$1 AND "retiredAt" IS NULL FOR UPDATE`, drawingID); err != nil {
			return err
		}
		return insertRev(tx, actor, drawingID, in, d)
	})
}

// RetireDrawing يسحب مخططاً من السجل (ألغي أو اندمج بغيره) بسبب؛ تاريخه يبقى.
func (s *PmService) RetireDrawing(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب السحب")
	}
	r, err := s.drawingRef(id)
	if err != nil {
		return err
	}
	if r.Retired != nil {
		return PmUserErr("المخطط مسحوب مسبقاً")
	}
	return s.tx(r.Project, actor, "drawing.retire", r.Number+": "+reason, func(tx *sqlx.Tx) error {
		res, err := tx.Exec(`UPDATE "PmDrawing" SET "retiredAt"=now(), "retiredById"=$2, "retireReason"=$3 WHERE id=$1 AND "retiredAt" IS NULL`, id, actor, reason)
		if err != nil {
			return err
		}
		return mustOne(res)
	})
}

// VoidDrawingRev يلغي مراجعة انسجلت غلط (بسبب). المراجعة المرسلة بكتاب فعّال ما تتلغى قبل إلغاء الكتاب.
func (s *PmService) VoidDrawingRev(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإلغاء")
	}
	var r struct {
		Project string `db:"projectId"`
		Label   string `db:"label"`
	}
	if err := s.db.Get(&r, `SELECT d."projectId", d.number || ' مراجعة ' || x.rev AS label
		FROM "PmDrawingRev" x JOIN "PmDrawing" d ON d.id=x."drawingId" WHERE x.id=$1 AND x."voidedAt" IS NULL`, id); err != nil {
		return PmUserErr("المراجعة ملغاة مسبقاً")
	}
	return s.tx(r.Project, actor, "drawing.rev_void", r.Label+": "+reason, func(tx *sqlx.Tx) error {
		var sent bool
		if err := tx.Get(&sent, `SELECT EXISTS (SELECT 1 FROM "PmTransmittalItem" ti JOIN "PmTransmittal" t ON t.id=ti."transmittalId"
			WHERE ti."revisionId"=$1 AND t."voidedAt" IS NULL)`, id); err != nil {
			return err
		}
		if sent {
			return PmUserErr("المراجعة مرسلة بكتاب إرسال فعّال؛ ألغِ الكتاب أولاً أو أصدر مراجعة أحدث")
		}
		res, err := tx.Exec(`UPDATE "PmDrawingRev" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3 WHERE id=$1 AND "voidedAt" IS NULL`, id, actor, reason)
		if err != nil {
			return err
		}
		return mustOne(res)
	})
}

type PmTransmittalLine struct {
	RevisionID string `json:"revisionId"`
	Copies     int    `json:"copies"`
}

type PmTransmittalInput struct {
	Recipient string              `json:"recipient"`
	Purpose   string              `json:"purpose"`
	SentOn    string              `json:"sentOn"`
	Note      *string             `json:"note"`
	Items     []PmTransmittalLine `json:"items"`
}

// AddTransmittal يسجّل كتاب إرسال مخططات لجهة: مراجعات فعّالة من مخططات فعّالة بنفس المشروع.
func (s *PmService) AddTransmittal(actor, projectID string, in PmTransmittalInput) (string, error) {
	in.Recipient, in.Note = strings.TrimSpace(in.Recipient), trim(in.Note)
	d, err := pdate(&in.SentOn, "تاريخ الإرسال")
	switch {
	case err != nil:
		return "", err
	case runes(in.Recipient) < 2 || runes(in.Recipient) > 160:
		return "", PmUserErr("الجهة المرسَل إليها من 2 إلى 160 حرفاً")
	case !oneOf(in.Purpose, pmDrawingPurposes...):
		return "", PmUserErr("غرض الإرسال")
	case d == nil:
		return "", PmUserErr("حدّد تاريخ الإرسال")
	case d.After(s.Today()):
		return "", PmUserErr("تاريخ الإرسال في المستقبل")
	case in.Note != nil && runes(*in.Note) > 500:
		return "", PmUserErr("الملاحظة أطول من 500 حرف")
	case len(in.Items) == 0:
		return "", PmUserErr("اختر مخططاً واحداً على الأقل")
	case len(in.Items) > 200:
		return "", PmUserErr("الكتاب الواحد حتى 200 مخطط")
	}
	ids := make([]string, 0, len(in.Items))
	seen := map[string]bool{}
	for i := range in.Items {
		it := &in.Items[i]
		if it.Copies == 0 {
			it.Copies = 1
		}
		if it.Copies < 1 || it.Copies > 100 {
			return "", PmUserErr("عدد النسخ من 1 إلى 100")
		}
		if seen[it.RevisionID] {
			return "", PmUserErr("المراجعة مكررة بالكتاب")
		}
		seen[it.RevisionID] = true
		ids = append(ids, it.RevisionID)
	}
	var id string
	err = s.tx(projectID, actor, "transmittal.add", fmt.Sprintf("إلى %s: %d مخطط", in.Recipient, len(in.Items)), func(tx *sqlx.Tx) error {
		var revs []struct {
			ID      string    `db:"id"`
			Issued  time.Time `db:"issuedOn"`
			Voided  bool      `db:"voided"`
			Retired bool      `db:"retired"`
			Project string    `db:"projectId"`
			Number  string    `db:"number"`
			Rev     string    `db:"rev"`
		}
		if err := tx.Select(&revs, `SELECT r.id, r."issuedOn", r."voidedAt" IS NOT NULL AS voided, d."retiredAt" IS NOT NULL AS retired, d."projectId", d.number, r.rev
			FROM "PmDrawingRev" r JOIN "PmDrawing" d ON d.id=r."drawingId" WHERE r.id = ANY($1) FOR SHARE OF r`, pq.Array(ids)); err != nil {
			return err
		}
		if len(revs) != len(ids) {
			return PmUserErr("إحدى المراجعات غير موجودة")
		}
		for _, r := range revs {
			switch {
			case r.Project != projectID:
				return PmUserErr("إحدى المراجعات ليست من هذا المشروع")
			case r.Voided:
				return PmUserErr("المراجعة " + r.Number + "/" + r.Rev + " ملغاة")
			case r.Retired:
				return PmUserErr("المخطط " + r.Number + " مسحوب")
			case d.Before(r.Issued):
				return PmUserErr("تاريخ الإرسال قبل إصدار " + r.Number + "/" + r.Rev)
			}
		}
		if err := tx.Get(&id, `INSERT INTO "PmTransmittal" ("projectId", seq, recipient, purpose, "sentOn", note, "createdById")
			VALUES ($1, (SELECT COALESCE(MAX(seq), 0) + 1 FROM "PmTransmittal" WHERE "projectId"=$1), $2,$3,$4,$5,$6) RETURNING id`,
			projectID, in.Recipient, in.Purpose, d, in.Note, actor); err != nil {
			return err
		}
		for _, it := range in.Items {
			if _, err := tx.Exec(`INSERT INTO "PmTransmittalItem" ("transmittalId", "revisionId", copies) VALUES ($1,$2,$3)`, id, it.RevisionID, it.Copies); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

type pmTransmittalRef struct {
	Project string    `db:"projectId"`
	Code    string    `db:"code"`
	SentOn  time.Time `db:"sentOn"`
	Acked   bool      `db:"acked"`
}

func (s *PmService) transmittalRef(id string) (pmTransmittalRef, error) {
	var r pmTransmittalRef
	if err := s.db.Get(&r, `SELECT t."projectId", `+pmTransmittalCode("t")+` AS code, t."sentOn", t."ackOn" IS NOT NULL AS acked
		FROM "PmTransmittal" t WHERE t.id=$1 AND t."voidedAt" IS NULL`, id); err != nil {
		return r, ErrPmNotFound
	}
	return r, nil
}

type PmTransmittalAck struct {
	AckOn string  `json:"ackOn"`
	AckBy *string `json:"ackBy"` // اسم المستلم كما بالتوقيع
}

// AckTransmittal يسجّل استلام الجهة للكتاب.
func (s *PmService) AckTransmittal(actor, id string, in PmTransmittalAck) error {
	in.AckBy = trim(in.AckBy)
	d, err := pdate(&in.AckOn, "تاريخ الاستلام")
	switch {
	case err != nil:
		return err
	case d == nil:
		return PmUserErr("حدّد تاريخ الاستلام")
	case d.After(s.Today()):
		return PmUserErr("تاريخ الاستلام في المستقبل")
	case in.AckBy != nil && runes(*in.AckBy) > 120:
		return PmUserErr("اسم المستلم أطول من 120 حرفاً")
	}
	r, err := s.transmittalRef(id)
	switch {
	case err != nil:
		return err
	case r.Acked:
		return PmUserErr("الاستلام مسجّل مسبقاً")
	case d.Before(r.SentOn):
		return PmUserErr("تاريخ الاستلام قبل تاريخ الإرسال")
	}
	return s.tx(r.Project, actor, "transmittal.ack", r.Code+" استُلم بتاريخ "+d.Format("2006-01-02"), func(tx *sqlx.Tx) error {
		res, err := tx.Exec(`UPDATE "PmTransmittal" SET "ackOn"=$2, "ackBy"=$3 WHERE id=$1 AND "ackOn" IS NULL AND "voidedAt" IS NULL`, id, d, in.AckBy)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return PmUserErr("الاستلام مسجّل مسبقاً")
		}
		return nil
	})
}

// VoidTransmittal يلغي كتاب إرسال انسجل غلط (بسبب).
func (s *PmService) VoidTransmittal(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإلغاء")
	}
	r, err := s.transmittalRef(id)
	if err != nil {
		return PmUserErr("الكتاب ملغى مسبقاً")
	}
	return s.tx(r.Project, actor, "transmittal.void", r.Code+": "+reason, func(tx *sqlx.Tx) error {
		res, err := tx.Exec(`UPDATE "PmTransmittal" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3 WHERE id=$1 AND "voidedAt" IS NULL`, id, actor, reason)
		if err != nil {
			return err
		}
		return mustOne(res)
	})
}

// pmLatestRev أحدث مراجعة فعّالة لكل مخطط فعّال (alias lr: drawingId, id, purpose, issuedOn).
const pmLatestRev = `(SELECT DISTINCT ON (r."drawingId") r."drawingId", r.id, r.purpose, r."issuedOn"
	FROM "PmDrawingRev" r JOIN "PmDrawing" d ON d.id=r."drawingId"
	WHERE d."projectId"=$1 AND d."retiredAt" IS NULL AND r."voidedAt" IS NULL ORDER BY r."drawingId", r.ord DESC) lr`

// drawingAlerts إنذارات سجل المخططات للوحة المشروع.
func drawingAlerts(q sqlx.Queryer, pid string, today time.Time) ([]pm.Alert, error) {
	var c struct {
		Unsent  int `db:"unsent"`
		Unacked int `db:"unacked"`
	}
	if err := sqlx.Get(q, &c, `SELECT
		(SELECT count(*) FROM `+pmLatestRev+` WHERE lr.purpose IN ('construction','as_built') AND lr."issuedOn" < $2::date - $3::int
			AND NOT EXISTS (SELECT 1 FROM "PmTransmittalItem" ti JOIN "PmTransmittal" t ON t.id=ti."transmittalId" WHERE ti."revisionId"=lr.id AND t."voidedAt" IS NULL)) AS unsent,
		(SELECT count(*) FROM "PmTransmittal" t WHERE t."projectId"=$1 AND t."voidedAt" IS NULL AND t."ackOn" IS NULL AND t."sentOn" < $2::date - $4::int) AS unacked`,
		pid, today, pmDrawingUnsentDays, pmTransmittalAckDays); err != nil {
		return nil, err
	}
	out := []pm.Alert{}
	if c.Unsent > 0 {
		out = append(out, pm.Alert{Level: "warn", Text: fmt.Sprintf("%d مخطط صدرت مراجعته للتنفيذ منذ أكثر من %d أيام ولم تُرسل", c.Unsent, pmDrawingUnsentDays)})
	}
	if c.Unacked > 0 {
		out = append(out, pm.Alert{Level: "warn", Text: fmt.Sprintf("%d كتاب إرسال مخططات بلا استلام منذ أكثر من %d يوماً", c.Unacked, pmTransmittalAckDays)})
	}
	return out, nil
}
