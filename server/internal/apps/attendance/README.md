# attendance — الدوام: الجداول، العطل الرسمية، الحضور، وحساب اليوم والشهر

**القواعد:** `docs/rules/ATTENDANCE.md` (معتمدة من دازاي 12-02). كل قاعدة إلها اختبار باسمها بـ`rules_test.go`
(مثل `TestRule_3_3_LateCountsFromScheduleStart`) — إذا انكسرت قاعدة، يطيح اختبارها.

## وين الحساب
`rules.go` — `Compute(DayInput) Day` (يوم واحد، بلا قاعدة) و`Summarize`. **نفس الدالة** للموظف («دوامي») وللمدير وللمراقب،
فالرقم ما يختلف بين شاشة وشاشة (شكوى دازاي عن النظام القديم).

| القاعدة | شلون |
|---|---|
| ١.١/١.٦ ماكو عطلة أسبوعية، الجمعة دوام | أيام الجدول الافتراضية = كل الأيام (127) |
| ١.٢ جدول ثابت أو مرن | `attendance_schedules` بتواريخ سريان، ما يتداخل (EXCLUDE)، ما يتعدل: جدول جديد من تاريخ يسكّر القديم |
| ١.٥ العطل الرسمية يحددها المالك | `attendance_holidays` — باليوم ماحد غايب، واللي يداوم حضوره يبين بلا تأخير |
| ٢.١ الحضور من شبكة الشركة | `attendance_networks` (CIDR)؛ الواجهة تنادي `POST /me/attendance/check-in` أول ما تفتح، والسيرفر يقرر من الـIP (خلف Caddy: `X-Real-IP`). أول تسجيل باليوم بس |
| ٢.٥ الميدان = أول شغلة | `MarkField(ctx, tx, accountID, ref)` — يناديه تطبيق الشغل (الحجوزات) بمعاملته |
| ٣.١ سماحية نص ساعة · ٣.٣ بعدها من وقت الدوام | 8:30 = بوقته، 8:40 = تأخير 40 دقيقة |
| ١.٤ تغيير الشفت ليوم بموافقة | `attendance_shift_changes` + مسار `attendance.shift_change` (السلسلة: اللي فوگ كرسيه يقرر). المعتمد يبدّل جدول ذاك اليوم بالحساب — `POST /api/v1/me/attendance/shift-changes` |
| ٣.٢ المرن بلا تأخير · ٤.٣ 8 ساعات من الحضور · ٥.٣ يوم ما داوم مو غياب | `KindFlexible` |
| ٤.١ الانصراف تلقائي بنهاية الشفت (والشفت يعبر نص الليل) | محسوب، مو مسجل |
| ٥.١ غياب = يوم دوام بلا حضور وبلا إجازة (بعد ما يخلص الشفت) | `absent`؛ قبل نهاية الشفت `pending` |
| ٥.٢ الإجازة مو غياب · ٦.٦ الزمنية ساعاتها مو تأخير | `leave` — من تطبيق `leaves` عن طريق `Service.Leaves` (`LeaveSource`)؛ الزمنية اللي تغطي بداية الدوام: الدوام يبدي من نهايتها |
| ٩.١ الشهر الميلادي | `?month=2026-12` |
| ٩.٢ تقرير إكسل لكل موظف يوم يوم | `GET /api/v1/attendance/export?month=&account=` (بنطاقه): ورقة الملخص + ورقة يوم بيوم — **نفس `Month`** اللي بالشاشة. المولّد `platform/xlsx` (بلا مكتبات، من اليمين لليسار، والنص ما ينقرا معادلة) |

## الجداول
`attendance_schedules` · `attendance_holidays` · `attendance_networks` · `attendance_checkins` (يُضاف بس، `UNIQUE(account_id, day)`).
القاعدة: ماكو حذف لأي شي، الجدول ما يتعدل (يتسكّر بس)، العطلة والشبكة توقف بسبب (مرة وحدة)، الحضور ما يتعدل.

## الأفعال
| الفعل | منو | المسار |
|---|---|---|
| `attendance.my` | سجلاته | `GET /api/v1/me/attendance?month=` |
| `attendance.request_shift_change` | سجلاته | `GET/POST /api/v1/me/attendance/shift-changes` |
| `attendance.check_in` | سجلاته | `POST /api/v1/me/attendance/check-in` (برّا الشبكة يرجع `checkedIn:false` ويا السبب، مو خطأ) |
| `attendance.view` | بنطاق وحداته | `GET /api/v1/attendance/team?month=` · `GET /api/v1/attendance/accounts/{id}?month=` |
| `attendance.manage_schedules` | بنطاق وحداته | `GET/POST /api/v1/attendance/accounts/{id}/schedules` (من اليوم وطالع، بسبب) |
| `attendance.manage_calendar` | الشركة كلها | `/api/v1/attendance/holidays` · `/api/v1/attendance/networks` (+ `/{id}/stop`) |

## الواجهة
«دوامي» `/me/attendance` (القائمة الدائرية) · «الدوام» `/admin/attendance` (الفريق + تفاصيل موظف + جداوله) · «العطل وشبكة الشركة» `/admin/attendance-calendar`.

## الجاي
- ✅ **المرحلة ب — الإجازات:** تطبيق `leaves` (شوف README مالته).
- **المرحلة ج:** ✅ الإكسل (٩.٢)، ✅ تغيير الشفت (١.٤). الباقي: ساعات البيت (٧) — تطبيق مستقل.
- **مؤجل:** الوقت المهدور (٨ — `docs/DEFERRED.md`).
