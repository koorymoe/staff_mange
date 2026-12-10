package service

import (
	"encoding/json"
	"fmt"

	"errors"
	"github.com/lib/pq"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/jmoiron/sqlx/types"
)

// ═══ 📐 سيت المخططات (ك) 11-10 ═══
// بطلب دازاي: «هذن ينضافن بوحدة التصاميم… تختار الي تريده وتسوي ابلود… ومن تسوي
// مجموعة من هاي التصاميم تسوي تنزيل ملف PDF بالهوية البصرية مال الشركة بي كل
// التصاميم بالإضافة الى عرض السعر». شاشة جديدة لحالها، ما تلمس «صيت التصاميم».
// الأقسام والأنواع نفس ورقة «Package Contents» مال الشركة (١٠ أقسام).
// الصلاحيات نفس صيت التصاميم: يدير = DesignSetService.CanManage، يشوف ويرفع = CanSeeAll.

type PlanType struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type PlanGroup struct {
	No    int        `json:"no"`
	Name  string     `json:"name"`
	En    string     `json:"en"`
	Types []PlanType `json:"types"`
}

// PlanCatalog الأقسام العشرة بأنواعها. الأرقام مصحّحة: بالورقة القسم ٥ و٦ و١٠ چانت
// أنواعها مرقّمة بأرقام قسم ثاني (4.x / 8.x)، فخليناها تبع قسمها.
var PlanCatalog = []PlanGroup{
	{1, "المخططات المعمارية", "Architectural Drawings", []PlanType{
		{"1.1", "مخطط الموقع العام"}, {"1.2", "مخطط الأبعاد"}, {"1.3", "مخطط الأثاث"},
		{"1.4", "الواجهات الخارجية"}, {"1.5", "الواجهات الداخلية"}, {"1.6", "المقاطع"},
		{"1.7", "مخطط الأسقف"}, {"1.8", "مخطط سطح المبنى"}, {"1.9", "مخطط تفصيلي خارجي"},
		{"1.10", "مخطط تفصيلي داخلي"},
	}},
	{2, "المخططات الإنشائية", "Structural Drawings", []PlanType{
		{"2.1", "مخطط الأساس والحفريات"}, {"2.2", "مخطط الأعمدة"}, {"2.3", "مخطط الأسقف"},
		{"2.4", "مخطط الأسطح والدرج"}, {"2.5", "جدول تسليح الإنشائي"}, {"2.6", "مخططات إنشائية تفصيلية"},
	}},
	{3, "المخططات الكهربائية", "Electrical Drawings", []PlanType{
		{"3.1", "مخطط الإنارة"}, {"3.2", "مخطط القوى والمآخذ الكهربائية"},
		{"3.3", "مخطط تغذية التكييف والأجهزة الثقيلة"}, {"3.4", "مخطط التغذية والتوصيلات الكهربائية"},
		{"3.5", "جدول الأحمال ولوحات التوزيع"}, {"3.6", "مخطط الخط الواحد"},
		{"3.7", "مخطط التأريض ومانعة الصواعق"}, {"3.8", "التفاصيل التنفيذية للكهرباء"},
	}},
	{4, "المخططات الميكانيكية والتكييف والصحي", "Mechanical, HVAC & Plumbing Drawings", []PlanType{
		{"4.1", "مخطط التكييف والتهوية"}, {"4.2", "مخطط التغذية بالمياه"},
		{"4.3", "مخطط تصريف مياه الأمطار والصرف الصحي"}, {"4.4", "مخطط مكافح الحريق"},
	}},
	{5, "مخطط الكاميرات والشبكة والصوت", "CCTV, Network & Sound System", []PlanType{
		{"5.1", "مخططات الكاميرات وتغطيتها"}, {"5.2", "مخطط الخريطة الحرارية لشبكة Wi-Fi"},
		{"5.3", "مخطط ربط الشبكات السلكية"}, {"5.4", "مخطط توزيع الهاتف الأرضي"},
		{"5.5", "مخطط مسارات وحوامل الكابلات الرئيسية والفرعية"}, {"5.6", "مخطط توزيع أجهزة القدرة الاحتياطية"},
		{"5.7", "مخطط أنظمة الصوت والإذاعة الداخلية"}, {"5.8", "مخطط الشاشات والعرض"},
		{"5.9", "مخطط التفاصيل التنفيذية"},
	}},
	// (ل) 11-10: الترتيب من ٦ لـ٩ حسب ورقة دازاي نفسها (قرار دازاي: «مثل صورتي») —
	// ٦ الأبواب والشبابيك، ٧ الكميات، ٨ تفاصيل البناء، ٩ المواصفات. التحويل: 0473.
	{6, "جدول الأبواب والشبابيك والتشطيبات", "Door, Window & Finishes Schedules", []PlanType{
		{"6.1", "جدول الأبواب"}, {"6.2", "جدول الشبابيك والفتحات"}, {"6.3", "جدول التشطيبات الداخلية"},
	}},
	{7, "جدول الكميات", "BOQ (Bill of Quantities)", []PlanType{{"7.1", "جدول الكميات"}}},
	{8, "تفاصيل البناء", "Construction Details", []PlanType{{"8.1", "تفاصيل البناء"}}},
	{9, "المواصفات الفنية", "Technical Specifications", []PlanType{{"9.1", "المواصفات الفنية"}}},
	// (ل) 11-22 دازاي: «النقاط الاربعه ينحذفن يبقه عندي بس حزمة العرض» — نوع واحد. الملفات القديمة: 0519.
	{10, "حزمة العرض", "3D Renderings & Presentation Boards", []PlanType{{"10.1", "حزمة العرض"}}},
}

func validPlanType(code string) bool {
	for _, g := range PlanCatalog {
		for _, t := range g.Types {
			if t.Code == code {
				return true
			}
		}
	}
	return false
}

func planTypeCount() int {
	n := 0
	for _, g := range PlanCatalog {
		n += len(g.Types)
	}
	return n
}

type PlanSet struct {
	ID          string  `db:"id" json:"id"`
	Title       string  `db:"title" json:"title"`
	ProjectID   *string `db:"projectId" json:"projectId"`
	ProjectCode *string `db:"projectCode" json:"projectCode"`
	ProjectName *string `db:"projectName" json:"projectName"`
	// (ل) 11-22: «عنوان المشروع» بالفورما = موقع المشروع
	ProjectAddress *string `db:"projectAddress" json:"projectAddress"`
	// (ل) 11-22: اسم/عنوان المشروع للفورما — تكتبهن المصممة مرة وحدة للسيت (يغلبن المشروع المربوط)
	SheetProjectName    *string    `db:"sheetProjectName" json:"sheetProjectName"`
	SheetProjectAddress *string    `db:"sheetProjectAddress" json:"sheetProjectAddress"`
	Notes               *string    `db:"notes" json:"notes"`
	CreatedByName       *string    `db:"createdByName" json:"createdByName"`
	CreatedAt           time.Time  `db:"createdAt" json:"createdAt"`
	ArchivedAt          *time.Time `db:"archivedAt" json:"archivedAt"`
	Files               int        `db:"files" json:"files"`
	Cover               *string    `db:"cover" json:"cover"`
	IsTemplate          bool       `db:"isTemplate" json:"isTemplate"`
	QuotationID         *string    `db:"quotationId" json:"quotationId"`
}

type PlanFile struct {
	ID             string    `db:"id" json:"id"`
	SetID          string    `db:"setId" json:"setId"`
	TypeCode       string    `db:"typeCode" json:"typeCode"`
	Title          string    `db:"title" json:"title"`
	FileKey        string    `db:"fileKey" json:"fileKey"`
	FileType       *string   `db:"fileType" json:"fileType"`
	UploadedByName *string   `db:"uploadedByName" json:"uploadedByName"`
	CreatedAt      time.Time `db:"createdAt" json:"createdAt"`
	// (ل) 11-12: فورما المخطط (اللوغو والتاريخ ثابتين؛ الباقي المصممة تعدّله)
	SheetPos   string         `db:"sheetPos" json:"sheetPos"`
	SheetName  *string        `db:"sheetName" json:"sheetName"`
	SheetNotes *string        `db:"sheetNotes" json:"sheetNotes"`
	SheetScale *string        `db:"sheetScale" json:"sheetScale"`
	SheetExtra types.JSONText `db:"sheetExtra" json:"sheetExtra"`
}

type PlanSetDetail struct {
	PlanSet
	Items     []PlanFile `json:"items"`
	CanManage bool       `json:"canManage"`
	// (ل) 11-22: يگدر يضيف خانات للفورما
	CanEditFields bool `json:"canEditFields"`
}

type PlanStats struct {
	Types    int `json:"types"`
	Projects int `db:"projects" json:"projects"`
	Sets     int `db:"sets" json:"sets"`
	Files    int `db:"files" json:"files"`
}

type PlanSetService struct {
	db     *sqlx.DB
	design *DesignSetService
}

func NewPlanSetService(db *sqlx.DB, design *DesignSetService) *PlanSetService {
	return &PlanSetService{db: db, design: design}
}

func (s *PlanSetService) CanManage(emp, role string, perms []string) bool {
	// (ل) 11-22: المصمم يسوي سيت المخططات ويرفع عليه — هذا شغله
	return s.design.CanManage(emp, role, perms) || isDesigner(role, perms)
}

func (s *PlanSetService) CanSee(emp, role string, perms []string) bool {
	return s.design.CanSeeAll(emp, role, perms)
}

func (s *PlanSetService) Projects() []ProjectOption { return s.design.Projects() }

// imageTypes الأنواع الي تنعرض صورة (الغلاف وحزمة الـPDF).
const planImageTypes = `('image/jpeg', 'image/png', 'image/webp')`

const planSetCols = `SELECT d.id, d.title, d."projectId", p.code AS "projectCode", p.name AS "projectName", p.location AS "projectAddress", d."sheetProjectName", d."sheetProjectAddress",
	d.notes, e.name AS "createdByName", d."createdAt", d."archivedAt", d."isTemplate", d."quotationId",
	(SELECT count(*) FROM "PlanFile" f WHERE f."setId" = d.id AND f."removedAt" IS NULL)::int AS files,
	(SELECT f."fileKey" FROM "PlanFile" f WHERE f."setId" = d.id AND f."removedAt" IS NULL
	   AND f."fileType" IN ` + planImageTypes + ` ORDER BY f."createdAt" LIMIT 1) AS cover
	FROM "PlanSet" d LEFT JOIN "Project" p ON p.id = d."projectId" LEFT JOIN "Employee" e ON e.id = d."createdById"`

func (s *PlanSetService) Stats() (PlanStats, error) {
	st := PlanStats{Types: planTypeCount()}
	err := s.db.Get(&st, `SELECT
		(SELECT count(DISTINCT "projectId") FROM "PlanSet" WHERE "archivedAt" IS NULL AND "projectId" IS NOT NULL)::int AS projects,
		(SELECT count(*) FROM "PlanSet" WHERE "archivedAt" IS NULL)::int AS sets,
		(SELECT count(*) FROM "PlanFile" f JOIN "PlanSet" d ON d.id = f."setId"
		  WHERE f."removedAt" IS NULL AND d."archivedAt" IS NULL)::int AS files`)
	st.Types = planTypeCount()
	return st, err
}

func (s *PlanSetService) List(emp, role string, perms []string) ([]PlanSet, error) {
	rows := []PlanSet{}
	if !s.CanSee(emp, role, perms) {
		return rows, ErrDesignHidden
	}
	err := s.db.Select(&rows, planSetCols+` ORDER BY (d."archivedAt" IS NOT NULL), d."createdAt" DESC LIMIT 300`)
	return rows, err
}

type PlanSetInput struct {
	Title      string `json:"title"`
	ProjectID  string `json:"projectId"`
	Notes      string `json:"notes"`
	IsTemplate bool   `json:"isTemplate"`
}

func (s *PlanSetService) Create(emp, role string, perms []string, in PlanSetInput) (string, error) {
	if !s.CanManage(emp, role, perms) {
		return "", ErrDesignHidden
	}
	in.Title = strings.TrimSpace(in.Title)
	if n := len([]rune(in.Title)); n < 3 || n > 200 {
		return "", errors.New("اكتب اسم السيت (مثلاً: سيت مشروع الجامعة)")
	}
	var id string
	err := s.db.Get(&id, `INSERT INTO "PlanSet" (title, "projectId", notes, "createdById", "isTemplate")
		VALUES ($1, NULLIF($2, ''), NULLIF(btrim($3), ''), $4, $5) RETURNING id`,
		in.Title, strings.TrimSpace(in.ProjectID), in.Notes, emp, in.IsTemplate)
	if err != nil && strings.Contains(err.Error(), "foreign key") {
		return "", errors.New("المشروع غير موجود")
	}
	return id, err
}

func (s *PlanSetService) Detail(emp, role string, perms []string, id string) (*PlanSetDetail, error) {
	if !s.CanSee(emp, role, perms) {
		return nil, ErrDesignHidden
	}
	d := &PlanSetDetail{Items: []PlanFile{}, CanManage: s.CanManage(emp, role, perms), CanEditFields: s.CanEditSheetFields(emp, role, perms)}
	if err := s.db.Get(&d.PlanSet, planSetCols+` WHERE d.id = $1`, id); err != nil {
		return nil, ErrDesignHidden
	}
	err := s.db.Select(&d.Items, `SELECT f.id, f."setId", f."typeCode", f.title, f."fileKey", f."fileType",
		e.name AS "uploadedByName", f."createdAt", f."sheetPos", f."sheetName", f."sheetNotes", f."sheetScale", f."sheetExtra"
		FROM "PlanFile" f LEFT JOIN "Employee" e ON e.id = f."uploadedById"
		WHERE f."setId" = $1 AND f."removedAt" IS NULL ORDER BY f."createdAt"`, id)
	return d, err
}

func (s *PlanSetService) Archive(emp, role string, perms []string, id string, archived bool) error {
	if !s.CanManage(emp, role, perms) {
		return ErrDesignHidden
	}
	q := `UPDATE "PlanSet" SET "archivedAt" = NULL WHERE id = $1`
	if archived {
		q = `UPDATE "PlanSet" SET "archivedAt" = now() WHERE id = $1`
	}
	_, err := s.db.Exec(q, id)
	return err
}

type PlanFileInput struct {
	TypeCode string `json:"typeCode"`
	Title    string `json:"title"`
	FileKey  string `json:"fileKey"`
	FileType string `json:"fileType"`
}

func (s *PlanSetService) AddFile(emp, role string, perms []string, setID string, in PlanFileInput) (string, error) {
	if !s.CanSee(emp, role, perms) {
		return "", ErrDesignHidden
	}
	var archived *time.Time
	if err := s.db.Get(&archived, `SELECT "archivedAt" FROM "PlanSet" WHERE id = $1`, setID); err != nil {
		return "", ErrDesignHidden
	}
	if archived != nil {
		return "", errors.New("السيت مؤرشف — رجّعه أول")
	}
	if !validPlanType(in.TypeCode) {
		return "", errors.New("اختار نوع المخطط")
	}
	in.FileKey, in.Title = strings.TrimSpace(in.FileKey), strings.TrimSpace(in.Title)
	// نفس مجلد صيت التصاميم: يقبل PDF وDWG والصور لحد ٢٤ ميگا.
	if !strings.HasPrefix(in.FileKey, "/api/files/designs/") {
		return "", errors.New("يجب رفع الملف إلى مجلد التصاميم")
	}
	if in.Title == "" {
		in.Title = in.TypeCode
	}
	if len([]rune(in.Title)) > 200 {
		return "", errors.New("الاسم طويل جداً")
	}
	var id string
	err := s.db.Get(&id, `INSERT INTO "PlanFile" ("setId", "typeCode", title, "fileKey", "fileType", "uploadedById")
		VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6) RETURNING id`,
		setID, in.TypeCode, in.Title, in.FileKey, strings.TrimSpace(in.FileType), emp)
	return id, err
}

// RemoveFile يشيل الملف من السيت (يبقى بالقاعدة بـremovedAt — ماكو حذف فعلي).
// يشيله الي رفعه أو الي يدير.
func (s *PlanSetService) RemoveFile(emp, role string, perms []string, fileID string) error {
	var up *string
	if err := s.db.Get(&up, `SELECT "uploadedById" FROM "PlanFile" WHERE id = $1 AND "removedAt" IS NULL`, fileID); err != nil {
		return ErrDesignHidden
	}
	if !s.CanManage(emp, role, perms) && (up == nil || *up != emp || !s.CanSee(emp, role, perms)) {
		return ErrDesignHidden
	}
	_, err := s.db.Exec(`UPDATE "PlanFile" SET "removedAt" = now(), "removedById" = $2 WHERE id = $1`, fileID, emp)
	return err
}

// ═══ واجهة «سيت المخططات» الجديدة — (ك) 11-10 بطلب دازاي «اريد هذا بالضبط» ═══
// كروت المشاريع، وآخر النشاطات، ونسبة النمو. كل الأرقام محسوبة من الجداول — ماكو رقم وهمي.

// PlanProjectCard مشروع بيه سيتات: الغلاف أول صورة بآخر سيت، والحالة «مكتمل» إذا كل سيتاته مؤرشفة.
type PlanProjectCard struct {
	ProjectID string    `db:"projectId" json:"projectId"`
	Code      string    `db:"code" json:"code"`
	Name      string    `db:"name" json:"name"`
	Location  *string   `db:"location" json:"location"`
	Sets      int       `db:"sets" json:"sets"`
	OpenSets  int       `db:"openSets" json:"openSets"`
	LastAt    time.Time `db:"lastAt" json:"lastAt"`
	Cover     *string   `db:"cover" json:"cover"`
	LatestSet string    `db:"latestSet" json:"latestSet"`
}

// PlanActivity آخر شي صار: سيت انفتح أو مخطط انرفع.
type PlanActivity struct {
	Kind  string    `db:"kind" json:"kind"` // set | file
	Title string    `db:"title" json:"title"`
	Sub   *string   `db:"sub" json:"sub"`
	SetID string    `db:"setId" json:"setId"`
	At    time.Time `db:"at" json:"at"`
}

// PlanGrowth نسبة الي انضاف آخر ٣٠ يوم مقابل الي چان قبلها — nil إذا ماكو أساس للمقارنة.
type PlanGrowth struct {
	Projects *float64 `json:"projects"`
	Sets     *float64 `json:"sets"`
	Files    *float64 `json:"files"`
	Pdfs     *float64 `json:"pdfs"`
}

type PlanOverview struct {
	Pdfs     int               `json:"pdfs"`
	Growth   PlanGrowth        `json:"growth"`
	Projects []PlanProjectCard `json:"projectCards"`
	Activity []PlanActivity    `json:"activity"`
}

func growth(newer, older int) *float64 {
	if older <= 0 {
		return nil
	}
	v := float64(newer) * 100 / float64(older)
	return &v
}

func (s *PlanSetService) Overview() (PlanOverview, error) {
	out := PlanOverview{Projects: []PlanProjectCard{}, Activity: []PlanActivity{}}
	var g struct {
		PdfAll  int `db:"pdfAll"`
		PdfNew  int `db:"pdfNew"`
		SetAll  int `db:"setAll"`
		SetNew  int `db:"setNew"`
		FileAll int `db:"fileAll"`
		FileNew int `db:"fileNew"`
		PrjAll  int `db:"prjAll"`
		PrjNew  int `db:"prjNew"`
	}
	const live = `f."removedAt" IS NULL AND d."archivedAt" IS NULL`
	const recent = `> now() - interval '30 days'`
	err := s.db.Get(&g, `SELECT
		(SELECT count(*) FROM "PlanFile" f JOIN "PlanSet" d ON d.id = f."setId" WHERE `+live+` AND f."fileType" = 'application/pdf')::int AS "pdfAll",
		(SELECT count(*) FROM "PlanFile" f JOIN "PlanSet" d ON d.id = f."setId" WHERE `+live+` AND f."fileType" = 'application/pdf' AND f."createdAt" `+recent+`)::int AS "pdfNew",
		(SELECT count(*) FROM "PlanSet" d WHERE d."archivedAt" IS NULL)::int AS "setAll",
		(SELECT count(*) FROM "PlanSet" d WHERE d."archivedAt" IS NULL AND d."createdAt" `+recent+`)::int AS "setNew",
		(SELECT count(*) FROM "PlanFile" f JOIN "PlanSet" d ON d.id = f."setId" WHERE `+live+`)::int AS "fileAll",
		(SELECT count(*) FROM "PlanFile" f JOIN "PlanSet" d ON d.id = f."setId" WHERE `+live+` AND f."createdAt" `+recent+`)::int AS "fileNew",
		(SELECT count(DISTINCT "projectId") FROM "PlanSet" WHERE "archivedAt" IS NULL AND "projectId" IS NOT NULL)::int AS "prjAll",
		(SELECT count(*) FROM (SELECT "projectId" FROM "PlanSet" WHERE "archivedAt" IS NULL AND "projectId" IS NOT NULL
		   GROUP BY "projectId" HAVING min("createdAt") `+recent+`) x)::int AS "prjNew"`)
	if err != nil {
		return out, err
	}
	out.Pdfs = g.PdfAll
	out.Growth = PlanGrowth{
		Projects: growth(g.PrjNew, g.PrjAll-g.PrjNew), Sets: growth(g.SetNew, g.SetAll-g.SetNew),
		Files: growth(g.FileNew, g.FileAll-g.FileNew), Pdfs: growth(g.PdfNew, g.PdfAll-g.PdfNew),
	}
	if err := s.db.Select(&out.Projects, `SELECT p.id AS "projectId", p.code, p.name, p.location,
			count(d.id)::int AS sets, count(d.id) FILTER (WHERE d."archivedAt" IS NULL)::int AS "openSets",
			max(d."createdAt") AS "lastAt",
			(SELECT f."fileKey" FROM "PlanFile" f JOIN "PlanSet" d2 ON d2.id = f."setId"
			  WHERE d2."projectId" = p.id AND f."removedAt" IS NULL AND f."fileType" IN `+planImageTypes+`
			  ORDER BY f."createdAt" DESC LIMIT 1) AS cover,
			(SELECT d3.id FROM "PlanSet" d3 WHERE d3."projectId" = p.id ORDER BY (d3."archivedAt" IS NOT NULL), d3."createdAt" DESC LIMIT 1) AS "latestSet"
		FROM "PlanSet" d JOIN "Project" p ON p.id = d."projectId"
		GROUP BY p.id ORDER BY max(d."createdAt") DESC LIMIT 12`); err != nil {
		return out, err
	}
	err = s.db.Select(&out.Activity, `SELECT * FROM (
		SELECT 'set' AS kind, d.title, p.name AS sub, d.id AS "setId", d."createdAt" AS at
		  FROM "PlanSet" d LEFT JOIN "Project" p ON p.id = d."projectId"
		UNION ALL
		SELECT 'file', f.title, d.title, d.id, f."createdAt"
		  FROM "PlanFile" f JOIN "PlanSet" d ON d.id = f."setId" WHERE f."removedAt" IS NULL
		) a ORDER BY at DESC LIMIT 6`)
	return out, err
}

// ═══ (ل) 11-10 دازاي: نماذج جاهزة، والنسخ منها، والربط بعرض السعر ═══

// PlanSetUpdate تعديل السيت: الاسم، المشروع، نموذج لو لا، وعرض السعر المرتبط.
// الحقل الي ما ينرسل (nil) ما يتغيّر.
type PlanSetUpdate struct {
	Title       *string `json:"title"`
	ProjectID   *string `json:"projectId"`
	IsTemplate  *bool   `json:"isTemplate"`
	QuotationID *string `json:"quotationId"`
	// (ل) 11-22: اسم وعنوان المشروع بالفورما ("" = يرجع للمشروع المربوط)
	SheetProjectName    *string `json:"sheetProjectName"`
	SheetProjectAddress *string `json:"sheetProjectAddress"`
}

func (s *PlanSetService) Update(emp, role string, perms []string, id string, in PlanSetUpdate) error {
	if !s.CanManage(emp, role, perms) {
		return ErrDesignHidden
	}
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if n := len([]rune(t)); n < 3 || n > 200 {
			return errors.New("اكتب اسم السيت (٣ حروف على الأقل)")
		}
		in.Title = &t
	}
	for _, v := range []*string{in.SheetProjectName, in.SheetProjectAddress} {
		if v != nil {
			*v = strings.TrimSpace(*v)
			if len([]rune(*v)) > 200 {
				return errors.New("اسم المشروع أو عنوانه طويل جداً")
			}
		}
	}
	res, err := s.db.Exec(`UPDATE "PlanSet" SET
		title = COALESCE($2, title),
		"projectId" = CASE WHEN $3::text IS NULL THEN "projectId" ELSE NULLIF($3, '') END,
		"isTemplate" = COALESCE($4, "isTemplate"),
		"quotationId" = CASE WHEN $5::text IS NULL THEN "quotationId" ELSE NULLIF($5, '') END,
		"sheetProjectName" = CASE WHEN $6::text IS NULL THEN "sheetProjectName" ELSE NULLIF($6, '') END,
		"sheetProjectAddress" = CASE WHEN $7::text IS NULL THEN "sheetProjectAddress" ELSE NULLIF($7, '') END
		WHERE id = $1`, id, in.Title, in.ProjectID, in.IsTemplate, in.QuotationID, in.SheetProjectName, in.SheetProjectAddress)
	if err != nil {
		if strings.Contains(err.Error(), "foreign key") {
			return errors.New("المشروع أو عرض السعر غير موجود")
		}
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrDesignHidden
	}
	return nil
}

// PlanCopyInput ينسخ من سيت (عادةً نموذج جاهز) لسيت ثاني: أقسام كاملة و/أو مخططات معيّنة.
// النسخة تشير لنفس الملف (ماكو تكرار ملفات)، وتنسجل باسم الي نسخ.
type PlanCopyInput struct {
	FromSetID string   `json:"fromSetId"`
	Sections  []int    `json:"sections"`
	FileIDs   []string `json:"fileIds"`
}

func (s *PlanSetService) Copy(emp, role string, perms []string, toSetID string, in PlanCopyInput) (int, error) {
	if !s.CanManage(emp, role, perms) {
		return 0, ErrDesignHidden
	}
	if in.FromSetID == "" || in.FromSetID == toSetID {
		return 0, errors.New("اختر السيت الذي تنسخ منه")
	}
	if len(in.Sections) == 0 && len(in.FileIDs) == 0 {
		return 0, errors.New("اختار قسم أو مخطط تنسخه")
	}
	var archived *time.Time
	if err := s.db.Get(&archived, `SELECT "archivedAt" FROM "PlanSet" WHERE id = $1`, toSetID); err != nil {
		return 0, ErrDesignHidden
	}
	if archived != nil {
		return 0, errors.New("السيت مؤرشف — رجّعه أول")
	}
	secs := make([]string, 0, len(in.Sections))
	for _, n := range in.Sections {
		secs = append(secs, fmt.Sprintf("%d.", n))
	}
	res, err := s.db.Exec(`INSERT INTO "PlanFile" ("setId", "typeCode", title, "fileKey", "fileType", "uploadedById", "sheetPos", "sheetName", "sheetNotes", "sheetScale", "sheetExtra")
		SELECT $2, f."typeCode", f.title, f."fileKey", f."fileType", $3, f."sheetPos", f."sheetName", f."sheetNotes", f."sheetScale", f."sheetExtra" FROM "PlanFile" f
		WHERE f."setId" = $1 AND f."removedAt" IS NULL
		  AND (f.id = ANY($4) OR EXISTS (SELECT 1 FROM unnest($5::text[]) p WHERE f."typeCode" LIKE p || '%'))
		  AND NOT EXISTS (SELECT 1 FROM "PlanFile" x WHERE x."setId" = $2 AND x."removedAt" IS NULL
		                  AND x."fileKey" = f."fileKey" AND x."typeCode" = f."typeCode")`,
		in.FromSetID, toSetID, emp, pq.Array(in.FileIDs), pq.Array(secs))
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// ═══ (ل) 11-12: فورما المخطط ═══

type PlanSheetInput struct {
	Pos   string `json:"pos"`
	Name  string `json:"name"`
	Notes string `json:"notes"`
	Scale string `json:"scale"`
	// Extra nil = ما تنمس (الي ما عنده الصلاحية يحفظ بلاها)
	Extra *[]SheetExtraField `json:"extra"`
}

// SheetExtraField خانة إضافية بالفورما. After: بعد أي قسم تنحط.
type SheetExtraField struct {
	Label string `json:"label"`
	Value string `json:"value"`
	After string `json:"after"`
}

var sheetExtraSlots = map[string]bool{"company": true, "project": true, "package": true, "scale": true, "notes": true}

// CanEditSheetFields صلاحية «فورما المخطط: إضافة خانات» (أو الإدارة)
func (s *PlanSetService) CanEditSheetFields(emp, role string, perms []string) bool {
	if s.design.CanManage(emp, role, perms) {
		return true
	}
	for _, p := range perms {
		if p == "plan_sheet_fields" {
			return true
		}
	}
	return false
}

// UpdateSheet المصممة (الي رفعت المخطط) أو الي يدير تعدّل الفورما.
func (s *PlanSetService) UpdateSheet(emp, role string, perms []string, fileID string, in PlanSheetInput) error {
	var up *string
	if err := s.db.Get(&up, `SELECT "uploadedById" FROM "PlanFile" WHERE id = $1 AND "removedAt" IS NULL`, fileID); err != nil {
		return ErrDesignHidden
	}
	if !s.CanManage(emp, role, perms) && (up == nil || *up != emp || !s.CanSee(emp, role, perms)) {
		return ErrDesignHidden
	}
	if in.Pos != "bottom" {
		in.Pos = "right"
	}
	in.Name, in.Notes, in.Scale = strings.TrimSpace(in.Name), strings.TrimSpace(in.Notes), strings.TrimSpace(in.Scale)
	if len([]rune(in.Name)) > 120 || len([]rune(in.Notes)) > 600 || len([]rune(in.Scale)) > 40 {
		return errors.New("النص طويل جداً")
	}
	if in.Extra != nil {
		if !s.CanEditSheetFields(emp, role, perms) {
			return ErrDesignHidden
		}
		clean := []SheetExtraField{}
		for _, f := range *in.Extra {
			f.Label, f.Value = strings.TrimSpace(f.Label), strings.TrimSpace(f.Value)
			if f.Label == "" {
				continue
			}
			if !sheetExtraSlots[f.After] {
				f.After = "notes"
			}
			if len([]rune(f.Label)) > 40 || len([]rune(f.Value)) > 300 {
				return errors.New("اسم الخانة أو معلومتها طويلة جداً")
			}
			clean = append(clean, f)
		}
		if len(clean) > 8 {
			return errors.New("الحد الأقصى ٨ خانات إضافية")
		}
		b, _ := json.Marshal(clean)
		if _, err := s.db.Exec(`UPDATE "PlanFile" SET "sheetExtra" = $2::jsonb WHERE id = $1`, fileID, string(b)); err != nil {
			return err
		}
	}
	_, err := s.db.Exec(`UPDATE "PlanFile" SET "sheetPos" = $2, "sheetName" = NULLIF($3, ''), "sheetNotes" = NULLIF($4, ''), "sheetScale" = NULLIF($5, '')
		WHERE id = $1`, fileID, in.Pos, in.Name, in.Notes, in.Scale)
	return err
}
