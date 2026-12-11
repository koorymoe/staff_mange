package service

// ═══ 🛡 مركز القيادة ← ما بعد التسليم (الموجة الثانية، الوحدة ٢٦) — قراءة فقط ═══
// صفحة وحدة لكل المشاريع المسلَّمة: فترة الضمان (الباقي منها)، عيوب الضمان المفتوحة، محتجز مقاولي
// الباطن اللي بعده ما انطلق، وهل طلبنا محتجزنا من الزبون؛ وتحتها كل ضمانات المصنّع من ملفات التسليم
// بالأقرب انتهاءً (للصيانة والمتابعة). كل الأرقام من السجلات، بلا جدول جديد.

type PmAftercareProject struct {
	ID            string  `db:"id" json:"id"`
	Code          string  `db:"code" json:"code"`
	Name          string  `db:"name" json:"name"`
	ClientName    string  `db:"clientName" json:"clientName"`
	Kind          string  `db:"kind" json:"kind"`
	Status        string  `db:"status" json:"status"`
	HandoverDate  string  `db:"handoverDate" json:"handoverDate"`
	DlpEnd        string  `db:"dlpEnd" json:"dlpEnd"`
	DlpLeft       int     `db:"dlpLeft" json:"dlpLeft"` // سالب = الفترة خلصت
	OpenDefects   int     `db:"openDefects" json:"openDefects"`
	ClosedDefects int     `db:"closedDefects" json:"closedDefects"`
	SubsHeld      float64 `db:"subsHeld" json:"subsHeld"` // محتجز الباطن غير المطلق
	RetentionPct  float64 `db:"retentionPct" json:"retentionPct"`
	RetentionAsk  bool    `db:"retentionAsked" json:"retentionAsked"` // في دفعة «محتجز» للزبون
	DocsMissing   int     `db:"docsMissing" json:"docsMissing"`       // بنود ملف تسليم مطلوبة ما وصلت الزبون
}

type PmAftercareWarranty struct {
	ProjectID   string  `db:"projectId" json:"projectId"`
	ProjectName string  `db:"projectName" json:"projectName"`
	Code        string  `db:"code" json:"code"`
	Title       string  `db:"title" json:"title"`
	Source      *string `db:"source" json:"source"`
	Serials     *string `db:"serials" json:"serials"`
	Until       string  `db:"until" json:"until"`
	Left        int     `db:"left" json:"left"`
}

type PmAftercare struct {
	Projects   []PmAftercareProject  `json:"projects"`
	Warranties []PmAftercareWarranty `json:"warranties"`
	Summary    struct {
		InDlp       int     `json:"inDlp"`       // مشاريع بفترة الضمان
		EndingSoon  int     `json:"endingSoon"`  // تخلص خلال 30 يوماً
		Ended       int     `json:"ended"`       // خلصت والمشروع ما تسكّر
		OpenDefects int     `json:"openDefects"` // عيوب ضمان مفتوحة بكل المشاريع
		SubsHeld    float64 `json:"subsHeld"`
		Warranties  int     `json:"warranties"` // ضمانات مصنّع سارية
		WarrSoon    int     `json:"warrantySoon"`
	} `json:"summary"`
}

// Aftercare المشاريع المسلَّمة (غير المؤرشفة وغير المسكّرة) وضمانات المصنّع السارية أو المنتهية حديثاً.
func (s *PmService) Aftercare() (*PmAftercare, error) {
	today := s.Today()
	out := &PmAftercare{Projects: []PmAftercareProject{}, Warranties: []PmAftercareWarranty{}}
	if err := s.db.Select(&out.Projects, `SELECT p.id, p.code, p.name, p."clientName", p.kind, p.status,
		to_char(p."handoverDate", 'YYYY-MM-DD') AS "handoverDate",
		to_char(p."handoverDate" + make_interval(months => p."dlpMonths"), 'YYYY-MM-DD') AS "dlpEnd",
		((p."handoverDate" + make_interval(months => p."dlpMonths"))::date - $1::date) AS "dlpLeft",
		(SELECT COUNT(*) FROM "PmSiteItem" si WHERE si."projectId" = p.id AND si.dlp AND `+pmSiteOpen+`) AS "openDefects",
		(SELECT COUNT(*) FROM "PmSiteItem" si WHERE si."projectId" = p.id AND si.dlp AND si.status = 'closed') AS "closedDefects",
		COALESCE((SELECT SUM(GREATEST(COALESCE((SELECT SUM(c.retention) FROM "PmCertificate" c
			WHERE c."subcontractId" = sc.id AND c.status <> 'draft' AND c."voidedAt" IS NULL), 0) - sc."retentionReleased", 0))
			FROM "PmSubcontract" sc WHERE sc."projectId" = p.id), 0)::float8 AS "subsHeld",
		p."retentionPct"::float8 AS "retentionPct",
		EXISTS (SELECT 1 FROM "PmBilling" b WHERE b."projectId" = p.id AND b.kind = 'retention' AND b."voidedAt" IS NULL) AS "retentionAsked",
		(SELECT COUNT(*) FROM "PmHandoverDoc" d WHERE d."projectId" = p.id AND d.required AND d.status IN ('pending', 'received') AND d."voidedAt" IS NULL) AS "docsMissing"
		FROM "PmProject" p
		WHERE p."handoverDate" IS NOT NULL AND p."archivedAt" IS NULL AND p.status <> 'closed'
		ORDER BY "dlpLeft", p.code`, today); err != nil {
		return nil, err
	}
	if err := s.db.Select(&out.Warranties, `SELECT d."projectId", p.name AS "projectName", `+pmHandoverCode("d")+` AS code, d.title, d.source, d.serials,
		to_char(d."warrantyUntil", 'YYYY-MM-DD') AS until, (d."warrantyUntil" - $1::date) AS "left"
		FROM "PmHandoverDoc" d JOIN "PmProject" p ON p.id = d."projectId"
		WHERE d.kind = 'warranty' AND d."warrantyUntil" IS NOT NULL AND d."voidedAt" IS NULL AND d.status <> 'waived'
			AND p."archivedAt" IS NULL AND d."warrantyUntil" >= $1::date - 90
		ORDER BY d."warrantyUntil", p.name, d.seq`, today); err != nil {
		return nil, err
	}
	sm := &out.Summary
	for _, p := range out.Projects {
		switch {
		case p.DlpLeft < 0:
			sm.Ended++
		case p.DlpLeft <= 30:
			sm.EndingSoon++
			sm.InDlp++
		default:
			sm.InDlp++
		}
		sm.OpenDefects += p.OpenDefects
		sm.SubsHeld += p.SubsHeld
	}
	for _, w := range out.Warranties {
		if w.Left >= 0 {
			sm.Warranties++
			if w.Left <= pmWarrantySoon {
				sm.WarrSoon++
			}
		}
	}
	return out, nil
}
