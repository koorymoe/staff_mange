package service

// ═══ ✉️ مركز القيادة ← سجل المراسلات (الموجة الثانية، الوحدة ٢٠) ═══
// الوارد (IN-NNN) والصادر (OUT-NNN) لكل مشروع بتاريخ وجهة وموضوع وتصنيف. الكتاب اللي يحتاج رد إله
// موعد؛ الرد = كتاب بالاتجاه المعاكس مربوط بيه، ويسكّره بنفس المعاملة. التسكير بلا رد يحتاج سبباً.
// إلغاء الرد يرجّع الأصل مفتوحاً إذا ما بقى إله رد ثاني. ماكو حذف: إلغاء بسبب. كل حركة بسجل المشروع.

import (
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/pm"
)

var pmLetterCats = []string{"general", "instruction", "approval", "payment", "variation", "delay", "claim", "notice", "handover", "other"}

type PmLetter struct {
	ID         string     `db:"id" json:"id"`
	Direction  string     `db:"direction" json:"direction"`
	Code       string     `db:"code" json:"code"`
	LetterDate string     `db:"letterDate" json:"letterDate"`
	Party      string     `db:"party" json:"party"`
	OurRef     *string    `db:"ourRef" json:"ourRef"`
	TheirRef   *string    `db:"theirRef" json:"theirRef"`
	Subject    string     `db:"subject" json:"subject"`
	Summary    *string    `db:"summary" json:"summary"`
	Category   string     `db:"category" json:"category"`
	NeedsReply bool       `db:"needsReply" json:"needsReply"`
	ReplyDue   *string    `db:"replyDue" json:"replyDue"`
	LateDays   int        `db:"lateDays" json:"lateDays"` // متأخر عن موعد الرد (والكتاب مفتوح)
	ReplyToID  *string    `db:"replyToId" json:"replyToId"`
	ReplyTo    *string    `db:"replyToCode" json:"replyToCode"`
	Replies    *string    `db:"replies" json:"replies"` // رموز الردود الفعّالة عليه
	ClosedAt   *time.Time `db:"closedAt" json:"closedAt"`
	ClosedBy   *string    `db:"closedByName" json:"closedByName"`
	CloseNote  *string    `db:"closeNote" json:"closeNote"`
	CreatedBy  string     `db:"createdByName" json:"createdByName"`
	CreatedAt  time.Time  `db:"createdAt" json:"createdAt"`
	VoidedAt   *time.Time `db:"voidedAt" json:"voidedAt"`
	VoidReason *string    `db:"voidReason" json:"voidReason"`
}

type PmLetterSummary struct {
	In          int `json:"in"`
	Out         int `json:"out"`
	AwaitUs     int `json:"awaitUs"`     // واردة تنتظر ردنا
	AwaitUsLate int `json:"awaitUsLate"` // منها فات موعدها
	AwaitThem   int `json:"awaitThem"`   // صادرة ننتظر ردهم
	ThemLate    int `json:"themLate"`
}

type PmLetters struct {
	Letters []PmLetter      `json:"letters"`
	Summary PmLetterSummary `json:"summary"`
}

func pmLetterCode(a string) string {
	return `CASE ` + a + `.direction WHEN 'in' THEN 'IN' ELSE 'OUT' END || '-' || lpad(` + a + `.seq::text, 3, '0')`
}

const pmLetterOpen = `l."needsReply" AND l."closedAt" IS NULL AND l."voidedAt" IS NULL`

// Letters سجل مراسلات المشروع: الأحدث أولاً، ويا الردود وموعد كل رد.
func (s *PmService) Letters(projectID string) (*PmLetters, error) {
	var ok bool
	if err := s.db.Get(&ok, `SELECT true FROM "PmProject" WHERE id=$1 AND "archivedAt" IS NULL`, projectID); err != nil {
		return nil, ErrPmNotFound
	}
	out := &PmLetters{Letters: []PmLetter{}}
	if err := s.db.Select(&out.Letters, `SELECT l.id, l.direction, `+pmLetterCode("l")+` AS code, to_char(l."letterDate",'YYYY-MM-DD') AS "letterDate",
		l.party, l."ourRef", l."theirRef", l.subject, l.summary, l.category, l."needsReply", to_char(l."replyDue",'YYYY-MM-DD') AS "replyDue",
		CASE WHEN `+pmLetterOpen+` AND l."replyDue" < $2::date THEN ($2::date - l."replyDue") ELSE 0 END AS "lateDays",
		l."replyToId", `+pmLetterCode("r")+` AS "replyToCode",
		(SELECT string_agg(`+pmLetterCode("x")+`, '، ' ORDER BY x.seq) FROM "PmLetter" x WHERE x."replyToId"=l.id AND x."voidedAt" IS NULL) AS replies,
		l."closedAt", ce.name AS "closedByName", l."closeNote", e.name AS "createdByName", l."createdAt", l."voidedAt", l."voidReason"
		FROM "PmLetter" l JOIN "Employee" e ON e.id=l."createdById" LEFT JOIN "Employee" ce ON ce.id=l."closedById" LEFT JOIN "PmLetter" r ON r.id=l."replyToId"
		WHERE l."projectId"=$1 ORDER BY l."voidedAt" IS NOT NULL, l."letterDate" DESC, l."createdAt" DESC`, projectID, s.Today()); err != nil {
		return nil, err
	}
	sm := &out.Summary
	for _, l := range out.Letters {
		if l.VoidedAt != nil {
			continue
		}
		if l.Direction == "in" {
			sm.In++
		} else {
			sm.Out++
		}
		if !l.NeedsReply || l.ClosedAt != nil {
			continue
		}
		switch l.Direction {
		case "in":
			sm.AwaitUs++
			if l.LateDays > 0 {
				sm.AwaitUsLate++
			}
		default:
			sm.AwaitThem++
			if l.LateDays > 0 {
				sm.ThemLate++
			}
		}
	}
	return out, nil
}

type PmLetterInput struct {
	Direction  string  `json:"direction"`
	LetterDate string  `json:"letterDate"`
	Party      string  `json:"party"`
	OurRef     *string `json:"ourRef"`
	TheirRef   *string `json:"theirRef"`
	Subject    string  `json:"subject"`
	Summary    *string `json:"summary"`
	Category   string  `json:"category"`
	NeedsReply bool    `json:"needsReply"`
	ReplyDue   *string `json:"replyDue"`
	ReplyToID  *string `json:"replyToId"`
}

// AddLetter يسجّل كتاباً وارداً أو صادراً برقمه التالي. إذا كان رداً يسكّر الكتاب الأصل بنفس المعاملة.
func (s *PmService) AddLetter(actor, projectID string, in PmLetterInput) (string, error) {
	in.Party, in.Subject = strings.TrimSpace(in.Party), strings.TrimSpace(in.Subject)
	in.OurRef, in.TheirRef, in.Summary, in.ReplyToID = trim(in.OurRef), trim(in.TheirRef), trim(in.Summary), trim(in.ReplyToID)
	if in.Category == "" {
		in.Category = "general"
	}
	d, err := pdate(&in.LetterDate, "تاريخ الكتاب")
	if err != nil {
		return "", err
	}
	due, err := pdate(in.ReplyDue, "موعد الرد")
	switch {
	case err != nil:
		return "", err
	case in.Direction != "in" && in.Direction != "out":
		return "", PmUserErr("الاتجاه: وارد أو صادر")
	case d == nil:
		return "", PmUserErr("حدّد تاريخ الكتاب")
	case d.After(s.Today()):
		return "", PmUserErr("تاريخ الكتاب في المستقبل")
	case runes(in.Party) < 2 || runes(in.Party) > 160:
		return "", PmUserErr(map[string]string{"in": "الجهة المرسِلة", "out": "الجهة المرسَل إليها"}[in.Direction])
	case runes(in.Subject) < 3 || runes(in.Subject) > 200:
		return "", PmUserErr("الموضوع من 3 إلى 200 حرف")
	case !oneOf(in.Category, pmLetterCats...):
		return "", PmUserErr("تصنيف الكتاب")
	case due != nil && !in.NeedsReply:
		return "", PmUserErr("موعد الرد لكتاب يحتاج رداً فقط")
	case due != nil && due.Before(*d):
		return "", PmUserErr("موعد الرد قبل تاريخ الكتاب")
	}
	kind := map[string]string{"in": "وارد", "out": "صادر"}[in.Direction]
	var id string
	err = s.tx(projectID, actor, "letter.add", kind+" — "+in.Party+": "+in.Subject, func(tx *sqlx.Tx) error {
		if in.ReplyToID != nil {
			var org struct {
				Dir     string     `db:"direction"`
				Voided  bool       `db:"voided"`
				Needs   bool       `db:"needsReply"`
				Closed  *time.Time `db:"closedAt"`
				Date    time.Time  `db:"letterDate"`
				Project string     `db:"projectId"`
			}
			if err := tx.Get(&org, `SELECT direction, "voidedAt" IS NOT NULL AS voided, "needsReply", "closedAt", "letterDate", "projectId" FROM "PmLetter" WHERE id=$1 FOR UPDATE`, *in.ReplyToID); err != nil || org.Project != projectID {
				return PmUserErr("الكتاب الأصل ليس من هذا المشروع")
			}
			switch {
			case org.Voided:
				return PmUserErr("الكتاب الأصل ملغي")
			case org.Dir == in.Direction:
				return PmUserErr("الرد يكون بالاتجاه المعاكس (وارد على صادر أو العكس)")
			case d.Before(org.Date):
				return PmUserErr("تاريخ الرد قبل تاريخ الكتاب الأصل")
			}
			if org.Needs && org.Closed == nil {
				if _, err := tx.Exec(`UPDATE "PmLetter" SET "closedAt"=now(), "closedById"=$2 WHERE id=$1`, *in.ReplyToID, actor); err != nil {
					return err
				}
			}
		}
		return tx.Get(&id, `INSERT INTO "PmLetter" ("projectId", direction, seq, "letterDate", party, "ourRef", "theirRef", subject, summary, category, "needsReply", "replyDue", "replyToId", "createdById")
			VALUES ($1, $2, (SELECT COALESCE(MAX(seq), 0) + 1 FROM "PmLetter" WHERE "projectId"=$1 AND direction=$2), $3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) RETURNING id`,
			projectID, in.Direction, d, in.Party, in.OurRef, in.TheirRef, in.Subject, in.Summary, in.Category, in.NeedsReply, due, in.ReplyToID, actor)
	})
	return id, err
}

func (s *PmService) letterProject(id string) (string, string, error) {
	var r struct {
		P    string `db:"projectId"`
		Code string `db:"code"`
	}
	if err := s.db.Get(&r, `SELECT l."projectId", `+pmLetterCode("l")+` AS code FROM "PmLetter" l WHERE l.id=$1`, id); err != nil {
		return "", "", ErrPmNotFound
	}
	return r.P, r.Code, nil
}

// CloseLetter يسكّر كتاباً يحتاج رداً بلا رد مكتوب (انحل بالهاتف، أو ما عاد مطلوب) — بسبب.
func (s *PmService) CloseLetter(actor, id, note string) error {
	note = strings.TrimSpace(note)
	if runes(note) < 3 {
		return PmUserErr("اكتب لماذا يُغلق بلا رد")
	}
	pid, code, err := s.letterProject(id)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "letter.close", code+": "+note, func(tx *sqlx.Tx) error {
		r, err := tx.Exec(`UPDATE "PmLetter" SET "closedAt"=now(), "closedById"=$2, "closeNote"=$3 WHERE id=$1 AND "needsReply" AND "closedAt" IS NULL AND "voidedAt" IS NULL`, id, actor, note)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return PmUserErr("الكتاب لا ينتظر رداً")
		}
		return nil
	})
}

// VoidLetter يلغي كتاباً انسجل غلط (بسبب). إذا كان رداً والأصل تسكّر بيه، الأصل يرجع مفتوحاً
// ما دام ما إله رد فعّال ثاني.
func (s *PmService) VoidLetter(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإلغاء")
	}
	pid, code, err := s.letterProject(id)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "letter.void", code+": "+reason, func(tx *sqlx.Tx) error {
		var replyTo *string
		if err := tx.Get(&replyTo, `UPDATE "PmLetter" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3 WHERE id=$1 AND "voidedAt" IS NULL RETURNING "replyToId"`, id, actor, reason); err != nil {
			return PmUserErr("الكتاب ملغي مسبقاً")
		}
		if replyTo == nil {
			return nil
		}
		_, err := tx.Exec(`UPDATE "PmLetter" o SET "closedAt"=NULL, "closedById"=NULL WHERE o.id=$1 AND o."closeNote" IS NULL AND o."closedAt" IS NOT NULL
			AND NOT EXISTS (SELECT 1 FROM "PmLetter" x WHERE x."replyToId"=o.id AND x."voidedAt" IS NULL)`, *replyTo)
		return err
	})
}

// letterAlerts إنذارات المراسلات للوحة المشروع: واردة فات موعد ردنا أو قريب، وصادرة تأخر ردهم.
func letterAlerts(q sqlx.Queryer, pid string, today time.Time) ([]pm.Alert, error) {
	var c struct {
		UsLate   int `db:"usLate"`
		UsSoon   int `db:"usSoon"`
		ThemLate int `db:"themLate"`
	}
	if err := sqlx.Get(q, &c, `SELECT
		count(*) FILTER (WHERE direction='in' AND "replyDue" < $2::date) AS "usLate",
		count(*) FILTER (WHERE direction='in' AND "replyDue" BETWEEN $2::date AND $2::date + 2) AS "usSoon",
		count(*) FILTER (WHERE direction='out' AND "replyDue" < $2::date) AS "themLate"
		FROM "PmLetter" l WHERE "projectId"=$1 AND `+pmLetterOpen, pid, today); err != nil {
		return nil, err
	}
	out := []pm.Alert{}
	if c.UsLate > 0 {
		out = append(out, pm.Alert{Level: "danger", Text: fmt.Sprintf("%d كتاب وارد فات موعد ردنا عليه", c.UsLate)})
	}
	if c.UsSoon > 0 {
		out = append(out, pm.Alert{Level: "warn", Text: fmt.Sprintf("%d كتاب وارد موعد ردنا عليه خلال يومين", c.UsSoon)})
	}
	if c.ThemLate > 0 {
		out = append(out, pm.Alert{Level: "warn", Text: fmt.Sprintf("%d كتاب صادر تأخر الرد عليه", c.ThemLate)})
	}
	return out, nil
}
