"""رموز صلاحيات حجز القاعات (في الكتالوج apps/authorization/codes.py؛ تُنشأ في القاعدة بقرار مدير النظام)."""

MANAGE_HALL = "halls.manage_hall"    # إضافة القاعات وتعديلها واختيار مسار حجزها (بنطاق وحدة القاعة)
BOOK_HALL = "halls.book_hall"        # حجز قاعة (بنطاق وحدة القاعة: يحجز القاعات التي يغطيها نطاقه فقط)
VIEW_BOOKING = "halls.view_booking"  # مشاهدة جدول حجوزات القاعة
VIEW_REPORTS = "halls.view_reports"  # تقارير الحجز والإشغال (بنطاق وحدة القاعة)

HALL_CODES = (MANAGE_HALL, BOOK_HALL, VIEW_BOOKING, VIEW_REPORTS)
