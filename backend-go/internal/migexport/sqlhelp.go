package migexport

import (
	"fmt"
	"strings"
)

// ═══ قطع SQL مشتركة بين الملفات ═══
//
// كل الاستعلامات تشتغل داخل معاملة وحدة REPEATABLE READ READ ONLY وبيها
// `SET LOCAL TIME ZONE 'UTC'`: أعمدة القديم `timestamp without time zone`
// مخزونة بالتوقيت العالمي (schema_baghdad_date.go)، فالتحويل الضمني لـ
// timestamptz يعاملها UTC صح، والمقارنة ويا لحظة اللقطة تصير مضبوطة.
//
// العلامات {AS_OF} و{TODAY}… تنبدل بقيم اللقطة (expand) — قيم نولّدها
// إحنا (أوقات وأرقام)، مو مدخلات مستخدم.

// bd يوم بغداد لوقت (بلا فرق نوعه).
func bd(x string) string {
	return fmt.Sprintf(`((%s)::timestamptz AT TIME ZONE 'Asia/Baghdad')::date`, x)
}

// np توحيد الهاتف بالـSQL — نفس خطوات العقد ٥.١ (١–٣) حتى المصدّر يطابق
// الزبون بالهاتف مثل ما يطابقه المستورد.
func np(x string) string {
	d := fmt.Sprintf(`regexp_replace(translate(COALESCE(%s, ''), '٠١٢٣٤٥٦٧٨٩۰۱۲۳۴۵۶۷۸۹', '01234567890123456789'), '[^0-9]', '', 'g')`, x)
	return fmt.Sprintf(`(SELECT CASE WHEN d ~ '^00964' THEN '0' || substr(d, 6)
		WHEN d ~ '^964' AND length(d) = 13 THEN '0' || substr(d, 4)
		WHEN d ~ '^7' AND length(d) = 10 THEN '0' || d ELSE d END FROM (SELECT %s AS d) z)`, d)
}

// nz نص فاضي = NULL (العقد ١: الفارغ = NULL).
func nz(x string) string { return fmt.Sprintf(`NULLIF(btrim(%s), '')`, x) }

// fileRef معرّف الملف (`<Table>:<id>[:<col>]`) إذا العمود بيه قيمة.
func fileRef(col, prefix string) string {
	return fmt.Sprintf(`CASE WHEN NULLIF(btrim(%s), '') IS NOT NULL THEN %s END`, col, prefix)
}

// scope من شرط.
func scope(live string) string {
	return fmt.Sprintf(`CASE WHEN %s THEN 'live' ELSE 'history' END`, live)
}

// orgWords كلمات تدل إن الزبون جهة مو شخص (العقد ٦ ملف 15، 12-07 بروفة النقل):
// القديم ما بيه نوع للزبون، والجديد يرفض اسم الشخص اللي مو رباعي — فـ«مطعم
// الضيافة» چان ينرفض E_NAME_4 ويسحب وياه حجوزاته. الكلمة تنقارن بعد شيل «ال»
// وتوحيد أ/إ/آ←ا وى←ي وه←ة بالآخر (فـ«كافيه» تنكتب «كافية»). ⚠️ كلمات تصير اسم شخص ما تنحط هنا
// (جامع، روضة، نادي، فرع…): الاقتراح لازم ما يغلط على الأشخاص.
var orgWords = []string{
	"شركة", "شركات", "مؤسسة", "مجموعة", "وكالة", "مكتب", "مكتبة", "مركز", "مجمع",
	"مدرسة", "ثانوية", "اعدادية", "متوسطة", "ابتدائية", "جامعة", "كلية", "معهد", "اكاديمية",
	"مطعم", "مطاعم", "كافية", "مقهي", "فندق", "صيدلية", "مختبر", "مختبرات", "مستشفي", "مستوصف", "عيادة",
	"معرض", "محل", "محلات", "اسواق", "سوق", "ماركت", "سوبرماركت", "هايبرماركت", "مول", "مخبز", "افران",
	"معمل", "مصنع", "مصرف", "بنك", "وزارة", "مديرية", "دائرة", "منظمة", "جمعية", "نقابة", "سفارة", "قنصلية",
	"مسجد", "حسينية", "كنيسة", "قاعة", "عمارة", "بناية", "مخزن", "مستودع", "ورشة", "كراج", "مولدة", "مزرعة",
	"صالون", "استوديو", "محطة",
}

// orgName شرط SQL: الاسم بيه كلمة من orgWords.
func orgName(x string) string {
	q := make([]string, len(orgWords))
	for i, w := range orgWords {
		q[i] = "'" + w + "'" // ثابتة بالكود — مو مدخلات
	}
	return fmt.Sprintf(`EXISTS (SELECT 1 FROM regexp_split_to_table(btrim(COALESCE(%s, '')), '\s+') w
		WHERE regexp_replace(regexp_replace(translate(w, 'أإآى', 'اااي'), '^ال', ''), 'ه$', 'ة') IN (%s))`, x, strings.Join(q, ", "))
}

// ── شروط «الحي» (القسم ٦) ──

func creditLive(c string) string {
	return fmt.Sprintf(`(%[1]s."settledAt" IS NULL AND %[1]s.amount - COALESCE((SELECT sum(cp.amount) FROM "CreditPayment" cp WHERE cp."creditId" = %[1]s.id), 0) > 0)`, c)
}

func projectLive(p string) string {
	return fmt.Sprintf(`(%s.stage NOT IN ('✅ مكتمل', '❌ مرفوض'))`, p)
}

// bookingLive ملف 40. WAITING (بانتظار الزبون) وPARTIAL (انجز جزء) شغل مفتوح فيحسبن
// live، وstatus_old يطلع بحالتهن الحقيقية — العقد ٦.٤٠أ يگول شلون يدخلن (12-07).
func bookingLive(b string) string {
	return strings.NewReplacer("B.", b+".").Replace(`(B."archivedAt" IS NULL AND B."cancelledAt" IS NULL AND B."settledLegacyAt" IS NULL AND (
		B.status::text IN ('PENDING', 'WAITING', 'CONFIRMED', 'IN_PROGRESS', 'PARTIAL')
		OR (B.status::text = 'COMPLETED' AND B."completedAt" >= {DONE_CUTOFF}
			AND NOT EXISTS (SELECT 1 FROM "LeaderInvoice" lix WHERE lix."bookingId" = B.id AND lix.status = 'APPROVED'))
		OR EXISTS (SELECT 1 FROM "CreditSale" cx WHERE cx."bookingId" = B.id AND cx.kind = 'BOOKING' AND ` + creditLive("cx") + `)
		OR EXISTS (SELECT 1 FROM "Project" px WHERE px."bookingId" = B.id AND ` + projectLive("px") + `)
		OR EXISTS (SELECT 1 FROM "Complaint" kx WHERE kx."bookingId" = B.id AND kx.status::text IN ('NEW', 'IN_PROGRESS'))
	))`)
}

// bookingScopeOf scope حجز من معرّفه (للملفات 41–45 «نفس scope حجزه»).
func bookingScopeOf(idExpr string) string {
	return fmt.Sprintf(`COALESCE((SELECT %s FROM "Booking" bs WHERE bs.id = %s), 'history')`, scope(bookingLive("bs")), idExpr)
}

func quotationLive(q string) string {
	return fmt.Sprintf(`((%[1]s.status::text IN ('NEW', 'SENT') AND (%[1]s."validUntil" IS NULL OR %[1]s."validUntil" >= {TODAY}))
		OR EXISTS (SELECT 1 FROM "Project" pq WHERE pq.id = %[1]s."projectId" AND %[2]s))`, q, projectLive("pq"))
}

// customerByPhone أقدم زبون بنفس الهاتف بعد التوحيد.
func customerByPhone(phoneExpr string) string {
	return fmt.Sprintf(`(SELECT cu.id FROM "Customer" cu WHERE %s = %s AND %s <> '' ORDER BY cu."createdAt", cu.id LIMIT 1)`,
		np(`cu.phone`), np(phoneExpr), np(phoneExpr))
}

// toolGroupsCTE الملف 21: اتحاد أنواع العُدد بالاسم بعد التنظيف. الأولوية
// لـOnDemandTool حتى طلبات العهدة (23) تأشر على نفس الصف.
// (توسعة) أسماء العدة الشخصية اللي ماكو إلها نوع بالقوالب تنضاف كصف رابع
// حتى ملف 22 ما يأشر على شي مو موجود.
const toolGroupsCTE = `tsrc AS (
		SELECT 'OnDemandTool:' || id AS oid, name, 1 AS pr, "createdAt" AS ca, id AS rid FROM "OnDemandTool"
		UNION ALL SELECT 'PersonalToolTemplateItem:' || id, name, 2, "createdAt", id FROM "PersonalToolTemplateItem"
		UNION ALL SELECT 'TeamInventoryToolCatalog:' || id, name, 3, "createdAt", id FROM "TeamInventoryToolCatalog"
	), tnorm AS (
		SELECT *, lower(regexp_replace(btrim(name), '\s+', ' ', 'g')) AS k FROM tsrc
	), tpers AS (
		SELECT DISTINCT ON (k) 'PersonalToolName:' || md5(k) AS oid, name, 4 AS pr, ca, NULL::text AS rid, k
		FROM (SELECT name, "createdAt" AS ca, lower(regexp_replace(btrim(name), '\s+', ' ', 'g')) AS k FROM "PersonalTool") p
		WHERE k <> '' AND NOT EXISTS (SELECT 1 FROM tnorm WHERE tnorm.k = p.k)
		ORDER BY k, ca
	), tall AS (
		SELECT oid, name, pr, ca, rid, k FROM tnorm WHERE k <> ''
		UNION ALL SELECT oid, name, pr, ca, rid, k FROM tpers
	), tgroup AS (
		SELECT k, (array_agg(oid ORDER BY pr, ca, oid))[1] AS primary_oid,
			(array_agg(name ORDER BY pr, ca, oid))[1] AS name
		FROM tall GROUP BY k
	)`
