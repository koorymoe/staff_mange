package repository

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"staffmange-api/internal/errlog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"staffmange-api/internal/model"
)

type BookingRepository struct {
	db *sqlx.DB
}

func NewBookingRepository(db *sqlx.DB) *BookingRepository {
	return &BookingRepository{db: db}
}

// List يرجّع الحجوزات العاملة. المؤرشفة (المحذوفة) مستثناة دائماً —
// تنجاب بـ ListArchived لوحدها.
func (r *BookingRepository) List(status, customerID, date string, limit int) ([]model.Booking, error) {
	// ⚠️ المطلوب حذفه ينستثنى من هنا هم — مو من شاشة «الحجوزات» وحدها.
	// هاي الدالة تخدم التنسيق والبحث وغيرهن، وبدون الشرط الحجز يختفي
	// من مكان ويضل ظاهراً بمكان ثاني (وهاي چانت العلّة).
	query := `SELECT * FROM "Booking" WHERE "archivedAt" IS NULL` +
		NotDeletePendingSQL(`"Booking"`)
	args := []any{}
	if date != "" {
		// نفس منطق "موعد الحجز الفعلي" بالواجهة: scheduledAt لو موجود، وإلا createdAt —
		// حتى فلترة التاريخ تصير بالسيرفر (نجيب يوم وحد فقط) بدل ما نجيب كل أرشيف
		// الحجوزات التاريخي ونفلتره بالواجهة، وهذا كان يبطّئ الصفحة مع تراكم البيانات.
		args = append(args, date)
		// ⚠️ الحجز المؤجل بلا موعد ينستثنى صراحةً: بدون هذا الشرط
		// يرجع للسطر الثاني (createdAt) ويطلع بجدول **يوم إنشائه**،
		// يعني نفس المشكلة الي أجّلناه حتى نتجنبها.
		// ⚠️ الحجز الي **ما انثبت** ما يطلع بجدول أي يوم.
		//
		// كان السطر الثاني ينزل على createdAt لما ماكو موعد — فالحجز
		// الي انسجّل اليوم ولسه ما انسّق يطلع بجدول اليوم كأنه شغل
		// مجدول، ويطلع بجدول «كذا تاريخ» بعدين. وهذا غلط: الحجز
		// بلا موعد مو شغل اليوم، هو **بانتظار التثبيت** ولازم يضل
		// بقائمة الانتظار لحد ما ينسّق وينثبت.
		//
		// خلّينا احتياط createdAt للحجز **المثبّت** الي ما إله موعد
		// (حالة نادرة بس موجودة) — أما غير المثبّت فما يطلع أبداً.
		query += fmt.Sprintf(` AND NOT "awaitingReschedule" AND (
			(("scheduledAt" IS NOT NULL) AND baghdad_date("scheduledAt") = $%d::date)
			OR (("scheduledAt" IS NULL) AND "confirmedAt" IS NOT NULL AND baghdad_date("createdAt") = $%d::date)
		)`, len(args), len(args))
	}
	if status != "" {
		// يدعم قائمة حالات مفصولة بفاصلة (مثلاً "PENDING,CONFIRMED,IN_PROGRESS") حتى
		// يقدر المنسق يجيب الحجوزات الفعالة بس بدل كل الأرشيف التاريخي (آلاف الحجوزات
		// القديمة المكتملة/الملغاة) بطلب واحد بدل ما يجيب كل شي ويفلتر بالواجهة.
		statuses := strings.Split(status, ",")
		if len(statuses) > 1 {
			args = append(args, pq.Array(statuses))
			query += fmt.Sprintf(` AND status = ANY($%d)`, len(args))
		} else {
			args = append(args, status)
			query += fmt.Sprintf(` AND status = $%d`, len(args))
		}
	}
	if customerID != "" {
		args = append(args, customerID)
		query += fmt.Sprintf(` AND "customerId" = $%d`, len(args))
	}
	query += ` ORDER BY "createdAt" DESC`
	// سقف اختياري: الشاشات الي تعرض «آخر كذا حجز» ما تحتاج الأرشيف كله،
	// وبدونه كل فتحة صفحة تسحب كل حجز انسجّل من يوم ما اشتغل النظام.
	// صفر = بلا سقف (السلوك القديم لأي نداء ما يمرّر حد).
	if limit > 0 {
		args = append(args, limit)
		query += fmt.Sprintf(` LIMIT $%d`, len(args))
	}

	bookings := []model.Booking{}
	if err := r.db.Select(&bookings, query, args...); err != nil {
		return nil, err
	}
	if err := r.hydrateAll(toPointers(bookings)); err != nil {
		return nil, err
	}
	return bookings, nil
}

// ListForAssignedEmployee يرجّع الحجوزات اللي الموظف معيّن عليها بـ BookingAssignment
// (مثلاً موظف مبيعات أو فني مرتبط بيها) — يستخدمها المساعد الذكي لعرض "حجوزاتي".
// ListHandovers كل الحجوزات المرحّلة للتقنيين (آخر ٩٠ يوم) — شاشة «حجوزات
// التقنيين» للمالك والمدير (قرار (ع) 10-09).
func (r *BookingRepository) ListHandovers() ([]model.Booking, error) {
	bookings := []model.Booking{}
	if err := r.db.Select(&bookings, `
		SELECT b.* FROM "Booking" b
		WHERE b."archivedAt" IS NULL AND b."handoverToId" IS NOT NULL
		  AND COALESCE(b."handoverAt", b."createdAt") > now() - interval '90 days'
		ORDER BY COALESCE(b."handoverAt", b."createdAt") DESC
		LIMIT 500`); err != nil {
		return nil, err
	}
	if err := r.hydrateAll(toPointers(bookings)); err != nil {
		return nil, err
	}
	return bookings, nil
}

func (r *BookingRepository) ListForAssignedEmployee(employeeID string, limit int) ([]model.Booking, error) {
	// ⚠️ التيم ليدر ما ينحفظ بجدول التعيينات — ينحفظ بعمود
	// projectSupervisorId على الحجز نفسه. فالاستعلام الي يشوف
	// التعيينات بس جان ما يرجّع للليدر حجوزاته أبداً: يكلّفه الإداري
	// وهو ما يشوف ولا حجز بشاشة «مهامي»، والفنيين يشوفونه.
	// الليدر فني قبل كل شي — لازم يشوف الحجز الي رايح له.
	bookings := []model.Booking{}
	err := r.db.Select(&bookings, `
		SELECT b.* FROM "Booking" b
		WHERE b."archivedAt" IS NULL
		  AND `+BookingPartySQL("b", 1)+`
		ORDER BY b."createdAt" DESC
		LIMIT $2
	`, employeeID, limit)
	if err != nil {
		return nil, err
	}
	if err := r.hydrateAll(toPointers(bookings)); err != nil {
		return nil, err
	}
	return bookings, nil
}

// ListManagerPaperwork يرجّع الحجوزات المكتملة الي **ورقها عليّ كمسؤول
// خدمة** — يعني خدماتها مؤشّرة `managerHandlesPaperwork` وأنا مسؤولها.
//
// ⚠️ **مسار مستقل مو معامل على استعلام الحجوزات العام.** استعلام
// الحجوزات تعتمد عليه شاشات كثيرة، وأي معامل جديد عليه يعني احتمال
// كسر بمكان ما ننتبه له. وهنا الحصر بالبناء: الاستعلام نفسه ما يرجّع
// إلا خدماتي، فما اكو طريق يسرّب حجز خدمة ثانية حتى لو انغلط بالنداء.
//
// ⚠️ وما نصفّي `hasReport/hasInvoice` بالـSQL: تنحسب بالـhydrate،
// والواجهة تعرض الي خلص كـ«✅ تمت» — عرض الحجز كامل الورق لثانية
// أوضح من اختفائه فجأة بلا ما يعرف المسؤول إنه خلص.
func (r *BookingRepository) ListManagerPaperwork(employeeID string, limit int) ([]model.Booking, error) {
	bookings := []model.Booking{}
	err := r.db.Select(&bookings, `
		SELECT b.* FROM "Booking" b
		JOIN "Service" s ON s.id = b."serviceId"
		JOIN "ServiceManager" sm ON sm."serviceId" = s.id
		WHERE b."archivedAt" IS NULL
		  AND b.status = 'COMPLETED'
		  AND s."managerHandlesPaperwork" = true
		  AND sm."employeeId" = $1
		ORDER BY b."completedAt" DESC NULLS LAST
		LIMIT $2
	`, employeeID, limit)
	if err != nil {
		return nil, err
	}
	if err := r.hydrateAll(toPointers(bookings)); err != nil {
		return nil, err
	}
	return bookings, nil
}

// ListServicePaperworkByKind حجوزات نوع خدمة معيَّن المنجزة — منتقي
// الربط بشاشة فاتورة الخدمة.
//
// (ع): «المفروض تطلعله حجوزات الجي بي اس حته يسوي الهن فواتيرهن،
// ونفس الشي للموظف الثاني الي راح يسوي فواتير الداش كام».
//
// 🔴🔴 **انشالن شرطان چانن يفرّغون القائمة للكل** — وهاي علّتي:
//
// ① `s."managerHandlesPaperwork" = true` — وهذا العمود
//
//	`DEFAULT false`، يعني ما يشتغل إلا إذا المالك أشّره بإيده
//	لكل خدمة. وبقاعدة (ع) **ماكو ولا خدمة مؤشَّرة**، فالقائمة
//	طلعت فاضية **للمالك ولمسؤول الخدمة سوه** (مقيس: صفر للاثنين
//	بعد إطفاء العلامة بالمختبر).
//
// ② `sm."employeeId" = $1` (تسجيل بجدول `ServiceManager`) — تسجيل
//
//	ثالث منفصل، والمالك أصلاً مو مسجَّل بولا خدمة.
//
// يعني چان لازم **ثلاث إعدادات** تتوافق حتى تطلع القائمة، وواحد
// منهن مطفي افتراضياً. و(ع) ينطي صلاحية «فاتورة الجي بي اس»
// ويتوقّع — بحق — إن هذا كل المطلوب. الإعداد الي ما يعرف الموظف
// إنه موجود هو إعداد مكسور.
//
// فالمصدر صار **صلاحية الفاتورة** (يحرسها المسار) + **نوع الخدمة**:
// من عنده `invoice_gps` يشوف حجوزات الجي بي اس، ومن عنده
// `invoice_dashcam` يشوف الداش كام. إعداد واحد، وهو الي يسوّيه أصلاً.
//
// ⚠️ **والمطابقة صارت صريحة** (`serviceKind = $1`) مو «المؤشَّرة أو
// غير المؤشَّرة»: بلا شرط الورق، «غير المؤشَّرة» تعني **كل خدمات
// الشركة** (٢٧ خدمة بالمختبر) — يعني قائمة الداش كام تطلّع حجوزات
// الصباغة والنجارة. وقائمة غلط أسوأ من فاضية. فالخدمة الي ما
// انتأشّر نوعها ما تطلع، **والواجهة تگول هذا بصراحة** وتدل على
// شاشة التأشير.
//
// ⚠️ وهاي تكشف أسماء زبائن حجوزات هذا النوع لصاحب صلاحية فاتورته —
// **وهذا مقصود**: ما يكدر يسوّي فاتورة لزبون بلا ما يعرف منو هو.
// والحصر بالنوع يبقى، فصاحب فاتورة الجي بي اس ما يشوف غير زبائنه.
func (r *BookingRepository) ListServicePaperworkByKind(kind string, limit int) ([]model.Booking, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	bookings := []model.Booking{}
	// ⚠️ الخدمة تنمسك من عمود الحجز **أو** من جدول الخدمات المتعددة:
	// حجز رئيسيته «كاميرات IP» وفيه داش كام كإضافة لازم يطلع.
	err := r.db.Select(&bookings, `
		SELECT b.* FROM "Booking" b
		WHERE b."archivedAt" IS NULL
		  -- بلاغ #38 (11-13): «عملت فاتورة لحجز ولم يظهر لي بالتقارير». الفاتورة
		  -- ما تشترط حالة الحجز، فحجز انفوتر وهو بعده مو «منجز» چان يختفي من
		  -- الطرفين: ما يطلع للفاتورة (مسوّية) ولا للتقرير (مو منجز). فالمفوتر
		  -- يطلع لتقريره مهما چانت حالته، إلا الملغي.
		  AND (b.status = 'COMPLETED' OR (b.status <> 'CANCELLED' AND EXISTS (
		      SELECT 1 FROM "LeaderInvoice" li0 WHERE li0."bookingId" = b.id AND li0.status <> 'DRAFT')))
		  -- ⚠️ الحجز المسوّى كـ«قديم» ينشال: (ع) «حجوزات قديمه جدا
		  -- من النظام القديم ماريدهني ضهرن، المفروض نرفع اكسل
		  -- يعادل الوضعيه». فالي انتسوّى حسابه ماعاد يستحق فاتورة.
		  AND b."settledLegacyAt" IS NULL
		  -- 🔴 **وحجوزات الاستيراد التاريخي تنشال** — نفس طلبه.
		  -- وكنت كتلتله إن ماكو علامة تميّزها وطلبت منه تاريخاً
		  -- فاصلاً، **وهذا چان غلطاً**: العلامة موجودة وهي كود
		  -- الحجز نفسه ('OLD-…') الي يحطّه سكربت الاستيراد التاريخي.
		  -- دوّرت على عمود بالجدول وعلى أداة استيراد الجي بي اس (وهي تسوّي
		  -- أجهزة مو حجوزات) وما فتحت سكربتات الجذر.
		  --
		  -- ⚠️ وفواتيرها **تنستورد من دفتر الحسابات** بسكربت
		  -- استيراد الفواتير التاريخية باسم المالك — مو ينكتبن
		  -- بالإيد. فعرضها هنا يعني مسؤول الخدمة يفوترها مرة ثانية
		  -- بسعر يخمّنه، ويزاحم ٢١٩٠ حجزاً شغلاً حقيقياً.
		  --
		  -- ⚠️ والشرط مكتوب هنا صراحةً مو مشتقاً من شرط «الورق مكتمل»:
		  -- ذاك يجاوب «ورقه مكتمل؟» وهذا يجاوب «يستحق فاتورة يدوية؟»
		  -- — سؤالان مختلفان، وخلطهما يخلي تعديل واحد يحرّك الاثنين.
		  AND b.code NOT LIKE 'OLD-%'
		  -- زيارة الكشف بلا فاتورة ولا تقرير أصلاً (isSurveySQL) — فما
		  -- تطالب صاحب ورق الخدمة بشي.
		  AND b."bookingType" <> 'SURVEY'
		  -- 🔴 والي انسوّت إله فاتورة **يختفي**: (ع) «الموظف يسوي
		  -- الفاتورة تروح للفواتير بس مجاي تختفي من عنده». وبلا
		  -- هذا الشرط الحجز يبقى بالقائمة بعد الحفظ، فالموظف
		  -- **يسوّيله فاتورة ثانية** — مبلغ مضاعف بحسابات الشركة،
		  -- وما عنده أي إشارة إنه سوّاها من قبل.
		  --
		  -- ⚠️ والشرط على الحالة مو على أي صف: المسودة الحقيقية
		  -- بالنظام تنحفظ بالمتصفح مو بالقاعدة، بس عمود الحالة
		  -- افتراضه DRAFT — فلو انكتب صف ناقص
		  -- يوماً، الحجز لازم **يبقى** ظاهراً حتى تنخلص فاتورته.
		  --
		  -- 🔴 وصارت «فواتير **وتقارير**» (٢٧ أيلول): الحجز يبقى لحد ما
		  -- تنخلص فاتورته **وتقريره**. التقرير ينطلب بس من حجوزات
		  -- اليوم وجاي — القديمة الي انفوترت ما ترجع للقائمة تطالب
		  -- بتقرير شغل صار قبل ما ينطلب.
		  AND (
		      NOT EXISTS (
		          SELECT 1 FROM "LeaderInvoice" li
		          WHERE li."bookingId" = b.id AND li.status <> 'DRAFT'
		            -- (11-13) حجز مختلط (جي بي اس + داش كام، أو ويا خدمة ثانية): فاتورة
		            -- نوع ثاني ما تغطي هذا النوع — چانت فاتورة الجي بي اس تشيل الحجز من
		            -- قائمة الداش كام. فبالمختلط بس فاتورة هذا النوع تشيله.
		            AND (li.systems @> jsonb_build_array($3::text)
		                 OR NOT EXISTS (
		                     SELECT 1 FROM "Service" so
		                     WHERE (so.id = b."serviceId" OR EXISTS (SELECT 1 FROM "BookingService" bso WHERE bso."bookingId" = b.id AND bso."serviceId" = so.id))
		                       AND so."serviceKind" IS DISTINCT FROM $1))
		      )
		      OR (
		          -- (دازاي 10-29) «كل حجز يبدي بـB اريده يضهر لمسؤول الخدمة، وكل
		          -- حجز يبدي بـOLD نعتبره منجز»: حجوزات النظام (B…) تطالب بتقرير مهما
		          -- قدمت، والاستيراد القديم (OLD-) ينشال فوك أصلاً.
		          (b."completedAt" IS NULL OR b."completedAt" >= '`+model.ReportRequiredSince+`' OR b.code LIKE 'B%')
		          AND NOT EXISTS (SELECT 1 FROM "WorkReport" wr WHERE wr."bookingId" = b.id)
		      )
		  )
		  AND EXISTS (
		      SELECT 1 FROM "Service" s
		      WHERE s."serviceKind" = $1
		        AND (s.id = b."serviceId"
		             OR EXISTS (SELECT 1 FROM "BookingService" bs
		                        WHERE bs."bookingId" = b.id AND bs."serviceId" = s.id))
		  )`+
		NotDeletePendingSQL(`b`)+`
		ORDER BY b."completedAt" DESC NULLS LAST
		LIMIT $2
	`, kind, limit, model.ServiceInvoiceKindLabel[kind])
	if err != nil {
		return nil, err
	}
	if err := r.hydrateAll(toPointers(bookings)); err != nil {
		return nil, err
	}
	return bookings, nil
}

// HasNoLeader هل الحجز ماكو بيه ليدر إطلاقاً؟
//
// (ع): «اكو حجوزات مامحددين الهن ليدر، هذا الحجز كله مابي ليدر،
// لازم فني واحد بس يشتغله». فبهيچ حجز الفني المكلَّف يسوق بنفسه —
// ماكو أحد ثاني يسوق.
//
// ⚠️ «ماكو ليدر» = ماكو مشرف مشروع **ولا** مكلَّف واحد مؤشَّر ليدر.
// وبس وحدة منهن موجودة، القيادة تبقى للليدر.
func (r *BookingRepository) HasNoLeader(bookingID string) (bool, error) {
	var none bool
	err := r.db.Get(&none, `
		SELECT b."projectSupervisorId" IS NULL
		   AND NOT EXISTS (
		       SELECT 1 FROM "BookingAssignment" a
		       JOIN "Employee" e ON e.id = a."employeeId"
		       WHERE a."bookingId" = b.id AND e."isLeader"
		   )
		FROM "Booking" b WHERE b.id = $1`, bookingID)
	return none, err
}

// toPointers تحول []model.Booking إلى []*model.Booking تشاور نفس عناصر المصفوفة
// الأصلية — لازم نمرر مؤشرات لـ hydrateAll حتى التعديلات (Customer, Service...)
// توصل فعلاً للسلايس الي يرجعه الكولر، مو لنسخة مؤقتة تنرمى بعد ما تخلص الدالة.
func toPointers(bookings []model.Booking) []*model.Booking {
	ptrs := make([]*model.Booking, len(bookings))
	for i := range bookings {
		ptrs[i] = &bookings[i]
	}
	return ptrs
}

func (r *BookingRepository) FindByID(id string) (*model.Booking, error) {
	var b model.Booking
	err := r.db.Get(&b, `SELECT * FROM "Booking" WHERE id = $1`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := r.hydrateAll([]*model.Booking{&b}); err != nil {
		return nil, err
	}
	return &b, nil
}

// FindByCode يدوّر حجز بكوده الظاهر بالشاشات (مثل OLD-xxxx) — يستخدمها
// ربط "إنجاز جزئي" حتى يحل كود يكتبه صاحب العمل بإيده لمعرّف حقيقي،
// بلا تخمين. بلا hydrate: نداءها للتحقق من الوجود بس، مو للعرض.
func (r *BookingRepository) FindByCode(code string) (*model.Booking, error) {
	var b model.Booking
	err := r.db.Get(&b, `SELECT * FROM "Booking" WHERE code = $1`, code)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

// SetPartialJobBookingID يربط/يفك ربط هذا الحجز بحجز آخر (نفس الشغلة،
// يوم مختلف). targetID فارغ = فك الربط.
func (r *BookingRepository) SetPartialJobBookingID(id string, targetID *string) error {
	res, err := r.db.Exec(
		`UPDATE "Booking" SET "partialJobBookingId" = $2 WHERE id = $1`,
		id, targetID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("الحجز غير موجود")
	}
	return nil
}

// FindByIDs يجلب مجموعة حجوزات بعلاقاتها كاملة بعدد استعلامات ثابت.
// يفيد المناداة الي تحتاج حجوزات كثيرة سوه (مثل قائمة المهام) بدل
// FindByID بحلقة — كل نداء منها يسوي حزمة استعلامات لحاله.
func (r *BookingRepository) FindByIDs(ids []string) (map[string]*model.Booking, error) {
	out := map[string]*model.Booking{}
	if len(ids) == 0 {
		return out, nil
	}
	rows := []model.Booking{}
	if err := r.db.Select(&rows, `SELECT * FROM "Booking" WHERE id = ANY($1)`, pq.Array(ids)); err != nil {
		return nil, err
	}
	ptrs := make([]*model.Booking, 0, len(rows))
	for i := range rows {
		ptrs = append(ptrs, &rows[i])
	}
	if err := r.hydrateAll(ptrs); err != nil {
		return nil, err
	}
	for _, b := range ptrs {
		out[b.ID] = b
	}
	return out, nil
}

// hydrateAll يجلب كل العلاقات المرتبطة بمجموعة حجوزات دفعة وحدة (batch) بدل استعلام
// منفصل لكل حجز — قبل هذا التعديل كل حجز كان يسوي 8-15+ استعلام لحاله (N+1)، فلما
// صار عدد الحجوزات بالآلاف بعد استيراد البيانات القديمة، صفحة الحجوزات صارت تسوي
// عشرات الآلاف من الاستعلامات المتسلسلة وتعلق. الحل: نجمع كل الـ IDs المطلوبة أول
// وبعدين نجيبهم بدفعة وحدة لكل نوع (WHERE id = ANY(...))، ونوزعهم بالذاكرة.
// completionState يترجم حالة الحجز + وجود الفاتورة والتقرير لحالة وحدة
// تنعرض بتنسيق الحجوزات. الإداري لازم يشوف بنظرة منو خلّص شغله كامل
// ومنو أنجز وترك الورق وراه.
func completionState(b *model.Booking, hasCrew bool) string {
	if b.Status != "COMPLETED" {
		// توقف العمل بيد الليدر، أو الحجز انلغى — الاثنين «متوقف»
		if b.Status == "CANCELLED" || b.WorkStoppedAt != nil {
			return "STOPPED"
		}
		// «مثبت» و«في حالة التكليف» حالتين مختلفات: المثبت انتأكد
		// بس ماكو أحد منكلّف بيه بعد — ولسه ينتظر الإداري. والمكلّف
		// انترحّل لليدر وصار عليه مسؤول. الفرق مهم للإداري: المثبت
		// شغل باقي عليه، والمكلّف شغل ماشي.
		if hasCrew {
			return "ASSIGNED"
		}
		return "CONFIRMED_ONLY"
	}
	switch {
	case b.HasInvoice && b.HasReport:
		return "DONE_FULL"
	case !b.HasInvoice && !b.HasReport:
		return "DONE_NO_BOTH"
	case !b.HasInvoice:
		return "DONE_NO_INVOICE"
	default:
		return "DONE_NO_REPORT"
	}
}

func (r *BookingRepository) hydrateAll(bookings []*model.Booking) error {
	if len(bookings) == 0 {
		return nil
	}

	customerIDs := make([]string, 0, len(bookings))
	serviceIDs := make([]string, 0)
	bookingIDs := make([]string, 0, len(bookings))
	empIDSet := map[string]bool{}
	addEmp := func(id *string) {
		if id != nil && *id != "" {
			empIDSet[*id] = true
		}
	}
	for _, b := range bookings {
		customerIDs = append(customerIDs, b.CustomerID)
		if b.ServiceID != nil {
			serviceIDs = append(serviceIDs, *b.ServiceID)
		}
		bookingIDs = append(bookingIDs, b.ID)
		addEmp(b.TransferEmployeeID)
		addEmp(b.ProjectSupervisorID)
		addEmp(b.ConfirmedByEmployeeID)
		addEmp(b.ExpenseResponsibleID)
		addEmp(b.MaterialsReadyByID)
		addEmp(b.ConfirmationContactedByID)
		addEmp(b.HandoverToID)
		addEmp(b.HandoverByID)
		addEmp(b.LastEditedByID)
		addEmp(b.CreatedByID)
		addEmp(b.CrewNotesByID)
		addEmp(b.ProjectNotesByID)
		addEmp(b.CancelledByID)
	}

	// 🔴 (ع 10-16) ليدر الحجز بالتعريف الموحّد (booking_leader_id) — الواجهة
	// تعرضه بدل ما تحسبه بنفسها (چانت تشوف المشرف والتكليف بس، مو ليدر المهمة).
	leaderOf := map[string]string{}
	{
		rows := []struct {
			ID  string  `db:"id"`
			LID *string `db:"lid"`
		}{}
		if err := r.db.Select(&rows, `SELECT id, booking_leader_id(id) AS lid FROM "Booking" WHERE id = ANY($1)`, pq.Array(bookingIDs)); err != nil {
			log.Printf("booking leaders: %v", err)
		}
		for _, x := range rows {
			if x.LID != nil {
				leaderOf[x.ID] = *x.LID
				addEmp(x.LID)
			}
		}
	}

	customers := map[string]model.Customer{}
	if len(customerIDs) > 0 {
		rows := []model.Customer{}
		if err := r.db.Select(&rows, `SELECT * FROM "Customer" WHERE id = ANY($1)`, pq.Array(customerIDs)); err == nil {
			for _, c := range rows {
				customers[c.ID] = c
			}
		}
	}

	services := map[string]model.Service{}
	if len(serviceIDs) > 0 {
		rows := []model.Service{}
		if err := r.db.Select(&rows, `SELECT * FROM "Service" WHERE id = ANY($1)`, pq.Array(serviceIDs)); err == nil {
			for _, s := range rows {
				services[s.ID] = s
			}
		}
	}

	// كل الخدمات المرتبطة بكل حجز (خدمات متعددة بالحجز الواحد) — استعلام
	// واحد لكل الحجوزات بدل استعلام لكل حجز.
	extraServicesByBooking := map[string][]model.Service{}
	if len(bookingIDs) > 0 {
		type bsRow struct {
			BookingID     string `db:"bookingId"`
			model.Service `db:",inline"`
		}
		rows := []bsRow{}
		if err := r.db.Select(&rows, `
			SELECT bs."bookingId", s.*
			FROM "BookingService" bs
			JOIN "Service" s ON s.id = bs."serviceId"
			WHERE bs."bookingId" = ANY($1)
			ORDER BY bs."createdAt"`, pq.Array(bookingIDs)); err == nil {
			for _, row := range rows {
				extraServicesByBooking[row.BookingID] = append(extraServicesByBooking[row.BookingID], row.Service)
			}
		}
	}

	// ═══ اكتمال الحجز: فاتورة وتقرير ═══
	// الإنجاز ما يكتمل إلا بفاتورة التكاليف المربوطة بالحجز + تقرير العمل.
	// نجيبهن باستعلامين لكل الحجوزات سوه (مو استعلام لكل حجز) حتى نضل
	// بنفس عدد الاستعلامات الثابت.
	withInvoice := map[string]bool{}
	withReport := map[string]bool{}
	if len(bookingIDs) > 0 {
		ids := []string{}
		if err := r.db.Select(&ids, `
			SELECT DISTINCT "bookingId" FROM "LeaderInvoice"
			WHERE "bookingId" = ANY($1)`, pq.Array(bookingIDs)); err == nil {
			for _, id := range ids {
				withInvoice[id] = true
			}
		}
		ids = []string{}
		if err := r.db.Select(&ids, `
			SELECT DISTINCT "bookingId" FROM "WorkReport"
			WHERE "bookingId" = ANY($1)`, pq.Array(bookingIDs)); err == nil {
			for _, id := range ids {
				withReport[id] = true
			}
		}
	}

	// ═══ منو دقّق الحجز مالياً ═══
	// آخر فاتورة للحجز المؤشَّرة بحكم تدقيق (auditedById) — DISTINCT
	// ON بترتيب الإنشاء تنازلياً يعطي أحدث فاتورة، نفس اختيار
	// «الأحدث» المستخدم بـ stampInvoiceVerdict بالضبط.
	type financeAuditInfo struct {
		BookingID string    `db:"bookingId"`
		Name      string    `db:"auditedByName"`
		At        time.Time `db:"auditedAt"`
	}
	financeAuditByBooking := map[string]financeAuditInfo{}
	if len(bookingIDs) > 0 {
		rows := []financeAuditInfo{}
		if err := r.db.Select(&rows, `
			SELECT DISTINCT ON (li."bookingId") li."bookingId" AS "bookingId",
			       e.name AS "auditedByName", li."auditedAt" AS "auditedAt"
			FROM "LeaderInvoice" li
			JOIN "Employee" e ON e.id = li."auditedById"
			WHERE li."bookingId" = ANY($1) AND li."auditedById" IS NOT NULL
			ORDER BY li."bookingId", li."createdAt" DESC`, pq.Array(bookingIDs)); err == nil {
			for _, row := range rows {
				financeAuditByBooking[row.BookingID] = row
			}
		}
	}

	// ═══ إنجاز جزئي بين حجوزات تاريخية منفصلة ═══
	// نجمع كل الأهداف المُشار إليها بدفعة الحجوزات هذي، ونجيب أكوادهم
	// باستعلام وحد — بلا استعلام لكل حجز.
	partialLinkTargets := map[string]model.PartialJobBookingLink{}
	{
		targetIDs := make([]string, 0)
		for _, b := range bookings {
			if b.PartialJobBookingID != nil && *b.PartialJobBookingID != "" {
				targetIDs = append(targetIDs, *b.PartialJobBookingID)
			}
		}
		if len(targetIDs) > 0 {
			rows := []model.PartialJobBookingLink{}
			if err := r.db.Select(&rows, `
				SELECT id, code FROM "Booking" WHERE id = ANY($1)`, pq.Array(targetIDs)); err == nil {
				for _, row := range rows {
					partialLinkTargets[row.ID] = row
				}
			}
		}
	}

	assignmentsByBooking := map[string][]model.BookingAssignment{}
	if len(bookingIDs) > 0 {
		rows := []model.BookingAssignment{}
		if err := r.db.Select(&rows, `SELECT * FROM "BookingAssignment" WHERE "bookingId" = ANY($1)`, pq.Array(bookingIDs)); err == nil {
			for _, a := range rows {
				addEmp(&a.EmployeeID)
				assignmentsByBooking[a.BookingID] = append(assignmentsByBooking[a.BookingID], a)
			}
		}
	}

	// قيمة الشغل الداخلي: فواتيره الداخلية (زر «سعّر» أو الفاتورة الداخلية) —
	// المبلغ ما ينكتب على الحجز، فبدون هذا الحجز يطلع بلا فلوس.
	internalIDs := []string{}
	for _, b := range bookings {
		if b.BookingType == "INTERNAL" {
			internalIDs = append(internalIDs, b.ID)
		}
	}
	if len(internalIDs) > 0 {
		rows := []struct {
			BookingID string  `db:"bookingId"`
			Total     float64 `db:"total"`
		}{}
		if err := r.db.Select(&rows, `SELECT "bookingId", SUM("netTotal") AS total FROM "LeaderInvoice"
			WHERE "bookingId" = ANY($1) AND "revokedAt" IS NULL AND systems::text LIKE '%شغل داخل الشركة%'
			GROUP BY "bookingId"`, pq.Array(internalIDs)); err == nil {
			totals := map[string]float64{}
			for _, x := range rows {
				totals[x.BookingID] = x.Total
			}
			for _, b := range bookings {
				if t, ok := totals[b.ID]; ok {
					v := t
					b.InternalInvoiceTotal = &v
				}
			}
		}
	}

	cartItemsByBooking := map[string][]model.CartItem{}
	if len(bookingIDs) > 0 {
		rows := []model.CartItem{}
		if err := r.db.Select(&rows, `SELECT * FROM "CartItem" WHERE "bookingId" = ANY($1) ORDER BY "createdAt" ASC`, pq.Array(bookingIDs)); err == nil {
			for _, c := range rows {
				cartItemsByBooking[c.BookingID] = append(cartItemsByBooking[c.BookingID], c)
			}
		}
	}

	logsByBooking := map[string][]model.ScheduleChangeLog{}
	if len(bookingIDs) > 0 {
		rows := []model.ScheduleChangeLog{}
		if err := r.db.Select(&rows, `SELECT * FROM "ScheduleChangeLog" WHERE "bookingId" = ANY($1) ORDER BY "createdAt" DESC`, pq.Array(bookingIDs)); err == nil {
			for _, l := range rows {
				addEmp(&l.ChangedByID)
				logsByBooking[l.BookingID] = append(logsByBooking[l.BookingID], l)
			}
		}
	}

	employees := map[string]model.Employee{}
	if len(empIDSet) > 0 {
		empIDs := make([]string, 0, len(empIDSet))
		for id := range empIDSet {
			empIDs = append(empIDs, id)
		}
		rows := []model.Employee{}
		if err := r.db.Select(&rows, `SELECT * FROM "Employee" WHERE id = ANY($1)`, pq.Array(empIDs)); err == nil {
			for _, e := range rows {
				employees[e.ID] = e
			}
		}
	}
	getEmp := func(id *string) *model.Employee {
		if id == nil {
			return nil
		}
		if e, ok := employees[*id]; ok {
			return &e
		}
		return nil
	}
	getEmpBrief := func(id *string) *model.EmployeeBrief {
		e := getEmp(id)
		if e == nil {
			return nil
		}
		return &model.EmployeeBrief{ID: e.ID, Name: e.Name}
	}

	for i := range bookings {
		b := bookings[i]
		if c, ok := customers[b.CustomerID]; ok {
			cc := c
			b.Customer = &cc
		}
		if b.ServiceID != nil {
			if s, ok := services[*b.ServiceID]; ok {
				ss := s
				b.Service = &ss
			}
		}
		// قائمة الخدمات: لو ما اكو صفوف بالجدول الجديد (حجز قديم) ننزل على
		// الخدمة المفردة حتى الواجهة تلاقي دائماً قائمة مو فاضية
		if list := extraServicesByBooking[b.ID]; len(list) > 0 {
			// الخدمة الرئيسية دائماً أول القائمة حتى العرض يكون ثابت ومفهوم
			if b.ServiceID != nil {
				for i, sv := range list {
					if sv.ID == *b.ServiceID && i != 0 {
						list[0], list[i] = list[i], list[0]
						break
					}
				}
			}
			b.Services = list
		} else if b.Service != nil {
			b.Services = []model.Service{*b.Service}
		}
		b.HasInvoice = withInvoice[b.ID]
		b.HasReport = withReport[b.ID]
		if fa, ok := financeAuditByBooking[b.ID]; ok {
			name, at := fa.Name, fa.At
			b.FinanceAuditedByName = &name
			b.FinanceAuditedAt = &at
		}
		if b.PartialJobBookingID != nil {
			if link, ok := partialLinkTargets[*b.PartialJobBookingID]; ok {
				linkCopy := link
				b.PartialJobBooking = &linkCopy
			}
		}

		b.TransferEmployee = getEmp(b.TransferEmployeeID)
		b.ProjectSupervisor = getEmp(b.ProjectSupervisorID)
		if lid, ok := leaderOf[b.ID]; ok {
			l := lid
			b.LeaderID = &l
			if e := getEmp(&l); e != nil {
				b.LeaderName = &e.Name
			}
		}
		b.ConfirmedByEmployee = getEmp(b.ConfirmedByEmployeeID)
		b.ExpenseResponsible = getEmp(b.ExpenseResponsibleID)
		b.MaterialsReadyBy = getEmpBrief(b.MaterialsReadyByID)
		b.ConfirmationContactedBy = getEmpBrief(b.ConfirmationContactedByID)
		b.HandoverTo = getEmpBrief(b.HandoverToID)
		b.HandoverBy = getEmpBrief(b.HandoverByID)
		b.LastEditedBy = getEmpBrief(b.LastEditedByID)

		// أسماء المراحل — الاسم لحاله يكفي بالعرض، ما نرجّع الموظف كله
		name := func(id *string) *string {
			if e := getEmp(id); e != nil {
				n := e.Name
				return &n
			}
			return nil
		}
		b.CreatedByName = name(b.CreatedByID)
		// (ع) 10-14: الحجز الي سجّله ماتركس من تطبيق الزبائن
		if b.Source != nil && *b.Source == "matrix_app" {
			mx := "🤖 ماتركس (تطبيق الزبائن)"
			b.CreatedByName = &mx
		}
		b.CrewNotesByName = name(b.CrewNotesByID)
		b.ProjectNotesByName = name(b.ProjectNotesByID)
		b.CancelledByName = name(b.CancelledByID)
		b.StageBucket = b.ComputeStageBucket()

		assignments := assignmentsByBooking[b.ID]
		for j := range assignments {
			if e := getEmp(&assignments[j].EmployeeID); e != nil {
				assignments[j].Employee = *e
			}
		}
		// الحالة تنحسب بعد التعيينات — لأن الفرق بين «مثبت» و«في حالة
		// التكليف» هو بالضبط: اكو كادر منكلّف على الحجز لو لا.
		// «مكلّف» يعني اكو أحد مسؤول عن الحجز — كادر معيّن أو تيم ليدر.
		// الليدر ينحفظ بعمود مستقل مو بجدول التعيينات، فلو ما حسبناه
		// يطلع الحجز «مثبت بلا كادر» وهو مكلّف فعلاً.
		hasCrew := len(assignments) > 0 || (b.ProjectSupervisorID != nil && *b.ProjectSupervisorID != "")
		b.CompletionState = completionState(b, hasCrew)
		// حجز عند إدارة المشاريع وما وصل التنفيذ = مقفول: المنسّق يشوفه
		// ويعرف وين وصل، بس ما يكدر يلمسه.
		b.ProjectLocked = b.TransferToProjects && b.ProjectExecutionAt == nil

		if assignments == nil {
			assignments = []model.BookingAssignment{}
		}
		b.Assignments = assignments

		cartItems := cartItemsByBooking[b.ID]
		if cartItems == nil {
			cartItems = []model.CartItem{}
		}
		b.CartItems = cartItems

		logs := logsByBooking[b.ID]
		for j := range logs {
			logs[j].ChangedBy = getEmp(&logs[j].ChangedByID)
		}
		if logs == nil {
			logs = []model.ScheduleChangeLog{}
		}
		b.ScheduleLogs = logs
	}

	return nil
}

func (r *BookingRepository) NextSequenceNumber() (int, error) {
	// (11-13) من sequence (0485): ما يتكرر حتى لو انحجزت عشرة بنفس اللحظة.
	var seq int64
	if err := r.db.Get(&seq, `SELECT nextval('"Booking_seq"')`); err != nil {
		return 0, err
	}
	return int(seq), nil
}

// Create يحفظ الحجز.
//
// ⚠️⚠️ **`deviceCount` و`solarSystemId` و`solarMonthlyKwh` جانن ناقصات
// من قائمة الأعمدة هنا** — تنقرا من الطلب وتنحطّ على الموديل
// (booking_service.go)، والخدمة **تلزم** عدد الأجهزة وترفض الحجز بلاه
// — وبعدها ينضيع بهدوء لأن العمود مو مكتوب بالإنسرت. فالبائع يكتب
// «4 أجهزة»، والحجز ينحفظ، وبالتقارير والفواتير يطلع فاضي.
//
// ⚠️ وولا تعليق SQL جوّا النص: sqlx يفسّر أي `:كلمة` بالتعليق
// كمعامل مسمّى ويطيح الاستعلام كله («could not find name»).
func (r *BookingRepository) Create(b *model.Booking) error {
	_, err := r.db.NamedExec(`
		INSERT INTO "Booking" (id, code, "sequenceNumber", "customerId", "serviceId", notes, "vehicleType", priority, "transferEmployeeId", address, "mapLatitude", "mapLongitude", "locationUrl",
			"bookingType", "workLocation", "internalEmployeeName", "internalEmployeePhone", "internalDepartment", "internalApproved",
			"internalDepartmentId", "internalHeadId", "internalHrNote",
			"deviceCount", "solarSystemId", "solarMonthlyKwh", "updatedAt")
		VALUES (:id, :code, :sequenceNumber, :customerId, :serviceId, :notes, :vehicleType, :priority, :transferEmployeeId, :address, :mapLatitude, :mapLongitude, :locationUrl,
			:bookingType, :workLocation, :internalEmployeeName, :internalEmployeePhone, :internalDepartment, :internalApproved,
			:internalDepartmentId, :internalHeadId, :internalHrNote,
			:deviceCount, :solarSystemId, :solarMonthlyKwh, now())
	`, b)
	return err
}

// SetServices يحدّث قائمة خدمات الحجز (يستبدلها بالكامل). أول خدمة بالقائمة
// تصير الخدمة الرئيسية بعمود serviceId حتى الشاشات القديمة تضل تشتغل.
func (r *BookingRepository) SetServices(bookingID string, serviceIDs []string) error {
	tx, err := r.db.Beginx()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(`DELETE FROM "BookingService" WHERE "bookingId" = $1`, bookingID); err != nil {
		return err
	}
	seen := map[string]bool{}
	var primary *string
	for _, sid := range serviceIDs {
		if sid == "" || seen[sid] {
			continue
		}
		seen[sid] = true
		if primary == nil {
			v := sid
			primary = &v
		}
		if _, err := tx.Exec(`
			INSERT INTO "BookingService" ("bookingId", "serviceId") VALUES ($1, $2)
			ON CONFLICT DO NOTHING`, bookingID, sid); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE "Booking" SET "serviceId" = $2, "updatedAt" = now() WHERE id = $1`,
		bookingID, primary); err != nil {
		return err
	}
	return tx.Commit()
}

// ServiceIDsFor يرجّع معرّفات خدمات الحجز بالترتيب.
func (r *BookingRepository) ServiceIDsFor(bookingID string) ([]string, error) {
	ids := []string{}
	err := r.db.Select(&ids, `
		SELECT "serviceId" FROM "BookingService" WHERE "bookingId" = $1 ORDER BY "createdAt"`, bookingID)
	return ids, err
}

func (r *BookingRepository) Confirm(id string, req model.ConfirmBookingRequest, scheduledAt *string) error {
	res, err := r.db.Exec(`
		UPDATE "Booking" SET
			status = 'CONFIRMED',
			"confirmedByName" = COALESCE($2, "confirmedByName"),
			"confirmedByEmployeeId" = COALESCE($3, "confirmedByEmployeeId"),
			"adminNotes" = COALESCE($4, "adminNotes"),
			"transferToProjects" = $5,
			-- وقت التحويل لتنسيق الحجوزات — أول مرة بس، ما ينداس بإعادة التثبيت
			"confirmedAt" = COALESCE("confirmedAt", now()),
			"quotedPrice" = COALESCE($6, "quotedPrice"),
			address = COALESCE($7, address),
			"scheduledAt" = COALESCE($8::timestamp, "scheduledAt"),
			"scheduledEndAt" = COALESCE($8::timestamp + interval '1 hour', "scheduledEndAt"),
			-- نفس القاعدة: أي مكان يحط موعد يلغي علم الانتظار
			"awaitingReschedule" = CASE WHEN $8::timestamp IS NULL
			                            THEN "awaitingReschedule" ELSE false END,
			-- التثبيت يعني الزبون رد: يطلع من «بانتظار موافقة الزبون/ما رد»
			-- وبلاها يبقى عالق بالمحطة ومخفي عن الحجوزات (شكوى (ع) 10-10)
			"waitingSince" = NULL, "waitingNote" = NULL, "waitingById" = NULL,
			"waitingKind" = NULL, "lastWaitingReminderAt" = NULL, "waitingReminderCount" = 0
		-- (فحص 10-11) الحجز المنجز أو الملغي ما يرجع «مثبّت» بالغلط
		WHERE id = $1 AND status NOT IN ('COMPLETED', 'CANCELLED')
	`, id, req.ConfirmedByName, req.ConfirmedByEmployeeID, req.AdminNotes, req.TransferToProjects, req.QuotedPrice, req.Address, scheduledAt)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("الحجز منجز أو ملغي — ما ينثبّت")
	}
	return nil
}

// MarkConfirmationContacted يسجّل لحظة "تم" الإداري بعد ما اتصل بالزبون وأكّد
// معه الموعد/الاتفاق — قبل الضغط الفعلي على "تثبيت" (Confirm). هذا يفصل خطوة
// "تواصلت مع الزبون وأقفلت الاتفاق" عن تغيير حالة الحجز نفسها، حتى يقدر المراقب
// (بصلاحية crew_management) يدقق هل الإداري فعلاً تواصل قبل ما يثبّت الحجز.
func (r *BookingRepository) MarkConfirmationContacted(id, byEmployeeID string) error {
	_, err := r.db.Exec(`
		UPDATE "Booking" SET "confirmationContactedAt" = now(), "confirmationContactedById" = $2
		WHERE id = $1
	`, id, byEmployeeID)
	return err
}

func (r *BookingRepository) UpdateDetails(id string, req model.UpdateBookingDetailsRequest) error {
	_, err := r.db.Exec(`
		UPDATE "Booking" SET
			"quotedPrice" = CASE WHEN $12::boolean THEN $2 ELSE "quotedPrice" END, -- (11-07) چان يمسحه بكل حفظ
			address = COALESCE($3, address),
			"assignedVehicle" = COALESCE($4, "assignedVehicle"),
			"mapLocation" = COALESCE($5, "mapLocation"),
			"mapLatitude" = COALESCE($6, "mapLatitude"),
			"mapLongitude" = COALESCE($7, "mapLongitude"),
			"expenseResponsibleId" = COALESCE($8, "expenseResponsibleId"),
			"locationUrl" = COALESCE($9, "locationUrl"),
			"internalHrNote" = COALESCE($10, "internalHrNote"),
			shift = CASE
				WHEN $11::text IS NULL THEN shift
				WHEN $11::text = '' THEN NULL
				ELSE $11::"Shift"
			END
		WHERE id = $1
	`, id, req.QuotedPrice, req.Address, req.AssignedVehicle, req.MapLocation, req.MapLatitude, req.MapLongitude, req.ExpenseResponsibleID, req.LocationUrl, req.InternalHrNote, req.Shift, req.QuotedPriceSent)
	return err
}

func (r *BookingRepository) ScheduleLog(bookingID string) ([]model.ScheduleChangeLog, error) {
	logs := []model.ScheduleChangeLog{}
	err := r.db.Select(&logs, `SELECT * FROM "ScheduleChangeLog" WHERE "bookingId" = $1 ORDER BY "createdAt" DESC`, bookingID)
	if err != nil {
		return nil, err
	}
	for i := range logs {
		var e model.Employee
		if err := r.db.Get(&e, `SELECT * FROM "Employee" WHERE id = $1`, logs[i].ChangedByID); err == nil {
			logs[i].ChangedBy = &e
		}
	}
	return logs, nil
}

// TouchLastEdited يسجّل مين آخر موظف عدّل تفاصيل/تكليف الحجز — منفصل عن "من أكّده".
func (r *BookingRepository) TouchLastEdited(id, editorID string) error {
	if editorID == "" {
		return nil
	}
	_, err := r.db.Exec(`UPDATE "Booking" SET "lastEditedById" = $2, "lastEditedAt" = now() WHERE id = $1`, id, editorID)
	return err
}

// StartWithResponseTime يبدأ العمل ويحسب كم دقيقة أخذ الفنيون بعد ما تيم ليدر جهّز
// المواد ولحد ما فعلاً بدأوا الشغل — حتى نعرف مين ضيّع وقت.
func (r *BookingRepository) StartWithResponseTime(id string) error {
	res, err := r.db.Exec(`
		UPDATE "Booking" SET
			status = 'IN_PROGRESS',
			"startedAt" = COALESCE("startedAt", now()),
			"responseMinutes" = CASE
				WHEN "materialsReadyAt" IS NOT NULL AND "responseMinutes" IS NULL
				THEN GREATEST(0, EXTRACT(EPOCH FROM (now() - "materialsReadyAt"))::int / 60)
				ELSE "responseMinutes"
			END
		WHERE id = $1 AND status NOT IN ('COMPLETED', 'CANCELLED')
		  AND (`+bookingHasCrewSQL+`)
	`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var finished bool
		if err := r.db.Get(&finished, `SELECT status IN ('COMPLETED','CANCELLED') FROM "Booking" WHERE id = $1`, id); err != nil {
			return errors.New("الحجز غير موجود")
		}
		if finished {
			return errors.New("الحجز منجز أو ملغي — ما يبدي")
		}
		return ErrBookingNoCrew
	}
	return nil
}

// ErrBookingNoCrew: بند ٨أ — ما نبدي حجز ماكو أحد برقبته (حتى ما يصير «قيد التنفيذ» وما ينحسب لأحد).
var ErrBookingNoCrew = errors.New("لا يمكنك بدء العمل — الحجز ما زال بلا كادر أو مسؤول. عيّن فريقاً أولاً")

// bookingHasCrewSQL: الحجز بيه كادر أو ليدر أو مسؤول — أو شغل داخل الشركة (الورشة) ما يحتاج.
const bookingHasCrewSQL = `"workLocation" = 'IN_HOUSE'
		  OR EXISTS (SELECT 1 FROM "BookingAssignment" ba WHERE ba."bookingId" = "Booking".id)
		  OR "projectSupervisorId" IS NOT NULL
		  OR "expenseResponsibleId" IS NOT NULL
		  OR "handoverToId" IS NOT NULL`

// MarkArrived يسجّل لحظة وصول الفنيين لموقع الزبون (قبل بدء العمل فعلياً) — يُستخدم
// لاحقاً كبديل عن startedAt عند حساب عيّنات مدة العمل لو startedAt غير متوفر.
func (r *BookingRepository) MarkArrived(id string) error {
	_, err := r.db.Exec(`
		UPDATE "Booking" SET "arrivedAt" = COALESCE("arrivedAt", now()) WHERE id = $1
	`, id)
	return err
}

// StopWork يسجّل توقف العمل بسببه ومنو أوقفه. الحجز ما ينلغى — يضل
// شغّال ويكدر الليدر يكمّله بعدين، بس يبين «متوقف» للإداري.
func (r *BookingRepository) StopWork(id, reason, byEmployeeID string) error {
	_, err := r.db.Exec(`
		UPDATE "Booking"
		SET "workStoppedAt" = now(), "workStopReason" = $2, "workStoppedById" = $3, "updatedAt" = now()
		WHERE id = $1
	`, id, reason, byEmployeeID)
	return err
}

// ResumeWork يشيل علامة التوقف لمن يرجع الليدر يكمّل الشغل.
func (r *BookingRepository) ResumeWork(id string) error {
	_, err := r.db.Exec(`
		UPDATE "Booking"
		SET "workStoppedAt" = NULL, "workStopReason" = NULL, "workStoppedById" = NULL, "updatedAt" = now()
		WHERE id = $1
	`, id)
	return err
}

// SetMaterialsReady يسجّل لحظة تجهيز المواد من تيم ليدر الفريق، ويبدأ عدّاد الاستجابة
func (r *BookingRepository) SetMaterialsReady(id, byEmployeeID string) error {
	_, err := r.db.Exec(`
		UPDATE "Booking" SET "materialsReadyAt" = now(), "materialsReadyById" = $2
		WHERE id = $1
	`, id, byEmployeeID)
	return err
}

// Complete يقفل الحجز — ويسجّل **طلعة الإنجاز**.
//
// ⚠️ الطلعة الأخيرة (الي خلّصت الشغل) ما إلها تقرير إنجاز جزئي، فلو
// ما سجّلناها هنا تنفقد من الإنتاجية بالكامل: حجز خلص بطلعة وحدة
// ينحسب صفر طلعات لكادره.
//
// وبمعاملة وحدة مع تحديث الحجز: حجز ينقفل بلا طلعة يعني شغل صار
// وما ينحسب لأحد.
func (r *BookingRepository) Complete(id string, req model.CompleteBookingRequest) error {
	tx, err := r.db.Beginx()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	// (فحص 10-11) ضغطة «تم» مرتين، أو على حجز ملغي، چانت تسجّل طلعتين
	// والكادر ياخذ إنجاز مضاعف — هسه الحجز المنجز/الملغي ما ينقفل ثاني.
	// ويطلع من محطات الانتظار (علم الانتظار ينمسح ويا الإنجاز).
	res, err := tx.Exec(`
		UPDATE "Booking" SET
			status = 'COMPLETED',
			"completedAt" = now(),
			"completionNotes" = COALESCE($2, "completionNotes"),
			"amountCollected" = COALESCE($3, "amountCollected"),
			"advancePaid" = COALESCE($4, "advancePaid"),
			"workLocation" = COALESCE(NULLIF($5,''), "workLocation"),
			"waitingSince" = NULL, "waitingKind" = NULL, "waitingNote" = NULL, "waitingById" = NULL,
			"awaitingReschedule" = false
		WHERE id = $1 AND status NOT IN ('COMPLETED', 'CANCELLED')
	`, id, req.CompletionNotes, req.AmountCollected, req.AdvancePaid, workLocationOrEmpty(req.WorkLocation))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("الحجز منجز أو ملغي من قبل")
	}

	if _, err = recordVisitTx(tx, id, "DONE", nil, nil); err != nil {
		return err
	}
	return tx.Commit()
}

// SettleLegacy يقفل حجز قديم «تم الإنجاز بدون تفاصيل».
//
// «هذني حجوزات قديمة احنا مشتغّليهن وما نعرف الكادر الي طلع ولا
// التكلفة… نريده ينكتب عليه تم الإنجاز بشكل كامل بدون تفاصيل».
//
// ⚠️ **ما نسجّل طلعة** بعكس الإنجاز العادي: الطلعة تعني «هذول ناس
// طلعوا بهذا اليوم»، وإحنا ما نعرف منو طلع. لو سجّلناها بالكادر
// الحالي (أو بلا كادر) نكون كتبنا تاريخاً ما صار، وإنتاجية موظف
// تنبني على تخمين — وهذا بالضبط عكس الي انبنت عشانه الطلعات.
//
// ⚠️ وما نلمس المبالغ: المبلغ المجهول يبقى فاضي مو صفر. الصفر رقم
// يدخل بالحسابات ويكذب، والفراغ يگول «ما نعرف» بصراحة.
// SettleOldImports (دازاي 10-26) أي حجز استيراد تاريخي (OLD-) ينحسب «تم» — نفس
// ترحيل 0399، حتى الي يستورد بعدين ما يطلع بطوابير الورق. يرجّع العدد.
func (r *BookingRepository) SettleOldImports() (int64, error) {
	res, err := r.db.Exec(`UPDATE "Booking" SET
			status = 'COMPLETED',
			"completedAt" = COALESCE("completedAt", "createdAt"),
			"settledLegacyAt" = now(),
			"settledLegacyNote" = 'من النظام القديم — يعتبر تم (قرار دازاي 10-26)',
			"awaitingReschedule" = false,
			"waitingSince" = NULL,
			"waitingKind" = NULL,
			"amountVerified" = true, -- (ع) 11-04: OLD يعتبر مدقق
			"updatedAt" = now()
		WHERE code LIKE 'OLD-%' AND "settledLegacyAt" IS NULL
		  AND "archivedAt" IS NULL AND status <> 'CANCELLED'`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (r *BookingRepository) SettleLegacy(id, byEmployeeID, note string) error {
	res, err := r.db.Exec(`
		UPDATE "Booking" SET
			status = 'COMPLETED',
			"completedAt" = COALESCE("completedAt", now()),
			"settledLegacyAt" = now(),
			"settledLegacyById" = $2,
			"settledLegacyNote" = NULLIF($3, ''),
			"awaitingReschedule" = false,
			"waitingSince" = NULL,
			"waitingKind" = NULL,
			"updatedAt" = now()
		WHERE id = $1 AND status NOT IN ('COMPLETED', 'CANCELLED') AND "archivedAt" IS NULL
	`, id, byEmployeeID, note)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("الحجز منجز أو ملغى أو غير موجود")
	}
	return nil
}

func (r *BookingRepository) Verify(id string) error {
	_, err := r.db.Exec(`UPDATE "Booking" SET "amountVerified" = true WHERE id = $1`, id)
	return err
}

// Unverify يرجّع الحجز لحالة «بانتظار التدقيق» بعد ما انتأشر مدقّق.
// التدقيق جان قرار نهائي ما إله رجعة: أي غلط بالمبلغ أو بالمستلم
// يبقى محبوس بالسجل، والمدقق ما يكدر يرجع يصحّحه. مدير النظام لازم
// يكدر يفتحه من جديد.
func (r *BookingRepository) Unverify(id string) error {
	_, err := r.db.Exec(`UPDATE "Booking" SET "amountVerified" = false, "updatedAt" = now() WHERE id = $1`, id)
	return err
}

func (r *BookingRepository) SetSchedule(id, scheduledAt string) error {
	// النهاية تنحسب تلقائياً ساعة بعد البداية — ما ننطي الإداري خانة
	// ثانية يعبّيها، المدى ثابت والقاعدة وحدة بكل النظام.
	_, err := r.db.Exec(`
		UPDATE "Booking"
		SET "scheduledAt" = $2::timestamp,
		    "scheduledEndAt" = $2::timestamp + interval '1 hour',
		    -- تحديد موعد يلغي «مؤجل بلا موعد» — وإلا الحجز ياخذ موعد
		    -- ويضل مخفي من جدول اليوم وعالق بقائمة المؤجلة.
		    "awaitingReschedule" = false
		WHERE id = $1`, id, scheduledAt)
	return err
}

// MarkProjectExecution يفتح حجز المشاريع للمنسّق — ينتنادى لما المشروع
// يوصل مرحلة «٥. البدء بالتنفيذ».
//
// COALESCE مقصود: إعادة الدخول لنفس المرحلة ما تصفّر وقت الفتح الأول،
// وإلا «كم قعد المشروع بالإجراءات» يصير رقم كذب.
func (r *BookingRepository) MarkProjectExecution(bookingID string) error {
	_, err := r.db.Exec(`
		UPDATE "Booking"
		SET "projectExecutionAt" = COALESCE("projectExecutionAt", now()),
		    "updatedAt" = now()
		WHERE id = $1`, bookingID)
	return err
}

// ClearProjectExecution يرجّع الحجز لحالته قبل المشاريع — ينتنادى وية
// إرجاعه لكادر الشد، حتى ما يبقى عليه أثر مشروع انلغى.
func (r *BookingRepository) ClearProjectExecution(bookingID string) error {
	_, err := r.db.Exec(`
		UPDATE "Booking" SET "projectExecutionAt" = NULL, "updatedAt" = now() WHERE id = $1`, bookingID)
	return err
}

func (r *BookingRepository) SetSupervisor(id string, employeeID *string) error {
	_, err := r.db.Exec(`UPDATE "Booking" SET "projectSupervisorId" = $2, "expenseResponsibleId" = $2 WHERE id = $1`, id, employeeID)
	return err
}

func (r *BookingRepository) SetAdminNotes(id, notes string) error {
	_, err := r.db.Exec(`UPDATE "Booking" SET "adminNotes" = $2 WHERE id = $1`, id, notes)
	return err
}

func (r *BookingRepository) SetExpenseResponsible(id, employeeID string) error {
	_, err := r.db.Exec(`UPDATE "Booking" SET "expenseResponsibleId" = $2 WHERE id = $1`, id, employeeID)
	return err
}

func (r *BookingRepository) SetAssignedVehicle(id, vehicle string) error {
	_, err := r.db.Exec(`UPDATE "Booking" SET "assignedVehicle" = $2 WHERE id = $1`, id, vehicle)
	return err
}

func (r *BookingRepository) CreateScheduleLog(bookingID, changedByID string, oldTime *string, newTime string) error {
	_, err := r.db.Exec(`
		INSERT INTO "ScheduleChangeLog" (id, "bookingId", "changedById", "oldTime", "newTime")
		VALUES (gen_random_uuid()::text, $1, $2, $3::timestamp, $4::timestamp)
	`, bookingID, changedByID, oldTime, newTime)
	return err
}

// UpsertAssignment يعيّن كادر على حجز، ويسجّل منو الإداري الي كلّفه —
// بدون هذا التسجيل ما نعرف منو نحاسب لو تأخر ورق الحجز.
func (r *BookingRepository) UpsertAssignment(bookingID, employeeID, role, assignedByID string) error {
	var by any
	if assignedByID != "" {
		by = assignedByID
	}
	_, err := r.db.Exec(`
		INSERT INTO "BookingAssignment" (id, "bookingId", "employeeId", role, "assignedById")
		VALUES (gen_random_uuid()::text, $1, $2, $3, $4)
		ON CONFLICT ("bookingId", role) DO UPDATE
			SET "employeeId" = EXCLUDED."employeeId",
			    "assignedById" = COALESCE(EXCLUDED."assignedById", "BookingAssignment"."assignedById")
	`, bookingID, employeeID, role, by)
	return err
}

// RemoveAssignment يشيل موظف من خانة كادر بحجز.
//
// «مرات من أخلي كادر للحجز أريد ألغي الكادر».
//
// ⚠️ ما كان موجود أبداً: `UpsertAssignment` تكدر **تبدّل** الموظف
// بالخانة بس ما تكدر تفرّغها، و`Assign` ترفض المعرّف الفارغ قبل ما
// توصلها. يعني الإداري الي يكلّف موظف بالغلط ما عنده أي طريق يشيله
// — يبدّله بواحد ثاني وبس، والحجز يبقى بكادر ما يخصه.
func (r *BookingRepository) RemoveAssignment(bookingID, role string) error {
	_, err := r.db.Exec(`
		DELETE FROM "BookingAssignment" WHERE "bookingId" = $1 AND role = $2
	`, bookingID, role)
	return err
}

// ActiveCountByLeader يرجّع لكل تيم ليدر عدد حجوزاته الشغّالة (مو منجزة
// ولا ملغاة) — يستخدمها فحص عدالة التوزيع.
func (r *BookingRepository) ActiveCountByLeader() (counts map[string]int, names map[string]string, err error) {
	rows := []struct {
		ID    string `db:"id"`
		Name  string `db:"name"`
		Count int    `db:"cnt"`
	}{}
	err = r.db.Select(&rows, `
		SELECT e.id, e.name, COUNT(b.id) FILTER (
			WHERE b.status NOT IN ('COMPLETED', 'CANCELLED')`+BookingCountableAndSQL(`b`)+`
		) AS cnt
		FROM "Employee" e
		LEFT JOIN "Booking" b ON (
			b."projectSupervisorId" = e.id
			OR EXISTS (SELECT 1 FROM "BookingAssignment" ba
			           WHERE ba."bookingId" = b.id AND ba."employeeId" = e.id)
		)
		WHERE e."isLeader" = true AND e.status = 'ACTIVE'
		GROUP BY e.id, e.name
	`)
	if err != nil {
		return nil, nil, err
	}
	counts = map[string]int{}
	names = map[string]string{}
	for _, r0 := range rows {
		counts[r0.ID] = r0.Count
		names[r0.ID] = r0.Name
	}
	return counts, names, nil
}

func (r *BookingRepository) ListAssignments(bookingID string) ([]model.BookingAssignment, error) {
	assignments := []model.BookingAssignment{}
	err := r.db.Select(&assignments, `SELECT * FROM "BookingAssignment" WHERE "bookingId" = $1`, bookingID)
	return assignments, err
}

// LastVisitOnlySQL (ك 11-28، دازاي: «الحجز حتى لو جزء أكثر من مرة يبقى حجز
// واحد») — يخلّي طلعة الموظف **الأخيرة** على الحجز بس هي الي تنعدّ. الجزئي
// اليوم والإكمال باچر = حجز واحد منجز (بيوم الإكمال)، فيطابق عدد المدقّق والمقيَّم.
func LastVisitOnlySQL(vc, v string) string {
	return ` AND NOT EXISTS (SELECT 1 FROM "BookingVisitCrew" lvc JOIN "BookingVisit" lv ON lv.id = lvc."visitId"
		WHERE lvc."employeeId" = ` + vc + `."employeeId" AND lv."bookingId" = ` + v + `."bookingId"
		  AND (lv."occurredAt", lv.id) > (` + v + `."occurredAt", ` + v + `.id))`
}

// CountCompletedForEmployeeMonth إنتاجية موظف بشهر — **بالطلعات**.
//
// ═══ ليش انتغيّر العدّ ═══
//
// «شلون يطلع الموظف ليوم للحجز وينطي إنجاز جزئي؟ … أريد كل مرة
// طلعناله تنحسب حجز للموظف. المشكلة الي تصير هسه إن الطلعة الأولى
// تختفي ويُحسب بس الطلعة الثانية — إنتاجية الموظف بالضيم».
//
// العدّ القديم كان: احسب **الحجوزات** المنجزة المربوطة بالموظف عبر
// `BookingAssignment`. وهذا يظلم مرتين:
//
//	١) `BookingAssignment` جدول **الحالة الحالية** — صف واحد لكل دور.
//	   لمن الإداري يبدّل الكادر للطلعة الثانية، الكادر الأول ينمحي
//	   من الحجز وكأنه ما طلع أبداً.
//	٢) وحتى لو ما تبدّل: أربع طلعات على نفس الحجز = حجز واحد بالعدّ.
//
// هسه العدّ من `BookingVisit`: كل طلعة تنعدّ لكادرها الي طلع بيها،
// بلا فرق إذا خلّصت الحجز أو قفلت يوم شغل.
func (r *BookingRepository) CountCompletedForEmployeeMonth(employeeID, monthPrefix string) (int, error) {
	var count int
	err := r.db.Get(&count, `
		SELECT (SELECT COUNT(*) FROM "BookingVisitCrew" vc
		JOIN "BookingVisit" v ON v.id = vc."visitId"
		JOIN "Booking" b ON b.id = v."bookingId"
		WHERE vc."employeeId" = $1 AND company_period(baghdad_date(v."occurredAt")) = $2
		  AND b.status::text <> 'CANCELLED'`+BookingCountableAndSQL("b")+LastVisitOnlySQL("vc", "v")+`)
		-- (11-19 «٠ من ٣٣») الحجز المنجز المسند إله بلا زيارة مسجّلة بيها اسمه ينحسب هم
		+ (SELECT COUNT(DISTINCT b.id) FROM "BookingAssignment" a JOIN "Booking" b ON b.id = a."bookingId"
		WHERE a."employeeId" = $1 AND b.status::text IN ('COMPLETED','PARTIAL') AND b."completedAt" IS NOT NULL
		  AND company_period(baghdad_date(b."completedAt")) = $2`+BookingCountableAndSQL("b")+`
		  AND NOT EXISTS (SELECT 1 FROM "BookingVisitCrew" vc JOIN "BookingVisit" v ON v.id = vc."visitId"
		                  WHERE v."bookingId" = b.id AND vc."employeeId" = $1))
	`, employeeID, monthPrefix)
	return count, err
}

// CountInHouseForEmployeeMonth الأعمال الي خلصها الموظف *داخل الشركة*
// خلال الشهر، وأسماء أنواعها (الخدمات) — عمودين بالإحصائية الشهرية.
func (r *BookingRepository) CountInHouseForEmployeeMonth(employeeID, monthPrefix string) (int, []string, error) {
	var rows []struct {
		Service *string `db:"service"`
		N       int     `db:"n"`
	}
	err := r.db.Select(&rows, `
		SELECT s.name AS service, COUNT(DISTINCT b.id) AS n
		FROM "Booking" b
		JOIN "BookingAssignment" ba ON ba."bookingId" = b.id
		LEFT JOIN "Service" s ON s.id = b."serviceId"
		WHERE ba."employeeId" = $1
		  AND b.status = 'COMPLETED'
		  AND b."workLocation" = 'IN_HOUSE'
		  AND company_period(baghdad_date(b."completedAt")) = $2`+BookingCountableAndSQL(`b`)+`
		GROUP BY s.name
		ORDER BY n DESC
	`, employeeID, monthPrefix)
	if err != nil {
		return 0, nil, err
	}
	total := 0
	types := []string{}
	for _, row := range rows {
		total += row.N
		if row.Service != nil && *row.Service != "" {
			types = append(types, *row.Service)
		}
	}
	return total, types, nil
}

// CountAssignedForEmployeeMonth يرجّع عدد كل الحجوزات المسندة لموظف معيّن خلال
// شهر معيّن، بكل الحالات (مثبت/ملغى/منجز...) — يُحسب حسب تاريخ الإنجاز أو
// الإلغاء الفعلي لو موجود، وإلا تاريخ الإسناد (createdAt) — مو الموعد
// المجدول، حتى تأجيل الموعد ما يغيّر الشهر الي تنحسب فيه.
func (r *BookingRepository) CountAssignedForEmployeeMonth(employeeID, monthPrefix string) (int, error) {
	var count int
	err := r.db.Get(&count, `
		SELECT COUNT(DISTINCT b.id) FROM "Booking" b
		JOIN "BookingAssignment" ba ON ba."bookingId" = b.id
		WHERE ba."employeeId" = $1
			AND company_period(baghdad_date(COALESCE(b."completedAt", b."createdAt"))) = $2`+BookingCountableAndSQL(`b`)+`
	`, employeeID, monthPrefix)
	return count, err
}

// CountMaintenanceForEmployeeMonth يرجّع عدد حجوزات الصيانة (bookingType =
// 'MAINTENANCE') المسندة لموظف معيّن خلال شهر معيّن.
func (r *BookingRepository) CountMaintenanceForEmployeeMonth(employeeID, monthPrefix string) (int, error) {
	var count int
	err := r.db.Get(&count, `
		SELECT COUNT(DISTINCT b.id) FROM "Booking" b
		JOIN "BookingAssignment" ba ON ba."bookingId" = b.id
		WHERE ba."employeeId" = $1 AND b."bookingType" = 'MAINTENANCE'
			AND company_period(baghdad_date(COALESCE(b."completedAt", b."createdAt"))) = $2`+BookingCountableAndSQL(`b`)+`
	`, employeeID, monthPrefix)
	return count, err
}

// CountFreeMaintenanceForEmployeeMonth يرجّع عدد حجوزات الصيانة المجانية (بدون
// تكلفة مقدّرة) المسندة لموظف معيّن خلال شهر معيّن.
func (r *BookingRepository) CountFreeMaintenanceForEmployeeMonth(employeeID, monthPrefix string) (int, error) {
	var count int
	err := r.db.Get(&count, `
		SELECT COUNT(DISTINCT b.id) FROM "Booking" b
		JOIN "BookingAssignment" ba ON ba."bookingId" = b.id
		WHERE ba."employeeId" = $1 AND b."bookingType" = 'MAINTENANCE'
			AND (b."quotedPrice" IS NULL OR b."quotedPrice" = 0)
			AND company_period(baghdad_date(COALESCE(b."completedAt", b."createdAt"))) = $2`+BookingCountableAndSQL(`b`)+`
	`, employeeID, monthPrefix)
	return count, err
}

// CountCompletedForEmployeeRange نفس CountCompletedForEmployeeMonth لكن لمدى
// تاريخ حر (from/to بصيغة "YYYY-MM-DD").
func (r *BookingRepository) CountCompletedForEmployeeRange(employeeID, from, to string) (int, error) {
	var count int
	err := r.db.Get(&count, `
		SELECT COUNT(DISTINCT b.id) FROM "Booking" b
		JOIN "BookingAssignment" ba ON ba."bookingId" = b.id
		WHERE ba."employeeId" = $1 AND b.status = 'COMPLETED' AND b."completedAt" IS NOT NULL
			AND baghdad_date(b."completedAt") BETWEEN $2::date AND $3::date`+BookingCountableAndSQL(`b`)+`
	`, employeeID, from, to)
	return count, err
}

// CountAssignedForEmployeeRange نفس CountAssignedForEmployeeMonth لكن لمدى
// تاريخ حر.
func (r *BookingRepository) CountAssignedForEmployeeRange(employeeID, from, to string) (int, error) {
	var count int
	err := r.db.Get(&count, `
		SELECT COUNT(DISTINCT b.id) FROM "Booking" b
		JOIN "BookingAssignment" ba ON ba."bookingId" = b.id
		WHERE ba."employeeId" = $1
			AND baghdad_date(COALESCE(b."completedAt", b."createdAt")) BETWEEN $2::date AND $3::date`+BookingCountableAndSQL(`b`)+`
	`, employeeID, from, to)
	return count, err
}

// CountMaintenanceForEmployeeRange نفس CountMaintenanceForEmployeeMonth لكن
// لمدى تاريخ حر.
func (r *BookingRepository) CountMaintenanceForEmployeeRange(employeeID, from, to string) (int, error) {
	var count int
	err := r.db.Get(&count, `
		SELECT COUNT(DISTINCT b.id) FROM "Booking" b
		JOIN "BookingAssignment" ba ON ba."bookingId" = b.id
		WHERE ba."employeeId" = $1 AND b."bookingType" = 'MAINTENANCE'
			AND baghdad_date(COALESCE(b."completedAt", b."createdAt")) BETWEEN $2::date AND $3::date`+BookingCountableAndSQL(`b`)+`
	`, employeeID, from, to)
	return count, err
}

// CountFreeMaintenanceForEmployeeRange نفس CountFreeMaintenanceForEmployeeMonth
// لكن لمدى تاريخ حر.
func (r *BookingRepository) CountFreeMaintenanceForEmployeeRange(employeeID, from, to string) (int, error) {
	var count int
	err := r.db.Get(&count, `
		SELECT COUNT(DISTINCT b.id) FROM "Booking" b
		JOIN "BookingAssignment" ba ON ba."bookingId" = b.id
		WHERE ba."employeeId" = $1 AND b."bookingType" = 'MAINTENANCE'
			AND (b."quotedPrice" IS NULL OR b."quotedPrice" = 0)
			AND baghdad_date(COALESCE(b."completedAt", b."createdAt")) BETWEEN $2::date AND $3::date`+BookingCountableAndSQL(`b`)+`
	`, employeeID, from, to)
	return count, err
}

// dailyDateExpr هو نفس منطق "relevantDate" المعتمد بصفحة الحجوزات: الموعد
// المحدد (scheduledAt) وإلا تاريخ التسجيل (createdAt) — حتى الإحصائية اليومية
// تلتقط الحجز باليوم الصحيح حتى لو تأجّل موعده لاحقاً.
const dailyDateExpr = `COALESCE(b."scheduledAt", b."createdAt")`

// dailyDayExpr «أي يوم؟» بتوقيت بغداد. ⚠️ لا تستعمل dailyDateExpr::date
// مباشرة: هذاك يعطي يوم غرينتش، فالحجز الي بعد منتصف الليل ينحسب على
// اليوم الي فات. (شوف schema_baghdad_date.go)
const dailyDayExpr = `baghdad_date(` + dailyDateExpr + `)`

// dailyHourExpr ساعة بغداد — تُستعمل بفرز صباحي/مسائي. بدونها «الصباح»
// يصير من ٣ الفجر لحد ٣ العصر بتوقيت بغداد.
const dailyHourExpr = `EXTRACT(HOUR FROM ` + dailyDateExpr + ` + interval '3 hours')`

// CountForDate يرجّع عدد كل الحجوزات (بكل الحالات) بتاريخ معيّن.
func (r *BookingRepository) CountForDate(date string) (int, error) {
	var count int
	// 🔴 المؤرشف والمطلوب حذفه مستثنيان: جدول اليوم ما يعرضهم، فلو
	// انعدّوا يطلع «١٢ حجز اليوم» والجدول يعرض ٩.
	err := r.db.Get(&count, `SELECT COUNT(*) FROM "Booking" b WHERE `+dailyDayExpr+` = $1::date
		AND `+BookingCountableSQL("b"), date)
	return count, err
}

// CountMorningEveningForDate يرجّع عدد الحجوزات الصباحية (قبل الساعة 12
// ظهراً) والمسائية بتاريخ معيّن.
func (r *BookingRepository) CountMorningEveningForDate(date string) (morning int, evening int, err error) {
	err = r.db.Get(&morning, `SELECT COUNT(*) FROM "Booking" b WHERE `+dailyDayExpr+` = $1::date AND `+dailyHourExpr+` < 12
		AND `+BookingCountableSQL("b"), date)
	if err != nil {
		return 0, 0, err
	}
	err = r.db.Get(&evening, `SELECT COUNT(*) FROM "Booking" b WHERE `+dailyDayExpr+` = $1::date AND `+dailyHourExpr+` >= 12
		AND `+BookingCountableSQL("b"), date)
	return morning, evening, err
}

// CountDistinctCrewForDate يرجّع عدد الموظفين المميزين المكلّفين بأي حجز
// بتاريخ معيّن (الكادر الي طلع للحجوزات).
func (r *BookingRepository) CountDistinctCrewForDate(date string) (int, error) {
	var count int
	err := r.db.Get(&count, `
		SELECT COUNT(DISTINCT ba."employeeId") FROM "Booking" b
		JOIN "BookingAssignment" ba ON ba."bookingId" = b.id
		WHERE `+dailyDayExpr+` = $1::date`+BookingCountableAndSQL(`b`)+`
	`, date)
	return count, err
}

// CountDistinctVehiclesForDate يرجّع عدد السيارات المميزة المستخدمة بحجوزات
// تاريخ معيّن.
func (r *BookingRepository) CountDistinctVehiclesForDate(date string) (int, error) {
	var count int
	err := r.db.Get(&count, `
		SELECT COUNT(DISTINCT b."assignedVehicle") FROM "Booking" b
		WHERE `+dailyDayExpr+` = $1::date AND b."assignedVehicle" IS NOT NULL AND b."assignedVehicle" != ''`+BookingCountableAndSQL(`b`)+`
	`, date)
	return count, err
}

// AssignedAndCompletedForEmployeeOnDate يرجّع عدد الحجوزات المكلّف بيها موظف
// معيّن بتاريخ معيّن، وشكد منهن أنجزهن فعلاً.
func (r *BookingRepository) AssignedAndCompletedForEmployeeOnDate(employeeID, date string) (assigned int, completed int, err error) {
	err = r.db.Get(&assigned, `
		SELECT COUNT(DISTINCT b.id) FROM "Booking" b
		JOIN "BookingAssignment" ba ON ba."bookingId" = b.id
		WHERE ba."employeeId" = $1 AND `+dailyDayExpr+` = $2::date`+BookingCountableAndSQL(`b`)+`
	`, employeeID, date)
	if err != nil {
		return 0, 0, err
	}
	// المنجز اليوم = طلعات اليوم، مو حجوزات اليوم: الفني الي طلع
	// وقفل يوم شغل على حجز ما خلص، شغل يوم كامل.
	err = r.db.Get(&completed, `
		SELECT COUNT(*) FROM "BookingVisitCrew" vc
		JOIN "BookingVisit" v ON v.id = vc."visitId"
		JOIN "Booking" b ON b.id = v."bookingId"
		WHERE vc."employeeId" = $1 AND (v."occurredAt" AT TIME ZONE 'Asia/Baghdad')::date = $2::date`+BookingCountableAndSQL(`b`)+LastVisitOnlySQL("vc", "v")+`
	`, employeeID, date)
	return assigned, completed, err
}

// CountEnteredThisWeekForEmployee يرجّع عدد الحجوزات الي أدخلها موظف مبيعات
// بالنظام (createdAt) خلال آخر 7 أيام — يُستخدم لقياس إنتاجية موظف المبيعات.
func (r *BookingRepository) CountEnteredThisWeekForEmployee(transferEmployeeID string) (int, error) {
	var count int
	err := r.db.Get(&count, `
		SELECT COUNT(*) FROM "Booking"
		WHERE "transferEmployeeId" = $1 AND "createdAt" >= now() - interval '7 days'
		  AND `+BookingCountableSQL(`"Booking"`)+`
	`, transferEmployeeID)
	return count, err
}

// CountCompletedForEmployeeLast7Days إنتاجية الأسبوع — بالطلعات كمان
// (نفس سبب `CountCompletedForEmployeeMonth`).
func (r *BookingRepository) CountCompletedForEmployeeLast7Days(employeeID string) (int, error) {
	var count int
	err := r.db.Get(&count, `
		SELECT COUNT(*) FROM "BookingVisitCrew" vc
		JOIN "BookingVisit" v ON v.id = vc."visitId"
		WHERE vc."employeeId" = $1 AND v."occurredAt" >= now() - interval '7 days'`+LastVisitOnlySQL("vc", "v")+`
	`, employeeID)
	return count, err
}

// CrewMatesForEmployee يرجّع كل الموظفين المميزين الي طلعوا مع موظف معيّن
// بنفس الحجز (عبر BookingAssignment) — يُستخدم لتقييد "تقييم فريقي" بالليدر
// على زملاء حجوزاته الفعليين بس، مو كل الموظفين بالنظام.
func (r *BookingRepository) CrewMatesForEmployee(employeeID string) ([]model.EmployeeBrief, error) {
	mates := []model.EmployeeBrief{}
	err := r.db.Select(&mates, `
		SELECT DISTINCT e.id, e.name FROM "BookingAssignment" ba
		JOIN "BookingAssignment" mine ON mine."bookingId" = ba."bookingId" AND mine."employeeId" = $1
		JOIN "Employee" e ON e.id = ba."employeeId"
		WHERE ba."employeeId" != $1
	`, employeeID)
	return mates, err
}

func (r *BookingRepository) EmployeeHasSkillForService(employeeID, serviceID string) (bool, error) {
	var count int
	err := r.db.Get(&count, `
		SELECT COUNT(*) FROM "EmployeeSkill" es
		JOIN "Skill" sk ON sk.id = es."skillId"
		WHERE es."employeeId" = $1 AND es."canPerform" = true AND sk."serviceId" = $2
	`, employeeID, serviceID)
	return count > 0, err
}

// ReturnToCrew يرجّع حجز محوّل لإدارة المشاريع رجعة لكادر الشد — يستخدمه
// مدير المشاريع لما يفتح تفاصيل الحجز ويلكاه مو مال مشروع أصلاً. الحجز يبقى
// مثبّتاً (CONFIRMED)، بس ينشال من قائمة "بانتظار الاستلام كمشروع".
func (r *BookingRepository) ReturnToCrew(id string, note *string, byID string) error {
	_, err := r.db.Exec(`
		UPDATE "Booking" SET
			"transferToProjects" = false,
			"returnedFromProjectsAt" = now(), "returnedFromProjectsNote" = NULLIF($2::text, ''),
			"returnedFromProjectsById" = NULLIF($3, ''), "returnHandledAt" = NULL, "returnHandledById" = NULL,
			"adminNotes" = CASE
				WHEN $2::text IS NULL OR $2::text = '' THEN "adminNotes"
				ELSE COALESCE("adminNotes" || E'\n', '') || 'أُعيد لكادر الشد: ' || $2::text
			END
		WHERE id = $1 AND "transferToProjects" = true
	`, id, note, byID)
	return err
}

// ReturnedFromProjects الحجوزات الي رجعت من إدارة المشاريع وبعد ما استلمها المنسّق.
type ReturnedFromProjectsRow struct {
	ID         string     `db:"id" json:"id"`
	Code       string     `db:"code" json:"code"`
	Customer   *string    `db:"customer" json:"customer"`
	Phone      *string    `db:"phone" json:"phone"`
	Status     string     `db:"status" json:"status"`
	ReturnedAt time.Time  `db:"returnedAt" json:"returnedAt"`
	Note       *string    `db:"note" json:"note"`
	By         *string    `db:"by" json:"by"`
	Scheduled  *time.Time `db:"scheduledAt" json:"scheduledAt"`
}

func (r *BookingRepository) ReturnedFromProjects() ([]ReturnedFromProjectsRow, error) {
	rows := []ReturnedFromProjectsRow{}
	err := r.db.Select(&rows, `SELECT b.id, b.code, c.name AS customer, c.phone, b.status::text AS status,
		b."returnedFromProjectsAt" AS "returnedAt", b."returnedFromProjectsNote" AS note, e.name AS by, b."scheduledAt"
		FROM "Booking" b LEFT JOIN "Customer" c ON c.id = b."customerId" LEFT JOIN "Employee" e ON e.id = b."returnedFromProjectsById"
		WHERE b."returnedFromProjectsAt" IS NOT NULL AND b."returnHandledAt" IS NULL AND NOT b."transferToProjects"
		  AND b."archivedAt" IS NULL AND b.status::text NOT IN ('COMPLETED', 'CANCELLED')
		ORDER BY b."returnedFromProjectsAt"`)
	return rows, err
}

// HandleReturn المنسّق استلم الحجز الراجع — ينشال من المحطة.
func (r *BookingRepository) HandleReturn(id, byID string) (bool, error) {
	res, err := r.db.Exec(`UPDATE "Booking" SET "returnHandledAt" = now(), "returnHandledById" = $2
		WHERE id = $1 AND "returnedFromProjectsAt" IS NOT NULL AND "returnHandledAt" IS NULL`, id, byID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// BookingPartySQL شرط «الموظف طرف بهذا الحجز» — تعريف **واحد**
// يستعمله فحص الصلاحية (`IsAssignedTo`) وترشيح القوائم سوه.
//
// ⚠️ نسختان تتفرّقان بأول تعديل: يصير موظف **يشوف** حجزاً وما يكدر
// يشتغل عليه، أو العكس — يشتغل على حجز ما يفروض يشوفه.
//
// ⚠️ `n` رقم المعامل الي بيه معرّف الموظف — النادي هو الي يحدده.
// چان الرقم مثبَّتاً على `$2` فاضطر النادي يحجز `$1` فارغاً، وبوستكرس
// يرفض استعلاماً يشير لـ`$2` بلا ما يستعمل `$1`: «there is no
// parameter $2». التمرير يشيل الحيلة من أصلها.
// (11-04 — محرك الصلاحيات) تعريف واحد لـ«طرف بالحجز»: قائمة «حجوزاتي» و«يگدر
// يشتغل عليه» صاروا نفس الشرط — قبل جان القائمة تنسى المحوَّل ومشرف الكشف،
// والشغل ينسى المستلم.
func BookingPartySQL(q string, n int) string {
	p := fmt.Sprintf("$%d", n)
	return `(` + q + `."expenseResponsibleId" = ` + p + `
			OR ` + q + `."projectSupervisorId" = ` + p + `
			OR ` + q + `."transferEmployeeId" = ` + p + `
			OR ` + q + `."inspectionSupervisorId" = ` + p + `
			OR ` + q + `."handoverToId" = ` + p + `
			OR EXISTS (
				SELECT 1 FROM "BookingAssignment" ba
				WHERE ba."bookingId" = ` + q + `.id AND ba."employeeId" = ` + p + `
			))`
}

// ReconcileExpenseResponsible يرجّع «المسؤول عن المصاريف» للي فعلاً بالكادر:
// الليدر المكلّف أولاً، وإلا الفني الوحيد، وإلا يبقى فاضي. ما يلمس المشرف
// (SetSupervisor يحطه بقصد) ولا مسؤولاً بعده مكلّف وماكو ليدر أحق منه.
func (r *BookingRepository) ReconcileExpenseResponsible(id string) error {
	_, err := r.db.Exec(`
		WITH want AS (
			SELECT COALESCE(
				(SELECT a."employeeId" FROM "BookingAssignment" a JOIN "Employee" e ON e.id = a."employeeId"
				  WHERE a."bookingId" = $1 AND e."isLeader" ORDER BY a.role LIMIT 1),
				(SELECT min(a."employeeId") FROM "BookingAssignment" a WHERE a."bookingId" = $1
				  HAVING count(*) = 1)) AS id
		)
		UPDATE "Booking" b SET "expenseResponsibleId" = (SELECT id FROM want)
		WHERE b.id = $1
		  AND b."expenseResponsibleId" IS DISTINCT FROM (SELECT id FROM want)
		  AND (b."expenseResponsibleId" IS NULL
		       OR (b."expenseResponsibleId" IS DISTINCT FROM b."projectSupervisorId"
		           AND (NOT EXISTS (SELECT 1 FROM "BookingAssignment" a WHERE a."bookingId" = b.id AND a."employeeId" = b."expenseResponsibleId")
		                OR NOT EXISTS (SELECT 1 FROM "Employee" e WHERE e.id = b."expenseResponsibleId" AND e."isLeader"))))
		  AND ((SELECT id FROM want) IS NOT NULL
		       OR NOT EXISTS (SELECT 1 FROM "BookingAssignment" a WHERE a."bookingId" = b.id AND a."employeeId" = b."expenseResponsibleId"))`, id)
	return err
}

// IsAssignedTo يفحص إذا الموظف مكلّف فعلاً بهذا الحجز — أساس التحقق قبل أي
// إجراء على مسار العمل (وصلت/بدأت/أنهيت). بدونه أي موظف مسجّل دخول يقدر
// "ينهي" حجز موظف ثاني أو يغيّر موعده (ثغرة IDOR).
//
// نعتبره مكلّفاً كذلك لو هو مسؤول المصاريف أو مشرف المشروع أو الي رحّل الحجز
// — هذول أطراف شرعية بنفس الحجز.
func (r *BookingRepository) IsAssignedTo(bookingID, employeeID string) (bool, error) {
	var n int
	err := r.db.Get(&n, `
		SELECT COUNT(*) FROM "Booking" b
		WHERE b.id = $1 AND `+BookingPartySQL("b", 2), bookingID, employeeID)
	return n > 0, err
}

// IsCartItemOfAssignedBooking يفحص إذا عنصر السلة يتبع حجز الموظف طرف بيه —
// بدونه أي موظف يعدّل أو يحذف عناصر سلة أي حجز بمجرد معرفة رقم العنصر.
func (r *BookingRepository) IsCartItemOfAssignedBooking(cartItemID, employeeID string) (bool, error) {
	var n int
	err := r.db.Get(&n, `
		SELECT COUNT(*) FROM "CartItem" ci
		JOIN "Booking" b ON b.id = ci."bookingId"
		WHERE ci.id = $1 AND (
			b."expenseResponsibleId" = $2
			OR b."projectSupervisorId" = $2
			OR b."transferEmployeeId" = $2
			OR b."inspectionSupervisorId" = $2
			OR EXISTS (
				SELECT 1 FROM "BookingAssignment" ba
				WHERE ba."bookingId" = b.id AND ba."employeeId" = $2
			)
		)`, cartItemID, employeeID)
	return n > 0, err
}

// ═══════════ الأرشيف ═══════════

// ListArchived يرجّع الحجوزات المؤرشفة (المحذوفة) بتفاصيلها الكاملة.
//
// «الحذف» بهذا النظام ما يمحي: الحجز يختفي من الحجوزات ومن تنسيق
// الحجوزات ويجي هنا — بسبب حذفه ومنو حذفه ومتى. هذا الي يخلينا نجاوب
// «شكد حجز انلغى الشهر هذا وليش؟».
func (r *BookingRepository) ListArchived(limit int) ([]model.Booking, error) {
	if limit <= 0 {
		limit = 300
	}
	bookings := []model.Booking{}
	if err := r.db.Select(&bookings, `
		SELECT * FROM "Booking"
		WHERE "archivedAt" IS NOT NULL
		ORDER BY "archivedAt" DESC
		LIMIT $1`, limit); err != nil {
		return nil, err
	}
	if err := r.hydrateAll(toPointers(bookings)); err != nil {
		return nil, err
	}
	return bookings, nil
}

// Archive ينقل الحجز للأرشيف بسبب مكتوب.
func (r *BookingRepository) Archive(id, byEmployeeID, reason string) error {
	res, err := r.db.Exec(`
		UPDATE "Booking"
		SET "archivedAt" = now(), "archivedById" = $2, "archiveReason" = $3
		WHERE id = $1 AND "archivedAt" IS NULL`, id, nullIfEmpty(byEmployeeID), reason)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("الحجز غير موجود أو مؤرشف من قبل")
	}
	return nil
}

// Restore يرجّع حجز من الأرشيف للعمل — الزبون رجع وقرر يكمّل.
func (r *BookingRepository) Restore(id string) error {
	res, err := r.db.Exec(`
		UPDATE "Booking"
		SET "archivedAt" = NULL, "archivedById" = NULL, "archiveReason" = NULL
		WHERE id = $1 AND "archivedAt" IS NOT NULL`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("الحجز ليس في الأرشيف")
	}
	return nil
}

// ═══════════ التأجيل ═══════════

// Postpone يأجّل موعد الحجز بسبب من الزبون.
//
// مو نفس تغيير الجدولة العادي: التأجيل ينعد ويتوثّق سببه، لأن حجز
// تأجل أربع مرات علامة على شي غلط ولازم يطلع للإداري.
//
// السطر ينكتب بسجل المواعيد بنوع POSTPONE حتى يبقى التاريخ كامل: منو
// أجّل ومن أي وقت لأي وقت وليش.
func (r *BookingRepository) Postpone(id, newTime, reason, byEmployeeID string) error {
	tx, err := r.db.Beginx()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var old *time.Time
	if err := tx.Get(&old, `SELECT "scheduledAt" FROM "Booking" WHERE id = $1`, id); err != nil {
		return errors.New("الحجز غير موجود")
	}

	// ⚠️ newTime فارغ = تأجيل بلا موعد. نمرّره *string مو نص فارغ:
	// ''::timestamp يطلّع خطأ بـPostgres، ما ينحوّل NULL بالسكوت.
	var newTimePtr *string
	if newTime != "" {
		newTimePtr = &newTime
	}

	// بموعد: النهاية ساعة بعد البداية (نفس قاعدة المدى بكل مكان).
	// بلا موعد: نفرّغ الموعد ونرفع علم «ينتظر جدولة» حتى ينزاح من
	// جدول اليوم ويطلع بقائمة المؤجلة.
	if _, err := tx.Exec(`
		UPDATE "Booking"
		SET "scheduledAt" = $2::timestamp,
		    "scheduledEndAt" = CASE WHEN $2::timestamp IS NULL
		                            THEN NULL
		                            ELSE $2::timestamp + interval '1 hour' END,
		    "awaitingReschedule" = ($2::timestamp IS NULL),
		    "postponeCount" = "postponeCount" + 1,
		    "lastPostponedAt" = now(),
		    "postponeReason" = NULLIF($3, ''),
		    "updatedAt" = now()
		WHERE id = $1`, id, newTimePtr, reason); err != nil {
		return err
	}

	if _, err := tx.Exec(`
		INSERT INTO "ScheduleChangeLog" (id, "bookingId", "changedById", "oldTime", "newTime", kind, reason)
		VALUES (gen_random_uuid()::text, $1, $2, $3, $4::timestamp, 'POSTPONE', NULLIF($5, ''))`,
		id, byEmployeeID, old, newTimePtr, reason); err != nil {
		return err
	}
	return tx.Commit()
}

// ListPostponed الحجوزات المؤجلة بلا موعد — الي تنتظر قرار من الإداري.
//
// بدون هاي القائمة الحجز المؤجل بلا موعد يضيع: مو بجدول اليوم (وهذا
// مقصود) ومو بأي مكان ثاني. الأقدم تأجيلاً أول، لأنه الي منتظر أكثر.
func (r *BookingRepository) ListPostponed() ([]model.Booking, error) {
	bookings := []model.Booking{}
	err := r.db.Select(&bookings, `
		SELECT * FROM "Booking"
		WHERE "archivedAt" IS NULL
		  AND "awaitingReschedule"
		  AND status NOT IN ('COMPLETED', 'CANCELLED')
		ORDER BY "lastPostponedAt" ASC
		LIMIT 1000`) // (11-15) حد أمان
	if err != nil {
		return nil, err
	}
	if err := r.hydrateAll(toPointers(bookings)); err != nil {
		return nil, err
	}
	return bookings, nil
}

// ═══════════ في الانتظار ═══════════

// MarkWaiting يحط الحجز بحالة «في الانتظار»: اتصلنا بالزبون وما رد.
//
// ليش حالة قائمة بذاتها؟ لأن الحجز لا ينلغى (الزبون ممكن يرد بكرة) ولا
// يضل مثبّت (يطلع بقائمة الجاهز للتوجيه ويربك التنسيق). فينزاح من
// طابور الشغل ويضل محفوظ.
//
// عدد المحاولات يزيد كل مرة — زبون ما رد مرة غير زبون ما رد خمس مرات.
//
// و`kind` يفرّق السببين: NO_ANSWER اتصلنا وما رد ·
// CUSTOMER_DECISION الزبون يستفسر ويرجعلنا خبر. نفس الآلية بالضبط
// (التذكير والإرجاع والبحث) بس بطابورين منفصلين، لأن الاثنين شغل
// مختلف: الأول نلحقه بمكالمة، والثاني ننتظر قراره.
//
// ⚠️ وعدّاد المحاولات ما يزيد لانتظار قرار الزبون: هاي مو محاولة
// اتصال فاشلة، وعدّها بيها يخلي «زبون ما رد ٥ مرات» كذباً.
func (r *BookingRepository) MarkWaiting(id, note, byEmployeeID, kind string) error {
	if kind != model.WaitingKindCustomerDecision {
		kind = model.WaitingKindNoAnswer
	}
	decision := kind == model.WaitingKindCustomerDecision
	res, err := r.db.Exec(`
		UPDATE "Booking"
		SET status = 'WAITING',
		    "waitingSince" = COALESCE("waitingSince", now()),
		    "waitingNote" = NULLIF($2, ''),
		    "waitingById" = $3,
		    "waitingKind" = $4,
		    -- (ع) 10-15: «مارد» على حجز ينتظر قرار الزبون = محاولة اتصال فعلية
		    -- (الحجز بالمحطة أصلاً) فتنعدّ، ويبقى بنفس محطته.
		    "contactAttempts" = "contactAttempts" + CASE WHEN $5 AND "waitingSince" IS NULL THEN 0 ELSE 1 END,
		    "lastContactAttemptAt" = CASE WHEN $5 AND "waitingSince" IS NULL THEN "lastContactAttemptAt" ELSE now() END,
		    -- محاولة اتصال جديدة تبدي سلّم التذكير من الأول: الإداري
		    -- توّه اتصل، ما ينفع نذكّره بعد ساعة.
		    "lastWaitingReminderAt" = NULL,
		    "waitingReminderCount" = 0,
		    "updatedAt" = now()
		WHERE id = $1 AND status NOT IN ('COMPLETED', 'CANCELLED') AND "archivedAt" IS NULL`,
		id, note, nullIfEmpty(byEmployeeID), kind, decision)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("لا يمكن وضع هذا الحجز في الانتظار بحالته الحالية")
	}
	return nil
}

// ResumeFromWaiting يرجّع الحجز من الانتظار — الزبون رد.
//
// يرجع لـCONFIRMED إذا جان مثبّت قبل (إله وقت تثبيت)، وإلا لـPENDING.
// عدد المحاولات يبقى مسجّل: التاريخ ما ينمسح لأن الزبون رد أخيراً.
func (r *BookingRepository) ResumeFromWaiting(id string) error {
	res, err := r.db.Exec(`
		UPDATE "Booking"
		SET status = CASE WHEN status <> 'WAITING' THEN status
		                  WHEN "confirmedAt" IS NOT NULL THEN 'CONFIRMED'::"BookingStatus"
		                  ELSE 'PENDING'::"BookingStatus" END,
		    "waitingSince" = NULL, "waitingNote" = NULL, "waitingById" = NULL,
		    -- ⚠️ النوع ينمسح معاهم: بلاها الحجز يرجع لطابور الشغل
		    -- وهو باقي مأشّر «ينتظر قرار الزبون».
		    "waitingKind" = NULL,
		    "lastWaitingReminderAt" = NULL, "waitingReminderCount" = 0,
		    "updatedAt" = now()
		-- المحطة تنقرا من waitingSince؛ فحجز تغيّرت حالته وبقى بيه علم
		-- الانتظار لازم «الزبون رد» يطلّعه هم، مو يقول «مو بالانتظار»
		WHERE id = $1 AND status <> 'CANCELLED'
		  AND (status = 'WAITING' OR "waitingSince" IS NOT NULL)`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("الحجز ليس في حالة الانتظار")
	}
	return nil
}

// WaitingReminderRow صف بتذكير المعاودة — الي يحتاجه الإشعار بس،
// مو الحجز كامل.
type WaitingReminderRow struct {
	ID              string  `db:"id"`
	Code            string  `db:"code"`
	ContactAttempts int     `db:"contactAttempts"`
	CustomerName    string  `db:"customerName"`
	CustomerPhone   *string `db:"customerPhone"`
}

// ListWaitingDueForReminder الحجوزات المستحقة تذكير معاودة اتصال.
//
// ثلاث شروط سوه تمنع الإزعاج:
//
//	minAge       ما نذكّر بنفس الشفت الي أشّر بيه الإداري
//	minGap       تذكير واحد بالكثير لكل حجز باليوم
//	maxReminders بعد عدد معيّن نوقف — هذا قرار مو انتظار
func (r *BookingRepository) ListWaitingDueForReminder(minAgeHours, minGapHours, maxReminders int) ([]WaitingReminderRow, error) {
	rows := []WaitingReminderRow{}
	err := r.db.Select(&rows, `
		SELECT b.id, b.code, b."contactAttempts",
		       c.name AS "customerName", c.phone AS "customerPhone"
		FROM "Booking" b
		JOIN "Customer" c ON c.id = b."customerId"
		WHERE b.status = 'WAITING'
		  AND b."archivedAt" IS NULL
		  AND b."waitingSince" < now() - ($1 || ' hours')::interval
		  AND (b."lastWaitingReminderAt" IS NULL
		       OR b."lastWaitingReminderAt" < now() - ($2 || ' hours')::interval)
		  AND b."waitingReminderCount" < $3
		ORDER BY b."waitingSince" ASC`, minAgeHours, minGapHours, maxReminders)
	return rows, err
}

// MarkWaitingReminded يسجّل إنه انذكّر — بدونها الكنسة الجاية تعيد
// نفس التذكير بعد ساعة.
func (r *BookingRepository) MarkWaitingReminded(ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := r.db.Exec(`
		UPDATE "Booking"
		SET "lastWaitingReminderAt" = now(),
		    "waitingReminderCount" = "waitingReminderCount" + 1
		WHERE id = ANY($1)`, pq.Array(ids))
	return err
}

// ChangeType يغيّر نوع الحجز (عادي / صيانة / داخل الشركة / طاقة شمسية).
//
// النوع ينتحدد وقت الإنشاء ويبقى ثابت — بس بالواقع ينغلط: الإداري
// يسجّل شغل داخلي كحجز عادي، أو حجز صيانة ينسجّل عادي فما ينحسب
// بإحصاءات الصيانة. وبدون تغيير، الحل الوحيد يلغي الحجز ويسوي غيره —
// فيضيع تاريخه وتكليفاته وتقاريره.
//
// ⚠️ التغيير يتسجّل بسجل تغييرات الموعد (kind = 'TYPE_CHANGE'): نوع
// الحجز يأثر على الإحصاءات والعمولات، فمو صح ينتغيّر بلا أثر.
func (r *BookingRepository) ChangeType(id, newType, byEmployeeID string) error {
	tx, err := r.db.Beginx()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var old struct {
		Type        string     `db:"bookingType"`
		ScheduledAt *time.Time `db:"scheduledAt"`
	}
	if err := tx.Get(&old, `SELECT "bookingType", "scheduledAt" FROM "Booking" WHERE id = $1`, id); err != nil {
		return errors.New("الحجز غير موجود")
	}
	if old.Type == newType {
		return errors.New("الحجز أصلاً بهذا النوع")
	}

	if _, err := tx.Exec(`
		UPDATE "Booking" SET "bookingType" = $2::"BookingType", "updatedAt" = now() WHERE id = $1
	`, id, newType); err != nil {
		return err
	}
	// قرار (ع) 10-07: حجز زبون انحسب داخلي بالغلط ويرجع — يطلع من «داخل الشركة»
	// بكل الإحصائيات (تقرير الأعمال الداخلية يعتمد مكان الشغل).
	if old.Type == "INTERNAL" && newType != "INTERNAL" {
		if _, err := tx.Exec(`UPDATE "Booking" SET "workLocation" = 'ON_SITE' WHERE id = $1`, id); err != nil {
			return err
		}
	}

	// السجل يحتاج newTime وهو NOT NULL — نحط موعد الحجز نفسه (ما
	// تغيّر)، لأن المقصود توثيق **منو غيّر النوع ومتى** مو الموعد.
	when := time.Now()
	if old.ScheduledAt != nil {
		when = *old.ScheduledAt
	}
	if _, err := tx.Exec(`
		INSERT INTO "ScheduleChangeLog" (id, "bookingId", "changedById", "newTime", reason, kind)
		VALUES ($1, $2, $3, $4, $5, 'TYPE_CHANGE')
	`, uuid.NewString(), id, byEmployeeID, when,
		"تغيير نوع الحجز من "+bookingTypeLabel(old.Type)+" إلى "+bookingTypeLabel(newType)); err != nil {
		return err
	}
	return tx.Commit()
}

// ═══ (12-06 بلاغ #73) «عمل داخلي للديكور» ═══
// «تحديد الحجوزات المرحّلة لهم بالأعمال الداخلية ليُقيَّم الكادر ولتكون إنتاجية للموظفين».
// التحويل: inHouseDivision = DECOR ومكان الشغل «داخل الشركة» — حتى يطلع بـ«الأعمال داخل الشركة» وقسم الديكور.
// ما يغيّر نوع الحجز ولا فواتيره ولا الإيراد: القيمة تقدير (نفس قاعدة بلاغ #70).
// السبب والي سوّاها ومكان الشغل قبل ينحفظن بسجل التدقيق (AuditTrail — ما ينعدّل ولا ينحذف)،
// وبيه يطلعن بـ«منو سوّى شنو» للحجز. مو بسجل المواعيد: ذاك ينحسب «تغيير موعد» بماتركس والتأخير.
// الرجوع: يشيل العلامة ويرجّع مكان الشغل مثل ما چان قبل التحويل.
// شنو يتحوّل (مراجعة 12-06): حجز نوعه «داخلي» (INTERNAL)، أو حجز زبون خلص وما بيه فلوس زبون
// (لا مستلم ولا فاتورة غير «شغل داخل الشركة»). ليش؟ InternalWorkAmountSQL يحسب المستلم «تقدير»
// وتوزيع الوارد ينقل حصص الفواتير لعمود «داخل الشركة» — فلوس زبون حقيقية چانت تنعدّ مرتين بالأعمدة؛
// وحجز شغّال لو انحط «داخل الشركة» يفلت من فحوصات الميدان (كادر، شغل بلا كادر). القرار الأوسع للمالك.

const (
	AuditDecorInternal     = "DECOR_INTERNAL"
	AuditDecorInternalUndo = "DECOR_INTERNAL_UNDO"
)

// ErrBookingNotFound الحجز مو موجود — الهاندلر يرجّعه 404.
var ErrBookingNotFound = errors.New("الحجز غير موجود")

// DecorTransferError رفض مفهوم للمستخدم (400) — غيره خطأ داخلي.
type DecorTransferError string

func (e DecorTransferError) Error() string { return string(e) }

func (r *BookingRepository) MarkInHouseDecor(id string, on bool, reason, byEmployeeID string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return DecorTransferError("اكتب السبب")
	}
	tx, err := r.db.Beginx()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var cur struct {
		Status   string  `db:"status"`
		Type     string  `db:"bookingType"`
		Location string  `db:"workLocation"`
		Division *string `db:"inHouseDivision"`
		Money    bool    `db:"money"`
	}
	err = tx.Get(&cur, `SELECT status::text AS status, "bookingType"::text AS "bookingType", "workLocation", "inHouseDivision",
			(COALESCE("amountCollected", 0) <> 0 OR EXISTS (SELECT 1 FROM "LeaderInvoice" li WHERE li."bookingId" = b.id
				AND li."revokedAt" IS NULL AND COALESCE(li."netTotal", 0) <> 0
				AND COALESCE(li.systems::text, '') NOT LIKE '%شغل داخل الشركة%')) AS money
		FROM "Booking" b WHERE id = $1 FOR UPDATE`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrBookingNotFound
	}
	if err != nil {
		return err
	}
	isDecor := cur.Division != nil && *cur.Division == "DECOR"
	if on && isDecor {
		return DecorTransferError("الحجز أصلاً محوّل عمل داخلي للديكور")
	}
	if !on && !isDecor {
		return DecorTransferError("الحجز غير محوّل للديكور")
	}
	if on && cur.Status == "CANCELLED" {
		return DecorTransferError("الحجز ملغي")
	}
	if on && cur.Type != model.BookingTypeInternal {
		if cur.Money {
			return DecorTransferError("هذا حجز زبون فيه أموال زبون — أمواله حقيقية ولا تُحسب تقديراً لعمل داخلي. إذا كان فعلاً عملاً للشركة فغيّر نوعه إلى «داخل الشركة» أولاً")
		}
		if cur.Status != "COMPLETED" {
			return DecorTransferError("حجز الزبون لا يتحوّل إلا بعد انتهائه — الحجز الجاري يبقى في مكانه حتى لا يفلت من فحوصات الميدان")
		}
	}
	action, newLoc := AuditDecorInternal, model.WorkInHouse
	var div *string
	if on {
		d := "DECOR"
		div = &d
	} else {
		action, newLoc = AuditDecorInternalUndo, cur.Location
		var prev sql.NullString
		_ = tx.Get(&prev, `SELECT before->>'workLocation' FROM "AuditTrail"
			WHERE entity = 'Booking' AND "entityId" = $1 AND action = $2 ORDER BY id DESC LIMIT 1`, id, AuditDecorInternal)
		if prev.Valid && model.ValidWorkLocation(prev.String) {
			newLoc = prev.String
		}
	}
	if _, err := tx.Exec(`UPDATE "Booking" SET "inHouseDivision" = $2, "workLocation" = $3, "updatedAt" = now() WHERE id = $1`, id, div, newLoc); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO "AuditTrail" (entity, "entityId", action, "actorId", before, after)
		VALUES ('Booking', $1, $2, NULLIF($3, ''),
			jsonb_build_object('workLocation', $4::text, 'inHouseDivision', $5::text),
			jsonb_build_object('workLocation', $6::text, 'inHouseDivision', $7::text, 'reason', $8::text))`,
		id, action, byEmployeeID, cur.Location, cur.Division, newLoc, div, reason); err != nil {
		return err
	}
	return tx.Commit()
}

// LinkDecor يربط حجز الديكور بأبوه — بعد الإنشاء (Create ما يعرف الأعمدة الجديدة).
func (r *BookingRepository) LinkDecor(id, parentID, timing string) error {
	_, err := r.db.Exec(`UPDATE "Booking" SET "parentBookingId" = $2, "decorTiming" = $3 WHERE id = $1`, id, parentID, timing)
	return err
}

// DecorChildren حجوزات الديكور المربوطة بحجز.
func (r *BookingRepository) DecorChildren(parentID string) ([]model.Booking, error) {
	rows := []model.Booking{}
	err := r.db.Select(&rows, `SELECT * FROM "Booking" WHERE "parentBookingId" = $1 ORDER BY "scheduledAt" NULLS LAST`, parentID)
	return rows, err
}

// bookingTypeLabel الاسم العربي لنوع الحجز — للسجل والإشعارات.
func bookingTypeLabel(t string) string {
	switch t {
	case "REGULAR":
		return "حجز عادي"
	case "MAINTENANCE":
		return "حجز صيانة"
	case "INTERNAL":
		return "شغل داخل الشركة"
	case "SOLAR":
		return "حجز طاقة شمسية"
	case "COMPLAINT":
		return "حجز شكوى"
	case "DECOR":
		return "حجز ديكور"
	}
	return t
}

// ═══ تتبّع المراحل ═══

// SetCreatedBy يسجّل منو أدخل الحجز.
//
// COALESCE مقصود: منو أدخله ما يتغيّر أبداً. لو انتحدّث مرة ثانية
// (تعديل، استرجاع من الأرشيف) يبقى الأول — هو الي أدخله فعلاً.
func (r *BookingRepository) SetCreatedBy(id, employeeID string) error {
	_, err := r.db.Exec(`
		UPDATE "Booking" SET "createdById" = COALESCE("createdById", $2) WHERE id = $1`,
		id, employeeID)
	return err
}

// SetCrewNotes ملاحظة الإداري للكادر المنفّذ.
func (r *BookingRepository) SetCrewNotes(id, note, byEmployeeID string) error {
	_, err := r.db.Exec(`
		UPDATE "Booking"
		SET "crewNotes" = NULLIF($2,''), "crewNotesById" = $3, "crewNotesAt" = now()
		WHERE id = $1`, id, note, byEmployeeID)
	return err
}

// SetProjectNotes ملاحظة الإداري لمدير المشاريع.
func (r *BookingRepository) SetProjectNotes(id, note, byEmployeeID string) error {
	_, err := r.db.Exec(`
		UPDATE "Booking"
		SET "projectNotes" = NULLIF($2,''), "projectNotesById" = $3, "projectNotesAt" = now()
		WHERE id = $1`, id, note, byEmployeeID)
	return err
}

// Cancel إلغاء الحجز بسبب مكتوب.
//
// ⚠️ الشرط على الحالة يمنع إلغاء حجز منجز: الشغل انعمل والفاتورة
// ممكن تكون انصدرت، وإلغاؤه بعدها يكسر الحسابات. ويمنع الإلغاء
// المكرر — الي يدوس على وقت الإلغاء الأول ومنو ألغى.
//
// ⚠️ ما نمسح waitingSince ولا awaitingReschedule: الحجز الي كان
// منتظر رد وانلغى، معلومة «كان منتظر» جزء من قصته. سلّة المرحلة
// تحسب الإلغاء أولاً فما تتلخبط.
func (r *BookingRepository) Cancel(id, reason, byEmployeeID string) error {
	res, err := r.db.Exec(`
		UPDATE "Booking"
		SET status = 'CANCELLED', "cancelledAt" = now(),
		    "cancelledById" = $2, "cancelReason" = $3
		WHERE id = $1 AND status NOT IN ('COMPLETED','CANCELLED') AND "archivedAt" IS NULL`,
		id, byEmployeeID, reason)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("الحجز منجز أو ملغى من قبل — لا يمكن إلغاؤه")
	}
	return nil
}

// ListByStageBucket الحجوزات الي بسلّة مرحلة معيّنة.
//
// الفرز «قبل/بعد التثبيت» يصير بالسيرفر مو بالواجهة: الواجهة چان
// لازم تجيب كل الحجوزات وتفرزهن بالمتصفح، وهذا يثقل مع التراكم.
func (r *BookingRepository) ListByStageBucket(bucket string, limit int) ([]model.Booking, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	var cond string
	switch bucket {
	case model.StageBucketCancelledBefore:
		cond = `status = 'CANCELLED' AND "confirmedAt" IS NULL`
	case model.StageBucketCancelledAfter:
		cond = `status = 'CANCELLED' AND "confirmedAt" IS NOT NULL`
	// 🔴 سلّتا «ما رد» تستثنيان انتظار قرار الزبون: الاثنان عندهم
	// waitingSince، فبلا الاستثناء يطلع نفس الحجز بسلّتين — والإداري
	// يشتغل عليه مرتين ويحسبه اثنين.
	case model.StageBucketNoAnswerBefore:
		cond = `status <> 'CANCELLED' AND "waitingSince" IS NOT NULL AND "confirmedAt" IS NULL AND COALESCE("waitingKind", 'NO_ANSWER') <> 'CUSTOMER_DECISION'`
	case model.StageBucketNoAnswerAfter:
		cond = `status <> 'CANCELLED' AND "waitingSince" IS NOT NULL AND "confirmedAt" IS NOT NULL AND COALESCE("waitingKind", 'NO_ANSWER') <> 'CUSTOMER_DECISION'`
	// «الزبون يرجع خبر» — بلا شرط تثبيت: ينتظر قراره سواء انثبت لو لا.
	case model.StageBucketCustomerDecision:
		cond = `status <> 'CANCELLED' AND "waitingSince" IS NOT NULL AND "waitingKind" = 'CUSTOMER_DECISION'`
	// ⚠️ بلا شرط `confirmedAt`: السلّة وحدة، والحجز المؤجل الي
	// (بسبب بيانات قديمة) ما عليه تثبيت لازم يبقى مرئي مو ينضاع.
	case model.StageBucketPostponed:
		cond = `status <> 'CANCELLED' AND "waitingSince" IS NULL AND "awaitingReschedule"`
	default:
		return nil, errors.New("سلّة غير معروفة")
	}
	bookings := []model.Booking{}
	err := r.db.Select(&bookings, `
		SELECT * FROM "Booking" b
		WHERE b."archivedAt" IS NULL AND `+cond+` AND NOT `+StationElsewhereSQL+`
		ORDER BY b."createdAt" DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	if err := r.hydrateAll(toPointers(bookings)); err != nil {
		return nil, err
	}
	return bookings, nil
}

// StageBucketCounts عدّاد كل سلّة — للأرقام فوق التبويبات.
func (r *BookingRepository) StageBucketCounts() (map[string]int, error) {
	row := struct {
		CancelBefore int `db:"cancelBefore"`
		CancelAfter  int `db:"cancelAfter"`
		NoAnsBefore  int `db:"noAnsBefore"`
		NoAnsAfter   int `db:"noAnsAfter"`
		CustDecision int `db:"custDecision"`
		Postponed    int `db:"postponed"`
	}{}
	err := r.db.Get(&row, `
		SELECT
		  COUNT(*) FILTER (WHERE status = 'CANCELLED' AND "confirmedAt" IS NULL) AS "cancelBefore",
		  COUNT(*) FILTER (WHERE status = 'CANCELLED' AND "confirmedAt" IS NOT NULL) AS "cancelAfter",
		  COUNT(*) FILTER (WHERE status <> 'CANCELLED' AND "waitingSince" IS NOT NULL AND "confirmedAt" IS NULL AND COALESCE("waitingKind", 'NO_ANSWER') <> 'CUSTOMER_DECISION') AS "noAnsBefore",
		  COUNT(*) FILTER (WHERE status <> 'CANCELLED' AND "waitingSince" IS NOT NULL AND "confirmedAt" IS NOT NULL AND COALESCE("waitingKind", 'NO_ANSWER') <> 'CUSTOMER_DECISION') AS "noAnsAfter",
		  COUNT(*) FILTER (WHERE status <> 'CANCELLED' AND "waitingSince" IS NOT NULL AND "waitingKind" = 'CUSTOMER_DECISION') AS "custDecision",
		  COUNT(*) FILTER (WHERE status <> 'CANCELLED' AND "waitingSince" IS NULL AND "awaitingReschedule") AS "postponed"
		FROM "Booking" b WHERE b."archivedAt" IS NULL AND NOT `+StationElsewhereSQL+NotDeletePendingSQL(`b`))
	if err != nil {
		return nil, err
	}
	return map[string]int{
		model.StageBucketCancelledBefore:  row.CancelBefore,
		model.StageBucketCancelledAfter:   row.CancelAfter,
		model.StageBucketNoAnswerBefore:   row.NoAnsBefore,
		model.StageBucketNoAnswerAfter:    row.NoAnsAfter,
		model.StageBucketCustomerDecision: row.CustDecision,
		model.StageBucketPostponed:        row.Postponed,
	}, nil
}

// AnyServiceRequiresDeviceInfo هل وحدة من هذي الخدمات تطلب تفاصيل أجهزة؟
//
// استعلام واحد لكل الخدمات مو واحد لكل خدمة — الحجز ممكن إله عدة
// خدمات، ولفّة عليهن تعني عدة رحلات لقاعدة البيانات بكل إنشاء حجز.
func (r *BookingRepository) AnyServiceRequiresDeviceInfo(serviceIDs []string) (bool, error) {
	if len(serviceIDs) == 0 {
		return false, nil
	}
	var n int
	err := r.db.Get(&n, `
		SELECT COUNT(*) FROM "Service"
		WHERE id = ANY($1) AND "requiresDeviceInfo"`, pq.Array(serviceIDs))
	return n > 0, err
}

// RecentPaperworkDone هل هذا الموظف خلّص ورق حجز (فاتورة أو تقرير
// عمل) خلال المدة الأخيرة؟
//
// ⚠️ يخدم مزاج الكيان «POSITIVE»: الفرح لازم يكون **إله سبب حقيقي
// مؤرّخ**، وإلا يصير احتفالاً بلا سبب — وهذا كذب بواجهة المستخدم.
//
// ⚠️ استعلام واحد بـUNION ALL و`LIMIT 1`: ما نحتاج العدد، نحتاج
// «صار أو ما صار» — فما نجرّ صفوفاً بلا فايدة.
func (r *BookingRepository) RecentPaperworkDone(employeeID string, since time.Time) (bool, error) {
	if employeeID == "" {
		return false, nil
	}
	var exists bool
	err := r.db.Get(&exists, `
		SELECT EXISTS (
			SELECT 1 FROM "LeaderInvoice"
			WHERE "employeeId" = $1 AND "createdAt" >= $2
			UNION ALL
			SELECT 1 FROM "WorkReport"
			WHERE "employeeId" = $1 AND "createdAt" >= $2
		)`, employeeID, since)
	return exists, err
}

// ListInternal يرجّع حجوزات **الشغل داخل الشركة** وبس.
//
// ⚠️ ليش استعلام مستقل مو معامل على `List`: الي يسوي فاتورة الشغل
// الداخلي (ليدر أو إداري كوادر) ما عنده صلاحية قراءة كل الحجوزات —
// وهذا **قيد أمان مقصود** (تعليق `canSeeAllBookings`): ما ننطي أحد
// أسماء زبائن الشركة وأرقامهم من مسار عام مقابل صلاحية فاتورة.
// والحجز الداخلي **ماكو بيه زبون خارجي أصلاً** — القسم وصاحب الطلب
// محلّه — فقراءته ما تكشف بيانات أي زبون.
//
// 🔴 وبلا هذا المسار الصلاحية شكلية: سلّة الحجوزات تطلع **فاضية**
// فما يكدر يختار حجزاً، والفاتورة ما تنكتب أبداً. انقاس فعلاً.
// partyEmployeeID فاضي = كل الحجوزات الداخلية (المالك والمدير
// والمحاسب والمراقب وإداري الكوادر). ومملوء = **حجوزاته هو وبس**.
//
// 🔴 صاحب النظام: «ماريد تطلعله كل الحجوزات داخل الشركة، يطلعله
// فقط الحجز الي توجّه اله». قبل هذا، أي واحد عنده صلاحية الفاتورة
// الداخلية يشوف **كل** حجوزات الشركة الداخلية بأسماء طالبيها
// وأقسامهم.
func (r *BookingRepository) ListInternal(status, partyEmployeeID string, limit int) ([]model.Booking, error) {
	query := `SELECT * FROM "Booking" b WHERE b."archivedAt" IS NULL AND b."bookingType" = 'INTERNAL'` +
		NotDeletePendingSQL(`b`)
	args := []any{}
	if partyEmployeeID != "" {
		args = append(args, partyEmployeeID)
		query += ` AND ` + BookingPartySQL("b", len(args))
	}
	if status != "" {
		args = append(args, status)
		query += fmt.Sprintf(` AND b.status = $%d`, len(args))
	}
	query += ` ORDER BY b."createdAt" DESC`
	if limit <= 0 || limit > 500 {
		limit = 500
	}
	args = append(args, limit)
	query += fmt.Sprintf(` LIMIT $%d`, len(args))

	rows := []model.Booking{}
	if err := r.db.Select(&rows, query, args...); err != nil {
		return nil, err
	}
	// نفس تعبئة بقية القوائم — الشاشة تحتاج الخدمة والزبون المرتبط.
	if err := r.hydrateAll(toPointers(rows)); err != nil {
		return nil, err
	}
	return rows, nil
}

// BookingMaterialPurchase طلب مواد مربوط بالحجز وانجهّز (انشترى).
type BookingMaterialPurchase struct {
	Code        string    `db:"code"`
	FulfilledAt time.Time `db:"fulfilledAt"`
	TotalCost   *float64  `db:"totalCost"`
	Supplier    *string   `db:"supplier"`
	By          *string   `db:"by"`
	Items       *string   `db:"items"`
}

// MaterialPurchases — «مادة انشترت» تطلع بقصة الحجز بدل صندوق المراقب (قرار (ع) 10-04).
func (r *BookingRepository) MaterialPurchases(bookingID string) ([]BookingMaterialPurchase, error) {
	rows := []BookingMaterialPurchase{}
	err := r.db.Select(&rows, `
		SELECT p.code, p."fulfilledAt", p."totalCost", COALESCE(s."companyName", s."ownerName") AS supplier, e.name AS by,
		       (SELECT string_agg(i."productName" || ' ×' || i.quantity, '، ') FROM "ProcurementItem" i WHERE i."requestId" = p.id) AS items
		FROM "ProcurementRequest" p
		LEFT JOIN "Supplier" s ON s.id = p."supplierId"
		LEFT JOIN "Employee" e ON e.id = p."fulfilledById"
		WHERE p."bookingId" = $1 AND p."fulfilledAt" IS NOT NULL
		ORDER BY p."fulfilledAt"`, bookingID)
	return rows, err
}

// ═══ ترحيل الحجز للتقني (0326) ═══

func (r *BookingRepository) Handover(id, toID, byID, reason string) error {
	_, err := r.db.Exec(`UPDATE "Booking" SET "handoverToId" = $2, "handoverById" = $3, "handoverAt" = now(),
		"handoverReason" = $4, "techContactedAt" = NULL, "techDiagnosis" = NULL, "techDiagnosedAt" = NULL,
		"techCrewRequestedAt" = NULL, "techDecision" = NULL, "techDecidedAt" = NULL, "techVisitAt" = NULL,
		"techVisitedAt" = NULL, "techVisitMoves" = 0, "techContactNote" = NULL, "techContactKpiAt" = NULL, "updatedAt" = now() WHERE id = $1`, id, toID, byID, reason)
	return err
}

func (r *BookingRepository) TechContacted(id, note string) error {
	_, err := r.db.Exec(`UPDATE "Booking" SET "techContactedAt" = COALESCE("techContactedAt", now()),
		"techContactNote" = COALESCE(NULLIF($2, ''), "techContactNote"), "updatedAt" = now() WHERE id = $1`, id, note)
	return err
}

func (r *BookingRepository) TechDiagnose(id, diagnosis string) error {
	_, err := r.db.Exec(`UPDATE "Booking" SET "techDiagnosis" = $2, "techDiagnosedAt" = COALESCE("techDiagnosedAt", now()),
		"techContactedAt" = COALESCE("techContactedAt", now()), "updatedAt" = now() WHERE id = $1`, id, diagnosis)
	return err
}

func (r *BookingRepository) TechRequestCrew(id string) error {
	_, err := r.db.Exec(`UPDATE "Booking" SET "techCrewRequestedAt" = now(), "updatedAt" = now() WHERE id = $1`, id)
	return err
}

// PhotosShort كم صورة «بعد الشغل» ناقصة حتى يوصل أقل عدد تطلبه الخدمة (دازاي 11-06).
// صفر = يكفي (أو الخدمة ما تطلب صور).
func (r *BookingRepository) PhotosShort(id string) (need, have int, err error) {
	err = r.db.QueryRow(`SELECT COALESCE(s."minPhotos", 0),
		(SELECT count(*) FROM "WorkPhoto" w WHERE w."bookingId" = b.id AND w.phase = 'AFTER')
		FROM "Booking" b LEFT JOIN "Service" s ON s.id = b."serviceId" WHERE b.id = $1`, id).Scan(&need, &have)
	return
}

func (r *BookingRepository) TechResolve(id, notes string) error {
	res, err := r.db.Exec(`UPDATE "Booking" SET status = 'COMPLETED', "completedAt" = now(),
		"completionNotes" = $2, "updatedAt" = now(),
		"waitingSince" = NULL, "waitingKind" = NULL, "waitingNote" = NULL, "waitingById" = NULL
		WHERE id = $1 AND status NOT IN ('COMPLETED', 'CANCELLED')`, id, notes)
	if err == nil {
		if n, _ := res.RowsAffected(); n == 0 {
			return errors.New("الحجز منجز أو ملغي من قبل")
		}
	}
	return err
}

// TechDecide قرار التقني بعد التواصل. VISIT ويا موعد: الموعد يصير موعد الحجز هم
// (حتى يطلع بالجداول)، وتغيير موعد سابق ينعد.
func (r *BookingRepository) TechDecide(id, decision string, visitAt *time.Time) error {
	_, err := r.db.Exec(`UPDATE "Booking" SET "techDecision" = $2,
		"techDecidedAt" = COALESCE("techDecidedAt", now() AT TIME ZONE 'UTC'),
		"techContactedAt" = COALESCE("techContactedAt", now() AT TIME ZONE 'UTC'),
		"techVisitMoves" = "techVisitMoves" + CASE WHEN "techVisitAt" IS NOT NULL AND $3::timestamptz IS NOT NULL
		                    AND "techVisitAt" <> ($3::timestamptz AT TIME ZONE 'UTC') THEN 1 ELSE 0 END,
		"techVisitAt" = COALESCE(($3::timestamptz AT TIME ZONE 'UTC'), "techVisitAt"),
		"scheduledAt" = COALESCE(($3::timestamptz AT TIME ZONE 'UTC'), "scheduledAt"),
		"updatedAt" = now() WHERE id = $1`, id, decision, visitAt)
	return err
}

func (r *BookingRepository) TechVisited(id string) error {
	_, err := r.db.Exec(`UPDATE "Booking" SET "techVisitedAt" = COALESCE("techVisitedAt", now() AT TIME ZONE 'UTC'),
		"updatedAt" = now() WHERE id = $1`, id)
	return err
}

// IsInvolved هل الموظف إله علاقة بالحجز (مكلّف، سجّله، محوّل إله، أو مشرفه) —
// للقراءات التفصيلية (التقدّم، الطلعات) لمن ما عنده صلاحية كل الحجوزات.
func (r *BookingRepository) IsInvolved(bookingID, employeeID string) bool {
	var ok bool
	errlog.Err(r.db.Get(&ok, `SELECT EXISTS (
		SELECT 1 FROM "Booking" b WHERE b.id = $1 AND (
			$2 IN (COALESCE(b."createdById", ''), COALESCE(b."handoverToId", ''), COALESCE(b."projectSupervisorId", ''),
			       COALESCE(b."inspectionSupervisorId", ''), COALESCE(b."confirmedByEmployeeId", ''))
			OR EXISTS (SELECT 1 FROM "BookingAssignment" ba WHERE ba."bookingId" = b.id AND ba."employeeId" = $2)))`,
		bookingID, employeeID))
	return ok
}

// RecentDuplicate (ع) 10-14: «الحجز ينحفظ مرتين» — نفس الزبون ونفس الخدمة
// الرئيسية ونفس العنوان خلال دقيقتين = نفس الحجز (ضغطتين أو نت بطيء يعيد الطلب).
func (r *BookingRepository) RecentDuplicate(customerID string, serviceID, address *string) (string, error) {
	var id string
	err := r.db.Get(&id, `SELECT id FROM "Booking" WHERE "customerId" = $1
		AND "serviceId" IS NOT DISTINCT FROM $2
		AND COALESCE(btrim(address), '') = COALESCE(btrim($3), '')
		AND "createdAt" > now() - interval '2 minutes' AND status::text <> 'CANCELLED'
		ORDER BY "createdAt" LIMIT 1`, customerID, serviceID, address)
	return id, err
}

// ArchiveStaleInquiries (ع) 10-23: «إذا متواصل ويا الزبون وعبرت عليه خمس أيام ما
// اريد الحجز، يتسجل بالأرشيف على إنه استفسار فقط». الي ينتظر قرار الزبون أكثر من
// ٥ أيام يتأرشف بسبب واضح — ويرجع من الأرشيف إذا الزبون رجع.
func (r *BookingRepository) ArchiveStaleInquiries() (int64, error) {
	res, err := r.db.Exec(`UPDATE "Booking" SET "archivedAt" = now(),
		"archiveReason" = '📝 استفسار فقط — الزبون ما قرر خلال ٥ أيام'
		WHERE "waitingKind" = 'CUSTOMER_DECISION' AND "waitingSince" < now() - interval '5 days'
		  AND "archivedAt" IS NULL AND status::text NOT IN ('COMPLETED', 'CANCELLED')`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// CrewIDs (11-15) معرّفات الكادر المعيّن على حجز — لإشعار الإلغاء.
func (r *BookingRepository) CrewIDs(bookingID string) ([]string, error) {
	ids := []string{}
	err := r.db.Select(&ids, `SELECT DISTINCT "employeeId" FROM "BookingAssignment" WHERE "bookingId" = $1`, bookingID)
	return ids, err
}
