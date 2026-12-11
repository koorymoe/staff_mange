package repository

import (
	"database/sql"
	"errors"
	"sort"
	"staffmange-api/internal/errlog"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"staffmange-api/internal/model"
)

type EmployeeRepository struct {
	db *sqlx.DB
}

func NewEmployeeRepository(db *sqlx.DB) *EmployeeRepository {
	return &EmployeeRepository{db: db}
}

// List يرجع الموظفين النشطين فقط (يستثني المؤرشفين والمحذوفين والموقوفين) —
// هذا افتراضي لكل واجهات النظام العادية.
func (r *EmployeeRepository) List() ([]model.Employee, error) {
	employees := []model.Employee{}
	// حساب المالك (OWNER) ما يطلع بأي قائمة موظفين عادية أبداً — حساب مخفي تماماً
	if err := r.db.Select(&employees, `SELECT * FROM "Employee" WHERE status NOT IN ('ARCHIVED', 'DELETED', 'SUSPENDED') AND role != 'OWNER' ORDER BY name ASC`); err != nil {
		return nil, err
	}
	if err := r.attachSkills(employees); err != nil {
		return nil, err
	}
	return employees, nil
}

// ListArchived يرجع المؤرشفين والمحذوفين والموقوفين تلقائياً (بسبب محاولات
// اختراق) — للأدمن/المالك حصراً، لمراجعة تاريخهم أو استرجاعهم عند الحاجة.
func (r *EmployeeRepository) ListArchived() ([]model.Employee, error) {
	employees := []model.Employee{}
	if err := r.db.Select(&employees, `SELECT * FROM "Employee" WHERE status IN ('ARCHIVED', 'DELETED', 'SUSPENDED') ORDER BY name ASC`); err != nil {
		return nil, err
	}
	if err := r.attachSkills(employees); err != nil {
		return nil, err
	}
	return employees, nil
}

func (r *EmployeeRepository) FindByID(id string) (*model.Employee, error) {
	var e model.Employee
	if err := r.db.Get(&e, `SELECT * FROM "Employee" WHERE id = $1`, id); err != nil {
		return nil, err
	}
	skills, err := r.SkillsForEmployee(e.ID)
	if err != nil {
		return nil, err
	}
	e.Skills = skills
	return &e, nil
}

// StatusByID استعلام خفيف يرجع حالة الموظف بس (بدون بقية بياناته) — يستخدمه
// RequireAuth بكل طلب يتحقق الحساب لسه فعّال (مو موقوف SUSPENDED) حتى لو
// التوكن نفسه لسه صالح.
func (r *EmployeeRepository) StatusByID(id string) (string, error) {
	var status string
	err := r.db.Get(&status, `SELECT status FROM "Employee" WHERE id = $1`, id)
	return status, err
}

// StatusAndRoleByID استعلام خفيف يرجع الحالة والدور الحاليين — يستخدمه RequireAuth
// بكل طلب حتى الدور المعتمد بالفحص يكون دايماً الدور الحقيقي بقاعدة البيانات
// الآن، مو الدور القديم المخزّن جوا التوكن وقت تسجيل الدخول (ثغرة كانت موجودة:
// تنزيل موظف من ADMIN لدور عادي ما يبطل صلاحياته إلا بعد انتهاء التوكن، لغاية
// ١٢ ساعة).
func (r *EmployeeRepository) StatusAndRoleByID(id string) (status string, role string, err error) {
	row := struct {
		Status string `db:"status"`
		Role   string `db:"role"`
	}{}
	err = r.db.Get(&row, `SELECT status, role FROM "Employee" WHERE id = $1`, id)
	return row.Status, row.Role, err
}

// IsLeaderFreshByID استعلام خفيف يرجع "isLeader" الحالية من قاعدة البيانات مباشرة —
// تُستخدم بگيت (middleware) صيانة الأجهزة العامة وجرد الفريق حتى القرار المعتمد
// دايماً يكون حسب قاعدة البيانات الآن، مو أي دور/علم قديم مخزّن جوا التوكن وقت
// تسجيل الدخول (نفس منطق StatusAndRoleByID تماماً بس لعلم isLeader).
func (r *EmployeeRepository) IsLeaderFreshByID(id string) (bool, error) {
	var isLeader bool
	err := r.db.Get(&isLeader, `SELECT "isLeader" FROM "Employee" WHERE id = $1`, id)
	return isLeader, err
}

// RecordAuthzViolation تسجل محاولة وصول مرفوضة (طلب عملية الموظف مو مخوّل لها
// فعلياً حسب دوره/صلاحياته الحاليين) — بس تسجيل وعدّاد، بدون أي إيقاف تلقائي
// للحساب. الإيقاف التلقائي (قبل هذا التعديل) كان خطر حقيقي: أي خطأ بالواجهة
// أو صلاحية ناقصة بالخطأ يقفل حساب موظف شرعي بمنتصف شغله بدون تدخل بشري —
// هسه بس ينبّه الإدارة (بعد grantRolePermission threshold) وتقرر هي.
func (r *EmployeeRepository) RecordAuthzViolation(id string) (violations int, err error) {
	err = r.db.Get(&violations, `
		UPDATE "Employee" SET "authzViolations" = "authzViolations" + 1
		WHERE id = $1
		RETURNING "authzViolations"
	`, id)
	return violations, err
}

// NameByID استعلام خفيف يرجع اسم الموظف بس — يستخدمه تنبيه محاولات الوصول
// المرفوضة المتكررة حتى الإدارة تعرف مين بالضبط تحتاج تراجعه.
func (r *EmployeeRepository) NameByID(id string) (string, error) {
	var name string
	err := r.db.Get(&name, `SELECT name FROM "Employee" WHERE id = $1`, id)
	return name, err
}

// UsernameOwner اسم الموظف الي ماخذ هذا اليوزر — بلا فرق بالحروف الكبيرة والصغيرة
// والفراغات (دازاي 10-26: «ما اريد نفس اليوزر يتكرر»). exceptID = الموظف نفسه
// وكت التعديل. فاضي = اليوزر متاح.
func (r *EmployeeRepository) UsernameOwner(username, exceptID string) string {
	var name string
	errlog.Err(r.db.Get(&name, `SELECT name FROM "Employee" WHERE lower(btrim(username)) = lower(btrim($1)) AND id <> $2 LIMIT 1`, username, exceptID))
	return name
}

func (r *EmployeeRepository) FindByUsername(username string) (*model.Employee, error) {
	var e model.Employee
	err := r.db.Get(&e, `SELECT * FROM "Employee" WHERE username = $1`, username)
	if err != nil {
		// الدخول ما يتأثر بالحروف الكبيرة/الصغيرة أو فراغ زايد — بس إذا التطابق واحد بالضبط
		var rows []model.Employee
		if e2 := r.db.Select(&rows, `SELECT * FROM "Employee" WHERE lower(btrim(username)) = lower(btrim($1)) LIMIT 2`, username); e2 != nil || len(rows) != 1 {
			return nil, err
		}
		e = rows[0]
	}
	skills, err := r.SkillsForEmployee(e.ID)
	if err != nil {
		return nil, err
	}
	e.Skills = skills
	return &e, nil
}

func (r *EmployeeRepository) SetTrainee(id string, isTrainee bool) error {
	_, err := r.db.Exec(`UPDATE "Employee" SET "isTrainee" = $2 WHERE id = $1`, id, isTrainee)
	return err
}

// SetPassword يحدّث كلمة مرور موظف معيّن (هاش جاهز مسبقاً) — تغيير ذاتي من
// إعدادات الموظف نفسه.
func (r *EmployeeRepository) SetPassword(id, hashedPassword string) error {
	_, err := r.db.Exec(`UPDATE "Employee" SET password = $2 WHERE id = $1`, id, hashedPassword)
	return err
}

// SetCommandPassword باسورد مركز القيادة — منفصل عن العادي.
func (r *EmployeeRepository) SetCommandPassword(id, hashedPassword string) error {
	_, err := r.db.Exec(`
		UPDATE "Employee"
		SET "commandPassword" = $2, "commandPasswordSetAt" = now()
		WHERE id = $1`, id, hashedPassword)
	return err
}

// CommandAccount حساب عنده رمز مركز القيادة.
type CommandAccount struct {
	ID       string     `db:"id" json:"id"`
	Name     string     `db:"name" json:"name"`
	Username *string    `db:"username" json:"username"`
	SetAt    *time.Time `db:"setAt" json:"setAt"`
}

func (r *EmployeeRepository) ListCommandAccounts() ([]CommandAccount, error) {
	rows := []CommandAccount{}
	err := r.db.Select(&rows, `SELECT id, name, username, "commandPasswordSetAt" AS "setAt" FROM "Employee"
		WHERE "commandPassword" IS NOT NULL AND "commandPassword" <> '' ORDER BY name`)
	return rows, err
}

func (r *EmployeeRepository) ClearCommandPassword(id string) error {
	_, err := r.db.Exec(`UPDATE "Employee" SET "commandPassword" = NULL, "commandPasswordSetAt" = NULL WHERE id = $1`, id)
	return err
}

// SetAttendanceIcon يحدّث الأيقونة الشخصية لموظف معيّن — بعد موافقة الإداري
// على طلب تغيير الرمز.
func (r *EmployeeRepository) SetAttendanceIcon(id, icon string) error {
	_, err := r.db.Exec(`UPDATE "Employee" SET "attendanceIcon" = $2 WHERE id = $1`, id, icon)
	return err
}

func (r *EmployeeRepository) Create(e *model.Employee) error {
	_, err := r.db.NamedExec(`
		INSERT INTO "Employee" (id, name, certificate, position, phone, username, password, "jobTitle", salary, shift, "shiftStart", "shiftEnd", role, division, "secondaryRoles")
		VALUES (:id, :name, :certificate, :position, :phone, :username, :password, :jobTitle, :salary, :shift, :shiftStart, :shiftEnd, :role, :division, :secondaryRoles)
	`, e)
	return err
}

const employeeUpdateSQL = `
	UPDATE "Employee" SET
		name = :name,
		language = COALESCE(NULLIF(:language, ''), language),
		certificate = :certificate,
		"photoUrl" = :photoUrl,
		position = :position,
		phone = :phone,
		email = :email,
		status = :status,
		role = :role,
		"secondaryRoles" = :secondaryRoles,
		"onDuty" = :onDuty,
		username = :username,
		password = COALESCE(NULLIF(:password, ''), password),
		"hasDrivingLicense" = :hasDrivingLicense,
		"hasSafetyCertificate" = :hasSafetyCertificate,
		"isLeader" = :isLeader,
		"isTrainee" = :isTrainee,
		"trainingFrom" = :trainingFrom,
		"trainingTo" = :trainingTo,
		salary = :salary,
		"contractEndDate" = :contractEndDate,
		shift = :shift,
		"shiftStart" = :shiftStart,
		"shiftEnd" = :shiftEnd,
		"flexibleHours" = :flexibleHours,
		"offSystemWork" = :offSystemWork,
		"monthlyLeaves" = :monthlyLeaves,
		"jobTitle" = :jobTitle,
		"authzViolations" = :authzViolations,
		-- ملف الموارد البشرية المنقول من نظام الطاقة الشمسية
		department = :department,
		"hireDate" = :hireDate,
		"experienceYears" = :experienceYears,
		"lastReview" = :lastReview,
		"careerStatus" = :careerStatus,
		"jobLevel" = :jobLevel,
		"nextRole" = :nextRole,
		"trainingNeeds" = :trainingNeeds
	WHERE id = :id
`

func (r *EmployeeRepository) Update(e *model.Employee) error {
	_, err := r.db.NamedExec(employeeUpdateSQL, e)
	return err
}

// UpdateWithLock يقرأ الموظف بقفل صف (`FOR UPDATE`) ويعدّله بدالة `mutate`
// ويحفظه — كله بمعاملة واحدة.
//
// ⚠️⚠️ بدون القفل: `Update` أعلاه يكتب **كل أعمدة الموظف** من نسخة قُرئت
// بذاكرة العملية قبل شوي. فلمن يصير تعديلان بنفس اللحظة تقريباً — مثلاً
// رفع صورة (`photoUrl`) وحفظ حقل نصي عند فقدان التركيز (`onBlur`) —
// الاثنان يقرآن الصف قبل ما أي وحدة تكتب، وبعدين يكتب كل وحدة **الصف
// الكامل** من نسختها. الي يكتب أخيراً يمحي صمتاً أي حقل غيّره التعديل
// الآخر، لأن نسخته بالذاكرة ما تعرف عن التغيير. هذا بالضبط سبب اختفاء
// صورة موظف بعد ما تُرفع وتُحفظ وتُحدَّث الصفحة — تعديل حقل ثاني (حتى لو
// غير مرتبط بالصورة إطلاقاً) كتب فوگها بنسخة قديمة بلا صورة.
//
// القفل يخلي التعديل الثاني ينتظر لين الأول يخلص ويلتزم، فيقرا نسخة
// طرية فيها تغيير الأول — بلا فقدان صامت لأي حقل.
func (r *EmployeeRepository) UpdateWithLock(id string, mutate func(*model.Employee) error) (*model.Employee, error) {
	tx, err := r.db.Beginx()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var e model.Employee
	if err := tx.Get(&e, `SELECT * FROM "Employee" WHERE id = $1 FOR UPDATE`, id); err != nil {
		return nil, err
	}
	skills, err := r.SkillsForEmployee(e.ID)
	if err != nil {
		return nil, err
	}
	e.Skills = skills

	if err := mutate(&e); err != nil {
		return nil, err
	}

	if _, err := tx.NamedExec(employeeUpdateSQL, &e); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &e, nil
}

// Supervisors يرجّع تيم ليدرز ومدراء المشاريع النشطين المؤهلين للإشراف على تكليف الفنيين
func (r *EmployeeRepository) Supervisors() ([]model.Employee, error) {
	employees := []model.Employee{}
	err := r.db.Select(&employees, `
		SELECT * FROM "Employee"
		WHERE status = 'ACTIVE' AND (role = 'PROJECT_MANAGER' OR "isLeader" = true
			OR id IN `+model.OrgRoleEmployeesSQL("ARRAY['PROJECT_MANAGER']")+`)
		ORDER BY name ASC
	`)
	return employees, err
}

// MatchForService يرجّع الكوادر الي ينفع تنكلّف بخدمة معيّنة، مع علامة
// إذا يمتلكون مهارتها.
//
// جان بيها قيدين خربوا التنسيق:
//
//	١. `"onDuty" = true` — يعني الموظف ما يظهر إلا إذا مسجّل حضور بهاي
//	   اللحظة. والمنسّق يوزّع حجوزات باچر وبعده، فيفتح الحجز ويلكه
//	   «لا يوجد موظف متاح» لمجرد إن الفني ما سجّل دوام هسه.
//
//	٢. `role = 'TECHNICIAN'` — يشيل المهندسين وأي كادر ثاني يمتلك مهارة
//	   الخدمة فعلاً. والمهارة هي المقياس الصح مو المسمّى الوظيفي.
//
//	٣. **والليدر ما جان معرّفاً أصلاً** — «اكو موظفين مسويهم ليدرية بس
//	   ميطلعون لإداري الكوادر من يريد يحددهم لحجز معين». الليدر الي دوره
//	   مو من الثلاثة (مدير مشاريع، مبيعات، مدير خدمة…) وما عنده مهارة
//	   مسجّلة لنفس الخدمة **ما جان يطلع أبداً** — ولهذا بعضهم يطلع
//	   وبعضهم لا، حسب دوره ومهاراته.
//
//	   والليدر يتكلّف بحكم كونه ليدراً، مو بحكم مهارة بخدمة بعينها —
//	   شغله يقود الكادر مو ينفّذ بإيده بالضرورة.
//
// هسه: الفنيين والمهندسين، **والليدرية**، وأي موظف عنده مهارة هاي
// الخدمة مهما جان دوره. والي عنده المهارة يطلع أول، وبعده الباقي.
func (r *EmployeeRepository) MatchForService(serviceID string) ([]model.Employee, error) {
	employees := []model.Employee{}
	if err := r.db.Select(&employees, `
		SELECT e.* FROM "Employee" e
		WHERE e.status = 'ACTIVE'
		  AND (
		    e.role IN ('TECHNICIAN', 'TECHNICAL', 'ENGINEER')
		    OR e."isLeader" = true
		    OR EXISTS (
		      SELECT 1 FROM "EmployeeSkill" es
		      JOIN "Skill" sk ON sk.id = es."skillId"
		      WHERE es."employeeId" = e.id AND es."canPerform" = true AND sk."serviceId" = $1
		    )
		  )
		ORDER BY e.name ASC
	`, serviceID); err != nil {
		return nil, err
	}
	if err := r.attachSkills(employees); err != nil {
		return nil, err
	}
	for i := range employees {
		hasSkill := false
		for _, s := range employees[i].Skills {
			if s.CanPerform && s.Skill != nil && s.Skill.ServiceID == serviceID {
				hasSkill = true
				break
			}
		}
		employees[i].HasRequiredSkill = &hasSkill
	}
	// الي عنده المهارة أول — المنسّق يشوف المناسب كدامه بدل ما يدوّر
	sort.SliceStable(employees, func(a, b int) bool {
		return employees[a].HasRequiredSkill != nil && *employees[a].HasRequiredSkill &&
			(employees[b].HasRequiredSkill == nil || !*employees[b].HasRequiredSkill)
	})
	return employees, nil
}

// attachSkills يعبّي مهارات كل الموظفين سوه باستعلامين، مهما جان عددهم.
//
// SkillsForEmployee تسوي استعلام للمهارات + استعلام لكل مهارة حتى تجيب
// تفاصيلها. نداؤها بحلقة على الموظفين معناها استعلام لكل موظف على الأقل،
// وقائمة الموظفين تنطلب بشاشات كثيرة (التنسيق، التعيين، الإحصاءات) —
// فالتأخير ينضرب بعدد الشاشات.
func (r *EmployeeRepository) attachSkills(employees []model.Employee) error {
	if len(employees) == 0 {
		return nil
	}
	ids := make([]string, 0, len(employees))
	for i := range employees {
		employees[i].Skills = []model.EmployeeSkillDetail{}
		ids = append(ids, employees[i].ID)
	}

	// المهارة وتفاصيلها بضربة وحدة (JOIN) بدل استعلام لكل مهارة
	type row struct {
		model.EmployeeSkillDetail `db:",inline"`
		SkillID2                  *string    `db:"s_id"`
		SkillName                 *string    `db:"s_name"`
		SkillServiceID            *string    `db:"s_serviceId"`
		SkillCreatedAt            *time.Time `db:"s_createdAt"`
	}
	rows := []row{}
	if err := r.db.Select(&rows, `
		SELECT es.*, s.id AS "s_id", s.name AS "s_name", s."serviceId" AS "s_serviceId", s."createdAt" AS "s_createdAt"
		FROM "EmployeeSkill" es
		LEFT JOIN "Skill" s ON s.id = es."skillId"
		WHERE es."employeeId" = ANY($1)`, pq.Array(ids)); err != nil {
		return err
	}

	byEmployee := map[string][]model.EmployeeSkillDetail{}
	for _, rw := range rows {
		d := rw.EmployeeSkillDetail
		if rw.SkillID2 != nil {
			d.Skill = &model.Skill{ID: *rw.SkillID2}
			if rw.SkillName != nil {
				d.Skill.Name = *rw.SkillName
			}
			if rw.SkillServiceID != nil {
				d.Skill.ServiceID = *rw.SkillServiceID
			}
			if rw.SkillCreatedAt != nil {
				d.Skill.CreatedAt = *rw.SkillCreatedAt
			}
		}
		byEmployee[d.EmployeeID] = append(byEmployee[d.EmployeeID], d)
	}
	for i := range employees {
		if list := byEmployee[employees[i].ID]; list != nil {
			employees[i].Skills = list
		}
	}
	return nil
}

// SkillsForEmployee يجلب كل مهارات موظف مع تفاصيل المهارة والخدمة المرتبطة بيها
func (r *EmployeeRepository) SkillsForEmployee(employeeID string) ([]model.EmployeeSkillDetail, error) {
	skills := []model.EmployeeSkillDetail{}
	if err := r.db.Select(&skills, `SELECT * FROM "EmployeeSkill" WHERE "employeeId" = $1`, employeeID); err != nil {
		return nil, err
	}
	for i := range skills {
		var skill model.Skill
		if err := r.db.Get(&skill, `SELECT * FROM "Skill" WHERE id = $1`, skills[i].SkillID); err == nil {
			skills[i].Skill = &skill
		}
	}
	return skills, nil
}

// CountDistinctServicesKnown يرجّع عدد الخدمات المميزة الي الموظف يعرف عليها
// مهارة واحدة على الأقل (canPerform = true) — يُستخدم بصفحة إحصائيات الموظفين
// الشهرية بدل تكرار نقاط الكي بي اي (موجودة أصلاً بصفحة التقديرات).
func (r *EmployeeRepository) CountDistinctServicesKnown(employeeID string) (int, error) {
	var count int
	err := r.db.Get(&count, `
		SELECT COUNT(DISTINCT sk."serviceId") FROM "EmployeeSkill" es
		JOIN "Skill" sk ON sk.id = es."skillId"
		WHERE es."employeeId" = $1 AND es."canPerform" = true
	`, employeeID)
	return count, err
}

// SkillDivisions يرجّع "division" الخدمة (Service) المالكة لكل مهارة من قائمة
// معرّفات المهارات المعطاة — يستخدمها EmployeeService.SetSkills حتى يتأكد إن
// كل مهارة يراد إسنادها تنتمي لنفس شعبة الموظف (ENGINEERING/DECOR) قبل الحفظ.
func (r *EmployeeRepository) SkillDivisions(skillIDs []string) (map[string]string, error) {
	result := make(map[string]string, len(skillIDs))
	if len(skillIDs) == 0 {
		return result, nil
	}
	rows := []struct {
		ID       string `db:"id"`
		Division string `db:"division"`
	}{}
	query, args, err := sqlx.In(`
		SELECT sk.id AS id, sv.division AS division
		FROM "Skill" sk JOIN "Service" sv ON sv.id = sk."serviceId"
		WHERE sk.id IN (?)
	`, skillIDs)
	if err != nil {
		return nil, err
	}
	query = r.db.Rebind(query)
	if err := r.db.Select(&rows, query, args...); err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.ID] = row.Division
	}
	return result, nil
}

// SetSkills يستبدل مهارات الموظف بالكامل (حذف القديم وإدخال الجديد بنفس المعاملة)
func (r *EmployeeRepository) SetSkills(employeeID string, skills []model.EmployeeSkillInput) error {
	tx, err := r.db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM "EmployeeSkill" WHERE "employeeId" = $1`, employeeID); err != nil {
		return err
	}
	for _, s := range skills {
		if _, err := tx.Exec(`
			INSERT INTO "EmployeeSkill" (id, "employeeId", "skillId", "canPerform")
			VALUES (gen_random_uuid()::text, $1, $2, $3)
		`, employeeID, s.SkillID, s.CanPerform); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// LinkHistoricalRecords يربط سجلات تاريخية (حجوزات/شكاوى مستوردة من نظام قديم بس
// بالاسم النصي، بدون حساب فعلي وقتها) بحساب موظف حالي بنفس الاسم — يستخدمها الأدمن
// يدوياً لما موظف قديم يرجع ويصير له حساب جديد بنفس اسمه بالضبط.
func (r *EmployeeRepository) LinkHistoricalRecords(employeeID, employeeName string) (bookingsLinked int, complaintsLinked int, err error) {
	res, err := r.db.Exec(`
		UPDATE "Booking" SET "confirmedByEmployeeId" = $1
		WHERE "confirmedByName" = $2 AND "confirmedByEmployeeId" IS NULL
	`, employeeID, employeeName)
	if err != nil {
		return 0, 0, err
	}
	if n, e := res.RowsAffected(); e == nil {
		bookingsLinked = int(n)
	}

	res, err = r.db.Exec(`
		UPDATE "Complaint" SET "relatedEmployeeId" = $1
		WHERE "relatedEmployeeName" = $2 AND "relatedEmployeeId" IS NULL
	`, employeeID, employeeName)
	if err != nil {
		return bookingsLinked, 0, err
	}
	if n, e := res.RowsAffected(); e == nil {
		complaintsLinked = int(n)
	}

	return bookingsLinked, complaintsLinked, nil
}

// SetSuspended يوقف حساب (ARCHIVED + السبب) أو يرجّعه ACTIVE — بلا حذف.
func (r *EmployeeRepository) SetSuspended(id string, suspend bool, reason, byID string) error {
	var res sql.Result
	var err error
	if suspend {
		res, err = r.db.Exec(`UPDATE "Employee" SET status = 'ARCHIVED', "onDuty" = false, "suspendedReason" = $2, "suspendedAt" = now(), "suspendedById" = $3
			WHERE id = $1 AND status = 'ACTIVE' AND role::text NOT IN ('ADMIN','OWNER')`, id, reason, byID)
	} else {
		res, err = r.db.Exec(`UPDATE "Employee" SET status = 'ACTIVE', "suspendedReason" = NULL, "suspendedAt" = NULL, "suspendedById" = NULL
			WHERE id = $1 AND status::text IN ('ARCHIVED','SUSPENDED','INACTIVE')`, id)
	}
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if suspend {
			return errors.New("الحساب موقوف أصلاً أو ما ينوقف")
		}
		return errors.New("الحساب غير موقوف")
	}
	return nil
}

type SuspendedEmployee struct {
	ID          string         `db:"id" json:"id"`
	Name        string         `db:"name" json:"name"`
	Role        string         `db:"role" json:"role"`
	Status      string         `db:"status" json:"status"`
	Reason      sql.NullString `db:"reason" json:"-"`
	ReasonText  string         `db:"-" json:"reason"`
	SuspendedAt sql.NullTime   `db:"suspendedAt" json:"-"`
	At          *string        `db:"-" json:"suspendedAt"`
	ByName      sql.NullString `db:"byName" json:"-"`
	By          string         `db:"-" json:"suspendedBy"`
}

func (r *EmployeeRepository) ListSuspended() ([]SuspendedEmployee, error) {
	rows := []SuspendedEmployee{}
	err := r.db.Select(&rows, `SELECT e.id, e.name, e.role::text AS role, e.status::text AS status, e."suspendedReason" AS reason, e."suspendedAt", b.name AS "byName"
		FROM "Employee" e LEFT JOIN "Employee" b ON b.id = e."suspendedById"
		WHERE e.status::text IN ('ARCHIVED','SUSPENDED','INACTIVE') AND e.role::text <> 'OWNER'
		ORDER BY e."suspendedAt" DESC NULLS LAST, e.name`)
	for i := range rows {
		rows[i].ReasonText = rows[i].Reason.String
		rows[i].By = rows[i].ByName.String
		if rows[i].SuspendedAt.Valid {
			s := rows[i].SuspendedAt.Time.Format("2006-01-02")
			rows[i].At = &s
		}
	}
	return rows, err
}

type ScheduleRow struct {
	ID         string         `db:"id" json:"id"`
	Name       string         `db:"name" json:"name"`
	Role       string         `db:"role" json:"role"`
	IsLeader   bool           `db:"isLeader" json:"isLeader"`
	Flexible   bool           `db:"flexibleHours" json:"flexibleHours"`
	OffSystem  bool           `db:"offSystemWork" json:"offSystemWork"`
	AIOnly     bool           `db:"aiOnlyRating" json:"aiOnlyRating"`
	Shift      sql.NullString `db:"shift" json:"-"`
	ShiftStart sql.NullString `db:"shiftStart" json:"-"`
	ShiftEnd   sql.NullString `db:"shiftEnd" json:"-"`
	CheckIn    sql.NullTime   `db:"checkIn" json:"-"`
	CheckOut   sql.NullTime   `db:"checkOut" json:"-"`
	// JSON
	ShiftV string  `db:"-" json:"shift"`
	StartV string  `db:"-" json:"shiftStart"`
	EndV   string  `db:"-" json:"shiftEnd"`
	InV    *string `db:"-" json:"checkIn"`
	OutV   *string `db:"-" json:"checkOut"`
}

// SetAIOnlyRating (دازاي 11-16) تقييم الموظف من ماتركس بس. false = ماكو موظف بهالرقم.
func (r *EmployeeRepository) SetAIOnlyRating(id string, on bool) (bool, error) {
	res, err := r.db.Exec(`UPDATE "Employee" SET "aiOnlyRating" = $2 WHERE id = $1 AND role::text NOT IN ('ADMIN', 'OWNER')`, id, on)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// WorkSchedule جدول كل الفعّالين + أول حضور وآخر انصراف اليوم.
func (r *EmployeeRepository) WorkSchedule() ([]ScheduleRow, error) {
	rows := []ScheduleRow{}
	err := r.db.Select(&rows, `SELECT e.id, e.name, e.role::text AS role, e."isLeader", e."flexibleHours", e."offSystemWork", e."aiOnlyRating", e.shift::text AS shift, e."shiftStart", e."shiftEnd",
		(SELECT MIN("checkIn") FROM "Attendance" a WHERE a."employeeId" = e.id AND baghdad_date(a."checkIn") = baghdad_today()) AS "checkIn",
		(SELECT MAX("checkOut") FROM "Attendance" a WHERE a."employeeId" = e.id AND baghdad_date(a."checkIn") = baghdad_today()) AS "checkOut"
		FROM "Employee" e WHERE e.status = 'ACTIVE' AND e.role::text <> 'OWNER' ORDER BY e.role, e.name`)
	for i := range rows {
		x := &rows[i]
		x.ShiftV, x.StartV, x.EndV = x.Shift.String, x.ShiftStart.String, x.ShiftEnd.String
		if x.CheckIn.Valid {
			s := x.CheckIn.Time.UTC().Format("2006-01-02T15:04:05Z")
			x.InV = &s
		}
		if x.CheckOut.Valid {
			s := x.CheckOut.Time.UTC().Format("2006-01-02T15:04:05Z")
			x.OutV = &s
		}
	}
	return rows, err
}

// HandoverCandidates التقنيين ومسؤولي الخدمات الفعّالين — لترحيل الحجز (0326).
func (r *EmployeeRepository) HandoverCandidates() ([]model.EmployeeBrief, error) {
	rows := []model.EmployeeBrief{}
	err := r.db.Select(&rows, `SELECT id, name, CASE WHEN role = 'TECHNICAL' THEN 'تقني' ELSE 'مسؤول خدمة' END AS position
		FROM "Employee" e WHERE status = 'ACTIVE' AND (role IN ('TECHNICAL', 'SERVICE_MANAGER')
		  OR EXISTS (SELECT 1 FROM "ServiceManager" sm WHERE sm."employeeId" = e.id)) ORDER BY position DESC, name`)
	return rows, err
}

// IsHandoverTarget تقني أو مسؤول خدمة (بدوره أو مسجّل بجدول مسؤولي الخدمات).
func (r *EmployeeRepository) IsHandoverTarget(id string) bool {
	var ok bool
	errlog.Err(r.db.Get(&ok, `SELECT EXISTS (SELECT 1 FROM "Employee" e WHERE e.id = $1 AND e.status = 'ACTIVE'
		AND (e.role IN ('TECHNICAL', 'SERVICE_MANAGER') OR EXISTS (SELECT 1 FROM "ServiceManager" sm WHERE sm."employeeId" = e.id)))`, id))
	return ok
}

// DB القاعدة نفسها — لاستعلامات صغيرة بالمعالج (نطاق الأدوار).
func (r *EmployeeRepository) DB() *sqlx.DB { return r.db }

// HasOrgRole هل للموظف دور فعلي من منصبه بالهيكل ضمن roles؟ (دازاي 11-01)
func (r *EmployeeRepository) HasOrgRole(employeeID string, roles ...string) bool {
	return HasOrgRole(r.db, employeeID, roles...)
}

// GrantMeMenuDefaults (دازاي 12-11) يمنح موظفاً جديداً بنود «أنا» الافتراضية لدوره (model.MeMenuDefaults)،
// حتى يرى قائمته مثل زملائه من أول دخول. المالك يغيّرها بعدها من شاشة الصلاحيات.
func (r *EmployeeRepository) GrantMeMenuDefaults(employeeID, role string) error {
	names := model.MeMenuDefaults(role)
	if len(names) == 0 {
		return nil
	}
	_, err := r.db.Exec(`
		INSERT INTO "EmployeePermission" (id, "employeeId", "permissionId")
		SELECT gen_random_uuid()::text, $1, p.id FROM "Permission" p
		WHERE p.name = ANY($2)
		  AND NOT EXISTS (SELECT 1 FROM "EmployeePermission" x WHERE x."employeeId" = $1 AND x."permissionId" = p.id)`,
		employeeID, pq.Array(names))
	return err
}
