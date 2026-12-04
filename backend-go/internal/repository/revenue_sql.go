package repository

// ═══ «الإيراد» — تعريف واحد لكل النظام (قرار (ع) 10-06) ═══
//
// قبل: الإحصائيات تجمع المحصّل حتى من الملغي والداخلي، ماتركس يجمع فواتير
// الليدر (حتى المسحوبة)، وتوزيع الخدمات يضيف العربون — فكل شاشة رقم.
// هسه: الإيراد = **الفلوس المستلمة فعلاً**:
//
//	المبلغ المستلم + الدفعة المقدّمة، لحجز منجز (تام أو جزئي)، مو داخلي،
//	مو مؤرشف، مو مطلوب حذفه — + دفعات المشاريع.
//
// قرار (ع) 10-09: دفعات المشروع **تنضاف** على مبلغ الحجز — قبل جانت تحل محله
// (أول دفعة تشيل مبلغ الحجز)، فالمشرف يرفع فلوس والمجموع ما يزيد.
// فواتير الليدر رقم ثاني «المفوتر»، والفرق بينهم يراقبه ماتركس.

// RevenueAmountSQL مبلغ الحجز المستلم.
func RevenueAmountSQL(q string) string {
	return `(COALESCE(` + q + `."amountCollected", 0) + COALESCE(` + q + `."advancePaid", 0))`
}

// RevenueBookingSQL شرط «حجز ينحسب بالإيراد» (بلا AND بادئة).
func RevenueBookingSQL(q string) string {
	return q + `.status::text IN ('COMPLETED', 'PARTIAL') AND ` + BookingCountableSQL(q) +
		` AND ` + q + `."bookingType" IS DISTINCT FROM 'INTERNAL'`
}

// ═══ الشغل داخل الشركة — **تقدير مو إيراد** (قرار (ع) 10-09) ═══
//
// الحجز الداخلي (شغل لأقسام الشركة، workLocation = IN_HOUSE) ما بيه فلوس زبون،
// فما يدخل بالإيراد فوگ. قيمته = المستلم + فاتورة «شغل داخل الشركة» (مبلغ يقدّره
// الليدر أو إداري الكوادر). تقرير «الأعمال داخل الشركة» و«وارد الموظفين» يستعملونه.
// (12-04 بلاغ #70: عمود «داخل الشركة» بوارد الموظفين چان صفر دايماً.)

// InternalWorkAmountSQL قيمة الشغل الداخلي للحجز.
func InternalWorkAmountSQL(q string) string {
	return `(COALESCE(` + q + `."amountCollected", 0) + COALESCE((SELECT SUM(li."netTotal") FROM "LeaderInvoice" li
		WHERE li."bookingId" = ` + q + `.id AND li."revokedAt" IS NULL AND li.systems::text LIKE '%شغل داخل الشركة%'), 0))`
}

// InternalWorkBookingSQL شرط «شغل داخل الشركة خلص» (بلا AND بادئة).
func InternalWorkBookingSQL(q string) string {
	return q + `.status = 'COMPLETED' AND ` + BookingCountableSQL(q) + ` AND ` + q + `."workLocation" = 'IN_HOUSE'`
}
