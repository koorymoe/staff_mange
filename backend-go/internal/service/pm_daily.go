package service

// ═══ 📋 مركز القيادة ← التقرير اليومي الكامل (الموجة الثانية، الوحدة ١٦) ═══
// يومية الموقع (PmDailyLog) صار إلها سطور: عمالة حسب المهنة، ومعدات وساعات تشغيلها، وتوقفات
// وأسبابها. السطر ينضاف ليومية موجودة بس (اليومية أولاً)، وما ينحذف: إلغاء بسبب.
// التقرير يجمع المدة يوماً بيوم: رجل·ساعة لكل مهنة، معدة·ساعة، ساعات التوقف لكل سبب.

import (
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

var pmLogCatAr = map[string]map[string]string{
	"crew":      {"own": "كادرنا", "sub": "مقاول باطن"},
	"equipment": {"owned": "مملوكة", "rented": "مؤجرة"},
	"stoppage": {"weather": "الطقس", "materials": "نقص مواد", "design": "تصميم أو مخططات", "client": "الزبون أو الاستشاري",
		"permits": "موافقات وتصاريح", "safety": "سلامة", "equipment": "عطل معدات", "labour": "نقص عمالة", "power": "انقطاع كهرباء", "other": "أخرى"},
}

var pmLogKindAr = map[string]string{"crew": "عمالة", "equipment": "معدة", "stoppage": "توقف"}

type PmLogLine struct {
	ID        string  `db:"id" json:"id"`
	LogID     string  `db:"logId" json:"logId"`
	LogDate   string  `db:"logDate" json:"logDate"`
	Kind      string  `db:"kind" json:"kind"`
	Category  string  `db:"category" json:"category"`
	Label     string  `db:"label" json:"label"`
	PartyID   *string `db:"partyId" json:"partyId"`
	Party     *string `db:"partyName" json:"partyName"`
	Qty       *int    `db:"qty" json:"qty"`
	Hours     float64 `db:"hours" json:"hours"`
	Note      *string `db:"note" json:"note"`
	CreatedBy string  `db:"createdByName" json:"createdByName"`
}

type PmLogLineInput struct {
	Kind     string  `json:"kind"`
	Category string  `json:"category"`
	Label    string  `json:"label"`
	PartyID  *string `json:"partyId"`
	Qty      *int    `json:"qty"`
	Hours    float64 `json:"hours"`
	Note     *string `json:"note"`
}

type PmDailyDay struct {
	Date       string             `json:"date"`
	LogID      *string            `json:"logId"`
	Workers    int                `json:"workers"`
	Headcount  int                `json:"headcount"`
	ManHours   float64            `json:"manHours"`
	EquipHours float64            `json:"equipHours"`
	StopHours  float64            `json:"stopHours"`
	ByTrade    map[string]float64 `json:"byTrade"`
}

type PmDailyAgg struct {
	Label string  `json:"label"`
	Hours float64 `json:"hours"`
	Count int     `json:"count"`
}

type PmDailyReport struct {
	From      string       `json:"from"`
	To        string       `json:"to"`
	Lines     []PmLogLine  `json:"lines"`
	Days      []PmDailyDay `json:"days"`
	Trades    []PmDailyAgg `json:"trades"`
	Equipment []PmDailyAgg `json:"equipment"`
	Stoppages []PmDailyAgg `json:"stoppages"`
	Totals    struct {
		ManHours   float64 `json:"manHours"`
		EquipHours float64 `json:"equipHours"`
		StopHours  float64 `json:"stopHours"`
		PeakCrew   int     `json:"peakCrew"`
		LogDays    int     `json:"logDays"`
	} `json:"totals"`
}

func (in *PmLogLineInput) check() error {
	in.Label = strings.TrimSpace(in.Label)
	cats, ok := pmLogCatAr[in.Kind]
	if !ok {
		return PmUserErr("نوع السطر: عمالة أو معدة أو توقف")
	}
	if _, ok := cats[in.Category]; !ok {
		return PmUserErr("اختر التصنيف")
	}
	if r := runes(in.Label); r < 2 || r > 120 {
		return PmUserErr(map[string]string{"crew": "المهنة", "equipment": "اسم المعدة", "stoppage": "وصف التوقف"}[in.Kind] + " من 2 إلى 120 حرفاً")
	}
	switch in.Kind {
	case "crew":
		if in.Qty == nil || *in.Qty < 1 || *in.Qty > 2000 {
			return PmUserErr("عدد العمال من 1 إلى 2000")
		}
	case "equipment":
		if in.Qty == nil || *in.Qty < 1 || *in.Qty > 500 {
			return PmUserErr("عدد المعدات من 1 إلى 500")
		}
	default:
		in.Qty = nil
	}
	if in.Hours <= 0 || in.Hours > 24 {
		return PmUserErr("الساعات أكثر من صفر وحتى 24")
	}
	in.Hours = float64(int(in.Hours*10+0.5)) / 10
	if in.PartyID != nil && *in.PartyID == "" {
		in.PartyID = nil
	}
	if in.PartyID != nil && in.Category != "sub" && in.Category != "rented" {
		return PmUserErr("الجهة للمقاول الباطن أو المعدة المؤجرة فقط")
	}
	in.Note = trim(in.Note)
	return nil
}

// AddLogLine يضيف سطراً ليومية موجودة. اليومية للمستقبل ممنوعة أصلاً، فالسطر يتبعها.
func (s *PmService) AddLogLine(actor, logID string, in PmLogLineInput) (string, error) {
	if err := in.check(); err != nil {
		return "", err
	}
	var lg struct {
		ProjectID string `db:"projectId"`
		Date      string `db:"logDate"`
	}
	if err := s.db.Get(&lg, `SELECT "projectId", to_char("logDate",'YYYY-MM-DD') AS "logDate" FROM "PmDailyLog" WHERE id=$1`, logID); err != nil {
		return "", ErrPmNotFound
	}
	if in.PartyID != nil {
		var ok bool
		if err := s.db.Get(&ok, `SELECT EXISTS (SELECT 1 FROM "PmParty" WHERE id=$1 AND "archivedAt" IS NULL)`, *in.PartyID); err != nil || !ok {
			return "", PmUserErr("الجهة غير موجودة بالدليل")
		}
	}
	var id string
	detail := fmt.Sprintf("%s %s: %s · %g ساعة", lg.Date, pmLogKindAr[in.Kind], in.Label, in.Hours)
	err := s.tx(lg.ProjectID, actor, "log.line", detail, func(tx *sqlx.Tx) error {
		return tx.Get(&id, `INSERT INTO "PmLogLine" ("projectId", "logId", kind, category, label, "partyId", qty, hours, note, "createdById")
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id`,
			lg.ProjectID, logID, in.Kind, in.Category, in.Label, in.PartyID, in.Qty, in.Hours, in.Note, actor)
	})
	return id, err
}

// VoidLogLine يلغي سطراً بسبب (ما ينحذف).
func (s *PmService) VoidLogLine(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإلغاء")
	}
	var r struct {
		ProjectID string     `db:"projectId"`
		Label     string     `db:"label"`
		Voided    *time.Time `db:"voidedAt"`
	}
	if err := s.db.Get(&r, `SELECT "projectId", label, "voidedAt" FROM "PmLogLine" WHERE id=$1`, id); err != nil {
		return ErrPmNotFound
	}
	if r.Voided != nil {
		return PmUserErr("السطر ملغى من قبل")
	}
	return s.tx(r.ProjectID, actor, "log.line.void", r.Label+" — "+reason, func(tx *sqlx.Tx) error {
		_, err := tx.Exec(`UPDATE "PmLogLine" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"=$3 WHERE id=$1 AND "voidedAt" IS NULL`, id, actor, reason)
		return err
	})
}

// DailyReport التقرير اليومي الكامل لمدة (حدها 120 يوماً). الفارغ = آخر 14 يوماً.
func (s *PmService) DailyReport(projectID, fromS, toS string) (*PmDailyReport, error) {
	var ok bool
	if err := s.db.Get(&ok, `SELECT EXISTS (SELECT 1 FROM "PmProject" WHERE id=$1)`, projectID); err != nil || !ok {
		return nil, ErrPmNotFound
	}
	to := s.Today()
	from := to.AddDate(0, 0, -13)
	var err error
	if strings.TrimSpace(toS) != "" {
		if to, err = time.Parse("2006-01-02", toS); err != nil {
			return nil, PmUserErr("تاريخ النهاية")
		}
	}
	if strings.TrimSpace(fromS) != "" {
		if from, err = time.Parse("2006-01-02", fromS); err != nil {
			return nil, PmUserErr("تاريخ البداية")
		}
	} else {
		from = to.AddDate(0, 0, -13)
	}
	if to.Before(from) {
		return nil, PmUserErr("النهاية قبل البداية")
	}
	if to.Sub(from) > 120*24*time.Hour {
		return nil, PmUserErr("المدة أطول من 120 يوماً")
	}
	out := &PmDailyReport{From: from.Format("2006-01-02"), To: to.Format("2006-01-02"), Lines: []PmLogLine{},
		Days: []PmDailyDay{}, Trades: []PmDailyAgg{}, Equipment: []PmDailyAgg{}, Stoppages: []PmDailyAgg{}}
	if err := s.db.Select(&out.Lines, `SELECT x.id, x."logId", to_char(l."logDate",'YYYY-MM-DD') AS "logDate", x.kind, x.category, x.label,
		x."partyId", p.name AS "partyName", x.qty, x.hours::float8 AS hours, x.note, e.name AS "createdByName"
		FROM "PmLogLine" x JOIN "PmDailyLog" l ON l.id=x."logId" JOIN "Employee" e ON e.id=x."createdById" LEFT JOIN "PmParty" p ON p.id=x."partyId"
		WHERE x."projectId"=$1 AND x."voidedAt" IS NULL AND l."logDate" BETWEEN $2 AND $3
		ORDER BY l."logDate" DESC, x.kind, x."createdAt"`, projectID, from, to); err != nil {
		return nil, err
	}
	logs := []struct {
		ID      string `db:"id"`
		Date    string `db:"logDate"`
		Workers int    `db:"workers"`
	}{}
	if err := s.db.Select(&logs, `SELECT id, to_char("logDate",'YYYY-MM-DD') AS "logDate", workers FROM "PmDailyLog"
		WHERE "projectId"=$1 AND "logDate" BETWEEN $2 AND $3`, projectID, from, to); err != nil {
		return nil, err
	}
	byDay := map[string]*PmDailyDay{}
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		k := d.Format("2006-01-02")
		out.Days = append(out.Days, PmDailyDay{Date: k, ByTrade: map[string]float64{}})
	}
	for i := range out.Days {
		byDay[out.Days[i].Date] = &out.Days[i]
	}
	for _, l := range logs {
		if d := byDay[l.Date]; d != nil {
			id := l.ID
			d.LogID, d.Workers = &id, l.Workers
			out.Totals.LogDays++
		}
	}
	trades, equip, stops := map[string]*PmDailyAgg{}, map[string]*PmDailyAgg{}, map[string]*PmDailyAgg{}
	agg := func(m map[string]*PmDailyAgg, k string, h float64, c int) {
		if m[k] == nil {
			m[k] = &PmDailyAgg{Label: k}
		}
		m[k].Hours += h
		m[k].Count += c
	}
	for _, x := range out.Lines {
		d := byDay[x.LogDate]
		if d == nil {
			continue
		}
		q := 0
		if x.Qty != nil {
			q = *x.Qty
		}
		switch x.Kind {
		case "crew":
			mh := float64(q) * x.Hours
			d.Headcount += q
			d.ManHours += mh
			d.ByTrade[x.Label] += mh
			agg(trades, x.Label, mh, q)
		case "equipment":
			eh := float64(q) * x.Hours
			d.EquipHours += eh
			agg(equip, x.Label, eh, q)
		case "stoppage":
			d.StopHours += x.Hours
			agg(stops, pmLogCatAr["stoppage"][x.Category], x.Hours, 1)
		}
	}
	for _, d := range out.Days {
		out.Totals.ManHours += d.ManHours
		out.Totals.EquipHours += d.EquipHours
		out.Totals.StopHours += d.StopHours
		if d.Headcount > out.Totals.PeakCrew {
			out.Totals.PeakCrew = d.Headcount
		}
	}
	flat := func(m map[string]*PmDailyAgg) []PmDailyAgg {
		r := []PmDailyAgg{}
		for _, v := range m {
			r = append(r, *v)
		}
		for i := 1; i < len(r); i++ { // ترتيب تنازلي بالساعات (قوائم قصيرة)
			for j := i; j > 0 && (r[j].Hours > r[j-1].Hours || (r[j].Hours == r[j-1].Hours && r[j].Label < r[j-1].Label)); j-- {
				r[j], r[j-1] = r[j-1], r[j]
			}
		}
		return r
	}
	out.Trades, out.Equipment, out.Stoppages = flat(trades), flat(equip), flat(stops)
	return out, nil
}
