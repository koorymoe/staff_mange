package service

// ═══ 📊 مركز القيادة ← نبض الشركة (12-10، المرحلة ح: لوحة المدير الموحّدة) ═══
//
// رقم واحد لكل وحدة من النظام بلوحة المشاريع: مبيعات الوحدات، العقارات المُدارة، مقاولي الباطن،
// الضمانات، وسجل الموقع. كلها محسوبة من السجلات نفسها — ماكو رقم يندخل باليد.

import (
	"github.com/jmoiron/sqlx"
)

func (s *PmService) pulse() (map[string]float64, error) {
	today := s.Today()
	out := map[string]float64{}
	rows, err := s.SalesOverview()
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out["unitsTotal"] += float64(r.Units)
		out["unitsSold"] += float64(r.Sold)
		out["unitsReserved"] += float64(r.Reserved)
		out["salesValue"] += r.Value
		out["salesCollected"] += r.Collected
		out["salesOverdue"] += r.Overdue
		out["salesDue30"] += r.Due30
	}
	var c struct {
		SubPayable    float64 `db:"subPayable"`
		CertDrafts    float64 `db:"certDrafts"`
		BondsExpiring float64 `db:"bondsExpiring"`
		BondsExpired  float64 `db:"bondsExpired"`
		NcrHigh       float64 `db:"ncrHigh"`
		HseHigh       float64 `db:"hseHigh"`
		SiteOverdue   float64 `db:"siteOverdue"`
		SiteOpen      float64 `db:"siteOpen"`
		DlpOpen       float64 `db:"dlpOpen"`
	}
	live := `(SELECT id FROM "PmProject" WHERE "archivedAt" IS NULL)`
	if err := sqlx.Get(s.db, &c, `SELECT
		COALESCE((SELECT SUM(net - "paidAmount") FROM "PmCertificate" WHERE "projectId" IN `+live+` AND "subcontractId" IS NOT NULL AND status = 'approved' AND "voidedAt" IS NULL), 0)::float8 AS "subPayable",
		(SELECT COUNT(*) FROM "PmCertificate" WHERE "projectId" IN `+live+` AND status = 'draft' AND "voidedAt" IS NULL)::float8 AS "certDrafts",
		(SELECT COUNT(*) FROM "PmBond" WHERE "projectId" IN `+live+` AND status = 'active' AND "expiresOn" BETWEEN $1::date AND $1::date + 30)::float8 AS "bondsExpiring",
		(SELECT COUNT(*) FROM "PmBond" WHERE "projectId" IN `+live+` AND status = 'active' AND "expiresOn" < $1::date)::float8 AS "bondsExpired",
		(SELECT COUNT(*) FROM "PmSiteItem" WHERE "projectId" IN `+live+` AND kind = 'ncr' AND severity IN ('high', 'critical') AND status IN ('open', 'in_progress'))::float8 AS "ncrHigh",
		(SELECT COUNT(*) FROM "PmSiteItem" WHERE "projectId" IN `+live+` AND kind = 'hse' AND severity IN ('high', 'critical') AND status IN ('open', 'in_progress'))::float8 AS "hseHigh",
		(SELECT COUNT(*) FROM "PmSiteItem" WHERE "projectId" IN `+live+` AND status IN ('open', 'in_progress') AND "dueDate" < $1::date)::float8 AS "siteOverdue",
		(SELECT COUNT(*) FROM "PmSiteItem" WHERE "projectId" IN `+live+` AND status IN ('open', 'in_progress'))::float8 AS "siteOpen",
		(SELECT COUNT(*) FROM "PmSiteItem" WHERE "projectId" IN `+live+` AND dlp AND status IN ('open', 'in_progress'))::float8 AS "dlpOpen"`, today); err != nil {
		return nil, err
	}
	out["subPayable"], out["certDrafts"], out["bondsExpiring"], out["bondsExpired"] = c.SubPayable, c.CertDrafts, c.BondsExpiring, c.BondsExpired
	out["ncrHigh"], out["hseHigh"], out["siteOverdue"], out["siteOpen"], out["dlpOpen"] = c.NcrHigh, c.HseHigh, c.SiteOverdue, c.SiteOpen, c.DlpOpen
	re, err := (&ReService{db: s.db, now: s.now}).Overview()
	if err != nil {
		return nil, err
	}
	for _, k := range []string{"properties", "units", "occupancyPct", "rentRoll", "overdue", "collectedMonth", "feesMonth", "ownerOwed", "ticketsOpen"} {
		out["re_"+k] = re.Totals[k]
	}
	return out, nil
}
