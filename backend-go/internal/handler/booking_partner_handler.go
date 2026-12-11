package handler

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"staffmange-api/internal/errlog"
	"staffmange-api/internal/middleware"
	"staffmange-api/internal/model"
	"staffmange-api/internal/repository"
	"staffmange-api/internal/service"
)

// ═══ حجوزات الشركاء (البروشور) — دازاي 12-01 ═══
// صديقه عنده بروشور، الزبون يحجز منه، والحجز يوصل لـ«بانتظار التثبيت» عدنا.
// الشريك عنده مفتاح (X-Partner-Key) يسوي شي واحد بس: يسجّل حجز PENDING
// ويقرا قائمة الخدمات. ما يقرا زبائن ولا حجوزات ولا أي شي ثاني.
// المفتاح ينحفظ hash — ينعرض للمالك مرة وحدة وقت الإنشاء.

type BookingPartnerHandler struct {
	db        *sqlx.DB
	bookings  *service.BookingService
	customers *repository.CustomerRepository
	notify    *repository.NotificationRepository
}

func NewBookingPartnerHandler(db *sqlx.DB, b *service.BookingService, c *repository.CustomerRepository, n *repository.NotificationRepository) *BookingPartnerHandler {
	return &BookingPartnerHandler{db: db, bookings: b, customers: c, notify: n}
}

func hashPartnerKey(k string) string {
	s := sha256.Sum256([]byte(k))
	return hex.EncodeToString(s[:])
}

type bookingPartner struct {
	ID      string `db:"id"`
	Name    string `db:"name"`
	KeyHash string `db:"keyHash"` // للمطابقة بس — ما يطلع بأي رد
}

// partnerFrom يرجع الشريك من الرأس، أو nil لو المفتاح غلط/موقوف.
func (h *BookingPartnerHandler) partnerFrom(r *http.Request) *bookingPartner {
	k := strings.TrimSpace(r.Header.Get("X-Partner-Key"))
	if len(k) < 20 || len(k) > 100 {
		return nil
	}
	var p bookingPartner
	if err := h.db.Get(&p, `SELECT id, name, "keyHash" FROM "BookingPartner" WHERE "keyHash" = $1 AND active`, hashPartnerKey(k)); err != nil {
		return nil
	}
	return &p
}

// GET /api/public/partner/services — الخدمات المتاحة للحجز (id + اسم + تصنيف)
func (h *BookingPartnerHandler) Services(w http.ResponseWriter, r *http.Request) {
	if h.partnerFrom(r) == nil {
		WriteError(w, http.StatusUnauthorized, "مفتاح الشريك غلط أو موقوف")
		return
	}
	type svc struct {
		ID       string  `db:"id" json:"id"`
		Name     string  `db:"name" json:"name"`
		Category *string `db:"category" json:"category"`
	}
	rows := []svc{}
	errlog.Err(h.db.Select(&rows, `SELECT s.id, s.name, s.category FROM "Service" s
		LEFT JOIN "ServiceApp" sa ON sa."serviceId" = s.id
		WHERE `+appServiceFilter+` AND COALESCE(sa.visible, true) ORDER BY s.category NULLS LAST, s.name`))
	WriteJSON(w, http.StatusOK, rows)
}

type partnerBookingInput struct {
	Name          string   `json:"name"`
	Phone         string   `json:"phone"`
	ServiceIDs    []string `json:"serviceIds"`
	City          string   `json:"city"`
	Address       string   `json:"address"`
	LocationURL   string   `json:"locationUrl"`
	PreferredTime string   `json:"preferredTime"`
	Notes         string   `json:"notes"`
	Website       string   `json:"website"` // فخ للبوتات — الإنسان ما يشوفه ولا يعبيه
}

var partnerPhoneRe = regexp.MustCompile(`^07[0-9]{9}$`)

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > n {
		return string([]rune(s)[:n])
	}
	return s
}

// POST /api/public/partner/bookings
func (h *BookingPartnerHandler) CreateBooking(w http.ResponseWriter, r *http.Request) {
	p := h.partnerFrom(r)
	if p == nil {
		WriteError(w, http.StatusUnauthorized, "مفتاح الشريك غلط أو موقوف")
		return
	}
	var in partnerBookingInput
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, http.StatusBadRequest, "البيانات ليست JSON صحيحاً")
		return
	}
	if in.Website != "" { // بوت — نرد نجاح وهمي حتى ما يتعلم
		WriteJSON(w, http.StatusOK, map[string]string{"code": "OK"})
		return
	}
	name, city, addr := clip(in.Name, 80), clip(in.City, 40), clip(in.Address, 300)
	phone := model.LocalPhone(strings.TrimSpace(in.Phone))
	if name == "" || city == "" || addr == "" {
		WriteError(w, http.StatusBadRequest, "الاسم والمحافظة والعنوان مطلوبات")
		return
	}
	if !partnerPhoneRe.MatchString(phone) {
		WriteError(w, http.StatusBadRequest, "رقم الهاتف لازم عراقي 11 رقم يبدي بـ07")
		return
	}
	if len(in.ServiceIDs) == 0 || len(in.ServiceIDs) > 5 {
		WriteError(w, http.StatusBadRequest, "اختار خدمة وحدة على الأقل (أقصى 5)")
		return
	}
	var okCount int
	errlog.Err(h.db.Get(&okCount, `SELECT count(*) FROM "Service" s LEFT JOIN "ServiceApp" sa ON sa."serviceId" = s.id
		WHERE s.id = ANY($1) AND `+appServiceFilter+` AND COALESCE(sa.visible, true)`, pq.Array(in.ServiceIDs)))
	if okCount != len(in.ServiceIDs) {
		WriteError(w, http.StatusBadRequest, "خدمة غير متاحة — خذ الأرقام من /api/public/partner/services")
		return
	}
	// منع التكرار: نفس الرقم عنده طلب مفتوح من نفس الشريك خلال ٢٤ ساعة
	var dup string
	_ = h.db.Get(&dup, `SELECT b.code FROM "Booking" b JOIN "Customer" c ON c.id = b."customerId"
		WHERE b."partnerId" = $1 AND c.phone = $2 AND b.status = 'PENDING' AND b."createdAt" > now() - interval '24 hours' LIMIT 1`, p.ID, phone)
	if dup != "" {
		WriteJSON(w, http.StatusOK, map[string]any{"code": dup, "duplicate": true})
		return
	}

	full := city + " — " + addr
	c, err := h.customers.FindByPhone(phone)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر تسجيل الطلب")
		return
	}
	if c == nil {
		if c, err = h.customers.Create(name, phone, &full, nil, nil); err != nil {
			WriteError(w, http.StatusInternalServerError, "تعذر تسجيل الزبون")
			return
		}
	}
	notes := "📰 طلب من بروشور الشريك: " + p.Name + "\nالاسم المكتوب بالطلب: " + name
	if t := clip(in.PreferredTime, 100); t != "" {
		notes += "\nالوقت المناسب للزبون: " + t
	}
	if n := clip(in.Notes, 1000); n != "" {
		notes += "\n" + n
	}
	req := model.CreateBookingRequest{CustomerID: c.ID, ServiceIDs: in.ServiceIDs, Notes: &notes, Address: &full}
	req.ServiceID = &in.ServiceIDs[0]
	if u := clip(in.LocationURL, 500); strings.HasPrefix(u, "https://") {
		req.LocationUrl = &u
	}
	b, err := h.bookings.Create(req)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	errlog.Exec(h.db.Exec(`UPDATE "Booking" SET source = 'partner', "partnerId" = $2 WHERE id = $1`, b.ID, p.ID))
	errlog.Exec(h.db.Exec(`UPDATE "BookingPartner" SET "lastUsedAt" = now(), bookings = bookings + 1 WHERE id = $1`, p.ID))
	_ = h.notify.CreateForRolesOrPermission([]string{"ADMIN", "MONITOR"}, "sales_booking", "BOOKING",
		"📰 حجز جديد من بروشور "+p.Name+": "+b.Code+" — بانتظار التثبيت")
	WriteJSON(w, http.StatusOK, map[string]any{"code": b.Code, "duplicate": false})
}

// ─── إدارة المفاتيح (المالك/مدير النظام) ───

type partnerRow struct {
	ID         string  `db:"id" json:"id"`
	Name       string  `db:"name" json:"name"`
	KeyHint    string  `db:"keyHint" json:"keyHint"`
	Active     bool    `db:"active" json:"active"`
	Bookings   int     `db:"bookings" json:"bookings"`
	CreatedAt  string  `db:"createdAt" json:"createdAt"`
	LastUsedAt *string `db:"lastUsedAt" json:"lastUsedAt"`
}

// GET /api/booking-partners
func (h *BookingPartnerHandler) List(w http.ResponseWriter, r *http.Request) {
	rows := []partnerRow{}
	errlog.Err(h.db.Select(&rows, `SELECT id, name, "keyHint", active, bookings, "createdAt"::text AS "createdAt", "lastUsedAt"::text AS "lastUsedAt"
		FROM "BookingPartner" ORDER BY "createdAt" DESC`))
	WriteJSON(w, http.StatusOK, rows)
}

// POST /api/booking-partners {name} — يرجع المفتاح مرة وحدة
func (h *BookingPartnerHandler) Create(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if err := DecodeJSON(r, &in); err != nil || clip(in.Name, 60) == "" {
		WriteError(w, http.StatusBadRequest, "اكتب اسم الشريك")
		return
	}
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر توليد المفتاح")
		return
	}
	key := "bp_" + hex.EncodeToString(buf)
	id := uuid.NewString()
	var by *string
	if u := middleware.EmployeeIDFromContext(r); u != "" {
		by = &u
	}
	if _, err := h.db.Exec(`INSERT INTO "BookingPartner" (id, name, "keyHash", "keyHint", "createdById") VALUES ($1,$2,$3,$4,$5)`,
		id, clip(in.Name, 60), hashPartnerKey(key), "…"+key[len(key)-4:], by); err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر الحفظ")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"id": id, "key": key})
}

// PUT /api/booking-partners/{id} {active} — إيقاف/تشغيل (ما ينحذف، الحجوزات تبقى مربوطة)
func (h *BookingPartnerHandler) SetActive(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Active bool `json:"active"`
	}
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غلط")
		return
	}
	res, err := h.db.Exec(`UPDATE "BookingPartner" SET active = $2 WHERE id = $1`, r.PathValue("id"), in.Active)
	if n, _ := res.RowsAffected(); err != nil || n == 0 {
		WriteError(w, http.StatusNotFound, "الشريك غير موجود")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
