package service

// ═══ 👷 مركز القيادة ← الفرق وتوزيعها على المواقع (الموجة الثانية، الوحدة ٣٦) ═══
// فرق الشركة وفرق مقاولي الباطن، وكل يوم عمل لفرقة بمشروع (بعدد الحاضرين المخطط ومرحلة اختيارية).
// الفرقة ما تنحجز بموقعين بنفس اليوم: الخدمة ترفض وتذكر الأيام المتعارضة، والقاعدة تضمنها بفهرس فريد.
// الجدول يبيّن لكل يوم: وين كل فرقة، وكم شخص بكل موقع، والمواقع القائمة بلا فرقة. الجمعة عطلة
// (تنتخطى بالتوزيع على مدة إلا إذا انطلب). ماكو حذف: إلغاء بسبب، وإيقاف الفرقة بسبب.

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"staffmange-api/internal/pm"
)

const (
	pmCrewMaxDays   = 31 // أطول مدة توزيع أو عرض بمرة وحدة
	pmCrewBackDays  = 30 // تسجيل توزيع فات (للتوثيق) لحد هذا العدد من الأيام
	pmCrewGapAlert  = 3  // مشروع قائم بلا فرقة بأيام العمل القادمة
	pmCrewPlanDays  = 14
	pmCrewMaxRetire = 300
)

type PmCrew struct {
	ID           string     `db:"id" json:"id"`
	Name         string     `db:"name" json:"name"`
	Kind         string     `db:"kind" json:"kind"`
	PartyID      *string    `db:"partyId" json:"partyId"`
	PartyName    *string    `db:"partyName" json:"partyName"`
	Discipline   *string    `db:"discipline" json:"discipline"`
	Leader       *string    `db:"leader" json:"leader"`
	Size         int        `db:"size" json:"size"`
	Note         *string    `db:"note" json:"note"`
	Upcoming     int        `db:"upcoming" json:"upcoming"` // أيام محجوزة من اليوم لأسبوعين
	RetiredAt    *time.Time `db:"retiredAt" json:"retiredAt"`
	RetireReason *string    `db:"retireReason" json:"retireReason"`
}

type PmCrewSlot struct {
	ID          string  `db:"id" json:"id"`
	CrewID      string  `db:"crewId" json:"crewId"`
	ProjectID   string  `db:"projectId" json:"projectId"`
	ProjectName string  `db:"projectName" json:"projectName"`
	ProjectCode string  `db:"projectCode" json:"projectCode"`
	WorkDate    string  `db:"workDate" json:"workDate"`
	Headcount   int     `db:"headcount" json:"headcount"`
	TaskID      *string `db:"taskId" json:"taskId"`
	TaskName    *string `db:"taskName" json:"taskName"`
	Note        *string `db:"note" json:"note"`
}

type PmCrewDay struct {
	Date   string `json:"date"`
	Friday bool   `json:"friday"`
}

type PmCrewSite struct {
	ProjectID string         `db:"id" json:"projectId"`
	Code      string         `db:"code" json:"code"`
	Name      string         `db:"name" json:"name"`
	Status    string         `db:"status" json:"status"`
	ByDay     map[string]int `db:"-" json:"byDay"` // التاريخ ← عدد الحاضرين المخطط
	Gaps      int            `db:"-" json:"gaps"`  // أيام عمل (غير الجمعة) بلا أي فرقة
}

type PmCrewPlan struct {
	From  string       `json:"from"`
	Days  []PmCrewDay  `json:"days"`
	Crews []PmCrew     `json:"crews"`
	Slots []PmCrewSlot `json:"slots"`
	Sites []PmCrewSite `json:"sites"`
	Today string       `json:"today"`
}

const pmCrewCols = `SELECT c.id, c.name, c.kind, c."partyId", pa.name AS "partyName", c.discipline, c.leader, c.size, c.note,
	(SELECT count(*) FROM "PmCrewAssignment" a WHERE a."crewId"=c.id AND a."cancelledAt" IS NULL AND a."workDate" BETWEEN $1::date AND $1::date + 13) AS upcoming,
	c."retiredAt", c."retireReason"
	FROM "PmCrew" c LEFT JOIN "PmParty" pa ON pa.id=c."partyId" `

// Crews كل الفرق: الفعّالة أولاً بالاسم، والموقوفة بالأخير.
func (s *PmService) Crews() ([]PmCrew, error) {
	out := []PmCrew{}
	err := s.db.Select(&out, pmCrewCols+`ORDER BY c."retiredAt" IS NOT NULL, c.name`, s.Today())
	return out, err
}

func isFriday(d time.Time) bool { return d.Weekday() == time.Friday }

// CrewPlan جدول التوزيع من تاريخ لعدد أيام (الافتراضي 14، الأقصى 31). projectID اختياري يحصر بمشروع.
func (s *PmService) CrewPlan(from string, days int, projectID string) (*PmCrewPlan, error) {
	today := s.Today()
	start := today
	if strings.TrimSpace(from) != "" {
		d, err := pdate(&from, "بداية الجدول")
		if err != nil {
			return nil, err
		}
		start = *d
	}
	if days <= 0 {
		days = pmCrewPlanDays
	}
	if days > pmCrewMaxDays {
		days = pmCrewMaxDays
	}
	end := start.AddDate(0, 0, days-1)
	out := &PmCrewPlan{From: start.Format("2006-01-02"), Days: []PmCrewDay{}, Crews: []PmCrew{}, Slots: []PmCrewSlot{}, Sites: []PmCrewSite{}, Today: today.Format("2006-01-02")}
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		out.Days = append(out.Days, PmCrewDay{Date: d.Format("2006-01-02"), Friday: isFriday(d)})
	}
	var pid any
	if projectID != "" {
		var ok bool
		if err := s.db.Get(&ok, `SELECT true FROM "PmProject" WHERE id=$1 AND "archivedAt" IS NULL`, projectID); err != nil {
			return nil, ErrPmNotFound
		}
		pid = projectID
	}
	if err := s.db.Select(&out.Slots, `SELECT a.id, a."crewId", a."projectId", p.name AS "projectName", p.code AS "projectCode",
		to_char(a."workDate",'YYYY-MM-DD') AS "workDate", a.headcount, a."taskId", t.name AS "taskName", a.note
		FROM "PmCrewAssignment" a JOIN "PmProject" p ON p.id=a."projectId" LEFT JOIN "PmTask" t ON t.id=a."taskId"
		WHERE a."cancelledAt" IS NULL AND a."workDate" BETWEEN $1 AND $2 AND ($3::text IS NULL OR a."projectId"=$3)
		ORDER BY a."workDate", p.name`, start, end, pid); err != nil {
		return nil, err
	}
	if err := s.db.Select(&out.Crews, pmCrewCols+`WHERE c."retiredAt" IS NULL
		OR EXISTS (SELECT 1 FROM "PmCrewAssignment" a WHERE a."crewId"=c.id AND a."cancelledAt" IS NULL AND a."workDate" BETWEEN $2 AND $3)
		ORDER BY c."retiredAt" IS NOT NULL, c.kind, c.name`, today, start, end); err != nil {
		return nil, err
	}
	// المواقع: القائمة (متعاقد أو قيد التنفيذ) + أي مشروع بيه توزيع بالمدة.
	if err := s.db.Select(&out.Sites, `SELECT p.id, p.code, p.name, p.status FROM "PmProject" p
		WHERE p."archivedAt" IS NULL AND ($3::text IS NULL OR p.id=$3) AND (
			(p.status IN ('contracted','active') AND p."handoverDate" IS NULL)
			OR EXISTS (SELECT 1 FROM "PmCrewAssignment" a WHERE a."projectId"=p.id AND a."cancelledAt" IS NULL AND a."workDate" BETWEEN $1 AND $2))
		ORDER BY p.status='active' DESC, p.name`, start, end, pid); err != nil {
		return nil, err
	}
	at := map[string]int{}
	for i := range out.Sites {
		out.Sites[i].ByDay = map[string]int{}
		at[out.Sites[i].ProjectID] = i
	}
	for _, sl := range out.Slots {
		if i, ok := at[sl.ProjectID]; ok {
			out.Sites[i].ByDay[sl.WorkDate] += sl.Headcount
		}
	}
	for i := range out.Sites {
		if out.Sites[i].Status != "active" {
			continue
		}
		for _, d := range out.Days {
			if !d.Friday && d.Date >= out.Today && out.Sites[i].ByDay[d.Date] == 0 {
				out.Sites[i].Gaps++
			}
		}
	}
	return out, nil
}

// ═══ الكتابة ═══

type PmCrewInput struct {
	Name       string  `json:"name"`
	Kind       string  `json:"kind"`
	PartyID    *string `json:"partyId"`
	Discipline *string `json:"discipline"`
	Leader     *string `json:"leader"`
	Size       int     `json:"size"`
	Note       *string `json:"note"`
}

// AddCrew يضيف فرقة (ما يكتب بسجل مشروع لأنها مو مربوطة بمشروع).
func (s *PmService) AddCrew(actor string, in PmCrewInput) (string, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.PartyID, in.Discipline, in.Leader, in.Note = trim(in.PartyID), trim(in.Discipline), trim(in.Leader), trim(in.Note)
	switch {
	case runes(in.Name) < 2 || runes(in.Name) > 80:
		return "", PmUserErr("اسم الفرقة من حرفين إلى 80")
	case !oneOf(in.Kind, "internal", "subcontractor"):
		return "", PmUserErr("نوع الفرقة: من الشركة أو مقاول باطن")
	case in.Kind == "subcontractor" && in.PartyID == nil:
		return "", PmUserErr("اختر مقاول الباطن من السجل")
	case in.Kind == "internal" && in.PartyID != nil:
		return "", PmUserErr("فرقة الشركة ما تنربط بمقاول")
	case in.Size < 1 || in.Size > 200:
		return "", PmUserErr("حجم الفرقة من 1 إلى 200")
	case in.Leader != nil && runes(*in.Leader) > 120:
		return "", PmUserErr("اسم المسؤول أطول من 120 حرفاً")
	case in.Note != nil && runes(*in.Note) > 300:
		return "", PmUserErr("الملاحظات أطول من 300 حرف")
	}
	if in.Discipline != nil {
		if _, ok := pm.DisciplineOf(*in.Discipline); !ok {
			return "", PmUserErr("اختصاص غير معروف")
		}
	}
	var id string
	err := s.tx("", actor, "", "", func(tx *sqlx.Tx) error {
		if in.PartyID != nil {
			var archived *time.Time
			if err := tx.Get(&archived, `SELECT "archivedAt" FROM "PmParty" WHERE id=$1`, *in.PartyID); err != nil {
				return PmUserErr("المقاول غير موجود")
			}
			if archived != nil {
				return PmUserErr("المقاول مشال من السجل")
			}
		}
		var taken bool
		if err := tx.Get(&taken, `SELECT EXISTS (SELECT 1 FROM "PmCrew" WHERE name=$1 AND "retiredAt" IS NULL)`, in.Name); err != nil {
			return err
		}
		if taken {
			return PmUserErr("أكو فرقة فعّالة بنفس الاسم")
		}
		return tx.Get(&id, `INSERT INTO "PmCrew" (name, kind, "partyId", discipline, leader, size, note, "createdById")
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, in.Name, in.Kind, in.PartyID, in.Discipline, in.Leader, in.Size, in.Note, actor)
	})
	return id, err
}

// RetireCrew يوقف الفرقة (بسبب). الحجوزات الجاية لازم تنلغى أولاً حتى ما يبقى موقع معتمد على فرقة موقوفة.
func (s *PmService) RetireCrew(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإيقاف")
	}
	return s.tx("", actor, "", "", func(tx *sqlx.Tx) error {
		var ahead int
		if err := tx.Get(&ahead, `SELECT count(*) FROM "PmCrewAssignment" WHERE "crewId"=$1 AND "cancelledAt" IS NULL AND "workDate" >= $2`, id, s.Today()); err != nil {
			return err
		}
		if ahead > 0 {
			return PmUserErr(fmt.Sprintf("للفرقة %d يوم محجوز من اليوم وجاي — ألغِها أولاً", ahead))
		}
		res, err := tx.Exec(`UPDATE "PmCrew" SET "retiredAt"=now(), "retiredById"=$2, "retireReason"=$3 WHERE id=$1 AND "retiredAt" IS NULL`, id, actor, reason)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			var ok bool
			if tx.Get(&ok, `SELECT true FROM "PmCrew" WHERE id=$1`, id) != nil {
				return ErrPmNotFound
			}
			return PmUserErr("الفرقة موقوفة مسبقاً")
		}
		return nil
	})
}

type PmCrewAssignInput struct {
	CrewID     string  `json:"crewId"`
	From       string  `json:"from"`
	To         string  `json:"to"`
	Headcount  *int    `json:"headcount"` // فارغ = حجم الفرقة
	TaskID     *string `json:"taskId"`
	Note       *string `json:"note"`
	IncludeFri bool    `json:"includeFridays"`
}

// AssignCrew يحجز الفرقة بالمشروع لكل يوم من «من» لـ«إلى» (الجمعة تنتخطى إلا إذا انطلبت). إذا أي يوم
// الفرقة محجوزة بيه (بنفس المشروع أو غيره) ما ينحجز شي ويطلع الخطأ بالأيام.
func (s *PmService) AssignCrew(actor, projectID string, in PmCrewAssignInput) (int, error) {
	in.TaskID, in.Note = trim(in.TaskID), trim(in.Note)
	from, err := pdate(&in.From, "من")
	if err != nil {
		return 0, err
	}
	to, err := pdate(&in.To, "إلى")
	if err != nil {
		return 0, err
	}
	today := s.Today()
	switch {
	case from == nil:
		return 0, PmUserErr("اكتب يوم البداية")
	case to == nil:
		to = from
	}
	switch {
	case to.Before(*from):
		return 0, PmUserErr("يوم النهاية قبل يوم البداية")
	case to.Sub(*from).Hours()/24 >= pmCrewMaxDays:
		return 0, PmUserErr(fmt.Sprintf("التوزيع بمرة وحدة أقصاه %d يوماً", pmCrewMaxDays))
	case from.Before(today.AddDate(0, 0, -pmCrewBackDays)):
		return 0, PmUserErr(fmt.Sprintf("ما ينسجّل توزيع أقدم من %d يوماً", pmCrewBackDays))
	case in.Headcount != nil && (*in.Headcount < 1 || *in.Headcount > 200):
		return 0, PmUserErr("عدد الحاضرين من 1 إلى 200")
	case in.Note != nil && runes(*in.Note) > 300:
		return 0, PmUserErr("الملاحظات أطول من 300 حرف")
	}
	var dates []time.Time
	for d := *from; !d.After(*to); d = d.AddDate(0, 0, 1) {
		if in.IncludeFri || !isFriday(d) || from.Equal(*to) {
			dates = append(dates, d)
		}
	}
	if len(dates) == 0 {
		return 0, PmUserErr("المدة كلها أيام جمعة")
	}
	var crew struct {
		Name    string     `db:"name"`
		Size    int        `db:"size"`
		Retired *time.Time `db:"retiredAt"`
	}
	if err := s.db.Get(&crew, `SELECT name, size, "retiredAt" FROM "PmCrew" WHERE id=$1`, in.CrewID); err != nil {
		return 0, PmUserErr("الفرقة غير موجودة")
	}
	if crew.Retired != nil {
		return 0, PmUserErr("الفرقة موقوفة")
	}
	head := crew.Size
	if in.Headcount != nil {
		head = *in.Headcount
	}
	detail := fmt.Sprintf("%s · %s", crew.Name, dates[0].Format("2006-01-02"))
	if len(dates) > 1 {
		detail += fmt.Sprintf(" إلى %s (%d يوم)", dates[len(dates)-1].Format("2006-01-02"), len(dates))
	}
	err = s.tx(projectID, actor, "crew.assign", detail, func(tx *sqlx.Tx) error {
		var status string
		if err := tx.Get(&status, `SELECT status FROM "PmProject" WHERE id=$1`, projectID); err != nil {
			return ErrPmNotFound
		}
		if !oneOf(status, "contracted", "active", "on_hold", "closing") {
			return PmUserErr("التوزيع بس لمشروع متعاقد أو قيد التنفيذ")
		}
		if in.TaskID != nil {
			var ok bool
			if err := tx.Get(&ok, `SELECT true FROM "PmTask" WHERE id=$1 AND "projectId"=$2 AND "archivedAt" IS NULL`, *in.TaskID, projectID); err != nil {
				return PmUserErr("المرحلة مو من هذا المشروع")
			}
		}
		// قفل الفرقة حتى ما يتسابق حجزان.
		if _, err := tx.Exec(`SELECT 1 FROM "PmCrew" WHERE id=$1 FOR UPDATE`, in.CrewID); err != nil {
			return err
		}
		var busy []struct {
			Day  time.Time `db:"workDate"`
			Name string    `db:"name"`
		}
		if err := tx.Select(&busy, `SELECT a."workDate", p.name FROM "PmCrewAssignment" a JOIN "PmProject" p ON p.id=a."projectId"
			WHERE a."crewId"=$1 AND a."cancelledAt" IS NULL AND a."workDate" = ANY($2::date[]) ORDER BY a."workDate"`, in.CrewID, pq.Array(dateStrs(dates))); err != nil {
			return err
		}
		if len(busy) > 0 {
			parts := []string{}
			for i, b := range busy {
				if i == 5 {
					parts = append(parts, fmt.Sprintf("و%d غيرها", len(busy)-5))
					break
				}
				parts = append(parts, b.Day.Format("2006-01-02")+" ("+b.Name+")")
			}
			return PmUserErr(crew.Name + " محجوزة: " + strings.Join(parts, "، "))
		}
		for _, d := range dates {
			if _, err := tx.Exec(`INSERT INTO "PmCrewAssignment" ("crewId", "projectId", "workDate", headcount, "taskId", note, "createdById")
				VALUES ($1,$2,$3,$4,$5,$6,$7)`, in.CrewID, projectID, d, head, in.TaskID, in.Note, actor); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return len(dates), nil
}

func dateStrs(ds []time.Time) []string {
	out := make([]string, len(ds))
	for i, d := range ds {
		out[i] = d.Format("2006-01-02")
	}
	return out
}

type PmCrewCancel struct {
	IDs    []string `json:"ids"`
	Reason string   `json:"reason"`
}

// CancelCrewSlots يلغي أيام توزيع (بسبب). كل مشروع ينكتب بسجله حدث واحد.
func (s *PmService) CancelCrewSlots(actor string, in PmCrewCancel) (int, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	switch {
	case runes(in.Reason) < 3:
		return 0, PmUserErr("اكتب سبب الإلغاء")
	case len(in.IDs) == 0:
		return 0, PmUserErr("اختر يوماً واحداً على الأقل")
	case len(in.IDs) > pmCrewMaxRetire:
		return 0, PmUserErr("أيام كثيرة بمرة وحدة")
	}
	var rows []struct {
		ID      string    `db:"id"`
		Project string    `db:"projectId"`
		Crew    string    `db:"name"`
		Day     time.Time `db:"workDate"`
	}
	if err := s.db.Select(&rows, `SELECT a.id, a."projectId", c.name, a."workDate" FROM "PmCrewAssignment" a JOIN "PmCrew" c ON c.id=a."crewId"
		WHERE a.id = ANY($1) AND a."cancelledAt" IS NULL ORDER BY a."workDate"`, pq.Array(in.IDs)); err != nil {
		return 0, err
	}
	if len(rows) != len(in.IDs) {
		return 0, PmUserErr("بعض الأيام ملغاة مسبقاً أو غير موجودة")
	}
	byProject := map[string][]int{}
	for i, r := range rows {
		byProject[r.Project] = append(byProject[r.Project], i)
	}
	projects := make([]string, 0, len(byProject))
	for p := range byProject {
		projects = append(projects, p)
	}
	sort.Strings(projects)
	n := 0
	for _, p := range projects {
		idx := byProject[p]
		ids := make([]string, len(idx))
		crews := map[string]bool{}
		for j, i := range idx {
			ids[j] = rows[i].ID
			crews[rows[i].Crew] = true
		}
		names := make([]string, 0, len(crews))
		for c := range crews {
			names = append(names, c)
		}
		sort.Strings(names)
		detail := fmt.Sprintf("%s · %d يوم من %s: %s", strings.Join(names, "، "), len(ids), rows[idx[0]].Day.Format("2006-01-02"), in.Reason)
		if err := s.tx(p, actor, "crew.cancel", detail, func(tx *sqlx.Tx) error {
			res, err := tx.Exec(`UPDATE "PmCrewAssignment" SET "cancelledAt"=now(), "cancelledById"=$2, "cancelReason"=$3 WHERE id = ANY($1) AND "cancelledAt" IS NULL`,
				pq.Array(ids), actor, in.Reason)
			if err != nil {
				return err
			}
			if k, _ := res.RowsAffected(); int(k) != len(ids) {
				return PmUserErr("بعض الأيام انلغت بنفس اللحظة — حدّث الصفحة")
			}
			return nil
		}); err != nil {
			return n, err
		}
		n += len(ids)
	}
	return n, nil
}

// crewAlerts مشروع قيد التنفيذ بدأ يستعمل التوزيع وما بيه فرقة بأيام العمل الثلاثة الجاية.
func crewAlerts(q sqlx.Queryer, pid, status string, today time.Time) ([]pm.Alert, error) {
	if status != "active" {
		return []pm.Alert{}, nil
	}
	var used bool
	if err := sqlx.Get(q, &used, `SELECT EXISTS (SELECT 1 FROM "PmCrewAssignment" WHERE "projectId"=$1 AND "cancelledAt" IS NULL)`, pid); err != nil {
		return nil, err
	}
	if !used {
		return []pm.Alert{}, nil
	}
	work := []string{}
	for d := today; len(work) < pmCrewGapAlert; d = d.AddDate(0, 0, 1) {
		if !isFriday(d) {
			work = append(work, d.Format("2006-01-02"))
		}
	}
	var covered int
	if err := sqlx.Get(q, &covered, `SELECT count(DISTINCT "workDate") FROM "PmCrewAssignment" WHERE "projectId"=$1 AND "cancelledAt" IS NULL AND "workDate" = ANY($2::date[])`,
		pid, pq.Array(work)); err != nil {
		return nil, err
	}
	if missing := len(work) - covered; missing > 0 {
		return []pm.Alert{{Level: "warn", Text: fmt.Sprintf("%d يوم عمل من الأيام الثلاثة القادمة بلا فرقة مجدولة بالموقع", missing)}}, nil
	}
	return []pm.Alert{}, nil
}
