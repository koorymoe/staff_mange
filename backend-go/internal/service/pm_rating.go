package service

// ═══ ⭐ مركز القيادة ← تقييم مقاولي الباطن والموردين (الموجة الثانية، الوحدة ٢٢) ═══
// تقييم من 1 إلى 5 على الجودة والالتزام بالوقت والسلامة (أو لا تنطبق) والتعاون، مربوط اختيارياً بمشروع
// وعقد باطن. أي درجة 2 أو أقل تحتاج ملاحظة. وبجانب التقييم البشري أرقام من النظام نفسه: عقودهم
// وعدم المطابقة والنواقص وملاحظات السلامة على عقودهم. تقييم فقط — ماكو غرامات. ماكو حذف: إلغاء بسبب.

import (
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

type PmPartyRating struct {
	ID          string    `db:"id" json:"id"`
	ProjectID   *string   `db:"projectId" json:"projectId"`
	Project     *string   `db:"projectName" json:"projectName"`
	SubCode     *string   `db:"subCode" json:"subCode"`
	RatedOn     string    `db:"ratedOn" json:"ratedOn"`
	Quality     int       `db:"quality" json:"quality"`
	Schedule    int       `db:"schedule" json:"schedule"`
	Safety      *int      `db:"safety" json:"safety"`
	Cooperation int       `db:"cooperation" json:"cooperation"`
	Overall     float64   `db:"overall" json:"overall"`
	Note        *string   `db:"note" json:"note"`
	CreatedBy   string    `db:"createdByName" json:"createdByName"`
	CreatedAt   time.Time `db:"createdAt" json:"createdAt"`
}

type PmPartyScore struct {
	Count       int      `db:"count" json:"count"`
	Overall     *float64 `db:"overall" json:"overall"`
	Quality     *float64 `db:"quality" json:"quality"`
	Schedule    *float64 `db:"schedule" json:"schedule"`
	Safety      *float64 `db:"safety" json:"safety"`
	Cooperation *float64 `db:"cooperation" json:"cooperation"`
	Last        *string  `db:"last" json:"last"`
}

// PmPartyFacts أرقام من النظام على عقود الطرف (مو رأي).
type PmPartyFacts struct {
	Subcontracts int `db:"subcontracts" json:"subcontracts"`
	Ncr          int `db:"ncr" json:"ncr"`
	NcrOpen      int `db:"ncrOpen" json:"ncrOpen"`
	Punch        int `db:"punch" json:"punch"`
	Hse          int `db:"hse" json:"hse"`
	Projects     int `db:"projects" json:"projects"`
}

type PmPartyProfile struct {
	Ratings []PmPartyRating `json:"ratings"`
	Score   PmPartyScore    `json:"score"`
	Facts   PmPartyFacts    `json:"facts"`
}

// overall متوسط الدرجات المنطبقة للتقييم الواحد.
const pmRatingOverall = `((r.quality + r.schedule + r.cooperation + COALESCE(r.safety, 0))::numeric / (3 + (r.safety IS NOT NULL)::int))`

// PartyProfile تقييمات الطرف ومتوسطاتها، وأرقام عقوده من النظام.
func (s *PmService) PartyProfile(partyID string) (*PmPartyProfile, error) {
	var ok bool
	if err := s.db.Get(&ok, `SELECT true FROM "PmParty" WHERE id=$1`, partyID); err != nil {
		return nil, ErrPmNotFound
	}
	out := &PmPartyProfile{Ratings: []PmPartyRating{}}
	if err := s.db.Select(&out.Ratings, `SELECT r.id, r."projectId", p.code || ' · ' || p.name AS "projectName", sc.code AS "subCode",
		to_char(r."ratedOn",'YYYY-MM-DD') AS "ratedOn", r.quality, r.schedule, r.safety, r.cooperation, round(`+pmRatingOverall+`, 2)::float8 AS overall,
		r.note, e.name AS "createdByName", r."createdAt"
		FROM "PmPartyRating" r JOIN "Employee" e ON e.id=r."createdById" LEFT JOIN "PmProject" p ON p.id=r."projectId" LEFT JOIN "PmSubcontract" sc ON sc.id=r."subcontractId"
		WHERE r."partyId"=$1 AND r."voidedAt" IS NULL ORDER BY r."ratedOn" DESC, r."createdAt" DESC`, partyID); err != nil {
		return nil, err
	}
	if err := s.db.Get(&out.Score, `SELECT count(*)::int AS count, round(avg(`+pmRatingOverall+`), 2)::float8 AS overall,
		round(avg(r.quality), 2)::float8 AS quality, round(avg(r.schedule), 2)::float8 AS schedule, round(avg(r.safety), 2)::float8 AS safety,
		round(avg(r.cooperation), 2)::float8 AS cooperation, to_char(max(r."ratedOn"),'YYYY-MM-DD') AS last
		FROM "PmPartyRating" r WHERE r."partyId"=$1 AND r."voidedAt" IS NULL`, partyID); err != nil {
		return nil, err
	}
	if err := s.db.Get(&out.Facts, `SELECT
		(SELECT count(*) FROM "PmSubcontract" sc WHERE sc."partyId"=$1 AND sc."archivedAt" IS NULL)::int AS subcontracts,
		(SELECT count(DISTINCT sc."projectId") FROM "PmSubcontract" sc WHERE sc."partyId"=$1 AND sc."archivedAt" IS NULL)::int AS projects,
		count(*) FILTER (WHERE si.kind='ncr')::int AS ncr,
		count(*) FILTER (WHERE si.kind='ncr' AND si.status IN ('open','in_progress'))::int AS "ncrOpen",
		count(*) FILTER (WHERE si.kind='punch')::int AS punch,
		count(*) FILTER (WHERE si.kind='hse')::int AS hse
		FROM "PmSiteItem" si JOIN "PmSubcontract" sc ON sc.id=si."subcontractId"
		WHERE sc."partyId"=$1 AND si.status <> 'cancelled'`, partyID); err != nil {
		return nil, err
	}
	return out, nil
}

type PmPartyRatingInput struct {
	ProjectID     *string `json:"projectId"`
	SubcontractID *string `json:"subcontractId"`
	RatedOn       string  `json:"ratedOn"`
	Quality       int     `json:"quality"`
	Schedule      int     `json:"schedule"`
	Safety        *int    `json:"safety"`
	Cooperation   int     `json:"cooperation"`
	Note          *string `json:"note"`
}

// AddPartyRating يسجّل تقييماً. إذا مربوط بمشروع ينكتب بسجل المشروع، والعقد لازم من نفس المشروع ونفس الطرف.
func (s *PmService) AddPartyRating(actor, partyID string, in PmPartyRatingInput) (string, error) {
	in.ProjectID, in.SubcontractID, in.Note = trim(in.ProjectID), trim(in.SubcontractID), trim(in.Note)
	d, err := pdate(&in.RatedOn, "تاريخ التقييم")
	score := func(v int) bool { return v >= 1 && v <= 5 }
	switch {
	case err != nil:
		return "", err
	case d == nil:
		return "", PmUserErr("حدّد تاريخ التقييم")
	case d.After(s.Today()):
		return "", PmUserErr("تاريخ التقييم في المستقبل")
	case !score(in.Quality) || !score(in.Schedule) || !score(in.Cooperation) || (in.Safety != nil && !score(*in.Safety)):
		return "", PmUserErr("الدرجات من 1 إلى 5")
	case in.SubcontractID != nil && in.ProjectID == nil:
		return "", PmUserErr("حدّد المشروع مع عقد الباطن")
	}
	low := in.Quality <= 2 || in.Schedule <= 2 || in.Cooperation <= 2 || (in.Safety != nil && *in.Safety <= 2)
	if low && (in.Note == nil || runes(*in.Note) < 3) {
		return "", PmUserErr("الدرجة 2 أو أقل تحتاج ملاحظة تبين السبب")
	}
	var name string
	if err := s.db.Get(&name, `SELECT name FROM "PmParty" WHERE id=$1 AND "archivedAt" IS NULL`, partyID); err != nil {
		return "", PmUserErr("الطرف غير موجود بالدليل")
	}
	pid := ""
	if in.ProjectID != nil {
		pid = *in.ProjectID
	}
	var id string
	err = s.tx(pid, actor, "party.rate", "تقييم "+name, func(tx *sqlx.Tx) error {
		if in.SubcontractID != nil {
			var ok bool
			if err := tx.Get(&ok, `SELECT true FROM "PmSubcontract" WHERE id=$1 AND "projectId"=$2 AND "partyId"=$3`, *in.SubcontractID, pid, partyID); err != nil {
				return PmUserErr("عقد الباطن ليس لهذا الطرف بهذا المشروع")
			}
		}
		return tx.Get(&id, `INSERT INTO "PmPartyRating" ("partyId", "projectId", "subcontractId", "ratedOn", quality, schedule, safety, cooperation, note, "createdById")
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id`, partyID, in.ProjectID, in.SubcontractID, d, in.Quality, in.Schedule, in.Safety, in.Cooperation, in.Note, actor)
	})
	return id, err
}

// VoidPartyRating يلغي تقييماً انسجل غلط (بسبب).
func (s *PmService) VoidPartyRating(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإلغاء")
	}
	var pid *string
	if err := s.db.Get(&pid, `SELECT "projectId" FROM "PmPartyRating" WHERE id=$1`, id); err != nil {
		return ErrPmNotFound
	}
	p := ""
	if pid != nil {
		p = *pid
	}
	return s.tx(p, actor, "party.rate.void", reason, func(tx *sqlx.Tx) error {
		r, err := tx.Exec(`UPDATE "PmPartyRating" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3 WHERE id=$1 AND "voidedAt" IS NULL`, id, actor, reason)
		if err != nil {
			return err
		}
		return mustOne(r)
	})
}
