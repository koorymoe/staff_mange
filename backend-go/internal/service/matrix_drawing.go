package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/drawing"
	"staffmange-api/internal/elecdesign"
	"staffmange-api/internal/model"
	"staffmange-api/internal/storage"
)

// ═══ 📐 ماتركس يرسم (ع 12-17) ═══
// «المفروض يكدر يصمم صورة ونتيجه قويه ومخطط… مثلهن وبدقتهن وباحترافيتهن».
//
// ماتركس نموذج لغة — ما يرسم بكسلات بدقة. فيعطي «مواصفة» (أحمال الكهرباء، الغرف بالأمتار، أجهزة
// الشبكة ومنو مربوط بمنو) والمحرّك internal/drawing يحسب ويرسم بالمسطرة: ورقة A3 بإطار ولوحة
// عنوان، رموز IEC، أبعاد، جداول كابلات ومواد، وتصدير DXF للأوتوكاد. والصور التصورية (واجهات،
// ديكور، بوسترات) بـGemini بوصف نصي بس.
//
// الصلاحية: وحدة التصميم ومعرض التصاميم وإدارة المشاريع وصلاحية «ماتركس يرسم» (matrix_drawings)،
// والمالك والمدير. الرسمة لصاحبها (والمالك والمدير) — الغريب «مو موجود».

// PermMatrixDrawings صلاحية «ماتركس يرسم مخططات وتصاميم» — شوف DefaultPermissions.
const PermMatrixDrawings = model.PermMatrixDrawings

var drawingPerms = []string{"unit_design", "design_gallery", "design_forms", "project_management", PermMatrixDrawings}

type MatrixDrawingService struct {
	db    *sqlx.DB
	elec  *ElecDesignService
	img   *GeminiImage
	store storage.Store
}

func NewMatrixDrawingService(db *sqlx.DB, elec *ElecDesignService, img *GeminiImage, store storage.Store) *MatrixDrawingService {
	return &MatrixDrawingService{db: db, elec: elec, img: img, store: store}
}

// RegisterDrawingTools يربط أدوات الرسم بمحادثة ماتركس (تنبني لكل رسالة حسب صلاحية الي يحاچي).
func (s *MatrixDrawingService) RegisterDrawingTools(a *MatrixAgent) {
	if a != nil {
		a.drawingTools = s.chatTools
	}
}

// CanDraw صاحب صلاحية تصميم/مشاريع/رسم، أو المالك والمدير.
func CanDraw(role string, perms []string) bool {
	if model.IsAdminRole(role) {
		return true
	}
	for _, p := range perms {
		for _, q := range drawingPerms {
			if p == q {
				return true
			}
		}
	}
	return false
}

// MatrixDrawingRow سطر بقائمة الرسومات.
type MatrixDrawingRow struct {
	ID        string    `db:"id" json:"id"`
	Kind      string    `db:"kind" json:"kind"`
	Title     string    `db:"title" json:"title"`
	Summary   string    `db:"summary" json:"summary"`
	FileKey   *string   `db:"fileKey" json:"fileKey"`
	CreatedAt time.Time `db:"createdAt" json:"createdAt"`
}

// MatrixDrawingFull الرسمة كاملة للعرض.
type MatrixDrawingFull struct {
	MatrixDrawingRow
	EmployeeID string   `db:"employeeId" json:"-"`
	SVGsRaw    string   `db:"svgs" json:"-"`
	WarnRaw    string   `db:"warnings" json:"-"`
	HasDXF     bool     `db:"hasDxf" json:"hasDxf"`
	FileURL    string   `json:"fileUrl"` // الصورة التصورية (/api/files/…)
	Formats    []string `json:"formats"` // صيغ التنزيل: dxf · ifc · obj · drawio
	Sheets     []string `json:"sheets"`
	Warnings   []string `json:"warnings"`
}

var ErrDrawingHidden = errors.New("غير موجود")

func (s *MatrixDrawingService) save(emp, kind, title string, spec any, d *drawing.Doc, fileKey string) (string, error) {
	specJSON, _ := json.Marshal(spec)
	svgs := []string{}
	dxf := ""
	if d != nil {
		svgs = d.SVGs()
		dxf = d.DXF()
	}
	svgJSON, _ := json.Marshal(svgs)
	warn := []string{}
	summary := ""
	if d != nil {
		warn = append(warn, d.Warnings...)
		summary = strings.Join(d.Summary, "\n")
	}
	warnJSON, _ := json.Marshal(warn)
	if utf8.RuneCountInString(title) > 160 {
		title = string([]rune(title)[:160])
	}
	var id string
	err := s.db.Get(&id, `INSERT INTO "MatrixDrawing" (id, "employeeId", kind, title, spec, svgs, dxf, "fileKey", summary, warnings)
		VALUES (gen_random_uuid()::text, $1, $2, $3, $4, $5, NULLIF($6, ''), NULLIF($7, ''), $8, $9) RETURNING id`,
		emp, kind, title, string(specJSON), string(svgJSON), dxf, fileKey, summary, string(warnJSON))
	return id, err
}

// List رسومات الموظف (الأحدث أول).
func (s *MatrixDrawingService) List(emp string) ([]MatrixDrawingRow, error) {
	out := []MatrixDrawingRow{}
	err := s.db.Select(&out, `SELECT id, kind, title, summary, "fileKey", "createdAt" FROM "MatrixDrawing"
		WHERE "employeeId" = $1 ORDER BY "createdAt" DESC LIMIT 100`, emp)
	return out, err
}

func (s *MatrixDrawingService) open(viewer string, top bool, id string) (*MatrixDrawingFull, error) {
	var d MatrixDrawingFull
	err := s.db.Get(&d, `SELECT id, kind, title, summary, "fileKey", "createdAt", "employeeId", svgs, warnings, dxf IS NOT NULL AS "hasDxf"
		FROM "MatrixDrawing" WHERE id = $1`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrDrawingHidden
	}
	if err != nil {
		return nil, err
	}
	if d.EmployeeID != viewer && !top {
		return nil, ErrDrawingHidden
	}
	return &d, nil
}

// Get الرسمة بأوراقها (SVG مع الخط والشعار مضمّنين).
func (s *MatrixDrawingService) Get(viewer string, top bool, id string) (*MatrixDrawingFull, error) {
	d, err := s.open(viewer, top, id)
	if err != nil {
		return nil, err
	}
	raw := []string{}
	_ = json.Unmarshal([]byte(d.SVGsRaw), &raw)
	d.Sheets = make([]string, 0, len(raw))
	for _, sv := range raw {
		d.Sheets = append(d.Sheets, drawing.Embed(sv))
	}
	d.Warnings = []string{}
	_ = json.Unmarshal([]byte(d.WarnRaw), &d.Warnings)
	if d.FileKey != nil && *d.FileKey != "" {
		d.FileURL = "/api/files/" + *d.FileKey
	}
	d.Formats = DrawingFormats(d.Kind)
	return d, nil
}

// DrawingFormats صيغ برامج التصميم لكل نوع رسمة (ع 12-18):
//
//	dxf    ← أوتوكاد وكل برامج الكاد (طبقات + كل جهاز بلوك بمعلوماته)
//	ifc    ← ريفت · أرشيكاد · سكتشاب (نموذج BIM ثلاثي)
//	obj    ← ثري دي ماكس · بلندر · لومين (نموذج ثلاثي ملوّن)
//	drawio ← draw.io/diagrams.net يتعدّل، ومنه Visio
func DrawingFormats(kind string) []string {
	switch kind {
	case "floorplan":
		return []string{"dxf", "ifc", "obj"}
	case "network":
		return []string{"dxf", "drawio"}
	case "electrical":
		return []string{"dxf"}
	}
	return []string{}
}

// DrawingFile ملف للتنزيل.
type DrawingFile struct {
	Data        []byte
	ContentType string
	Ext         string
	Title       string
}

// ErrDrawingFormat صيغة ما تنطبق على هالرسمة.
var ErrDrawingFormat = errors.New("الصيغة غير متوفرة لهالرسمة")

// Export يطلّع الرسمة بصيغة برنامج تصميم — من المواصفة المحفوظة، فحتى الرسومات القديمة
// تاخذ آخر تحسينات المحرّك (العربي بالأوتوكاد، البلوكات، النموذج الثلاثي).
func (s *MatrixDrawingService) Export(viewer string, top bool, id, format string) (*DrawingFile, error) {
	d, err := s.open(viewer, top, id)
	if err != nil {
		return nil, err
	}
	ok := false
	for _, f := range DrawingFormats(d.Kind) {
		ok = ok || f == format
	}
	if !ok {
		return nil, ErrDrawingFormat
	}
	var row struct {
		Spec string         `db:"spec"`
		DXF  sql.NullString `db:"dxf"`
	}
	if err := s.db.Get(&row, `SELECT spec, dxf FROM "MatrixDrawing" WHERE id = $1`, id); err != nil {
		return nil, err
	}
	out := &DrawingFile{Title: d.Title, Ext: format}
	switch format {
	case "dxf":
		out.ContentType = "application/dxf"
		var doc *drawing.Doc
		switch d.Kind {
		case "floorplan":
			var spec drawing.PlanSpec
			if json.Unmarshal([]byte(row.Spec), &spec) == nil {
				doc, _ = drawing.FloorPlan(spec)
			}
		case "network":
			var spec drawing.NetSpec
			if json.Unmarshal([]byte(row.Spec), &spec) == nil {
				doc, _ = drawing.Network(spec)
			}
		case "electrical":
			var spec drawing.ElecSpec
			if json.Unmarshal([]byte(row.Spec), &spec) == nil {
				doc, _ = drawing.Electrical(spec)
			}
		}
		switch {
		case doc != nil:
			out.Data = drawing.DXFFile(doc.DXF())
		case row.DXF.Valid:
			out.Data = drawing.DXFFile(row.DXF.String) // المحفوظ وقت الرسم
		default:
			return nil, ErrDrawingFormat
		}
	case "ifc", "obj":
		var spec drawing.PlanSpec
		if err := json.Unmarshal([]byte(row.Spec), &spec); err != nil {
			return nil, err
		}
		if format == "ifc" {
			out.ContentType = "application/x-step"
			out.Data, err = drawing.FloorPlanIFC(spec)
		} else {
			out.ContentType, out.Ext = "application/zip", "zip"
			out.Data, err = drawing.FloorPlanOBJ(spec)
		}
		if err != nil {
			return nil, err
		}
	case "drawio":
		var spec drawing.NetSpec
		if err := json.Unmarshal([]byte(row.Spec), &spec); err != nil {
			return nil, err
		}
		out.ContentType = "application/vnd.jgraph.mxfile"
		if out.Data, err = drawing.NetworkDrawio(spec); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// ── أدوات ماتركس ──

func decodeInto(in map[string]any, v any) error {
	b, err := json.Marshal(in)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func drawingReply(id string, d *drawing.Doc) string {
	var b strings.Builder
	fmt.Fprintf(&b, "✅ الرسمة جاهزة (%d ورقة A3). التنزيل من البطاقة: %s.\n", len(d.Sheets), formatsAr(d.Kind))
	fmt.Fprintf(&b, "ضيف هالرمز بجوابك كما هو حتى تنعرض للموظف: [[drawing:%s]]\n", id)
	for _, l := range d.Summary {
		b.WriteString("- " + l + "\n")
	}
	if len(d.Warnings) > 0 {
		b.WriteString("⚠️ تنبيهات المحرّك (گولها للموظف وصحّح إذا تگدر):\n")
		for _, w := range d.Warnings {
			b.WriteString("- " + w + "\n")
		}
	}
	return strings.TrimSpace(b.String())
}

// formatsAr الصيغ بكلام الموظف — حتى ماتركس وكمال يگولونها صح.
func formatsAr(kind string) string {
	parts := []string{"PDF للطباعة", "SVG (إليستريتر/إنكسكيب/كورل)"}
	for _, f := range DrawingFormats(kind) {
		switch f {
		case "dxf":
			parts = append(parts, "DXF للأوتوكاد وكل برامج الكاد (طبقات، وكل جهاز بلوك بمعلوماته)")
		case "ifc":
			parts = append(parts, "IFC نموذج BIM ثلاثي للريفت والأرشيكاد والسكتشاب")
		case "obj":
			parts = append(parts, "OBJ نموذج ثلاثي للثري دي ماكس وبلندر ولومين")
		case "drawio":
			parts = append(parts, "draw.io يتعدّل (ومنه Visio)")
		}
	}
	return strings.Join(parts, "، ")
}

var (
	roomSchema = map[string]any{"type": "object", "properties": map[string]any{
		"name":   map[string]any{"type": "string", "description": "اسم الغرفة بالإنكليزي (Bedroom 1, Kitchen…)"},
		"nameAr": map[string]any{"type": "string", "description": "الاسم بالعربي"},
		"type":   map[string]any{"type": "string", "description": "bedroom · master · living · majlis · dining · kitchen · bath · wc · corridor · hall · stairs · store · laundry · garage · office · open_office · meeting · reception · lobby · waiting · server · ward · icu · or · clinic · exam · nurse · lab · pharmacy · classroom · prayer"},
		"x":      map[string]any{"type": "number", "description": "يسار الغرفة (م) من الركن الشمالي الغربي"},
		"y":      map[string]any{"type": "number", "description": "أعلى الغرفة (م) — y يزيد للجنوب"},
		"w":      map[string]any{"type": "number", "description": "العرض شرق-غرب (م)"},
		"d":      map[string]any{"type": "number", "description": "العمق شمال-جنوب (م)"},
		"area":   map[string]any{"type": "number", "description": "المساحة م² (بس إذا ما تعرف الأبعاد — يترتب تلقائياً على ممر)"},
	}, "required": []string{"name"}}
	deviceSchema = map[string]any{"type": "object", "properties": map[string]any{
		"type":  map[string]any{"type": "string", "description": "camera (بولت) · dome · ptz · fisheye · ap · data (نقطة شبكة) · rack · reader (بصمة) · smoke · tv"},
		"label": map[string]any{"type": "string", "description": "رمز قصير اختياري (CAM-01)"},
		"x":     map[string]any{"type": "number"},
		"y":     map[string]any{"type": "number"},
		"dir":   map[string]any{"type": "number", "description": "اتجاه الكاميرا بالدرجات من الشمال مع عقارب الساعة (0 فوگ، 90 يمين، 180 تحت). بلا قيمة = لمركز الغرفة"},
		"fov":   map[string]any{"type": "number", "description": "زاوية الرؤية (بولت 2.8مم≈100، 4مم≈85، 6مم≈55)"},
		"res":   map[string]any{"type": "string", "description": "2MP · 4MP · 5MP · 8MP"},
		"range": map[string]any{"type": "number", "description": "مدى (م) اختياري"},
	}, "required": []string{"type", "x", "y"}}
	netDeviceSchema = map[string]any{"type": "object", "properties": map[string]any{
		"id":        map[string]any{"type": "string", "description": "رمز فريد قصير (FW, CORE, SW-1, CAM…)"},
		"type":      map[string]any{"type": "string", "description": "isp · ont · router · firewall · core_switch · switch · poe_switch · ap · camera · dome · ptz · nvr · server · pc · laptop · printer · phone · tv · ups · controller"},
		"name":      map[string]any{"type": "string"},
		"model":     map[string]any{"type": "string", "description": "الموديل إذا معروف (من الكتالوج أو الطلب)"},
		"uplink":    map[string]any{"type": "string", "description": "id الجهاز الي مربوط بيه للأعلى (فارغ للجذر)"},
		"link":      map[string]any{"type": "string", "description": "cat6 · cat6a · fiber · wireless"},
		"speed":     map[string]any{"type": "string", "description": "1G · 2.5G · 10G"},
		"count":     map[string]any{"type": "integer", "description": "عدد الأجهزة المتشابهة (١٤ كاميرا = جهاز واحد count=14)"},
		"ports":     map[string]any{"type": "integer"},
		"poeBudget": map[string]any{"type": "number"},
		"vlan":      map[string]any{"type": "integer"},
		"ip":        map[string]any{"type": "string"},
		"location":  map[string]any{"type": "string"},
	}, "required": []string{"id", "type"}}
)

func (s *MatrixDrawingService) chatTools(userID string, top bool, perms []string) []agentTool {
	role := ""
	if top {
		role = "ADMIN"
	}
	if !CanDraw(role, perms) {
		return nil
	}
	who := Who{ID: userID, Role: role, Perms: perms}
	tools := []agentTool{
		{Name: "draw_electrical",
			Desc: "يرسم طقم مخطط كهرباء منظومة شمسية احترافي (٣ أوراق A3): مخطط الخط الواحد SLD برموز IEC (سلاسل الألواح، صندوق التجميع بالفيوزات والعوازل والـSPD، الإنفرترات، البطاريات، الوطنية/المولدة والـATS، البورد الرئيسي والفرعي، التأريض)، وجدول دوائر البورد مع توازن الفازات والشكل الأمامي، وجداول التصميم والكابلات والفحوصات والمواد. الأرقام كلها من حاسبة الكهرباء بالنظام (نفس محرك «تصميم الكهرباء»). انطي code لتصميم موجود، أو loads (الأجهزة) ويحسب الباقي. لا تخترع أرقام — إذا ناقص الأحمال اسأل.",
			Props: map[string]any{
				"code":       map[string]any{"type": "string", "description": "كود تصميم كهرباء موجود بالنظام (اختياري)"},
				"project":    map[string]any{"type": "string", "description": "وصف المشروع للوحة العنوان بلا اسم زبون (مثل: فيلا سكنية — بغداد)"},
				"title":      map[string]any{"type": "string"},
				"loads":      map[string]any{"type": "array", "items": map[string]any{"type": "object", "properties": map[string]any{"name": map[string]any{"type": "string"}, "watts": map[string]any{"type": "number"}, "qty": map[string]any{"type": "number"}, "dayHours": map[string]any{"type": "number"}, "nightHours": map[string]any{"type": "number"}, "surge": map[string]any{"type": "number", "description": "معامل الإقلاع: مكيف/مضخة≈3، إنارة=1"}}, "required": []string{"name", "watts", "qty"}}},
				"systemType": map[string]any{"type": "string", "enum": []string{"auto", "on_grid", "off_grid", "hybrid"}},
				"phases":     map[string]any{"type": "integer", "enum": []int{1, 3}},
				"gridHours":  map[string]any{"type": "number", "description": "ساعات الوطنية باليوم"},
				"generator":  map[string]any{"type": "boolean"},
				"panelW":     map[string]any{"type": "number", "description": "قدرة اللوح (واط)"},
				"overrides":  map[string]any{"type": "object", "description": "أرقام يدوية تغلب المحسوب (مثل {\"inverters.unitKW\": 10})"},
			},
			Run: func(in map[string]any, _ *nameMask) (string, error) {
				return s.drawElectrical(who, userID, in)
			}},
		{Name: "draw_floor_plan",
			Desc: "يرسم مخطط معماري احترافي A3 بالمقياس (بيت، فيلا، شركة، مستشفى، عيادة، مدرسة): جدران خارجية ٢٥ سم وداخلية ١٥ سم، أبواب بأقواس الفتح وشبابيك (تنحط تلقائياً: كل غرفة توصل للمدخل)، أثاث حسب نوع الغرفة، سلاسل أبعاد، سهم الشمال، جدول المساحات. وإذا انطيت devices يصير مخطط كاميرات وشبكة: مخاريط تغطية الكاميرات حسب كثافة البكسل (IEC 62676-4: تمييز ٢٥٠، تعرّف ١٢٥، مراقبة ٦٢٫٥ بكسل/م)، دوائر تغطية الأكسس بوينت، نقاط الداتا، الرك، ومسارات الكابل للرك بأطوالها وعدد الكراتين. الغرف مستطيلات بالأمتار: x يمين(شرق) و y تحت(جنوب) من الركن الشمالي الغربي، والغرف المتجاورة تتلاصق بالضبط (نفس الإحداثي) وما تتداخل. صمّم ترتيب منطقي (ممر أو صالة توزّع، الحمامات قرب غرف النوم، المطبخ قرب الطعام). ويطلع كمان نموذج ثلاثي: IFC للريفت والأرشيكاد والسكتشاب وOBJ للثري دي ماكس.",
			Props: map[string]any{
				"project":  map[string]any{"type": "string", "description": "وصف المشروع بلا اسم زبون"},
				"building": map[string]any{"type": "string", "enum": []string{"house", "villa", "office", "hospital", "clinic", "school", "shop", "warehouse"}},
				"floor":    map[string]any{"type": "string", "description": "مثل: Ground Floor / الطابق الأرضي"},
				"title":    map[string]any{"type": "string"},
				"titleAr":  map[string]any{"type": "string"},
				"rooms":    map[string]any{"type": "array", "items": roomSchema},
				"entrance": map[string]any{"type": "object", "description": "المدخل الرئيسي: room و wall (N/S/E/W)", "properties": map[string]any{"room": map[string]any{"type": "string"}, "wall": map[string]any{"type": "string"}, "width": map[string]any{"type": "number"}}},
				"doors":    map[string]any{"type": "array", "description": "أبواب إضافية اختيارية: between [غرفة، غرفة] أو room+wall", "items": map[string]any{"type": "object"}},
				"windows":  map[string]any{"type": "array", "description": "اختياري — بلاها تنحط تلقائياً على الجدران الخارجية", "items": map[string]any{"type": "object"}},
				"devices":  map[string]any{"type": "array", "items": deviceSchema},
				"height":   map[string]any{"type": "number", "description": "ارتفاع السقف (م) للنموذج الثلاثي IFC/OBJ — افتراضي ٣"},
			},
			Req: []string{"rooms"},
			Run: func(in map[string]any, _ *nameMask) (string, error) {
				var spec drawing.PlanSpec
				if err := decodeInto(in, &spec); err != nil {
					return "", fmt.Errorf("المواصفة مو مفهومة: %v", err)
				}
				d, err := drawing.FloorPlan(spec)
				if err != nil {
					return "", err
				}
				id, err := s.save(userID, "floorplan", d.Title+" — "+firstNonEmpty(spec.Project, spec.Building), spec, d, "")
				if err != nil {
					return "", err
				}
				return drawingReply(id, d), nil
			}},
		{Name: "draw_network",
			Desc: "يرسم مخطط شبكة احترافي (ورقتين A3): الطوبولوجيا الكاملة من الإنترنت للأجهزة بطبقات (WAN، الحماية، القلب، التوزيع، الأجهزة) بأيقونات ووصلات ملوّنة (فايبر، Cat6، لاسلكي) وسرعاتها، وعدد المنافذ وميزانية الـPoE لكل سويج؛ وورقة الرك (وحدات U بالترتيب الصحيح) وخطة VLAN وعناوين IP (يقترحها إذا ما انطيت) وجدول المواد. كل جهاز إله id و type و uplink (منو مربوط بيه)، والمتشابهة تتجمع بـcount. ينبّه إذا المنافذ أو الـPoE ما تكفي.",
			Props: map[string]any{
				"project": map[string]any{"type": "string", "description": "وصف المشروع بلا اسم زبون"},
				"title":   map[string]any{"type": "string"},
				"titleAr": map[string]any{"type": "string"},
				"devices": map[string]any{"type": "array", "items": netDeviceSchema},
				"vlans":   map[string]any{"type": "array", "items": map[string]any{"type": "object", "properties": map[string]any{"id": map[string]any{"type": "integer"}, "name": map[string]any{"type": "string"}, "subnet": map[string]any{"type": "string"}, "gateway": map[string]any{"type": "string"}, "purpose": map[string]any{"type": "string"}}}},
			},
			Req: []string{"devices"},
			Run: func(in map[string]any, _ *nameMask) (string, error) {
				var spec drawing.NetSpec
				if err := decodeInto(in, &spec); err != nil {
					return "", fmt.Errorf("المواصفة مو مفهومة: %v", err)
				}
				d, err := drawing.Network(spec)
				if err != nil {
					return "", err
				}
				id, err := s.save(userID, "network", d.Title+" — "+spec.Project, spec, d, "")
				if err != nil {
					return "", err
				}
				return drawingReply(id, d), nil
			}},
	}
	if s.img != nil && s.store != nil {
		tools = append(tools, agentTool{Name: "concept_render",
			Desc: "صورة تصورية فوتوغرافية (مو مخطط هندسي): واجهة بيت أو شركة، تصميم داخلي، لوبي مستشفى، غرفة سيرفر مرتبة، منظومة شمسية على سطح، بوستر خدمة. اكتب الوصف بالإنكليزي ومفصّل (المبنى، الطراز، المواد، الإضاءة، زاوية الكاميرا). ممنوع بالوصف: أسماء أشخاص أو زبائن، وجوه أشخاص حقيقيين، شعارات شركات ثانية. للأبعاد والكابلات والأرقام استعمل أدوات draw_* مو هاي.",
			Props: map[string]any{
				"prompt": map[string]any{"type": "string", "description": "وصف الصورة بالإنكليزي"},
				"aspect": map[string]any{"type": "string", "enum": []string{"16:9", "4:3", "1:1", "3:4", "9:16"}},
				"title":  map[string]any{"type": "string", "description": "عنوان قصير بالعربي"},
			},
			Req: []string{"prompt"},
			Run: func(in map[string]any, names *nameMask) (string, error) {
				return s.render(userID, in, names)
			}})
	}
	return tools
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

func (s *MatrixDrawingService) drawElectrical(who Who, userID string, in map[string]any) (string, error) {
	var args struct {
		Code       string                 `json:"code"`
		Project    string                 `json:"project"`
		Title      string                 `json:"title"`
		Loads      []elecdesign.Appliance `json:"loads"`
		SystemType string                 `json:"systemType"`
		Phases     int                    `json:"phases"`
		GridHours  *float64               `json:"gridHours"`
		Generator  *bool                  `json:"generator"`
		PanelW     float64                `json:"panelW"`
		Overrides  map[string]float64     `json:"overrides"`
	}
	if err := decodeInto(in, &args); err != nil {
		return "", fmt.Errorf("المواصفة مو مفهومة: %v", err)
	}
	spec := drawing.ElecSpec{Project: args.Project, Title: args.Title, Overrides: elecdesign.Overrides{}}
	if c := strings.TrimSpace(args.Code); c != "" && s.elec != nil {
		var id string
		if err := s.db.Get(&id, `SELECT id FROM "ElecDesign" WHERE upper(code) = upper($1)`, c); err != nil {
			return "", fmt.Errorf("ماكو تصميم كهرباء بالكود %s (أو مو ضمن صلاحيتك)", c)
		}
		det, err := s.elec.Get(who, id)
		if err != nil {
			return "", fmt.Errorf("ماكو تصميم كهرباء بالكود %s (أو مو ضمن صلاحيتك)", c)
		}
		spec.Inputs, spec.Overrides = det.Inputs, det.Overrides
		spec.DrawingNo = "AMU-EL-" + det.Code
		if spec.Title == "" {
			spec.Title = det.Title
		}
		if spec.Project == "" && det.ProjectName != nil {
			spec.Project = *det.ProjectName
		}
	} else {
		var inp elecdesign.Inputs
		inp.Fill()
		inp.Loads.Items = args.Loads
		if args.SystemType != "" {
			inp.Loads.SystemType = args.SystemType
		}
		if args.Phases == 1 || args.Phases == 3 {
			inp.Loads.Phases = args.Phases
		}
		if args.GridHours != nil {
			inp.Loads.GridHours = *args.GridHours
		}
		if args.Generator != nil {
			inp.Loads.Generator = *args.Generator
		}
		if args.PanelW > 0 {
			inp.PV.PanelW = args.PanelW
		}
		inp.Fill()
		spec.Inputs = inp
	}
	for k, v := range args.Overrides {
		spec.Overrides[k] = v
	}
	d, err := drawing.Electrical(spec)
	if err != nil {
		return "", err
	}
	id, err := s.save(userID, "electrical", d.Title+" — "+firstNonEmpty(spec.Project, args.Code), spec, d, "")
	if err != nil {
		return "", err
	}
	return drawingReply(id, d), nil
}

const renderStyle = "Professional architectural / engineering visualization for an Iraqi engineering company (solar, CCTV, networks, security). Photorealistic, clean composition, realistic proportions, natural lighting. No text, no captions, no watermarks, no logos, no recognizable real people. Scene: "

func (s *MatrixDrawingService) render(userID string, in map[string]any, names *nameMask) (string, error) {
	prompt, _ := in["prompt"].(string)
	prompt = strings.TrimSpace(prompt)
	if utf8.RuneCountInString(prompt) < 15 {
		return "", errors.New("الوصف قصير — اكتب وصف مفصّل بالإنكليزي")
	}
	if utf8.RuneCountInString(prompt) > 1800 {
		prompt = string([]rune(prompt)[:1800])
	}
	// 🔴 ماكو اسم موظف أو زبون يطلع للمزوّد
	if strings.Contains(prompt, "موظف#") || names.HasName(prompt) {
		return "", errors.New("الوصف بيه اسم شخص — شيل الأسماء (ممنوع تطلع أسماء الموظفين والزبائن للمزوّد) وجرّب")
	}
	aspect, _ := in["aspect"].(string)
	title, _ := in["title"].(string)
	if strings.TrimSpace(title) == "" {
		title = "صورة تصورية"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
	defer cancel()
	img, mt, modelName, err := s.img.Generate(ctx, renderStyle+prompt, aspect)
	if err != nil {
		return "", err
	}
	if len(img) > storage.MaxFileBytes {
		return "", errors.New("الصورة طلعت أكبر من ١٠ ميغا")
	}
	key := storage.NewKey("matrix-renders", mt)
	if err := s.store.Put(ctx, key, img, mt); err != nil {
		return "", err
	}
	d := &drawing.Doc{Kind: "render", Title: title, Summary: []string{"صورة تصورية (" + modelName + ") — للعرض والإلهام، مو مخطط تنفيذي بأبعاد"}}
	id, err := s.save(userID, "render", title, map[string]any{"prompt": prompt, "aspect": aspect, "model": modelName}, d, key)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("✅ الصورة جاهزة. ضيف هالرمز بجوابك كما هو حتى تنعرض: [[drawing:%s]]\n- صورة تصورية مو مخطط تنفيذي؛ للأبعاد استعمل draw_floor_plan.", id), nil
}

// DrawingMark علامة «آخر رسمة» قبل رسالة — نص حتى ما تلعب المناطق الزمنية بالمقارنة.
func (s *MatrixDrawingService) DrawingMark(emp string) string {
	var m string
	_ = s.db.Get(&m, `SELECT COALESCE(max("createdAt")::text, '-infinity') FROM "MatrixDrawing" WHERE "employeeId" = $1`, emp)
	if m == "" {
		m = "-infinity"
	}
	return m
}

// TokensSince الرسومات الي انسوّت لهالموظف بعد العلامة — حتى لو ماتركس نسى يحط رمزها بالجواب.
func (s *MatrixDrawingService) TokensSince(emp, mark string) []string {
	ids := []string{}
	_ = s.db.Select(&ids, `SELECT id FROM "MatrixDrawing" WHERE "employeeId" = $1 AND "createdAt" > $2::timestamp ORDER BY "createdAt"`, emp, mark)
	return ids
}
