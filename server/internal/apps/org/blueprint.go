package org

import (
	"context"
	"fmt"

	"alamani/internal/core"
	"alamani/internal/platform/db"
)

// ═══ الهيكل الجديد (دازاي 10-29 / 10-30 / 11-01) — docs/STRUCTURE.md ═══
// يبني **مسودة** بالإدارات ووحداتها ومناصبها، والمالك يراجعها بالشاشة ويعدّل ويفعّل.
// الصلاحيات ما تنحط هنا: تنبني ويا كل شغلة (الحجوزات، المخزن…) حسب جدول STRUCTURE.md.

func init() {
	db.Register(db.Migration{Version: 7, App: "org", Name: "kinds_deputy_member", SQL: `
INSERT INTO org_position_kinds (code, name_ar, is_leadership) VALUES
	('deputy_division_manager', 'نائب مدير إدارة', true),
	('unit_deputy', 'نائب رئيس وحدة', true),
	('unit_member', 'عضو وحدة', false)
ON CONFLICT (code) DO NOTHING;
UPDATE org_position_kinds SET name_ar = 'رئيس وحدة' WHERE code = 'unit_manager';
`})
	// مسودة «مطروحة»: ما تنحذف — تنحفظ للسجل، ما تتفعل، وما تتعدل.
	db.Register(db.Migration{Version: 8, App: "org", Name: "discarded_drafts", SQL: `
ALTER TABLE org_structure_versions DROP CONSTRAINT org_structure_versions_status_check;
ALTER TABLE org_structure_versions ADD CONSTRAINT org_structure_versions_status_check
	CHECK (status IN ('draft','active','archived','discarded'));
ALTER TABLE org_structure_versions DROP CONSTRAINT org_structure_versions_check;
ALTER TABLE org_structure_versions ADD CONSTRAINT org_structure_versions_check
	CHECK (status IN ('draft','discarded') OR effective_from IS NOT NULL);
ALTER TABLE org_structure_versions ADD COLUMN discarded_at timestamptz;
ALTER TABLE org_structure_versions ADD COLUMN discarded_by uuid REFERENCES accounts(id);
ALTER TABLE org_structure_versions ADD COLUMN discard_reason text;
ALTER TABLE org_structure_versions ADD CONSTRAINT org_discarded_has_reason
	CHECK ((status = 'discarded') = (discarded_at IS NOT NULL AND length(btrim(discard_reason)) >= 3));
CREATE OR REPLACE FUNCTION org_archived_frozen() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF EXISTS (SELECT 1 FROM org_structure_versions WHERE id = COALESCE(NEW.version_id, OLD.version_id) AND status IN ('archived','discarded')) THEN
		RAISE EXCEPTION 'org: النسخة المؤرشفة أو المطروحة ما تتعدل';
	END IF;
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'org: ماكو حذف — أوقفه بسبب'; END IF;
	RETURN NEW;
END $$;
`})
}

type bpUnit struct{ Code, Name string }

type bpDivision struct {
	Code, Name, Summary string
	UnderAdmin          bool // تحت «الإدارة» (وإلا تحت الشركة مباشرة)
	Units               []bpUnit
}

// Blueprint الإدارات والوحدات كما شرحها دازاي.
var Blueprint = []bpDivision{
	{Code: "admin", Name: "الإدارة", Summary: "مراقبة شغل كل الوحدات وتقاريرهم، والحسابات، والرقابة", Units: []bpUnit{
		{"admin_monitoring", "مراقبة الوحدات"}, {"admin_accounts", "الحسابات"}, {"admin_oversight", "الرقابة"}}},
	{Code: "ops", Name: "العمليات", UnderAdmin: true, Summary: "التدقيق، والعُدد والمركبات، وإدارة الكوادر، والحجوزات والتنسيق", Units: []bpUnit{
		{"ops_audit", "التدقيق"}, {"ops_fleet", "العُدد والمركبات"}, {"ops_staff", "إدارة الكوادر"}, {"ops_bookings", "الحجوزات والتنسيق"}}},
	{Code: "bizdev", Name: "تطوير الأعمال", UnderAdmin: true, Summary: "التقنيين والخدمات (GPS، الشمسية، الداش كام)، والتدريب", Units: []bpUnit{
		{"bizdev_tech", "التقنيين والخدمات"}, {"bizdev_training", "التدريب"}}},
	{Code: "eng", Name: "الهندسية", UnderAdmin: true, Summary: "إدارة المشاريع والتصميم", Units: []bpUnit{
		{"eng_projects", "إدارة المشاريع"}, {"eng_design", "التصميم"}}},
	{Code: "quality", Name: "الجودة", UnderAdmin: true, Summary: "متابعة الجودة والشكاوي", Units: []bpUnit{
		{"quality_followup", "متابعة الجودة والشكاوي"}}},
	{Code: "supply", Name: "سلاسل التوريد", UnderAdmin: true, Summary: "المشتريات والمخزن", Units: []bpUnit{
		{"supply_procurement", "المشتريات والمخزن"}}},
	{Code: "contracts", Name: "العقود والشؤون التجارية والإعلامية", UnderAdmin: true, Summary: "الإعلام والعلاقات العامة", Units: []bpUnit{
		{"contracts_media", "الإعلام والعلاقات العامة"}}},
	{Code: "it", Name: "التقنية IT", Summary: "وحدة مستقلة («IT يضل وحده»)", Units: []bpUnit{
		{"it_main", "التقنية IT"}}},
}

// الرتب: الأعلى أقوى. ماحد يعيّن بمنصب أعلى من رتبته.
const (
	rankAdminManager = 90
	rankAdminDeputy  = 85
	rankDivManager   = 80
	rankDivDeputy    = 75
	rankUnitHead     = 60
	rankUnitDeputy   = 55
	rankUnitMember   = 20
)

type BlueprintResult struct {
	Version   Version `json:"version"`
	Divisions int     `json:"divisions"`
	Units     int     `json:"units"`
	Positions int     `json:"positions"`
}

// CreateFromBlueprint يفتح مسودة بالهيكل الجديد كامل (للمالك — الفعل org.manage_structure).
func (s *Service) CreateFromBlueprint(ctx context.Context, by core.Actor, name string) (BlueprintResult, error) {
	var res BlueprintResult
	if name == "" {
		name = "الهيكل الجديد"
	}
	v, err := s.CreateVersion(ctx, by, NewVersion{Name: name, RootName: "شركة الأماني"})
	if err != nil {
		return res, err
	}
	// البناء خطوات كثيرة: لو وحدة فشلت، المسودة تنطرح (ما يبقى نص هيكل يسد الطريق)
	ok := false
	defer func() {
		if !ok {
			_ = s.Discard(context.WithoutCancel(ctx), by, v.ID, "فشل بناء الهيكل الجديد تلقائياً")
		}
	}()
	tree, _, err := s.Tree(ctx, v.ID)
	if err != nil {
		return res, err
	}
	pos := func(unit, kind, code, nameAr string, rank int, multi bool, reports string) (string, error) {
		id, err := s.CreatePosition(ctx, by, NewPosition{UnitID: unit, KindCode: kind, Code: code, NameAr: nameAr,
			AuthorityRank: rank, AllowsMultiple: multi, ReportsTo: reports})
		if err == nil {
			res.Positions++
		}
		return id, err
	}
	var adminUnit, adminMgr string
	for i, d := range Blueprint {
		parent := tree.ID
		if d.UnderAdmin {
			parent = adminUnit
		}
		du, err := s.CreateUnit(ctx, by, NewUnit{ParentID: parent, TypeCode: "division", Code: d.Code, NameAr: d.Name, SortOrder: i})
		if err != nil {
			return res, fmt.Errorf("%s: %w", d.Name, err)
		}
		res.Divisions++
		mRank, dRank := rankDivManager, rankDivDeputy
		if d.Code == "admin" {
			mRank, dRank = rankAdminManager, rankAdminDeputy
		}
		reportsTo := ""
		if d.UnderAdmin {
			reportsTo = adminMgr
		}
		mgr, err := pos(du, "division_manager", d.Code+"_manager", "مدير "+d.Name, mRank, false, reportsTo)
		if err != nil {
			return res, fmt.Errorf("مدير %s: %w", d.Name, err)
		}
		if _, err := pos(du, "deputy_division_manager", d.Code+"_deputy", "نائب مدير "+d.Name, dRank, false, mgr); err != nil {
			return res, err
		}
		if d.Code == "admin" {
			adminUnit, adminMgr = du, mgr
		}
		for j, u := range d.Units {
			uu, err := s.CreateUnit(ctx, by, NewUnit{ParentID: du, TypeCode: "unit", Code: u.Code, NameAr: u.Name, SortOrder: j})
			if err != nil {
				return res, fmt.Errorf("%s: %w", u.Name, err)
			}
			res.Units++
			head, err := pos(uu, "unit_manager", u.Code+"_head", "رئيس "+u.Name, rankUnitHead, false, mgr)
			if err != nil {
				return res, err
			}
			if _, err := pos(uu, "unit_deputy", u.Code+"_deputy", "نائب رئيس "+u.Name, rankUnitDeputy, false, head); err != nil {
				return res, err
			}
			if _, err := pos(uu, "unit_member", u.Code+"_member", "عضو "+u.Name, rankUnitMember, true, head); err != nil {
				return res, err
			}
		}
	}
	ok = true
	res.Version = v
	return res, nil
}
