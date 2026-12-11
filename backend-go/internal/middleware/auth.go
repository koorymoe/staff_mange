package middleware

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"staffmange-api/internal/model"
	"staffmange-api/internal/repository"
	"staffmange-api/internal/service"
)

// authzViolationNotifyThreshold أول عدد محاولات وصول مرفوضة نبعث بعده تنبيه
// للإدارة — وبعدها كل مضاعف له (3، 6, 9...) حتى ننبه لو المحاولات استمرت
// بدون ما نغرق الإدارة برسالة كل محاولة وحدة.
const authzViolationNotifyThreshold = 3

type contextKey string

const (
	ContextEmployeeID contextKey = "employeeId"
	ContextRole       contextKey = "role"
	ContextRealm      contextKey = "realm"
	// ContextStealthBy 🕶️ معرّف المالك إذا الجلسة دخول متخفي (ع 10-23).
	ContextStealthBy contextKey = "stealthBy"
)

// writeError يكتب استجابة خطأ بنفس شكل handler.WriteError دون استيراد حزمة
// handler هنا (تفادياً لحلقة استيراد بما إن handler يستورد middleware أيضاً).
func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

// SessionCookie اسم كوكي الجلسة (٧ي): HttpOnly — كود الصفحة ما يگدر يقراها.
const SessionCookie = "sm_session"

// SetSessionCookie يحط الكوكي بعد الدخول (طبقة الموظفين بس).
func SetSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{Name: SessionCookie, Value: token, Path: "/api", HttpOnly: true,
		Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https", SameSite: http.SameSiteStrictMode, MaxAge: 12 * 3600})
}

// ClearSessionCookie يمسحها بالخروج.
func ClearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: SessionCookie, Value: "", Path: "/api", HttpOnly: true,
		Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https", SameSite: http.SameSiteStrictMode, MaxAge: -1})
}

// RequireAuth يتحقق من وجود JWT صالح بالطلب ويرفض أي طلب بدونه. كمان يتحقق
// من حالة الحساب والدور الحقيقيين بقاعدة البيانات بكل طلب (مو بس وقت تسجيل
// الدخول) — حتى لو التوكن نفسه لسه صالح تقنياً:
//   - حساب موقوف (SUSPENDED) أو محذوف ما يقدر يستخدم النظام أبداً بعدها.
//   - الدور المعتمد بكل فحص صلاحيات هو دور الموظف الحالي بقاعدة البيانات،
//     مو الدور القديم المخزّن جوا التوكن وقت تسجيل الدخول — قبل هذا التعديل،
//     تنزيل موظف من ADMIN لدور عادي ما كان يبطل صلاحياته العملية إلا بعد
//     انتهاء التوكن (لغاية ١٢ ساعة) أو تسجيل خروج/دخول يدوي.
func RequireAuth(auth *service.AuthService, employees *repository.EmployeeRepository) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// (دازاي 11-29) مفتاح المراجعة — قراءة بس بعين المالك
			if ctx, ok, denied := agentReader(r); ok { // (بالتجربة: AGENT_KEY_WRITE يفتح الكتابة)
				if denied {
					writeError(w, http.StatusForbidden, "🔑 مفتاح المراجعة — قراءة فقط")
					return
				}
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}
			header := r.Header.Get("Authorization")
			var tokenString string
			if strings.HasPrefix(header, "Bearer ") {
				tokenString = strings.TrimPrefix(header, "Bearer ")
			} else if c, err := r.Cookie(SessionCookie); err == nil && c.Value != "" {
				// ٧ي (11-04، بالتدريج): الكوكي المحمية بديل الترويسة. حماية CSRF:
				// أي كتابة بالكوكي لازم وياها ترويسة X-Requested-With (المتصفح ما يحطها
				// لطلب جاي من موقع ثاني)، وفوقها SameSite=Strict.
				if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions &&
					r.Header.Get("X-Requested-With") == "" {
					writeError(w, http.StatusForbidden, "طلب مرفوض (CSRF)")
					return
				}
				tokenString = c.Value
			} else {
				writeError(w, http.StatusUnauthorized, "يجب تسجيل الدخول")
				return
			}
			claims, err := auth.ParseToken(tokenString)
			if err != nil {
				writeError(w, http.StatusUnauthorized, "جلسة الدخول منتهية، الرجاء تسجيل الدخول مجدداً")
				return
			}

			status, role, err := employees.StatusAndRoleByID(claims.EmployeeID)
			if err != nil || status != "ACTIVE" {
				writeError(w, http.StatusUnauthorized, "تم إيقاف هذا الحساب — راجع إدارة النظام")
				return
			}

			// إبطال الجلسات: أي توكن صدر قبل آخر إبطال (تغيير كلمة سر، حظر،
			// إنهاء جلسات) يُرفض فوراً — بدونه التوكن المسروق يضل شغّال 12 ساعة.
			if !auth.SessionValid(claims.EmployeeID, claims.IssuedAt) {
				writeError(w, http.StatusUnauthorized, "انتهت صلاحية الجلسة — سجّل دخول مجدداً")
				return
			}

			// الطبقة: التوكنات القديمة بلا realm تنعتبر staff.
			realm := claims.Realm
			if realm == "" {
				realm = service.RealmStaff
			}
			// ⚠️ توكن مركز القيادة **ما يشتغل** على مسارات الموظفين.
			// بدون هذا الحاجز، الفصل بين الطبقتين يصير بالاسم بس: يكفي
			// تبدّل المسار بالمتصفح وتشتغل بكل النظام بتوكن القيادة.
			// مسارات القيادة تسمح لنفسها بحارس مستقل (RequireCommandRealm).
			if realm != service.RealmStaff && !strings.HasPrefix(r.URL.Path, "/api/command/") {
				writeError(w, http.StatusForbidden, "توكن مركز القيادة ما يشتغل على هذا المسار")
				return
			}

			stealth := claims.StealthBy != ""
			// 🕶️ المتخفي ما يطلّع الموظف «متصل هسه»
			if seenRecorder != nil && !stealth {
				seenRecorder(claims.EmployeeID)
			}
			// (دازاي 11-29) موجود بشبكة الشركة؟ (المتخفي ما ينحسب)
			if networkRecorder != nil && !stealth {
				networkRecorder(claims.EmployeeID, ClientIP(r))
			}
			ctx := context.WithValue(r.Context(), ContextEmployeeID, claims.EmployeeID)
			ctx = context.WithValue(ctx, ContextRole, role)
			ctx = context.WithValue(ctx, ContextRealm, realm)
			if stealth {
				ctx = context.WithValue(ctx, ContextStealthBy, claims.StealthBy)
				// 🔍 وضع الفحص **قراءة بس** (ع 10-23: «اريد بس افحص»): أي تعديل
				// ينرفض من السيرفر — ما ينحفظ شي باسم الموظف أبداً، ولا ينحسب مخالفة.
				if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
					// كتابات تلقائية من الواجهة (قريت الإشعار، موقع الجهاز): «تمام» بلا ما
					// تنحفظ — حتى ما تطلع رسالة خطأ، ولا تتأشّر إشعارات الموظف مقروءة.
					if p := r.URL.Path; strings.HasPrefix(p, "/api/notifications/") || strings.HasPrefix(p, "/api/location-pings") {
						w.Header().Set("Content-Type", "application/json")
						_, _ = w.Write([]byte(`{"success":true,"ok":true}`))
						return
					}
					if stealthRecorder != nil {
						go stealthRecorder(claims.StealthBy, claims.EmployeeID, r.Method, r.URL.Path, http.StatusForbidden)
					}
					writeError(w, http.StatusForbidden, "🔍 وضع الفحص — قراءة فقط، لا يُحفظ شيء باسم الموظف")
					return
				}
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}
			// سجل النشاط: كل حفظ ناجح (مو قراءة) ينكتب — «شنو سوّى اليوم».
			if activityRecorder != nil && r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
				sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
				next.ServeHTTP(sw, r.WithContext(ctx))
				if sw.status < 400 {
					go activityRecorder(claims.EmployeeID, r.Method, r.Pattern, r.URL.Path, sw.status)
				}
				return
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// lockoutRepo يُحقن مرة وحدة عند الإقلاع — الميدل وير ما ياخذه بكل نداء حتى
// ما نغيّر توقيع كل الدوال الموجودة.
var lockoutRepo *repository.SecurityLockoutRepository

// SetLockoutRepository يربط مستودع الحظر بالميدل وير (يُنادى من main).
func SetLockoutRepository(r *repository.SecurityLockoutRepository) { lockoutRepo = r }

// عتبة الحظر التلقائي على محاولات الوصول غير المخوّلة.
//
// ليش عتبة مو حظر من أول محاولة؟ الحظر الفوري كان يوكع بيه الموظف العادي:
// القائمة الجانبية تعرض رابط، الصفحة تنادي خادم ما يخصه، يجي ٤٠٣ واحد،
// وينحظر الحساب حظر دائم ما ينفك إلا بيد المالك. المهاجم الحقيقي يجرّب
// عشرات المسارات، فالعتبة تمسكه، والموظف الي دس دوسة غلط ما تأذيه.
const (
	authzLockThreshold = 5
	authzLockWindow    = 10 * time.Minute
)

// authzViolationLog يخزّن أوقات المحاولات المرفوضة الأخيرة لكل موظف حتى
// نحسب "٥ محاولات خلال ١٠ دقائق" بدل العدّاد التراكمي مدى الحياة.
var authzViolationLog = struct {
	sync.Mutex
	hits map[string][]time.Time
}{hits: make(map[string][]time.Time)}

// registerAuthzViolation يسجّل محاولة جديدة ويرجّع عددها داخل النافذة.
func registerAuthzViolation(employeeID string, now time.Time) int {
	authzViolationLog.Lock()
	defer authzViolationLog.Unlock()

	cutoff := now.Add(-authzLockWindow)
	kept := authzViolationLog.hits[employeeID][:0]
	for _, t := range authzViolationLog.hits[employeeID] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	kept = append(kept, now)
	authzViolationLog.hits[employeeID] = kept

	// تنظيف دوري: نشيل الموظفين الي ما عدهم محاولات فعّالة حتى الخريطة ما
	// تكبر بلا حدود على سيرفر شغّال أشهر.
	if len(authzViolationLog.hits) > 1000 {
		for id, times := range authzViolationLog.hits {
			if len(times) == 0 || !times[len(times)-1].After(cutoff) {
				delete(authzViolationLog.hits, id)
			}
		}
	}
	return len(kept)
}

// recordViolationAndBlock تسجل محاولة وصول مرفوضة وترد "ممنوع".
//
// الحظر التلقائي ما ينحرك إلا بشرطين مع بعض:
//  1. الطلب مو مجرد قراءة (GET/HEAD/OPTIONS) — فتح صفحة غلط مو اعتداء.
//  2. الموظف تجاوز authzLockThreshold محاولة خلال authzLockWindow.
//
// وبكل الحالات ننبّه الإدارة حتى القرار البشري يضل موجود.
func recordViolationAndBlock(w http.ResponseWriter, r *http.Request, employees *repository.EmployeeRepository, notifications *repository.NotificationRepository, employeeID string) {
	// 🕶️ المالك بالدخول المتخفي: الرفض ما ينحسب مخالفة على الموظف ولا يقرّبه من الحظر
	if r != nil && IsStealth(r) {
		writeError(w, http.StatusForbidden, "🔍 وضع الفحص — هذا غير مسموح لدور هذا الموظف (لم تُحسب مخالفة)")
		return
	}
	RecordViolation(r, employees, notifications, employeeID)
	// (دازاي 11-15) قاعدة النظام: الرفض = 404 — الي ما مسموحله ما يعرف حتى إن الشي موجود.
	writeError(w, http.StatusNotFound, "لا تملك صلاحية الوصول لهذه العملية")
}

// RecordViolation يسجّل محاولة وصول مرفوضة (العدّ، الحظر التلقائي على الكتابات،
// تنبيه الإدارة) **بلا ما يكتب رد** — نواة «ون بيس» ترد 404 بنفسها. المتخفي ما ينحسب.
func RecordViolation(r *http.Request, employees *repository.EmployeeRepository, notifications *repository.NotificationRepository, employeeID string) {
	if r != nil && IsStealth(r) {
		return
	}
	if employeeID != "" && employees != nil {
		if violations, err := employees.RecordAuthzViolation(employeeID); err == nil {
			name, nameErr := employees.NameByID(employeeID)
			if nameErr != nil || name == "" {
				name = employeeID
			}
			readOnly := r != nil && (r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions)
			// القراءات ما تُحسب بالنافذة أصلاً — لا تحظر ولا تقرّب الموظف من
			// الحظر. لو حسبناها، موظف جمّع ٤٠٣ من روابط قائمة مكسورة ينحظر
			// بأول عملية كتابة عادية.
			recent := 0
			if !readOnly {
				recent = registerAuthzViolation(employeeID, time.Now())
			}

			if lockoutRepo != nil {
				_ = lockoutRepo.LogEvent(&employeeID, name, "AUTHZ_VIOLATION",
					fmt.Sprintf("محاولة وصول غير مخوّلة رقم %d (%d كتابة خلال %s)", violations, recent, authzLockWindow), "", "")

				if recent >= authzLockThreshold {
					locked, _ := lockoutRepo.Lock(employeeID, repository.LockReasonAuthzAbuse,
						fmt.Sprintf("حاول %d مرات الوصول إلى عمليات غير مخوّل بها خلال %s", recent, authzLockWindow))
					if locked {
						_ = lockoutRepo.LogEvent(&employeeID, name, "ACCOUNT_LOCKED",
							"انحظر تلقائياً بعد تكرار محاولات وصول غير مخوّلة", "", "")
						if notifications != nil {
							_ = notifications.CreateForRole("ADMIN", "authz_violation",
								fmt.Sprintf("🔒 انحظر حساب %s تلقائياً — كرّر محاولات وصول غير مخوّلة", name))
						}
					}
				}
			}
			if violations > 0 && violations%authzViolationNotifyThreshold == 0 && notifications != nil {
				_ = notifications.CreateForRole("ADMIN", "authz_violation",
					fmt.Sprintf("⚠️ الموظف %s حاول %d مرة الوصول إلى عملية غير مخوّل بها — راجع صلاحياته/دوره", name, violations))
			}
		}
	}
}

// RequireRole يمنع الوصول إلا لأصحاب الأدوار المذكورة (يُستخدم بعد RequireAuth).
// أي محاولة وصول مرفوضة تُسجَّل، وتكرارها ينبّه الإدارة (بدون إيقاف تلقائي).
func RequireRole(employees *repository.EmployeeRepository, notifications *repository.NotificationRepository, roles ...string) func(http.Handler) http.Handler {
	allowed := make(map[string]bool, len(roles))
	for _, role := range roles {
		allowed[role] = true
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			role, _ := r.Context().Value(ContextRole).(string)
			// OWNER يتخطى أي قيد أدوار — حساب المالك الأساسي، أقوى من أي دور ثاني بما فيه ADMIN
			// (ع) 10-16: صاحب صلاحية monitoring يعدّي وين ما الدور «MONITOR» مسموح.
			if role != "OWNER" && !(allowed[role] || (allowed["MONITOR"] && IsMonitor(r)) || hasOrgRoleIn(r, allowed)) {
				recordViolationAndBlock(w, r, employees, notifications, EmployeeIDFromContext(r))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequirePermission يسمح بالوصول لـ ADMIN دائماً، أو لأي موظف عنده الصلاحية المذكورة
// من جدول الصلاحيات المخصصة (يُستخدم بعد RequireAuth). أي محاولة وصول مرفوضة
// تُسجَّل، وتكرارها ينبّه الإدارة (بدون إيقاف تلقائي).
func RequirePermission(permissions *repository.PermissionRepository, employees *repository.EmployeeRepository, notifications *repository.NotificationRepository, permissionName string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			role, _ := r.Context().Value(ContextRole).(string)
			if model.IsAdminRole(role) {
				next.ServeHTTP(w, r)
				return
			}
			employeeID, _ := r.Context().Value(ContextEmployeeID).(string)
			perms, err := permissions.ListForEmployee(employeeID)
			if err != nil {
				recordViolationAndBlock(w, r, employees, notifications, employeeID)
				return
			}
			for _, p := range perms {
				if p.Name == permissionName {
					next.ServeHTTP(w, r)
					return
				}
			}
			recordViolationAndBlock(w, r, employees, notifications, employeeID)
		})
	}
}

// RequireAnyPermission نفس RequirePermission لكن يسمح لو الموظف عنده أي وحدة
// من عدة صلاحيات معطاة (OR مو AND) — يُستخدم لما ميزة وحدة يقدر يوصلها أكثر
// من مستوى صلاحية (مثلاً عروض الأسعار: إضافة فقط / إضافة وتعديل / الكل).
func RequireAnyPermission(permissions *repository.PermissionRepository, employees *repository.EmployeeRepository, notifications *repository.NotificationRepository, permissionNames ...string) func(http.Handler) http.Handler {
	allowed := make(map[string]bool, len(permissionNames))
	for _, name := range permissionNames {
		allowed[name] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			role, _ := r.Context().Value(ContextRole).(string)
			if model.IsAdminRole(role) {
				next.ServeHTTP(w, r)
				return
			}
			employeeID, _ := r.Context().Value(ContextEmployeeID).(string)
			perms, err := permissions.ListForEmployee(employeeID)
			if err != nil {
				recordViolationAndBlock(w, r, employees, notifications, employeeID)
				return
			}
			for _, p := range perms {
				if allowed[p.Name] {
					next.ServeHTTP(w, r)
					return
				}
			}
			recordViolationAndBlock(w, r, employees, notifications, employeeID)
		})
	}
}

// RequireLeader يسمح بالوصول فقط للموظفين "ليدر" (isLeader=true) — يُقرأ العلم
// طازج من قاعدة البيانات بكل طلب (مو من التوكن) لنفس سبب StatusAndRoleByID:
// تنزيل موظف من ليدر ما لازم يبقى فعّال إلا بعد تحديث قاعدة البيانات مباشرة.
// ADMIN وOWNER يتخطون هذا الشرط دايماً.
func RequireLeader(employees *repository.EmployeeRepository, notifications *repository.NotificationRepository) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			role, _ := r.Context().Value(ContextRole).(string)
			if model.IsAdminRole(role) {
				next.ServeHTTP(w, r)
				return
			}
			employeeID := EmployeeIDFromContext(r)
			isLeader, err := employees.IsLeaderFreshByID(employeeID)
			if err != nil || !isLeader {
				recordViolationAndBlock(w, r, employees, notifications, employeeID)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireLeaderOrBookingServiceManager نفس RequireLeader بالضبط، بس
// يسمح زيادةً لـ**مسؤول خدمة الحجز** الي بالطلب.
//
// ليش موجود: بخدمات مثل الجي بي اس والداش كام، الفاتورة على مسؤول
// الخدمة مو على الفني — ومسؤول الخدمة مو بالضرورة ليدر.
//
// ⚠️⚠️ **الحارس يتوسّع ما ينفكّ.** الي مو ليدر ولا مسؤول الخدمة يبقى
// يمر بنفس `recordViolationAndBlock` — يعني تنسجّل مخالفته ويتقرّب من
// الحظر التلقائي، بالضبط مثل اليوم. لو نقلنا الفحص جوّا الهاندلر
// (أسهل بكثير) چان ضاع هالجزء بصمت: الرفض يصير رسالة خطأ عادية،
// والي يجرّب يفوّت الحارس مية مرة ما ينحظر ولا أحد ينتبه.
//
// ⚠️ ويقرا الجسم ويرجّعه: `bookingId` ما يجي بالمسار، يجي بجسم الطلب.
// بلا الإرجاع، الهاندلر يلگه جسماً فاضياً — وتصير الفاتورة تفشل
// بـ«بيانات الطلب غير صحيحة» بلا أي علاقة بالسبب الحقيقي.
func RequireLeaderOrBookingServiceManager(
	employees *repository.EmployeeRepository,
	notifications *repository.NotificationRepository,
	isManagerOfBooking func(employeeID, bookingID string) (bool, error),
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			role, _ := r.Context().Value(ContextRole).(string)
			if model.IsAdminRole(role) {
				next.ServeHTTP(w, r)
				return
			}
			employeeID := EmployeeIDFromContext(r)

			if isLeader, err := employees.IsLeaderFreshByID(employeeID); err == nil && isLeader {
				next.ServeHTTP(w, r)
				return
			}

			// مو ليدر — نشوف إذا مسؤول خدمة هالحجز
			bookingID := ""
			if r.Body != nil {
				raw, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
				_ = r.Body.Close()
				if err == nil {
					r.Body = io.NopCloser(bytes.NewReader(raw))
					var probe struct {
						BookingID string `json:"bookingId"`
					}
					_ = json.Unmarshal(raw, &probe)
					bookingID = probe.BookingID
				}
			}
			if bookingID != "" && isManagerOfBooking != nil {
				if ok, err := isManagerOfBooking(employeeID, bookingID); err == nil && ok {
					next.ServeHTTP(w, r)
					return
				}
			}

			recordViolationAndBlock(w, r, employees, notifications, employeeID)
		})
	}
}

// RequireOwner يقصر المسار على حساب المالك وحده — ولا حتى ADMIN.
//
// ثلاث فروقات مقصودة عن RequireRole("OWNER"):
//
//  1. يرجّع 404 مو 403. الـ403 يعترف إن المسار موجود ويكشف وجود الميزة
//     لأي واحد يجرّب. الـ404 ما يفرّق عن أي رابط مو موجود أصلاً.
//  2. ما ينبّه الإدارة ولا يسجّل مخالفة. تنبيه «فلان حاول يوصل لعملية
//     مو مخوّل لها» يوصل لـADMIN — يعني نفس الشي الي نخبّيه ينكشف
//     بالإشعار.
//  3. ما يقرّب أحد من الحظر التلقائي.
//
// تُستخدم لمراقبة النسخ الاحتياطية: المالك سلّم إدارة النظام لكن
// الإشراف على النسخ يبقى عنده هو بس.
func RequireOwner() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if role, _ := r.Context().Value(ContextRole).(string); role != "OWNER" {
				writeError(w, http.StatusNotFound, "المسار غير موجود")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireOwnerOnly يقصر المسار على المالك — ولا حتى ADMIN — بس **بلا
// عقوبة**: يرجّع 403 برسالة واضحة، ما يسجّل مخالفة ولا يقرّب أحد من
// الحظر التلقائي.
//
// ⚠️ ليش مو RequireRole("OWNER")؟
// لأنها تنادي recordViolationAndBlock، ويعني مدير النظام الي يضغط زر
// باقي بواجهة قديمة بالكاش **ينحظر حسابه بعد ٣ ضغطات**. الميزة هنا
// محصورة مو مخفية، والمنع المشروع مو محاولة اختراق.
//
// ⚠️ وليش مو RequireOwner (الـ404)؟
// الـ404 للأشياء الي وجودها نفسه سر (النسخ الاحتياطية). فتح الحسابات
// مو سر — مدير النظام يعرف إن الحسابات موجودة، بس ما إله يفتحها.
// رسالة واضحة أحسن من إخفاء يخلّيه يظن النظام مكسور.
//
// تُستخدم لفتح الحسابات: المالك سلّم إدارة النظام، بس **منو يدخل
// النظام** يبقى قراره هو.
func RequireOwnerOnly(message string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if role, _ := r.Context().Value(ContextRole).(string); role != "OWNER" {
				writeError(w, http.StatusNotFound, message) // (11-15) الرفض = 404
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireLeaderOrPermission يسمح بالوصول لليدر (isLeader فريش من قاعدة البيانات،
// نفس RequireLeader) أو لأي موظف عنده صلاحية مخصصة معينة (نفس RequirePermission)
// أو ADMIN/OWNER. تُستخدم لسلة الليدر (leader_basket): افتراضياً حصراً لليدر،
// لكن الإدارة تقدر تمنحها لموظف MONITOR أيضاً عبر صفحة الصلاحيات بدون ما يصير
// ليدر فعلياً (isLeader=false يبقى كما هو).
// RequireRoleOrPermission يسمح بالوصول لأي موظف دوره ضمن roles المذكورة (زي
// RequireRole) أو لأي موظف عنده الصلاحية المخصصة permissionName (زي RequirePermission)
// أو ADMIN/OWNER دايماً. يُستخدم لتوسيع وصول مبني على الدور (مثلاً requireHR)
// ليشمل أيضاً أي موظف مُنح صلاحية مخصصة مكافئة من صفحة الصلاحيات، بدون ما نلغي
// وصول الأدوار الأصلية.
func RequireRoleOrPermission(permissions *repository.PermissionRepository, employees *repository.EmployeeRepository, notifications *repository.NotificationRepository, roles []string, permissionName string) func(http.Handler) http.Handler {
	allowed := make(map[string]bool, len(roles))
	for _, role := range roles {
		allowed[role] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			role, _ := r.Context().Value(ContextRole).(string)
			if model.IsAdminRole(role) || (allowed[role] || (allowed["MONITOR"] && IsMonitor(r))) || hasOrgRoleIn(r, allowed) {
				next.ServeHTTP(w, r)
				return
			}
			employeeID := EmployeeIDFromContext(r)
			if perms, err := permissions.ListForEmployee(employeeID); err == nil {
				for _, p := range perms {
					if p.Name == permissionName {
						next.ServeHTTP(w, r)
						return
					}
				}
			}
			recordViolationAndBlock(w, r, employees, notifications, employeeID)
		})
	}
}

// RequireRoleOrAnyPermission نفس RequireRoleOrPermission لكن يقبل أكثر من صلاحية
// (OR) — يُستخدم لما ميزة وحدة يقدر يوصلها دور معيّن أو أي وحدة من عدة صلاحيات
// (مثلاً إنشاء مشروع: مدير المشاريع، أو صلاحية إدارة المشاريع الكاملة، أو صلاحية
// "إضافة مشروع فقط" المبسّطة).
func RequireRoleOrAnyPermission(permissions *repository.PermissionRepository, employees *repository.EmployeeRepository, notifications *repository.NotificationRepository, roles []string, permissionNames ...string) func(http.Handler) http.Handler {
	ok := RoleOrAnyPermissionCheck(permissions, roles, permissionNames...)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if ok(r) {
				next.ServeHTTP(w, r)
				return
			}
			recordViolationAndBlock(w, r, employees, notifications, EmployeeIDFromContext(r))
		})
	}
}

// RoleOrAnyPermissionCheck نفس شرط RequireRoleOrAnyPermission بس بلا تسجيل مخالفة —
// للفحص داخل الـhandler (مثلاً: صاحب السجل يشوفه، والمراقب يشوف الكل).
func RoleOrAnyPermissionCheck(permissions *repository.PermissionRepository, roles []string, permissionNames ...string) func(*http.Request) bool {
	allowedRoles := make(map[string]bool, len(roles))
	for _, role := range roles {
		allowedRoles[role] = true
	}
	allowedPerms := make(map[string]bool, len(permissionNames))
	for _, name := range permissionNames {
		allowedPerms[name] = true
	}
	return func(r *http.Request) bool {
		role, _ := r.Context().Value(ContextRole).(string)
		if model.IsAdminRole(role) || (allowedRoles[role] || (allowedRoles["MONITOR"] && IsMonitor(r))) || hasOrgRoleIn(r, allowedRoles) {
			return true
		}
		if perms, err := permissions.ListForEmployee(EmployeeIDFromContext(r)); err == nil {
			for _, p := range perms {
				if allowedPerms[p.Name] {
					return true
				}
			}
		}
		return false
	}
}

func RequireLeaderOrPermission(permissions *repository.PermissionRepository, employees *repository.EmployeeRepository, notifications *repository.NotificationRepository, permissionName string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			role, _ := r.Context().Value(ContextRole).(string)
			if model.IsAdminRole(role) {
				next.ServeHTTP(w, r)
				return
			}
			employeeID := EmployeeIDFromContext(r)
			if isLeader, err := employees.IsLeaderFreshByID(employeeID); err == nil && isLeader {
				next.ServeHTTP(w, r)
				return
			}
			if perms, err := permissions.ListForEmployee(employeeID); err == nil {
				for _, p := range perms {
					if p.Name == permissionName {
						next.ServeHTTP(w, r)
						return
					}
				}
			}
			recordViolationAndBlock(w, r, employees, notifications, employeeID)
		})
	}
}

// RequireLeaderOrAnyPermission نفس السابقة بس تقبل أكثر من صلاحية — تُستخدم
// لفواتير الليدر: يشوفها الليدر، أو صاحب سلة الليدر، أو المحاسب.
func RequireLeaderOrAnyPermission(permissions *repository.PermissionRepository, employees *repository.EmployeeRepository, notifications *repository.NotificationRepository, permissionNames ...string) func(http.Handler) http.Handler {
	allowed := make(map[string]bool, len(permissionNames))
	for _, n := range permissionNames {
		allowed[n] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			role, _ := r.Context().Value(ContextRole).(string)
			if model.IsAdminRole(role) {
				next.ServeHTTP(w, r)
				return
			}
			employeeID := EmployeeIDFromContext(r)
			if isLeader, err := employees.IsLeaderFreshByID(employeeID); err == nil && isLeader {
				next.ServeHTTP(w, r)
				return
			}
			if perms, err := permissions.ListForEmployee(employeeID); err == nil {
				for _, p := range perms {
					if allowed[p.Name] {
						next.ServeHTTP(w, r)
						return
					}
				}
			}
			recordViolationAndBlock(w, r, employees, notifications, employeeID)
		})
	}
}

// RequireLeaderOrRoleOrAnyPermission يمرّر: الليدر · أو دوراً من القائمة ·
// أو منو عنده وحدة من الصلاحيات.
//
// ⚠️ ليش انبنت؟ الصلاحيات بهذا النظام تنقرأ من صفوف "EmployeePermission"
// **فقط** — `RoleDefaultPermissions` تنطبّق وقت إنشاء الموظف مو وقت
// الفحص. يعني حارس مبني على الصلاحية وحدها **ما يمرّر المراقب بدوره**
// لو حسابه ماكو إله الصف (حسابات قديمة، أو انمسح الصف بتعديل صلاحيات).
//
// وهذا خطر حقيقي لمن ننشل بنداً من قائمته ونحوّله لمكتبه: الواجهة
// تعرض التبويب حسب الدور، والخادم يرفض حسب الصلاحية — فيفتح المراقب
// شاشة فاضية ويظن النظام مكسوراً. الحارس لازم يطابق شرط العرض بالضبط.
func RequireLeaderOrRoleOrAnyPermission(permissions *repository.PermissionRepository, employees *repository.EmployeeRepository, notifications *repository.NotificationRepository, roles []string, permissionNames ...string) func(http.Handler) http.Handler {
	allowedRoles := make(map[string]bool, len(roles))
	for _, rr := range roles {
		allowedRoles[rr] = true
	}
	allowed := make(map[string]bool, len(permissionNames))
	for _, n := range permissionNames {
		allowed[n] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			role, _ := r.Context().Value(ContextRole).(string)
			if model.IsAdminRole(role) || (allowedRoles[role] || (allowedRoles["MONITOR"] && IsMonitor(r))) || hasOrgRoleIn(r, allowedRoles) {
				next.ServeHTTP(w, r)
				return
			}
			employeeID := EmployeeIDFromContext(r)
			if isLeader, err := employees.IsLeaderFreshByID(employeeID); err == nil && isLeader {
				next.ServeHTTP(w, r)
				return
			}
			if perms, err := permissions.ListForEmployee(employeeID); err == nil {
				for _, p := range perms {
					if allowed[p.Name] {
						next.ServeHTTP(w, r)
						return
					}
				}
			}
			recordViolationAndBlock(w, r, employees, notifications, employeeID)
		})
	}
}

func EmployeeIDFromContext(r *http.Request) string {
	id, _ := r.Context().Value(ContextEmployeeID).(string)
	return id
}

// RealmFromContext الطبقة: "staff" (نظام الشركة) أو "command" (مركز القيادة).
func RealmFromContext(r *http.Request) string {
	realm, _ := r.Context().Value(ContextRealm).(string)
	return realm
}

func RoleFromContext(r *http.Request) string {
	role, _ := r.Context().Value(ContextRole).(string)
	return role
}

// ═══ المراقب بالصلاحية — (ع) 10-16 ═══
// «مراقب جديد بنفس الصلاحيات يشوف نفس الشي»: صاحب صلاحية monitoring
// ينعامل مراقب بكل فحص كان مكتوب على اسم الدور.
var monitorPermChecker func(employeeID string) bool

// SetMonitorPermChecker يربط فحص صلاحية monitoring (يُنادى بالـmain).
func SetMonitorPermChecker(f func(employeeID string) bool) { monitorPermChecker = f }

// IsMonitor: دوره مراقب أو عنده صلاحية monitoring.
func IsMonitor(r *http.Request) bool {
	if RoleFromContext(r) == "MONITOR" {
		return true
	}
	return monitorPermChecker != nil && monitorPermChecker(EmployeeIDFromContext(r))
}

// ═══ الدور من المنصب — دازاي 11-01 ═══
// صاحب منصب بالهيكل ياخذ الدور الفعلي لوحدته (model.OrgUnitRole) فوك دوره.
var orgRolesFn func(employeeID string) []string

// SetOrgRolesFn يربط قراءة الأدوار الفعلية من الهيكل (يُنادى بالـmain).
func SetOrgRolesFn(f func(employeeID string) []string) { orgRolesFn = f }

type ctxKeyOrgRoles struct{}

// OrgRoles الأدوار الفعلية من منصب صاحب الطلب (فاضية للمدير/المالك).
func OrgRoles(r *http.Request) []string {
	role := RoleFromContext(r)
	if model.IsAdminRole(role) || orgRolesFn == nil {
		return nil
	}
	if v, ok := r.Context().Value(ctxKeyOrgRoles{}).([]string); ok {
		return v
	}
	roles := orgRolesFn(EmployeeIDFromContext(r))
	// تخزين بالطلب: نفس الطلب يفحص الدور أكثر من مرة
	*r = *r.WithContext(context.WithValue(r.Context(), ctxKeyOrgRoles{}, roles))
	return roles
}

// HasRole دوره الأصلي، أو المراقب بالصلاحية، أو دور فعلي من منصبه — واحد من roles.
func HasRole(r *http.Request, roles ...string) bool {
	role := RoleFromContext(r)
	for _, want := range roles {
		if role == want {
			return true
		}
		if want == "MONITOR" && IsMonitor(r) {
			return true
		}
	}
	for _, or := range OrgRoles(r) {
		for _, want := range roles {
			if or == want {
				return true
			}
		}
	}
	return false
}

// EffectiveRole مثل RoleFromContext، بس صاحب صلاحية monitoring (من غير
// المدير/المالك) يرجع "MONITOR"، وصاحب المنصب يرجع دور وحدته (دازاي 11-01)
// — للفحوصات المبنية على اسم الدور.
func EffectiveRole(r *http.Request) string {
	role := RoleFromContext(r)
	if model.IsAdminRole(role) {
		return role
	}
	if IsMonitor(r) {
		return "MONITOR"
	}
	if ors := OrgRoles(r); len(ors) > 0 {
		for _, p := range model.OrgRolePriority {
			for _, or := range ors {
				if or == p {
					return p
				}
			}
		}
	}
	return role
}

// ═══ سجل النشاط ═══
var activityRecorder func(employeeID, method, pattern, path string, status int)

var seenRecorder func(employeeID string)

var stealthRecorder func(ownerID, employeeID, method, path string, status int)

// SetStealthRecorder يربط سجل الدخول المتخفي (يُنادى من main).
func SetStealthRecorder(f func(ownerID, employeeID, method, path string, status int)) {
	stealthRecorder = f
}

// IsStealth الطلب من جلسة دخول متخفي؟
func IsStealth(r *http.Request) bool {
	v, _ := r.Context().Value(ContextStealthBy).(string)
	return v != ""
}

// SetSeenRecorder يربط «آخر ظهور» — يُنادى بكل طلب مسجّل (المسجِّل نفسه يخفف الكتابة).
func SetSeenRecorder(f func(employeeID string)) { seenRecorder = f }

// networkRecorder (دازاي 11-29) يسجّل الموظف موجود بالشركة إذا طلبه جاي من شبكتها.
var networkRecorder func(employeeID, ip string)

func SetNetworkRecorder(f func(employeeID, ip string)) { networkRecorder = f }

// SetActivityRecorder يربط مسجّل النشاط (يُنادى من main).
func SetActivityRecorder(f func(employeeID, method, pattern, path string, status int)) {
	activityRecorder = f
}

type statusWriter struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (s *statusWriter) WriteHeader(code int) {
	if !s.wrote {
		s.status, s.wrote = code, true
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusWriter) Write(b []byte) (int, error) {
	s.wrote = true
	return s.ResponseWriter.Write(b)
}

// Unwrap حتى http.ResponseController يوصل للـFlusher وغيره.
func (s *statusWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// clearAuthzViolations يصفّي سجل الموظف (يُستعمل بالاختبارات وبعد فك الحظر).
func clearAuthzViolations(employeeID string) {
	authzViolationLog.Lock()
	defer authzViolationLog.Unlock()
	delete(authzViolationLog.hits, employeeID)
}

// SkipInStealth 🕶️ مسارات تخص الموظف نفسه (موقعه بالـGPS…) — بالدخول المتخفي
// ترجع «تمام» بلا ما تسجّل شي، حتى موقع جهاز المالك ما ينحسب موقع الموظف.
func SkipInStealth() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if IsStealth(r) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"ok":true,"stealth":true}`))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// IsOwner الدور الحقيقي مالك (RoleFromContext يقلبه ADMIN).
func IsOwner(r *http.Request) bool {
	role, _ := r.Context().Value(ContextRole).(string)
	return role == "OWNER"
}

// hasOrgRoleIn دور فعلي من المنصب ضمن المسموح (ADMIN/OWNER ما ينعطون من المنصب).
func hasOrgRoleIn(r *http.Request, allowed map[string]bool) bool {
	for _, or := range OrgRoles(r) {
		if allowed[or] {
			return true
		}
	}
	return false
}
