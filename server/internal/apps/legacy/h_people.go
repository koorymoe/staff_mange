package legacy

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"github.com/lib/pq"
	"regexp"
	"strconv"
	"strings"
	"time"

	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

// NoPassword قيمة كلمة السر للحساب المنقول: مو bcrypt، فما يطابق أي كلمة — الحساب ما يدخل لحد ما المالك يعيّن
// كلمة سر بـ«تعيين كلمة سر» (٠.٢). القاعدة تطلب password_hash للموظف، فـNULL ما يصير.
const NoPassword = "!legacy-import:no-password"

// ═══ 00 فهرس الملفات ═══

func filesIndex(r *run, t *table) error {
	for _, rw := range t.Rows {
		v := rw.V
		if v["old_id"] == "" {
			continue
		}
		miss, _ := parseBool("missing", v["missing"])
		r.fileIdx[v["old_id"]] = fileEntry{OldID: v["old_id"], Folder: strings.ToLower(v["folder"]), ZipPath: v["zip_path"], Name: v["original_name"],
			SHA: strings.ToLower(v["sha256"]), OwnerTable: v["owner_table"], Missing: miss, Line: rw.Line}
	}
	return nil
}

func sniff(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}):
		return "image/jpeg"
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case len(b) >= 12 && bytes.HasPrefix(b, []byte("RIFF")) && string(b[8:12]) == "WEBP":
		return "image/webp"
	case bytes.HasPrefix(b, []byte("%PDF-")):
		return "application/pdf"
	}
	return ""
}

// fileRow يفحص الملف (موجود بالحزمة، البصمة، النوع) — الحفظ يصير لما صف يأشر عليه (بتطبيقه وغرضه).
func fileRow(r *run, c *x) (outcome, error) {
	fe := r.fileIdx[c.OldID]
	if fe.Missing {
		c.warn("E_FILE_MISSING", "missing", "الملف %s ما انلگى بالقديم وقت التصدير — الصف اللي يأشر عليه ينقبل بلاه إذا مو لازم", c.OldID)
		return outcome{Kind: "same"}, nil
	}
	if m, _ := r.mapGet("files", c.OldID); m != nil {
		return outcome{Kind: "same"}, nil
	}
	zf := r.pkg.zipFiles[zipKey(fe.ZipPath)]
	if zf == nil {
		delete(r.fileIdx, c.OldID)
		return outcome{}, rerr("E_FILE_MISSING", "zip_path", "الملف %s مو بالحزمة", fe.ZipPath)
	}
	b, err := readZip(zf)
	if err != nil {
		delete(r.fileIdx, c.OldID)
		return outcome{}, rerr("E_FILE_MISSING", "zip_path", "الملف %s ما ينقرا من الحزمة", fe.ZipPath)
	}
	if ct := sniff(b); ct == "" {
		delete(r.fileIdx, c.OldID)
		return outcome{}, rerr("E_FILE_TYPE", "content_type", "نوع الملف (%s) ما ينقبل بالجديد — حوّله JPG/PDF وارفعه", c.v("content_type"))
	}
	if len(b) > 50<<20 {
		delete(r.fileIdx, c.OldID)
		return outcome{}, rerr("E_FILE_TYPE", "size_bytes", "الملف %s أكبر من 50 ميغا", fe.ZipPath)
	}
	if h := sha(b); fe.SHA != "" && h != fe.SHA {
		delete(r.fileIdx, c.OldID)
		return outcome{}, rerr("E_FILE_HASH", "sha256", "الملف %s تخربط بالنقل (البصمة ما تطابق)", fe.ZipPath)
	}
	return outcome{Kind: "created"}, nil
}

// ═══ 01–02 الهيكل: مطابقة بس (٠.٦ ماكو هيكل مخترع) ═══

func activeVersion(r *run) (string, error) {
	var id string
	err := r.tx.QueryRowContext(r.ctx, `SELECT id FROM org_structure_versions WHERE status = 'active'`).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

func needOrg(r *run, t *table) error {
	v, err := activeVersion(r)
	if err != nil {
		return err
	}
	if v == "" {
		r.issue("block", "B_NO_ACTIVE_ORG", "", "ماكو هيكل مفعّل بالجديد — فعّل الهيكل (📐 مسودة من الهيكل الجديد) أول", 0, "")
	}
	return nil
}

func unitByCode(r *run, code string, division bool) (id, name, parent string, err error) {
	q := `SELECT u.id, u.name_ar, COALESCE(u.parent_id::text, '') FROM org_units u JOIN org_structure_versions v ON v.id = u.version_id AND v.status = 'active'
		WHERE u.code = $1 AND u.active AND u.type_code <> 'company' AND (u.type_code = 'division') = $2`
	err = r.tx.QueryRowContext(r.ctx, q, strings.ToLower(code), division).Scan(&id, &name, &parent)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", "", nil
	}
	return
}

func orgDivision(r *run, c *x) (outcome, error) {
	code := c.v("v2_unit_code")
	id, _, _, err := unitByCode(r, code, true)
	if err != nil {
		return outcome{}, err
	}
	if code == "" || id == "" {
		return outcome{}, rerr("E_ORG_UNMAPPED", "v2_unit_code", "الإدارة «%s» ما إلها مقابل بالهيكل الجديد — اكتب رمزها بعمود v2_unit_code، أو خليها والتعيينات بيها تنترك", c.v("name"))
	}
	return outcome{Kind: "matched", Table: "org_units", ID: id, Code: c.OldID, Data: map[string]any{"name": c.v("name"), "v2": code}}, nil
}

func orgUnit(r *run, c *x) (outcome, error) {
	code := c.v("v2_unit_code")
	id, _, parent, err := unitByCode(r, code, false)
	if err != nil {
		return outcome{}, err
	}
	if code == "" || id == "" {
		return outcome{}, rerr("E_ORG_UNMAPPED", "v2_unit_code", "الوحدة «%s» ما إلها مقابل بالهيكل الجديد — اكتب رمزها بعمود v2_unit_code، أو خليها والتعيينات بيها تنترك", c.v("name"))
	}
	if d := c.v("division_old_id"); d != "" {
		if m, _ := r.mapGet("org_divisions", d); m != nil && m.ID != parent {
			c.warn("W_ORG_PARENT_DIFFERS", "division_old_id", "الوحدة «%s» أبوها بالجديد غير إدارتها بالقديم (%s)", c.v("name"), d)
		}
	}
	return outcome{Kind: "matched", Table: "org_units", ID: id, Code: c.OldID, Data: map[string]any{"name": c.v("name"), "v2": code}}, nil
}

// ═══ 03 الموظفين ═══

var (
	usernameRe = regexp.MustCompile(`^[a-z0-9_.]{3,40}$`)
	emailRe    = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
)

var (
	userSepRe  = regexp.MustCompile(`[\s\-]+`)
	userBadRe  = regexp.MustCompile(`[^a-z0-9_.]`)
	userDotsRe = regexp.MustCompile(`\.{2,}`)
)

// safeUsername يطلّع اسم دخول صالح من اسم القديم: المسافة والشارحة ← نقطة، والباقي غير الصالح ينشال.
// إذا ما بقى شي (عربي مثلاً) ← emp.<أول 8 من الرقم القديم>. فارغ = ما ينصلح.
func safeUsername(u, oldID string) string {
	v := userDotsRe.ReplaceAllString(userBadRe.ReplaceAllString(userSepRe.ReplaceAllString(u, "."), ""), ".")
	v = strings.Trim(v, "._")
	if len(v) > 40 {
		v = strings.Trim(v[:40], "._")
	}
	if usernameRe.MatchString(v) {
		return v
	}
	id := strings.Trim(userBadRe.ReplaceAllString(strings.ToLower(oldID), ""), "._")
	if len(id) > 8 {
		id = id[:8]
	}
	if v = "emp." + id; len(id) > 0 && usernameRe.MatchString(v) {
		return v
	}
	return ""
}

type empIn struct {
	name, display, user, phone, email string
	active                            bool
	userFixed                         bool // اسم الدخول انصلح من القديم — ما نربط بيه، ونضمن إنه ما مكرر
	reason                            string
	suspendedAt                       *time.Time
}

func readEmployee(c *x) (empIn, error) {
	var e empIn
	e.name = httpx.CleanName(c.v("name"))
	if runeLen(e.name) < 2 {
		return e, rerr("E_REQUIRED", "name", "العمود name لازم (حرفين أو أكثر)")
	}
	e.display = e.name
	if runeLen(e.name) > 80 {
		e.display = strings.TrimSpace(cut(e.name, 80))
		c.warn("W_NAME_CUT", "name", "اسم «%s» أطول من 80 حرف — الظاهر انقص والكامل بالملف الشخصي", e.name)
	}
	if runeLen(e.name) > 120 {
		e.name = cut(e.name, 120)
	}
	e.user = strings.ToLower(strings.TrimSpace(c.v("username")))
	if !usernameRe.MatchString(e.user) {
		// (12-10 بروفة دازاي ببياناته الحقيقية: 46 من 51 موظف انرفضوا) القديم ما چان يقيّد اسم الدخول (مسافات، شارحة، عربي).
		// كلمات السر أصلاً ما تنتقل (٠.٢)، فنطلّع اسم دخول صالح منه ونگول للمالك بالتنبيه — بدل ما يترفض الموظف وكل شي وراه.
		fixed := safeUsername(e.user, c.OldID)
		if fixed == "" {
			return e, rerr("E_USERNAME", "username", "اسم الدخول «%s» ما يصلح (حروف إنگليزية صغيرة وأرقام و_ و. من 3 لـ40) — صحّحه بالملف", c.v("username"))
		}
		c.warn("W_USERNAME_CHANGED", "username", "اسم الدخول «%s» ما يصلح بالجديد — صار «%s» (يدخل بيه ويا كلمة السر الجديدة)", c.v("username"), fixed)
		e.user, e.userFixed = fixed, true
	}
	if p := c.v("phone"); p != "" {
		if n, ok := normPhone(p); ok {
			e.phone = n
		} else {
			c.warn("E_PHONE", "phone", "رقم الهاتف %s مو عراقي صحيح (لازم 07 + 9 أرقام) — انشال", p)
		}
	}
	if m := strings.ToLower(c.v("email")); m != "" {
		if emailRe.MatchString(m) {
			e.email = m
		} else {
			c.warn("W_EMAIL", "email", "الإيميل «%s» غلط — انشال", m)
		}
	}
	switch strings.ToUpper(c.v("status")) {
	case "ACTIVE":
		e.active = true
	case "INACTIVE":
	default:
		return e, rerr("E_ENUM", "status", "status: «%s» مو من القيم المقبولة (ACTIVE, INACTIVE)", c.v("status"))
	}
	var err error
	if e.suspendedAt, err = c.tsOpt("suspended_at"); err != nil {
		return e, err
	}
	if e.suspendedAt != nil {
		e.active = false
	}
	e.reason = httpx.CleanName(c.v("suspended_reason"))
	if runeLen(e.reason) < 3 {
		e.reason = "موقوف بالنظام القديم"
	}
	return e, nil
}

func employee(r *run, c *x) (outcome, error) {
	e, err := readEmployee(c)
	if err != nil {
		return outcome{}, err
	}
	data := map[string]any{}
	for _, k := range cols("old_role old_secondary_roles old_job_title old_department old_division is_leader has_driving_license monthly_leaves") {
		if v := c.v(k); v != "" {
			data[k] = v
		}
	}
	data["name"] = e.name
	if c.Existing != nil {
		if !c.Existing.Created {
			return outcome{Kind: "same", Table: "accounts", ID: c.Existing.ID, Data: data}, nil
		}
		return updateEmployee(r, c, e, data)
	}
	// قبل ما يسوي حساب: نفس الهاتف ثم نفس اسم الدخول بحسابات الموظفين ← يربط بس
	var id, nm string
	if e.phone != "" {
		r.tx.QueryRowContext(r.ctx, `SELECT id, display_name FROM accounts WHERE kind = 'staff' AND phone = $1`, e.phone).Scan(&id, &nm)
	}
	if id == "" && !e.userFixed {
		r.tx.QueryRowContext(r.ctx, `SELECT id, display_name FROM accounts WHERE kind = 'staff' AND username = $1`, e.user).Scan(&id, &nm)
	}
	if id != "" {
		c.warn("W_LINKED_EXISTING", "", "%s موجود بالجديد — انربط بحسابه (%s) وما تغيّر", e.name, nm)
		return outcome{Kind: "linked", Table: "accounts", ID: id, Data: data}, nil
	}
	var taken string
	r.tx.QueryRowContext(r.ctx, `SELECT username FROM accounts WHERE username = $1`, e.user).Scan(&taken)
	for n := 2; taken != "" && e.userFixed && n < 100; n++ { // المصلَّح ياخذ رقم إذا الاسم مأخوذ
		cand := fmt.Sprintf("%s.%d", strings.TrimRight(cut(e.user, 36), "._"), n)
		taken = ""
		r.tx.QueryRowContext(r.ctx, `SELECT username FROM accounts WHERE username = $1`, cand).Scan(&taken)
		if taken == "" {
			c.warn("W_USERNAME_CHANGED", "username", "اسم الدخول «%s» مأخوذ — صار «%s»", e.user, cand)
			e.user = cand
		}
	}
	if taken != "" {
		return outcome{}, rerr("E_USERNAME_TAKEN", "username", "اسم الدخول «%s» مأخوذ بالجديد", e.user)
	}
	created := time.Now()
	if t, err := c.tsOpt("created_at"); err != nil {
		return outcome{}, err
	} else if t != nil {
		created = *t
	}
	var deactAt, deactBy, reason any
	if !e.active {
		at := r.asOf
		if e.suspendedAt != nil {
			at = *e.suspendedAt
		}
		deactAt, deactBy, reason = at, r.by.ID, e.reason
	}
	if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO accounts (kind, username, display_name, phone, email, password_hash, is_owner, active, deactivated_at, deactivated_by, deactivation_reason, created_at)
		VALUES ('staff', $1, $2, $3, $4, $5, false, $6, $7, $8, $9, $10) RETURNING id`,
		e.user, e.display, nz(e.phone), nz(e.email), NoPassword, e.active, deactAt, deactBy, reason, created).Scan(&id); err != nil {
		return outcome{}, err
	}
	if _, err := r.tx.ExecContext(r.ctx, `INSERT INTO profiles (account_id, full_name, updated_by) VALUES ($1, $2, $3)`, id, e.name, r.by.ID); err != nil {
		return outcome{}, err
	}
	if fid, err := c.fileID("photo_file_old_id", "profile", "photo", false); err != nil {
		return outcome{}, err
	} else if fid != "" {
		if _, err := r.tx.ExecContext(r.ctx, `INSERT INTO profile_photos (account_id, file_id) VALUES ($1, $2)`, id, fid); err != nil {
			return outcome{}, err
		}
	}
	if err := employeeSchedule(r, c, id); err != nil {
		return outcome{}, err
	}
	if err := employeeContract(r, c, id); err != nil {
		return outcome{}, err
	}
	return outcome{Kind: "created", Table: "accounts", ID: id, Created: true, Data: data}, nil
}

func updateEmployee(r *run, c *x, e empIn, data map[string]any) (outcome, error) {
	id := c.Existing.ID
	if e.phone != "" {
		var other string
		r.tx.QueryRowContext(r.ctx, `SELECT display_name FROM accounts WHERE kind = 'staff' AND phone = $1 AND id::text <> $2`, e.phone, id).Scan(&other)
		if other != "" {
			return outcome{}, rerr("E_PHONE_TAKEN", "phone", "الهاتف %s لموظف ثاني بالجديد (%s)", e.phone, other)
		}
	}
	var wasActive bool
	if err := r.tx.QueryRowContext(r.ctx, `SELECT active FROM accounts WHERE id::text = $1 FOR UPDATE`, id).Scan(&wasActive); err != nil {
		return outcome{}, err
	}
	q := `UPDATE accounts SET display_name = $2, phone = $3, email = $4, updated_at = now()`
	args := []any{id, e.display, nz(e.phone), nz(e.email)}
	switch {
	case wasActive && !e.active:
		at := r.asOf
		if e.suspendedAt != nil {
			at = *e.suspendedAt
		}
		q += `, active = false, deactivated_at = $5, deactivated_by = $6, deactivation_reason = $7`
		args = append(args, at, r.by.ID, e.reason)
	case !wasActive && e.active:
		// مراجعة الأمان 12-07: إعادة النقل ما ترجّع حساب موقوف بالجديد لحاله — ممكن المالك وقفه بالجديد
		// (فصل/ترك) وبعدها تغيّر شي ثاني بصفه بالقديم فالبصمة تتغير؛ الرجوع چان يفتح الدخول ساكت إذا عنده كلمة سر.
		// المالك يرجّعه بإيده من «الموظفين والحسابات».
		c.warn("W_REACTIVATE_MANUAL", "status", "%s شغال بالقديم بس حسابه موقوف بالجديد — ما رجّعناه لحاله؛ رجّعه من «الموظفين والحسابات» إذا لازم", e.name)
		r.todo("staff_reactivate", todo{OldID: c.OldID, Text: e.name})
	}
	if _, err := r.tx.ExecContext(r.ctx, q+` WHERE id::text = $1`, args...); err != nil {
		return outcome{}, err
	}
	if _, err := r.tx.ExecContext(r.ctx, `UPDATE profiles SET full_name = $2, updated_by = $3, updated_at = now() WHERE account_id::text = $1`, id, e.name, r.by.ID); err != nil {
		return outcome{}, err
	}
	return outcome{Kind: "updated", Table: "accounts", ID: id, Data: data}, nil
}

func employeeSchedule(r *run, c *x, id string) error {
	flex, err := c.boolOpt("flexible_hours", false)
	if err != nil {
		return err
	}
	day := bdDay(r.asOf)
	const why = "جدول الدوام من النظام القديم"
	if flex {
		_, err := r.tx.ExecContext(r.ctx, `INSERT INTO attendance_schedules (account_id, kind, days, valid_from, reason, created_by) VALUES ($1, 'flexible', 127, $2, $3, $4)`, id, day, why, r.by.ID)
		return err
	}
	if c.v("shift_start") == "" && c.v("shift_end") == "" {
		c.warn("W_NO_SCHEDULE", "shift_start", "%s ماله ساعات دوام بالقديم — حط جدوله بالجديد", c.v("name"))
		return nil
	}
	st, err := parseHM("shift_start", c.v("shift_start"))
	if err != nil {
		return err
	}
	en, err := parseHM("shift_end", c.v("shift_end"))
	if err != nil {
		return err
	}
	if en == 0 {
		en = 1440
	}
	if st == en || st >= 1440 {
		return rerr("E_SHIFT_HOURS", "shift_end", "ساعة نهاية الدوام نفس ساعة البداية (%s)", c.v("shift_start"))
	}
	shift := strings.ToLower(c.v("shift"))
	if shift != "morning" && shift != "evening" {
		c.warn("W_NO_SCHEDULE", "shift", "%s ماله شفت (MORNING/EVENING) بالقديم — جدوله ما انكتب، حطه بالجديد", c.v("name"))
		return nil
	}
	_, err = r.tx.ExecContext(r.ctx, `INSERT INTO attendance_schedules (account_id, kind, shift, start_min, end_min, days, valid_from, reason, created_by)
		VALUES ($1, 'fixed', $2, $3, $4, 127, $5, $6, $7)`, id, shift, st, en, day, why, r.by.ID)
	return err
}

func employeeContract(r *run, c *x, id string) error {
	hire, err := c.dateOpt("hire_date")
	if err != nil {
		return err
	}
	if hire == nil {
		c.warn("W_NO_HIRE_DATE", "hire_date", "%s بلا تاريخ تعيين بالقديم — ماكو عقد، ضيفه من «عقود الموظفين»", c.v("name"))
		return nil
	}
	end, err := c.dateOpt("contract_end_date")
	if err != nil {
		return err
	}
	kind := "open"
	var ends any
	trainee, _ := c.boolOpt("is_trainee", false)
	if trainee && c.v("training_to") != "" {
		if d, err := parseDate("training_to", c.v("training_to")); err == nil {
			kind, ends = "probation", d
		} else {
			c.warn("W_TRAINING_DATE", "training_to", "نهاية التدريب «%s» ما تنقرا كتاريخ", c.v("training_to"))
		}
	}
	if kind == "open" && end != nil {
		kind, ends = "fixed", *end
	}
	if t, ok := ends.(time.Time); ok && t.Before(*hire) {
		c.warn("W_CONTRACT_DATES", "contract_end_date", "نهاية العقد قبل بدايته — العقد ما انكتب")
		return nil
	}
	_, err = r.tx.ExecContext(r.ctx, `INSERT INTO employment_contracts (account_id, kind, starts_on, ends_on, note, created_by) VALUES ($1, $2, $3, $4, 'من النظام القديم', $5)`,
		id, kind, *hire, ends, r.by.ID)
	return err
}

// employeesAfter «موظفين بلا كلمة سر» — كل اللي سواهم الاستيراد وللحين بلا كلمة سر.
func employeesAfter(r *run) error {
	rows, err := r.tx.QueryContext(r.ctx, `SELECT m.old_id, a.username, a.display_name FROM legacy_map m JOIN accounts a ON a.id::text = m.new_id
		WHERE m.entity = 'employees' AND m.created AND a.active AND a.password_hash = $1 ORDER BY a.display_name`, NoPassword)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var o, u, n string
		rows.Scan(&o, &u, &n)
		r.todo("staff_no_password", todo{OldID: o, Code: u, Text: n})
	}
	return rows.Err()
}

// ═══ 04 المناصب ═══

func assignment(r *run, c *x) (outcome, error) {
	acc, err := c.ref("employee_old_id", "employees")
	if err != nil {
		return outcome{}, err
	}
	div, err := c.ref("division_old_id", "org_divisions")
	if err != nil {
		return outcome{}, err
	}
	unit, err := c.ref("unit_old_id", "org_units")
	if err != nil {
		return outcome{}, err
	}
	target := div
	if unit != "" {
		target = unit
	}
	var tcode string
	if err := r.tx.QueryRowContext(r.ctx, `SELECT code FROM org_units WHERE id::text = $1`, target).Scan(&tcode); err != nil {
		return outcome{}, err
	}
	pos := strings.ToUpper(c.v("position"))
	suffix := map[bool]map[string]string{true: {"DIRECTOR": "_head", "DEPUTY": "_deputy", "MEMBER": "_member"}, false: {"DIRECTOR": "_manager", "DEPUTY": "_deputy"}}[unit != ""][pos]
	if pos != "DIRECTOR" && pos != "DEPUTY" && pos != "MEMBER" {
		return outcome{}, rerr("E_ENUM", "position", "position: «%s» مو من القيم المقبولة (DIRECTOR, DEPUTY, MEMBER)", c.v("position"))
	}
	if suffix == "" {
		return outcome{}, rerr("E_ORG_NO_POSITION", "unit_old_id", "عضو على إدارة «%s» بلا وحدة — بالجديد العضو لازم بوحدة؛ حدد الوحدة بعمود unit_old_id", tcode)
	}
	var pid, pname string
	var multi bool
	err = r.tx.QueryRowContext(r.ctx, `SELECT p.id, p.name_ar, p.allows_multiple FROM org_positions p JOIN org_structure_versions v ON v.id = p.version_id AND v.status = 'active'
		WHERE p.code = $1 AND p.active`, tcode+suffix).Scan(&pid, &pname, &multi)
	if errors.Is(err, sql.ErrNoRows) {
		return outcome{}, rerr("E_ORG_NO_POSITION", "position", "المنصب «%s» مو موجود بالهيكل المفعّل", tcode+suffix)
	}
	if err != nil {
		return outcome{}, err
	}
	acting, err := parseBool("acting", c.v("acting"))
	if err != nil {
		return outcome{}, err
	}
	start, err := parseTS("started_at", c.v("started_at"))
	if err != nil {
		return outcome{}, err
	}
	today := bdDay(r.asOf)
	// نفس الموظف ونفس المنصب ساري ← يتربط
	var same string
	r.tx.QueryRowContext(r.ctx, `SELECT id FROM org_position_assignments WHERE account_id::text = $1 AND position_id = $2 AND active AND (end_date IS NULL OR end_date >= $3) LIMIT 1`, acc, pid, today).Scan(&same)
	if same != "" {
		return outcome{Kind: "linked", Table: "org_position_assignments", ID: same}, nil
	}
	typ := "regular"
	var end any
	if acting {
		typ = "acting"
		if t, err := c.tsOpt("acting_until"); err != nil {
			return outcome{}, err
		} else if t != nil {
			end = bdDay(*t)
		}
	}
	if !multi {
		var holder string
		r.tx.QueryRowContext(r.ctx, `SELECT ac.display_name FROM org_position_assignments a JOIN accounts ac ON ac.id = a.account_id
			WHERE a.position_id = $1 AND a.active AND a.type = $2 AND a.single_holder AND (a.end_date IS NULL OR a.end_date >= $3) LIMIT 1`, pid, typ, today).Scan(&holder)
		if holder != "" {
			return outcome{}, rerr("E_POSITION_TAKEN", "position", "منصب «%s» ماسكه %s بالجديد — ما نبدّل أحد؛ أنهِ تعيينه أول إذا تريد", pname, holder)
		}
	}
	by := c.actor("created_by_old_id")
	var id string
	err = r.tx.QueryRowContext(r.ctx, `INSERT INTO org_position_assignments (account_id, position_id, type, start_date, end_date, single_holder, note, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`, acc, pid, typ, bdDay(start), end, !multi, nz(cut(c.v("note"), 500)), by).Scan(&id)
	if err != nil {
		return outcome{}, err
	}
	return outcome{Kind: "created", Table: "org_position_assignments", ID: id, Created: true, Data: map[string]any{"position": tcode + suffix}}, nil
}

// noPositionAfter «موظفين بلا منصب» (W_NO_POSITION) — الشغالين المنقولين بلا تعيين ساري.
func noPositionAfter(r *run) error {
	rows, err := r.tx.QueryContext(r.ctx, `SELECT m.old_id, a.display_name FROM legacy_map m JOIN accounts a ON a.id::text = m.new_id
		WHERE m.entity = 'employees' AND a.active AND NOT a.is_owner
		  AND NOT EXISTS (SELECT 1 FROM org_effective_assignments($1::date) ea WHERE ea.account_id = a.id) ORDER BY a.display_name`, bdDay(r.asOf))
	if err != nil {
		return err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var o, name string
		rows.Scan(&o, &name)
		r.todo("staff_no_position", todo{OldID: o, Text: name})
		n++
	}
	if n > 0 {
		r.issue("warning", "W_NO_POSITION", "", fmt.Sprintf("%d موظف بلا منصب — ينطى من صفحة الهيكل (بلا منصب ما ياخذ صلاحيات)", n), 0, "")
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	return accessCompare(r)
}

// accessCompare (طلب دازاي 12-10 «الصلاحيات تنتقل صح؟»): الصلاحيات القديمة ما تنتقل (العقد ٠.١) — تجي من المنصب.
// حتى ما يضيع أحد صلاحية جان يحتاجها، الفحص يطلّع لكل موظف: دوره بالقديم (old_role + الثانوية) ← شنو راح ياخذ بـv2
// (الأفعال الحية من منصبه بنفس المعاملة، مجمّعة بالتطبيق). صاحب دور إداري بالقديم وبـv2 ماكو ولا صلاحية = تنبيه W_ACCESS_LOST.
func accessCompare(r *run) error {
	rows, err := r.tx.QueryContext(r.ctx, `SELECT m.old_id, a.display_name, COALESCE(m.data->>'old_role', ''), COALESCE(m.data->>'old_secondary_roles', ''),
			COALESCE((SELECT string_agg(DISTINCT p.name_ar, '، ') FROM org_effective_assignments($1::date) ea JOIN org_positions p ON p.id = ea.position_id WHERE ea.account_id = a.id), ''),
			COALESCE((SELECT array_agg(DISTINCT g.action ORDER BY g.action) FROM authz_live_grants(a.id, $1::date) g), '{}')
		FROM legacy_map m JOIN accounts a ON a.id::text = m.new_id
		WHERE m.entity = 'employees' AND a.active AND NOT a.is_owner ORDER BY a.display_name`, bdDay(r.asOf))
	if err != nil {
		return err
	}
	defer rows.Close()
	lost := 0
	for rows.Next() {
		var o, name, role, second, pos string
		var acts []string
		if err := rows.Scan(&o, &name, &role, &second, &pos, pq.Array(&acts)); err != nil {
			return err
		}
		old := role
		if second != "" {
			old += " + " + second
		}
		if old == "" {
			old = "—"
		}
		apps := map[string]int{}
		order := []string{}
		for _, a := range acts {
			app := strings.SplitN(a, ".", 2)[0]
			if apps[app] == 0 {
				order = append(order, app)
			}
			apps[app]++
		}
		parts := make([]string, 0, len(order))
		for _, app := range order {
			parts = append(parts, fmt.Sprintf("%s(%d)", app, apps[app]))
		}
		now := "ولا صلاحية"
		if len(acts) > 0 {
			now = fmt.Sprintf("%d صلاحية: %s", len(acts), strings.Join(parts, " "))
		}
		if pos == "" {
			pos = "بلا منصب"
		}
		r.todo("staff_access", todo{OldID: o, Code: role, Text: fmt.Sprintf("%s — بالقديم: %s ← بـv2 (%s): %s", name, old, pos, now)})
		if len(acts) == 0 && adminRole(role+" "+second) {
			lost++
		}
	}
	if lost > 0 {
		r.issue("warning", "W_ACCESS_LOST", "", fmt.Sprintf("%d موظف جان عنده دور إداري بالقديم وبـv2 ما راح ياخذ ولا صلاحية — شوف «مقارنة الصلاحيات» وانطيه منصبه أو دوره قبل التطبيق", lost), 0, "")
	}
	return rows.Err()
}

func adminRole(s string) bool {
	s = strings.ToUpper(s)
	for _, k := range []string{"ADMIN", "MANAGER", "DIRECTOR", "DEPUTY", "SUPERVISOR", "ACCOUNTANT", "HR", "QUALITY", "LEADER"} {
		if strings.Contains(s, k) {
			return true
		}
	}
	return false
}

// ═══ 05 الرواتب 🔒 ═══

func salary(r *run, c *x) (outcome, error) {
	acc, err := c.ref("employee_old_id", "employees")
	if err != nil {
		return outcome{}, err
	}
	var name string
	r.tx.QueryRowContext(r.ctx, `SELECT display_name FROM accounts WHERE id::text = $1`, acc).Scan(&name)
	sal, err := c.moneyOpt("salary")
	if err != nil {
		return outcome{}, err
	}
	cost, err := c.moneyOpt("cost_salary")
	if err != nil {
		return outcome{}, err
	}
	if sal != nil && cost != nil && *cost > 0 && *cost != *sal {
		c.warn("W_SALARY_TWO_VALUES", "cost_salary", "راتب %s بالقديم رقمين (%d و%d) — انكتب %d، راجعه", name, *sal, *cost, *sal)
	}
	if a, err := c.moneyOpt("position_allowance"); err != nil {
		return outcome{}, err
	} else if a != nil && *a > 0 {
		if err := allowance(r, c, acc, name, *a); err != nil {
			return outcome{}, err
		}
	}
	if err := payrollProfile(r, c, acc); err != nil {
		return outcome{}, err
	}
	if sal == nil || *sal <= 0 {
		c.warn("W_NO_SALARY", "salary", "%s بلا راتب بالقديم — ما انكتب راتب", name)
		return outcome{Kind: "same"}, nil
	}
	first := bdDay(r.asOf)
	first = time.Date(first.Year(), first.Month(), 1, 0, 0, 0, 0, time.UTC)
	var curID string
	var cur int64
	err = r.tx.QueryRowContext(r.ctx, `SELECT id, amount FROM payroll_salaries WHERE account_id::text = $1 AND (valid_to IS NULL OR valid_to >= $2) ORDER BY valid_from DESC LIMIT 1`, acc, first).Scan(&curID, &cur)
	if err == nil {
		if cur != *sal {
			c.warn("W_SALARY_DIFFERS", "salary", "راتب %s بالجديد %d وبالقديم %d — صحّحه بصفحة الرواتب إذا لازم", name, cur, *sal)
		}
		return outcome{Kind: "linked", Table: "payroll_salaries", ID: curID}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return outcome{}, err
	}
	var id string
	if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO payroll_salaries (account_id, amount, valid_from, reason, created_by) VALUES ($1, $2, $3, 'الراتب من النظام القديم (avg)', $4) RETURNING id`,
		acc, *sal, first, r.by.ID).Scan(&id); err != nil {
		return outcome{}, err
	}
	return outcome{Kind: "created", Table: "payroll_salaries", ID: id, Created: true}, nil
}

// allowance علاوة المنصب 🔒 (بروفة 12-07: 675,000 بالشهر چانت تنترك): الجديد ما بي علاوة ثابتة بالمنصب، فتنكتب «إضافة» (bonus)
// لكشف شهر النقل بنفس رقم القديم، ويا تنبيه إنها شهرية — المالك يقرر مكانها الدائم (سؤال ١٠). موجودة لنفس الشهر ← ما تتكرر.
// كشف الشهر مقفول ← تنبيه بس.
func allowance(r *run, c *x, acc, name string, amount int64) error {
	month := r.firstOfMonth()
	const reason = "علاوة منصب من النظام القديم (شهرية)"
	var n int
	if err := r.tx.QueryRowContext(r.ctx, `SELECT count(*) FROM payroll_adjustments WHERE account_id::text = $1 AND month = $2 AND reason = $3 AND voided_at IS NULL`, acc, month, reason).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	if _, err := r.tx.ExecContext(r.ctx, `SAVEPOINT al`); err != nil {
		return err
	}
	if _, err := r.tx.ExecContext(r.ctx, `INSERT INTO payroll_adjustments (account_id, month, kind, amount, reason, created_by) VALUES ($1, $2, 'bonus', $3, $4, $5)`,
		acc, month, amount, reason, r.by.ID); err != nil {
		r.tx.ExecContext(r.ctx, `ROLLBACK TO SAVEPOINT al`)
		r.tx.ExecContext(r.ctx, `RELEASE SAVEPOINT al`) // ROLLBACK TO يخليه عايش
		c.warn("W_ALLOWANCE_NO_HOME", "position_allowance", "علاوة منصب %d لـ%s ما انكتبت (%s) — ضيفها إضافة شهرية من صفحة الرواتب", amount, name, dbErr(err).Error())
		return nil
	}
	r.tx.ExecContext(r.ctx, `RELEASE SAVEPOINT al`)
	c.warn("W_ALLOWANCE_MONTHLY", "position_allowance", "علاوة منصب %d لـ%s انكتبت «إضافة» بكشف %s — الجديد ما بي علاوة ثابتة؛ الأشهر الجاية تنضاف يدوياً لحد ما يتقرر مكانها", amount, name, month.Format("2006-01"))
	r.todo("allowances_monthly", todo{OldID: c.OldID, Text: fmt.Sprintf("%s · %d د.ع بالشهر", name, amount)})
	return nil
}

func payrollProfile(r *run, c *x, acc string) error {
	kind := strings.ToLower(c.v("cost_kind"))
	if kind == "" {
		return nil
	}
	if kind != "earner" && kind != "admin" && kind != "booking_admin" {
		return rerr("E_ENUM", "cost_kind", "cost_kind: «%s» مو من القيم المقبولة (EARNER, ADMIN, BOOKING_ADMIN)", c.v("cost_kind"))
	}
	var shift any
	if s := strings.ToLower(c.v("cost_shift")); s == "morning" || s == "evening" {
		shift = s
	}
	hours, days := 8.0, 26.0
	if h, err := c.numOpt("hours_per_day"); err != nil {
		return err
	} else if h != nil && *h >= 1 && *h <= 16 {
		hours = *h
	} else if h != nil {
		c.warn("W_RANGE", "hours_per_day", "ساعات اليوم %v برّا 1–16 — بقت 8 (افتراضي الجديد)", *h)
	}
	if d, err := c.numOpt("days_per_month"); err != nil {
		return err
	} else if d != nil && *d >= 1 && *d <= 31 {
		days = *d
	} else if d != nil {
		c.warn("W_RANGE", "days_per_month", "أيام الشهر %v برّا 1–31 — بقت 26 (افتراضي الجديد)", *d)
	}
	var target any
	if t, err := c.moneyOpt("daily_target"); err != nil {
		return err
	} else if t != nil && *t > 0 {
		target = *t
	}
	_, err := r.tx.ExecContext(r.ctx, `INSERT INTO payroll_profiles (account_id, kind, shift, hours_per_day, days_per_month, daily_target, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (account_id) DO UPDATE SET kind = EXCLUDED.kind, shift = EXCLUDED.shift, hours_per_day = EXCLUDED.hours_per_day,
			days_per_month = EXCLUDED.days_per_month, daily_target = EXCLUDED.daily_target, updated_by = EXCLUDED.updated_by, updated_at = now()`,
		acc, kind, shift, hours, days, target, r.by.ID)
	return err
}

// ═══ 09–10 المهارات ═══

func skill(r *run, c *x) (outcome, error) {
	name := httpx.CleanName(c.v("name"))
	if runeLen(name) < 2 || runeLen(name) > 80 {
		return outcome{}, rerr("E_TYPE", "name", "اسم المهارة «%s» لازم 2–80 حرف", name)
	}
	if c.Existing != nil {
		if c.Existing.Created {
			var cur string
			r.tx.QueryRowContext(r.ctx, `SELECT name_ar FROM settings_items WHERE id::text = $1`, c.Existing.ID).Scan(&cur)
			if cur != name {
				if _, err := r.tx.ExecContext(r.ctx, `UPDATE settings_items SET name_ar = $2, updated_by = $3, updated_at = now() WHERE id::text = $1`, c.Existing.ID, name, r.by.ID); err != nil {
					return outcome{}, err
				}
				return outcome{Kind: "updated", Table: "settings_items", ID: c.Existing.ID}, nil
			}
		}
		return outcome{Kind: "same", Table: "settings_items", ID: c.Existing.ID}, nil
	}
	var id string
	r.tx.QueryRowContext(r.ctx, `SELECT id FROM settings_items WHERE kind = 'skills' AND active AND lower(btrim(name_ar)) = lower($1)`, name).Scan(&id)
	if id != "" {
		return outcome{Kind: "linked", Table: "settings_items", ID: id}, nil
	}
	if err := r.tx.QueryRowContext(r.ctx, `INSERT INTO settings_items (kind, code, name_ar, created_by, updated_by) VALUES ('skills', $1, $2, $3, $3) RETURNING id`,
		avgCode(c.OldID), name, r.by.ID).Scan(&id); err != nil {
		return outcome{}, err
	}
	c.warn("W_CREATED_SETTING", "name", "انضافت مهارة «%s»", name)
	return outcome{Kind: "created", Table: "settings_items", ID: id, Created: true}, nil
}

func employeeSkill(r *run, c *x) (outcome, error) {
	acc, err := c.ref("employee_old_id", "employees")
	if err != nil {
		return outcome{}, err
	}
	sk, err := c.ref("skill_old_id", "skills")
	if err != nil {
		return outcome{}, err
	}
	can, err := parseBool("can_perform", c.v("can_perform"))
	if err != nil {
		return outcome{}, err
	}
	at := time.Now()
	if t, err := c.tsOpt("created_at"); err != nil {
		return outcome{}, err
	} else if t != nil {
		at = *t
	}
	var prev sql.NullBool
	r.tx.QueryRowContext(r.ctx, `SELECT can_perform FROM employee_skills WHERE account_id::text = $1 AND skill_id::text = $2`, acc, sk).Scan(&prev)
	if prev.Valid && prev.Bool == can {
		return outcome{Kind: "same", Table: "employee_skills", ID: acc + ":" + sk}, nil
	}
	if _, err := r.tx.ExecContext(r.ctx, `INSERT INTO employee_skills (account_id, skill_id, can_perform, note, set_by, set_at) VALUES ($1, $2, $3, 'من النظام القديم', $4, $5)
		ON CONFLICT (account_id, skill_id) DO UPDATE SET can_perform = EXCLUDED.can_perform, set_by = EXCLUDED.set_by, set_at = now()`, acc, sk, can, r.by.ID, at); err != nil {
		return outcome{}, err
	}
	kind := "created"
	if prev.Valid {
		kind = "updated"
	}
	return outcome{Kind: kind, Table: "employee_skills", ID: acc + ":" + sk, Created: !prev.Valid}, nil
}

func sha(b []byte) string {
	h := shaSum(b)
	return h
}

func itoa(n int) string { return strconv.Itoa(n) }

var bd = clock.Baghdad
