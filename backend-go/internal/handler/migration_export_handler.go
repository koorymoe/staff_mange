package handler

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"time"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/errlog"
	"staffmange-api/internal/middleware"
	"staffmange-api/internal/migexport"
	"staffmange-api/internal/storage"
)

// ═══ تصدير كل البيانات CSV للنقل للنظام الجديد (دازاي 12-06) ═══
//
// عقد v2:docs/MIGRATION-CSV.md القسم ٣. للمالك وحده: المسارات بقسم owner
// (OwnerOnly → 404)، والمعالج نفسه يتأكد مرة ثانية — ملفات الرواتب ما تطلع
// لأي أحد غيره حتى لو انفتح المسار بالغلط.
// قراءة بس (لقطة وحدة)، والملف ينكتب stream على الاتصال.
type MigrationExportHandler struct {
	db  *sqlx.DB
	exp *migexport.Exporter
}

func NewMigrationExportHandler(db *sqlx.DB, store storage.Store) *MigrationExportHandler {
	return &MigrationExportHandler{db: db, exp: &migexport.Exporter{DB: db, Store: store}}
}

var migrationFileName = regexp.MustCompile(`^[0-9]{2}_[a-z_]+\.csv$`)

func (h *MigrationExportHandler) opts(r *http.Request) (migexport.Options, bool) {
	// (ل) 12-07 مراجعة: مفتاح المراجعة (X-Agent-Reader-Token) يدخل بعين المالك — بس الحزمة
	// كلها (صور الموظفين وأسماؤهم ورواتبهم) ما تروح لذكاء خارجي (العقد ٠.٧) → 404 مثل غيره.
	// والدخول المتخفي نفس الشي: التصدير بجلسة المالك نفسه بس.
	if middleware.RoleFromContext(r) != "OWNER" || middleware.IsAgentReader(r) || middleware.IsStealth(r) {
		return migexport.Options{}, false
	}
	q := r.URL.Query()
	return migexport.Options{
		Salaries: q.Get("salaries") != "0", // الافتراضي للمالك: تطلع (العقد ٢)
		Binaries: q.Get("binaries") != "0",
		ByID:     middleware.EmployeeIDFromContext(r),
	}, true
}

// longWrite التصدير الكبير ياخذ أكثر من WriteTimeout (30 ثانية) — نمدّه لهذا الطلب بس.
func longWrite(w http.ResponseWriter) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(2 * time.Hour))
}

// audit سطر بالسجل + صف بـAuditTrail (الجدول الموجود للتدقيق) — بعد ما تخلص اللقطة.
func (h *MigrationExportHandler) audit(r *http.Request, what string, after map[string]any, started time.Time, err error) {
	by := middleware.EmployeeIDFromContext(r)
	if err != nil {
		log.Printf("[migration-export] %s by=%s فشل بعد %s: %v", what, by, time.Since(started).Round(time.Millisecond), err)
		after["error"] = err.Error()
	} else {
		log.Printf("[migration-export] %s by=%s خلص بـ%s %v", what, by, time.Since(started).Round(time.Millisecond), after)
	}
	b, _ := json.Marshal(after)
	_, aerr := h.db.Exec(`INSERT INTO "AuditTrail" (entity, "entityId", action, "actorId", after) VALUES ('MigrationExport', $1, 'EXPORT', $2, $3)`,
		what, by, string(b))
	errlog.Err(aerr)
}

// GET /api/owner/migration/export.zip[?salaries=0][&binaries=0]
func (h *MigrationExportHandler) Zip(w http.ResponseWriter, r *http.Request) {
	opt, ok := h.opts(r)
	if !ok {
		WriteError(w, http.StatusNotFound, "المسار غير موجود")
		return
	}
	longWrite(w)
	started := time.Now()
	name := fmt.Sprintf("avg-export-%s.zip", started.In(time.FixedZone("+03", 3*3600)).Format("20060102-1504"))
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Cache-Control", "no-store")
	bw := bufio.NewWriterSize(w, 256<<10)
	m, err := h.exp.WriteZip(r.Context(), bw, opt)
	if err == nil {
		err = bw.Flush()
	}
	after := map[string]any{"salaries": opt.Salaries, "binaries": opt.Binaries}
	if m != nil {
		rows := 0
		for _, f := range m.Files {
			rows += f.Rows
		}
		after["files"], after["rows"], after["binaryCount"], after["missing"] = len(m.Files), rows, m.Binaries.Count, len(m.Binaries.Missing)
	}
	h.audit(r, "export.zip", after, started, err)
	// الترويسة انكتبت — الخطأ بالنص ينقطع الملف (المتصفح يبين التنزيل فشل)
}

// GET /api/owner/migration/{file}  — ملف واحد NN_entity.csv
func (h *MigrationExportHandler) File(w http.ResponseWriter, r *http.Request) {
	opt, ok := h.opts(r)
	name := r.PathValue("file")
	if !ok || !migrationFileName.MatchString(name) {
		WriteError(w, http.StatusNotFound, "المسار غير موجود")
		return
	}
	longWrite(w)
	started := time.Now()
	// نكتب لبافر أول بس للخطأ قبل أول بايت: الملف نفسه يطلع stream
	pw := &lazyHeaderWriter{w: w, name: name}
	fe, err := h.exp.WriteCSV(r.Context(), pw, name, opt)
	switch {
	case errors.Is(err, migexport.ErrUnknownFile), errors.Is(err, migexport.ErrSalaryFile):
		WriteError(w, http.StatusNotFound, "المسار غير موجود")
		return
	case err != nil && !pw.started:
		WriteError(w, http.StatusInternalServerError, "تعذر تجهيز الملف")
	}
	h.audit(r, name, map[string]any{"rows": fe.Rows, "salaries": opt.Salaries}, started, err)
}

// GET /api/owner/migration/manifest.json — معاينة الأعداد بلا ملفات
func (h *MigrationExportHandler) Manifest(w http.ResponseWriter, r *http.Request) {
	opt, ok := h.opts(r)
	if !ok {
		WriteError(w, http.StatusNotFound, "المسار غير موجود")
		return
	}
	longWrite(w)
	started := time.Now()
	m, err := h.exp.Preview(r.Context(), opt)
	// (ل) 12-07 مراجعة الأمان: المعاينة بيها مجموع الرواتب (checks.salaries_total) — تنسجل بالتدقيق مثل الحزمة
	h.audit(r, "manifest.json", map[string]any{"salaries": opt.Salaries}, started, err)
	if err != nil {
		errlog.Err(err)
		WriteError(w, http.StatusInternalServerError, "تعذر حساب الأعداد")
		return
	}
	WriteJSON(w, http.StatusOK, m)
}

// lazyHeaderWriter ترويسات التنزيل تنكتب ويا أول بايت — حتى الخطأ قبلها يطلع JSON.
type lazyHeaderWriter struct {
	w       http.ResponseWriter
	name    string
	started bool
}

func (l *lazyHeaderWriter) Write(b []byte) (int, error) {
	if !l.started {
		l.started = true
		l.w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		l.w.Header().Set("Content-Disposition", `attachment; filename="`+l.name+`"`)
		l.w.Header().Set("Cache-Control", "no-store")
	}
	return l.w.Write(b)
}
