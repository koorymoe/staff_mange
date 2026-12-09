package power

import (
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"strings"
	"time"

	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

// ═══ ٨ سلاسل التوريد: الموردين (قطع، وقود، فنيين مصلحين)، مخزن القطع، وطلبات التوريد ═══

var SupplierKindAr = map[string]string{"parts": "مورد مواد وقطع", "fuel": "مورد وقود ودهن", "contractor": "فني مصلّح (مقاول)"}
var PartCatAr = map[string]string{"filter": "فلاتر", "oil": "دهن وسوائل", "belt": "سيورات", "battery": "بطاريات", "electrical": "كهربائيات", "breaker": "قواطع", "cable": "كيبلات", "engine": "محرك", "cooling": "تبريد", "fuel": "منظومة وقود", "other": "غيرها"}
var OrderKindAr = map[string]string{"parts": "قطع ومواد", "fuel": "وقود ودهن", "service": "شغل مقاول"}
var OrderStatusAr = map[string]string{"requested": "مطلوب", "ordered": "انطلب من المورد", "received": "استلمنا", "cancelled": "ملغي"}

type SupplierIn struct {
	Kind        string   `json:"kind"`
	Name        string   `json:"name"`
	ContactName string   `json:"contactName"`
	Phone       string   `json:"phone"`
	Specialties []string `json:"specialties"`
	Area        string   `json:"area"`
	Note        string   `json:"note"`
}

func (s *Service) SaveSupplier(ctx context.Context, by core.Actor, id string, in SupplierIn) (string, error) {
	in.Name = httpx.CleanName(in.Name)
	if SupplierKindAr[in.Kind] == "" {
		return "", uerr{Msg: "النوع: مورد قطع، مورد وقود، أو فني مصلّح"}
	}
	if err := need(in.Name, 2, 120, "اسم المورد إجباري"); err != nil {
		return "", err
	}
	in.Phone = strings.TrimSpace(in.Phone)
	if in.Phone != "" && !phoneOK(in.Phone) {
		return "", uerr{Msg: "الهاتف بصيغة 07xxxxxxxxx"}
	}
	if len(in.Specialties) > 12 {
		return "", uerr{Msg: "لحد 12 تخصص"}
	}
	sp := []string{}
	for _, x := range in.Specialties {
		if x = strings.TrimSpace(x); x != "" {
			if len([]rune(x)) > 40 {
				return "", uerr{Msg: "التخصص لحد 40 حرف"}
			}
			sp = append(sp, x)
		}
	}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if id == "" {
			if err := tx.QueryRowContext(ctx, `INSERT INTO power_suppliers (kind, name, contact_name, phone, specialties, area, note, created_by) VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
				in.Kind, in.Name, nz(in.ContactName), nz(in.Phone), pqArray(sp), nz(in.Area), nz(in.Note), by.ID).Scan(&id); err != nil {
				return err
			}
		} else {
			res, err := tx.ExecContext(ctx, `UPDATE power_suppliers SET kind=$2, name=$3, contact_name=$4, phone=$5, specialties=$6, area=$7, note=$8 WHERE id::text = $1 AND active`,
				id, in.Kind, in.Name, nz(in.ContactName), nz(in.Phone), pqArray(sp), nz(in.Area), nz(in.Note))
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return httpx.NotFound{Msg: "المورد مو موجود"}
			}
		}
		return record(ctx, tx, by, ActSupply, "power_supplier", id, in, "")
	})
	return id, err
}

type Supplier struct {
	ID          string   `json:"id"`
	Code        string   `json:"code"`
	Kind        string   `json:"kind"`
	KindAr      string   `json:"kindAr"`
	Name        string   `json:"name"`
	ContactName *string  `json:"contactName"`
	Phone       *string  `json:"phone"`
	Specialties []string `json:"specialties"`
	Area        *string  `json:"area"`
	Note        *string  `json:"note"`
	Active      bool     `json:"active"`
	Orders      int      `json:"orders"`
	Spent       int64    `json:"spent"`       // مجموع المستلم + تصليح الأعطال + الوقود (آخر 12 شهر)
	OnTimePct   *int     `json:"onTimePct"`   // الطلبات اللي وصلت قبل «نحتاجه بـ»
	AvgLeadDays *float64 `json:"avgLeadDays"` // من الطلب للاستلام
	Quality     *float64 `json:"quality"`     // معدل التقييم 1–5
	Jobs        int      `json:"jobs"`        // أعطال صلّحها (للمقاول)
	Score       *int     `json:"score"`       // ٨.٣ تقييم المورد 0–100
}

func (s *Service) Suppliers(ctx context.Context) ([]Supplier, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT sp.id, sp.code, sp.kind, sp.name, sp.contact_name, sp.phone, sp.specialties::text, sp.area, sp.note, sp.active,
		(SELECT count(*) FROM power_orders o WHERE o.supplier_id = sp.id AND o.status <> 'cancelled'),
		COALESCE((SELECT sum(total) FROM power_orders o WHERE o.supplier_id = sp.id AND o.status = 'received' AND o.received_at > power_now() - interval '12 months'), 0)::bigint
		+ COALESCE((SELECT sum(repair_cost) FROM power_faults f WHERE f.contractor_id = sp.id AND f.resolved_at > power_now() - interval '12 months'), 0)::bigint
		+ COALESCE((SELECT sum(cost) FROM power_fuel_logs l WHERE l.supplier_id = sp.id AND l.voided_at IS NULL AND l.on_day > power_now() - interval '12 months'), 0)::bigint,
		(SELECT round(100.0 * avg(CASE WHEN o.received_at::date <= o.needed_by THEN 1 ELSE 0 END))::int FROM power_orders o WHERE o.supplier_id = sp.id AND o.status = 'received' AND o.needed_by IS NOT NULL),
		(SELECT round(avg(extract(epoch FROM o.received_at - o.requested_at) / 86400)::numeric, 1)::float8 FROM power_orders o WHERE o.supplier_id = sp.id AND o.status = 'received'),
		(SELECT round(avg(o.quality)::numeric, 1)::float8 FROM power_orders o WHERE o.supplier_id = sp.id AND o.quality IS NOT NULL),
		(SELECT count(*) FROM power_faults f WHERE f.contractor_id = sp.id)
		FROM power_suppliers sp ORDER BY sp.active DESC, sp.kind, sp.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Supplier{}
	for rows.Next() {
		var v Supplier
		var sp string
		if err := rows.Scan(&v.ID, &v.Code, &v.Kind, &v.Name, &v.ContactName, &v.Phone, &sp, &v.Area, &v.Note, &v.Active, &v.Orders, &v.Spent, &v.OnTimePct, &v.AvgLeadDays, &v.Quality, &v.Jobs); err != nil {
			return nil, err
		}
		v.KindAr = SupplierKindAr[v.Kind]
		v.Specialties = []string{}
		for _, x := range parsePgArray(sp) {
			v.Specialties = append(v.Specialties, strings.Trim(x, `"`))
		}
		// ٨.٣ التقييم: الجودة 60٪ + الالتزام بالموعد 40٪ (إذا ماكو بيانات = ما ينحسب)
		if v.Quality != nil || v.OnTimePct != nil {
			sc, w := 0.0, 0.0
			if v.Quality != nil {
				sc += (*v.Quality / 5 * 100) * 0.6
				w += 0.6
			}
			if v.OnTimePct != nil {
				sc += float64(*v.OnTimePct) * 0.4
				w += 0.4
			}
			x := int(math.Round(sc / w))
			v.Score = &x
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// ═══ مخزن القطع ═══

type PartIn struct {
	Name     string  `json:"name"`
	PartNo   string  `json:"partNo"`
	Category string  `json:"category"`
	Unit     string  `json:"unit"`
	MinQty   float64 `json:"minQty"`
}

func (s *Service) SavePart(ctx context.Context, by core.Actor, id string, in PartIn) (string, error) {
	in.Name, in.Unit = strings.TrimSpace(in.Name), strings.TrimSpace(in.Unit)
	if err := need(in.Name, 2, 120, "اسم القطعة إجباري"); err != nil {
		return "", err
	}
	if PartCatAr[in.Category] == "" {
		return "", uerr{Msg: "فئة القطعة غلط"}
	}
	if in.Unit == "" {
		in.Unit = "قطعة"
	}
	if in.MinQty < 0 {
		return "", uerr{Msg: "الحد الأدنى ما يكون سالب"}
	}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if id == "" {
			if err := tx.QueryRowContext(ctx, `INSERT INTO power_parts (name, part_no, category, unit, min_qty, created_by) VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`,
				in.Name, nz(in.PartNo), in.Category, in.Unit, in.MinQty, by.ID).Scan(&id); err != nil {
				return err
			}
		} else {
			res, err := tx.ExecContext(ctx, `UPDATE power_parts SET name=$2, part_no=$3, category=$4, unit=$5, min_qty=$6 WHERE id::text = $1 AND active`, id, in.Name, nz(in.PartNo), in.Category, in.Unit, in.MinQty)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return httpx.NotFound{Msg: "القطعة مو موجودة"}
			}
		}
		return record(ctx, tx, by, ActSupply, "power_part", id, in, "")
	})
	return id, err
}

type Part struct {
	ID       string  `json:"id"`
	Code     string  `json:"code"`
	Name     string  `json:"name"`
	PartNo   *string `json:"partNo"`
	Category string  `json:"category"`
	CatAr    string  `json:"categoryAr"`
	Unit     string  `json:"unit"`
	MinQty   float64 `json:"minQty"`
	Qty      float64 `json:"qty"`
	LastCost *int64  `json:"lastCost"`
	Low      bool    `json:"low"`
	Used90   float64 `json:"used90"`
}

func (s *Service) Parts(ctx context.Context) ([]Part, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT p.id, p.code, p.name, p.part_no, p.category, p.unit, p.min_qty::float8, p.qty::float8, p.last_cost::bigint,
		COALESCE((SELECT -sum(m.delta) FROM power_part_moves m WHERE m.part_id = p.id AND m.kind = 'use' AND m.at > power_now() - interval '90 days'), 0)::float8
		FROM power_parts p WHERE p.active ORDER BY (p.qty < p.min_qty) DESC, p.category, p.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Part{}
	for rows.Next() {
		var v Part
		if err := rows.Scan(&v.ID, &v.Code, &v.Name, &v.PartNo, &v.Category, &v.Unit, &v.MinQty, &v.Qty, &v.LastCost, &v.Used90); err != nil {
			return nil, err
		}
		v.CatAr, v.Low = PartCatAr[v.Category], v.Qty < v.MinQty
		out = append(out, v)
	}
	return out, rows.Err()
}

type UsePartIn struct {
	PartID      string  `json:"partId"`
	Qty         float64 `json:"qty"`
	TaskID      string  `json:"taskId"`
	FaultID     string  `json:"faultId"`
	GeneratorID string  `json:"generatorId"`
	Note        string  `json:"note"`
	Adjust      bool    `json:"adjust"` // جرد: تصحيح الكمية (بسبب بالملاحظة)
}

// UsePart صرف قطعة على مهمة/عطل/مولدة (كلفتها بآخر سعر) أو تصحيح جرد.
func (s *Service) UsePart(ctx context.Context, by core.Actor, act core.Action, in UsePartIn) error {
	if in.Qty == 0 || (!in.Adjust && in.Qty < 0) {
		return uerr{Msg: "الكمية رقم موجب"}
	}
	if in.Adjust {
		if _, err := reasonOK(in.Note); err != nil {
			return uerr{Msg: "سبب تصحيح الجرد إجباري"}
		}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var cost sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT last_cost FROM power_parts WHERE id::text = $1 AND active FOR UPDATE`, in.PartID).Scan(&cost); err != nil {
			return notFound(err, "القطعة")
		}
		delta, kind := -in.Qty, "use"
		var unit any = cost.Int64
		if in.Adjust {
			delta, kind, unit = in.Qty, "adjust", nil
		}
		if in.TaskID != "" && in.GeneratorID == "" {
			_ = tx.QueryRowContext(ctx, `SELECT COALESCE(generator_id::text, '') FROM power_tasks WHERE id::text = $1`, in.TaskID).Scan(&in.GeneratorID)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE power_parts SET qty = qty + $2 WHERE id::text = $1`, in.PartID, delta); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO power_part_moves (part_id, delta, kind, unit_cost, task_id, fault_id, generator_id, note, by_id) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
			in.PartID, delta, kind, unit, nz(in.TaskID), nz(in.FaultID), nz(in.GeneratorID), nz(in.Note), by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, act, "power_part", in.PartID, in, in.Note)
	})
}

// ═══ طلبات التوريد ═══

type OrderLine struct {
	PartID   string  `json:"partId,omitempty"`
	Name     string  `json:"name"`
	Qty      float64 `json:"qty"`
	UnitCost int64   `json:"unitCost"`
}

type OrderIn struct {
	SupplierID  string      `json:"supplierId"`
	Kind        string      `json:"kind"`
	Title       string      `json:"title"`
	GeneratorID string      `json:"generatorId"`
	FaultID     string      `json:"faultId"`
	Lines       []OrderLine `json:"lines"`
	NeededBy    string      `json:"neededBy"`
	Note        string      `json:"note"`
}

func (s *Service) AddOrder(ctx context.Context, by core.Actor, in OrderIn) (string, error) {
	if OrderKindAr[in.Kind] == "" {
		return "", uerr{Msg: "نوع الطلب: قطع، وقود، أو شغل مقاول"}
	}
	in.Title = strings.TrimSpace(in.Title)
	if err := need(in.Title, 3, 160, "عنوان الطلب إجباري"); err != nil {
		return "", err
	}
	if len(in.Lines) == 0 || len(in.Lines) > 50 {
		return "", uerr{Msg: "الطلب بيه 1–50 سطر"}
	}
	var total int64
	for i := range in.Lines {
		l := &in.Lines[i]
		l.Name = strings.TrimSpace(l.Name)
		if l.PartID == "" {
			if err := need(l.Name, 2, 120, "اسم كل سطر إجباري"); err != nil {
				return "", err
			}
		}
		if l.Qty <= 0 || l.UnitCost < 0 {
			return "", uerr{Msg: "الكمية موجبة والسعر ما يكون سالب"}
		}
		total += int64(math.Round(l.Qty * float64(l.UnitCost)))
	}
	var needed any
	if in.NeededBy != "" {
		d, err := clock.ParseDay(in.NeededBy)
		if err != nil {
			return "", uerr{Msg: "«نحتاجه بـ» تاريخ غلط"}
		}
		needed = d
	}
	var id string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var skind string
		if err := tx.QueryRowContext(ctx, `SELECT kind FROM power_suppliers WHERE id::text = $1 AND active`, in.SupplierID).Scan(&skind); err != nil {
			return notFound(err, "المورد")
		}
		want := map[string]string{"parts": "parts", "fuel": "fuel", "service": "contractor"}[in.Kind]
		if skind != want {
			return uerr{Msg: "المورد " + SupplierKindAr[skind] + " — والطلب " + OrderKindAr[in.Kind]}
		}
		for i := range in.Lines {
			if in.Lines[i].PartID != "" {
				if err := tx.QueryRowContext(ctx, `SELECT name FROM power_parts WHERE id::text = $1 AND active`, in.Lines[i].PartID).Scan(&in.Lines[i].Name); err != nil {
					return notFound(err, "القطعة")
				}
			}
		}
		lines, _ := json.Marshal(in.Lines)
		if err := tx.QueryRowContext(ctx, `INSERT INTO power_orders (supplier_id, kind, title, generator_id, fault_id, lines, total, needed_by, note, requested_by) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id`,
			in.SupplierID, in.Kind, in.Title, nz(in.GeneratorID), nz(in.FaultID), lines, total, needed, nz(in.Note), by.ID).Scan(&id); err != nil {
			return err
		}
		return record(ctx, tx, by, ActSupply, "power_order", id, in, "")
	})
	return id, err
}

type OrderStepIn struct {
	Step    string `json:"step"` // ordered · received · cancelled
	Quality *int   `json:"quality"`
	Reason  string `json:"reason"`
}

func (s *Service) OrderStep(ctx context.Context, by core.Actor, id string, in OrderStepIn) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var status, kind string
		var lines []byte
		var gen sql.NullString
		if err := tx.QueryRowContext(ctx, `SELECT status, kind, lines, generator_id FROM power_orders WHERE id::text = $1 FOR UPDATE`, id).Scan(&status, &kind, &lines, &gen); err != nil {
			return notFound(err, "الطلب")
		}
		switch in.Step {
		case "ordered":
			if status != "requested" {
				return uerr{Msg: "الطلب " + OrderStatusAr[status]}
			}
			if _, err := tx.ExecContext(ctx, `UPDATE power_orders SET status = 'ordered', ordered_at = power_now() WHERE id::text = $1`, id); err != nil {
				return err
			}
		case "received":
			if status != "requested" && status != "ordered" {
				return uerr{Msg: "الطلب " + OrderStatusAr[status]}
			}
			if in.Quality == nil || *in.Quality < 1 || *in.Quality > 5 {
				return uerr{Msg: "قيّم المورد 1–5 (الجودة والمطابقة)"}
			}
			if _, err := tx.ExecContext(ctx, `UPDATE power_orders SET status = 'received', received_at = power_now(), received_by = $2, quality = $3, ordered_at = COALESCE(ordered_at, power_now()) WHERE id::text = $1`,
				id, by.ID, *in.Quality); err != nil {
				return err
			}
			// القطع تدخل المخزن بسعرها (٨.٢)
			var ls []OrderLine
			if err := json.Unmarshal(lines, &ls); err != nil {
				return err
			}
			for _, l := range ls {
				if l.PartID == "" {
					continue
				}
				if _, err := tx.ExecContext(ctx, `UPDATE power_parts SET qty = qty + $2, last_cost = $3 WHERE id::text = $1`, l.PartID, l.Qty, l.UnitCost); err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, `INSERT INTO power_part_moves (part_id, delta, kind, unit_cost, order_id, by_id) VALUES ($1,$2,'receive',$3,$4,$5)`, l.PartID, l.Qty, l.UnitCost, id, by.ID); err != nil {
					return err
				}
			}
		case "cancelled":
			r, err := reasonOK(in.Reason)
			if err != nil {
				return err
			}
			if status == "received" || status == "cancelled" {
				return uerr{Msg: "الطلب محسوم"}
			}
			if _, err := tx.ExecContext(ctx, `UPDATE power_orders SET status = 'cancelled', cancel_reason = $2 WHERE id::text = $1`, id, r); err != nil {
				return err
			}
		default:
			return uerr{Msg: "الخطوة غلط"}
		}
		return record(ctx, tx, by, ActSupply, "power_order", id, in, in.Reason)
	})
}

type Order struct {
	ID          string      `json:"id"`
	Code        string      `json:"code"`
	Supplier    string      `json:"supplier"`
	SupplierID  string      `json:"supplierId"`
	Kind        string      `json:"kind"`
	KindAr      string      `json:"kindAr"`
	Title       string      `json:"title"`
	Generator   *string     `json:"generator"`
	Fault       *string     `json:"fault"`
	Lines       []OrderLine `json:"lines"`
	Total       int64       `json:"total"`
	Status      string      `json:"status"`
	StatusAr    string      `json:"statusAr"`
	NeededBy    *string     `json:"neededBy"`
	Late        bool        `json:"late"`
	Note        *string     `json:"note"`
	RequestedBy string      `json:"requestedBy"`
	RequestedAt string      `json:"requestedAt"`
	ReceivedAt  *string     `json:"receivedAt"`
	LeadDays    *float64    `json:"leadDays"`
	Quality     *int        `json:"quality"`
}

func (s *Service) Orders(ctx context.Context) ([]Order, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT o.id, o.code, sp.name, o.supplier_id, o.kind, o.title, g.code || ' ' || g.name, f.code, o.lines, o.total::bigint, o.status,
		to_char(o.needed_by, 'YYYY-MM-DD'), o.note, a.display_name, o.requested_at, o.received_at, o.quality
		FROM power_orders o JOIN power_suppliers sp ON sp.id = o.supplier_id JOIN accounts a ON a.id = o.requested_by
		LEFT JOIN power_generators g ON g.id = o.generator_id LEFT JOIN power_faults f ON f.id = o.fault_id
		ORDER BY (o.status IN ('requested','ordered')) DESC, o.requested_at DESC LIMIT 300`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Order{}
	today := clock.Format(s.today())
	for rows.Next() {
		var v Order
		var lines []byte
		var req time.Time
		var rec sql.NullTime
		if err := rows.Scan(&v.ID, &v.Code, &v.Supplier, &v.SupplierID, &v.Kind, &v.Title, &v.Generator, &v.Fault, &lines, &v.Total, &v.Status, &v.NeededBy, &v.Note, &v.RequestedBy, &req, &rec, &v.Quality); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(lines, &v.Lines)
		v.KindAr, v.StatusAr, v.RequestedAt, v.ReceivedAt = OrderKindAr[v.Kind], OrderStatusAr[v.Status], req.Format(time.RFC3339), ts(rec)
		if rec.Valid {
			d := math.Round(rec.Time.Sub(req).Hours()/24*10) / 10
			v.LeadDays = &d
		}
		v.Late = v.NeededBy != nil && (v.Status == "requested" || v.Status == "ordered") && *v.NeededBy < today
		out = append(out, v)
	}
	return out, rows.Err()
}
