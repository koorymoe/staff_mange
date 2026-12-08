package bookings

// ٢.٦ البروشور (دازاي 12-03): الشريك يرسل «طلب» بمفتاحه، وعضو الحجوزات يحوّله لحجز «جديد» بمصدر «بروشور» بعد ما يكمّل الزبون.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/lib/pq"

	"alamani/internal/apps/customers"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

func hashKey(k string) string {
	h := sha256.Sum256([]byte(k))
	return hex.EncodeToString(h[:])
}

type PartnerKey struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Hint      string    `json:"hint"`
	Active    bool      `json:"active"`
	Reason    *string   `json:"reason,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	Leads     int       `json:"leads"`
}

// CreateKey يطلع مفتاح جديد — **ينعرض مرة وحدة بس** (القاعدة تخزن بصمته).
func (s *Service) CreateKey(ctx context.Context, by core.Actor, name string) (string, string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if l := utf8.RuneCountInString(name); l < 2 || l > 80 {
		return "", "", uerr{Msg: "اسم الشريك من 2 لـ80 حرف"}
	}
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return "", "", err
	}
	key := "pk_" + hex.EncodeToString(raw)
	id, err := s.write(ctx, by, ActSettings, "partner_key", func(tx *sql.Tx) (string, any, error) {
		var id string
		err := tx.QueryRowContext(ctx, `INSERT INTO partner_keys (name, key_hash, key_hint, created_by) VALUES ($1, $2, $3, $4) RETURNING id`,
			name, hashKey(key), key[len(key)-4:], by.ID).Scan(&id)
		if err != nil && strings.Contains(err.Error(), "duplicate key") {
			return "", nil, uerr{Msg: "اسم الشريك مستعمل"}
		}
		return id, map[string]any{"name": name}, err // المفتاح نفسه ما ينكتب بالسجل
	})
	return id, key, err
}

func (s *Service) Keys(ctx context.Context) ([]PartnerKey, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT k.id, k.name, k.key_hint, k.active, k.reason, k.created_at, (SELECT count(*) FROM booking_leads l WHERE l.partner_id = k.id)
		FROM partner_keys k ORDER BY k.active DESC, k.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PartnerKey{}
	for rows.Next() {
		var k PartnerKey
		if err := rows.Scan(&k.ID, &k.Name, &k.Hint, &k.Active, &k.Reason, &k.CreatedAt, &k.Leads); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// StopKey يوقف مفتاح (بسبب) — ما يرجع؛ للشريك مفتاح جديد.
func (s *Service) StopKey(ctx context.Context, by core.Actor, id, reason string) error {
	reason, err := reasonOK(reason)
	if err != nil {
		return err
	}
	_, err = s.write(ctx, by, ActSettings, "partner_key", func(tx *sql.Tx) (string, any, error) {
		res, err := tx.ExecContext(ctx, `UPDATE partner_keys SET active = false, reason = $2 WHERE id::text = $1 AND active`, id, reason)
		if err != nil {
			return "", nil, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return "", nil, httpx.NotFound{Msg: "المفتاح مو موجود أو موقوف"}
		}
		return id, map[string]any{"active": false, "reason": reason}, nil
	})
	return err
}

// partnerOf يتعرّف على الشريك من مفتاحه. غلط أو موقوف = 401 بلا تفاصيل.
func (s *Service) partnerOf(ctx context.Context, key string) (string, string, error) {
	var id, name string
	if !strings.HasPrefix(key, "pk_") {
		return "", "", errUnauthorized
	}
	err := s.DB.QueryRowContext(ctx, `SELECT id, name FROM partner_keys WHERE key_hash = $1 AND active`, hashKey(key)).Scan(&id, &name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", errUnauthorized
	}
	return id, name, err
}

var errUnauthorized = errors.New("partner: مفتاح غلط")

type PartnerService struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (s *Service) PartnerServices(ctx context.Context) ([]PartnerService, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name_ar FROM services WHERE active ORDER BY sort_order, name_ar`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PartnerService{}
	for rows.Next() {
		var p PartnerService
		if err := rows.Scan(&p.ID, &p.Name); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// PartnerGov محافظة لموقع الشريك: الرمز والاسم (٢.٦ — الشريك ياخذ القائمة بمفتاحه).
type PartnerGov struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

func governorates(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}) ([]PartnerGov, error) {
	rows, err := q.QueryContext(ctx, `SELECT code, name_ar FROM geo_divisions WHERE parent_code IS NULL ORDER BY code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PartnerGov{}
	for rows.Next() {
		var g PartnerGov
		if err := rows.Scan(&g.Code, &g.Name); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *Service) PartnerGovernorates(ctx context.Context) ([]PartnerGov, error) {
	return governorates(ctx, s.DB)
}

// govAlias أسماء ثانية يكتبها الناس للمحافظة (مركزها أو لقبها) ← اسمها بالقائمة. تنطبّع بـnormGov وقت الفحص.
var govAlias = map[string]string{
	"الرمادي": "الانبار", "الفلوجة": "الانبار", "الديوانية": "القادسية", "الناصرية": "ذي قار", "الموصل": "نينوى", "الحلة": "بابل",
	"الكوت": "واسط", "العمارة": "ميسان", "السماوة": "المثنى", "تكريت": "صلاح الدين", "بعقوبة": "ديالى", "هولير": "اربيل",
	"النجف الأشرف": "النجف", "كربلاء المقدسة": "كربلاء",
}

// normGov يطبّع اسم المحافظة: بلا «محافظة» وبلا «ال» وبلا تشكيل، أ/إ/آ = ا، ة = ه، ى = ي.
func normGov(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		switch {
		case r >= 0x064B && r <= 0x0652, r == 0x0640: // تشكيل وتطويل
			continue
		case r == 'أ' || r == 'إ' || r == 'آ' || r == 'ٱ':
			r = 'ا'
		case r == 'ة':
			r = 'ه'
		case r == 'ى':
			r = 'ي'
		}
		b.WriteRune(r)
	}
	f := strings.Fields(b.String())
	if len(f) > 1 && (f[0] == "محافظه" || f[0] == "محافظة") {
		f = f[1:]
	}
	for i, w := range f {
		if strings.HasPrefix(w, "ال") && utf8.RuneCountInString(w) > 3 {
			f[i] = strings.TrimPrefix(w, "ال")
		}
	}
	return strings.Join(f, " ")
}

// govCode يرجّع رمز المحافظة من رمزها (IQG12 أو iqg12) أو اسمها العربي (كربلاء، محافظة كربلاء، الديوانية…) — وإلا "".
func govCode(govs []PartnerGov, in string) string {
	in = strings.TrimSpace(in)
	if in == "" {
		return ""
	}
	n := normGov(in)
	for k, v := range govAlias {
		if normGov(k) == n {
			n = normGov(v)
			break
		}
	}
	for _, g := range govs {
		if strings.EqualFold(g.Code, in) || normGov(g.Name) == n {
			return g.Code
		}
	}
	return ""
}

type LeadIn struct {
	Name        string   `json:"name"`
	Phone       string   `json:"phone"`
	Services    []string `json:"services"`
	Governorate string   `json:"governorate"` // رمز المحافظة (IQG12) أو اسمها (كربلاء)
	Address     string   `json:"address"`
	Notes       string   `json:"notes"`
	Website     string   `json:"website"` // فخ للبوتات: الإنسان ما يشوفه ولا يعبيه
}

// Intake (٢.٦) طلب من الشريك. نفس الهاتف ونفس الخدمات من نفس الشريك خلال 24 ساعة = نفس الرقم.
func (s *Service) Intake(ctx context.Context, partner, ip string, in LeadIn) (string, error) {
	if strings.TrimSpace(in.Website) != "" {
		return "", uerr{Msg: "الطلب مو صالح"}
	}
	in.Name, in.Address, in.Notes = strings.Join(strings.Fields(in.Name), " "), strings.TrimSpace(in.Address), strings.TrimSpace(in.Notes)
	phone := customers.NormalizePhone(in.Phone)
	switch {
	case utf8.RuneCountInString(in.Name) < 2 || utf8.RuneCountInString(in.Name) > 80:
		return "", uerr{Msg: "الاسم من 2 لـ80 حرف"}
	case len(phone) != 11 || !strings.HasPrefix(phone, "07"):
		return "", uerr{Msg: "الهاتف عراقي 11 رقم يبدي بـ07"}
	case len(in.Services) < 1 || len(in.Services) > 5:
		return "", uerr{Msg: "اختار خدمة وحدة لحد 5"}
	case utf8.RuneCountInString(in.Address) < 2 || utf8.RuneCountInString(in.Address) > 300:
		return "", uerr{Msg: "العنوان لحد 300 حرف"}
	case utf8.RuneCountInString(in.Notes) > 1000:
		return "", uerr{Msg: "الملاحظات طويلة"}
	}
	var code string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM services WHERE id::text = ANY($1) AND active`, pq.Array(in.Services)).Scan(&n); err != nil {
			return err
		}
		if n != len(in.Services) {
			return uerr{Msg: "خدمة مو موجودة أو مكررة"}
		}
		govs, gerr := governorates(ctx, tx)
		if gerr != nil {
			return gerr
		}
		if in.Governorate = govCode(govs, in.Governorate); in.Governorate == "" {
			return uerr{Msg: "المحافظة مو معروفة — اكتب اسمها (مثل «كربلاء») أو رمزها من GET /api/v1/partner/governorates"}
		}
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('lead:' || $1))`, phone); err != nil {
			return err
		}
		err := tx.QueryRowContext(ctx, `SELECT code FROM booking_leads WHERE partner_id = $1 AND phone = $2 AND created_at > now() - interval '24 hours'
			AND (SELECT array_agg(x ORDER BY x) FROM unnest(services) x) = (SELECT array_agg(x::uuid ORDER BY x::uuid) FROM unnest($3::text[]) x)
			ORDER BY created_at LIMIT 1`, partner, phone, pq.Array(in.Services)).Scan(&code)
		if err == nil {
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		var id string
		if err := tx.QueryRowContext(ctx, `INSERT INTO booking_leads (partner_id, name, phone, services, governorate_code, address_text, notes, ip)
			VALUES ($1, $2, $3, $4::uuid[], $5, $6, $7, $8) RETURNING id, code`, partner, in.Name, phone, pq.Array(in.Services), in.Governorate, in.Address, nz(in.Notes), nz(ip)).Scan(&id, &code); err != nil {
			return err
		}
		to, err := holders(ctx, tx, ActManage, s.today())
		if err != nil {
			return err
		}
		for _, a := range to {
			if err := notifyLead(ctx, tx, a, code, id); err != nil {
				return err
			}
		}
		return nil
	})
	return code, err
}

type Lead struct {
	ID          string    `json:"id"`
	Code        string    `json:"code"`
	Partner     string    `json:"partner"`
	Name        string    `json:"name"`
	Phone       string    `json:"phone"`
	Services    []string  `json:"services"`
	ServiceIDs  []string  `json:"serviceIds"`
	Governorate string    `json:"governorate"`
	GovCode     string    `json:"governorateCode"`
	Address     string    `json:"address"`
	Notes       *string   `json:"notes"`
	Status      string    `json:"status"`
	Booking     *string   `json:"booking"`
	Reason      *string   `json:"reason"`
	CreatedAt   time.Time `json:"createdAt"`
	// إذا الهاتف لزبون موجود (يسهّل التحويل)
	CustomerID   *string `json:"customerId"`
	CustomerName *string `json:"customerName"`
}

func (s *Service) Leads(ctx context.Context, status string) ([]Lead, error) {
	if status == "" {
		status = "open"
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT l.id, l.code, k.name, l.name, l.phone,
		ARRAY(SELECT s.name_ar FROM services s WHERE s.id = ANY(l.services) ORDER BY s.name_ar), l.services::text[], g.name_ar, l.governorate_code, l.address_text, l.notes,
		l.status, b.code, l.reason, l.created_at, c.id, c.name
		FROM booking_leads l JOIN partner_keys k ON k.id = l.partner_id JOIN geo_divisions g ON g.code = l.governorate_code
		LEFT JOIN bookings b ON b.id = l.booking_id
		LEFT JOIN customers c ON (c.phone = l.phone OR c.phone2 = l.phone) AND c.merged_into IS NULL
		WHERE l.status = $1 ORDER BY l.created_at DESC LIMIT 200`, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Lead{}
	for rows.Next() {
		var l Lead
		var names, sids pq.StringArray
		if err := rows.Scan(&l.ID, &l.Code, &l.Partner, &l.Name, &l.Phone, &names, &sids, &l.Governorate, &l.GovCode, &l.Address, &l.Notes,
			&l.Status, &l.Booking, &l.Reason, &l.CreatedAt, &l.CustomerID, &l.CustomerName); err != nil {
			return nil, err
		}
		l.Services, l.ServiceIDs = names, sids
		out = append(out, l)
	}
	return out, rows.Err()
}

// ConvertLead يحوّل الطلب لحجز «جديد» بمصدر «بروشور» (الزبون من صفحة الزبائن — كامل). مرة وحدة.
func (s *Service) ConvertLead(ctx context.Context, by core.Actor, leadID string, in In) (Created, error) {
	var partner, status string
	err := s.DB.QueryRowContext(ctx, `SELECT k.name, l.status FROM booking_leads l JOIN partner_keys k ON k.id = l.partner_id WHERE l.id::text = $1`, leadID).Scan(&partner, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return Created{}, httpx.NotFound{Msg: "الطلب مو موجود"}
	}
	if err != nil {
		return Created{}, err
	}
	if status != "open" {
		return Created{}, uerr{Msg: "الطلب انحسم قبل"}
	}
	c, err := s.create(ctx, by.ID, "partner", partner, in, &by, func(tx *sql.Tx, booking string) error {
		res, err := tx.ExecContext(ctx, `UPDATE booking_leads SET status = 'converted', booking_id = $2, decided_by = $3, decided_at = now() WHERE id::text = $1 AND status = 'open'`, leadID, booking, by.ID)
		if err != nil {
			if strings.Contains(err.Error(), "booking_leads_booking_id_key") {
				return uerr{Msg: "هالحجز محوّل من طلب ثاني"}
			}
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return uerr{Msg: "الطلب انحسم قبل"}
		}
		return nil
	})
	if err == nil && c.Existing {
		return c, uerr{Msg: "نفس الحجز انسجل قبل دقيقتين (" + c.Code + ") — افتحه بدل التحويل"}
	}
	return c, err
}

func (s *Service) DismissLead(ctx context.Context, by core.Actor, leadID, reason string) error {
	reason, err := reasonOK(reason)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE booking_leads SET status = 'dismissed', reason = $2, decided_by = $3, decided_at = now() WHERE id::text = $1 AND status = 'open'`, leadID, reason, by.ID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return httpx.NotFound{Msg: "الطلب مو موجود أو انحسم"}
		}
		return recordT(ctx, tx, by, ActManage, "booking_lead", leadID, map[string]any{"status": "dismissed"}, reason)
	})
}

// ═══ حد 10 بالدقيقة لكل IP (٢.٦) ═══

type limiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
	max  int
	per  time.Duration
}

func newLimiter(max int, per time.Duration) *limiter {
	return &limiter{hits: map[string][]time.Time{}, max: max, per: per}
}

func (l *limiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	keep := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if now.Sub(t) < l.per {
			keep = append(keep, t)
		}
	}
	if len(keep) >= l.max {
		l.hits[key] = keep
		return false
	}
	l.hits[key] = append(keep, now)
	if len(l.hits) > 10000 { // ما نخلي الذاكرة تكبر بلا حد
		for k, v := range l.hits {
			if len(v) == 0 || now.Sub(v[len(v)-1]) >= l.per {
				delete(l.hits, k)
			}
		}
	}
	return true
}
