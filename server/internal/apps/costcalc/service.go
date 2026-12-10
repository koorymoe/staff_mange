// Package costcalc — حاسبات الكلفة (نقل «حساب الكلفة» القديم 12-10): كلفة الشبكات من جدول أسعار يعدّله المالك،
// وكلفة الكاميرات بمعادلة الشيت. الحساب بالسيرفر حتى كل الأجهزة تطلّع نفس الرقم، وما ينحفظ شي.
package costcalc

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"

	"github.com/lib/pq"
)

type Service struct{ DB *sql.DB }

func New(db *sql.DB) *Service { return &Service{DB: db} }

type uerr = httpx.UserError

func (s *Service) Items(ctx context.Context, all bool) ([]Item, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, label, unit, mode, base_price, included_qty, extra_per_unit, brackets, note, sort_order, active, reason, updated_at
		FROM cost_network_items WHERE active OR $1 ORDER BY active DESC, sort_order, label`, all)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		var it Item
		var br []byte
		if err := rows.Scan(&it.ID, &it.Label, &it.Unit, &it.Mode, &it.BasePrice, &it.IncludedQty, &it.ExtraPerUnit, &br, &it.Note, &it.SortOrder, &it.Active, &it.Reason, &it.UpdatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(br, &it.Brackets); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Service) Network(ctx context.Context, lines []NetLine, discount int64) (NetResult, error) {
	items, err := s.Items(ctx, false)
	if err != nil {
		return NetResult{}, err
	}
	m := map[string]Item{}
	for _, it := range items {
		m[it.ID] = it
	}
	res, err := network(m, lines, discount)
	if err != nil {
		return res, err
	}
	var count float64
	for _, l := range lines {
		count += l.Quantity
	}
	res.Customer, err = s.priceFor(ctx, "network", res.Final, count)
	return res, err
}

func (s *Service) Camera(ctx context.Context, in CamIn) (CamResult, error) {
	res, err := camera(in)
	if err != nil {
		return res, err
	}
	res.Customer, err = s.priceFor(ctx, "camera", res.Final, float64(res.CameraCount))
	return res, err
}

func check(in *ItemIn) error {
	in.Label, in.Unit, in.Note, in.Mode = strings.TrimSpace(in.Label), strings.TrimSpace(in.Unit), strings.TrimSpace(in.Note), strings.TrimSpace(in.Mode)
	if n := utf8.RuneCountInString(in.Label); n < 2 || n > 120 {
		return uerr{Msg: "اسم الفقرة من 2 لـ120 حرف"}
	}
	if in.Unit == "" {
		in.Unit = "قطعة"
	}
	if utf8.RuneCountInString(in.Unit) > 30 || utf8.RuneCountInString(in.Note) > 500 {
		return uerr{Msg: "الوحدة لحد 30 حرف والملاحظة لحد 500"}
	}
	if in.Brackets == nil {
		in.Brackets = []Bracket{}
	}
	switch in.Mode {
	case "flat":
		if in.BasePrice <= 0 {
			return uerr{Msg: "سعر الوحدة لازم أكبر من صفر"}
		}
	case "tiered":
		if in.BasePrice <= 0 || in.IncludedQty <= 0 || in.ExtraPerUnit < 0 {
			return uerr{Msg: "المقطوع والكمية المشمولة لازم أكبر من صفر، وسعر الزيادة ما يصير بالسالب"}
		}
	case "bracket":
		if len(in.Brackets) == 0 || len(in.Brackets) > 20 {
			return uerr{Msg: "لازم شريحة وحدة على الأقل (لحد 20)"}
		}
		prev := 0.0
		for i, b := range in.Brackets {
			if b.UnitPrice <= 0 {
				return uerr{Msg: "سعر كل شريحة لازم أكبر من صفر"}
			}
			if b.UpTo <= 0 && i != len(in.Brackets)-1 {
				return uerr{Msg: "الشريحة المفتوحة («وأكثر») لازم تكون آخر وحدة"}
			}
			if b.UpTo > 0 && b.UpTo <= prev {
				return uerr{Msg: "الشرائح لازم تصاعدية"}
			}
			prev = b.UpTo
		}
	default:
		return uerr{Msg: "نمط التسعير: مقطوع للوحدة، أو مقطوع لحد كمية وبعدها زيادة، أو شرائح"}
	}
	if in.BasePrice < 0 || in.BasePrice > 1e12 || in.ExtraPerUnit > 1e12 {
		return uerr{Msg: "السعر مو منطقي"}
	}
	return nil
}

func dup(err error) error {
	var pe *pq.Error
	if errors.As(err, &pe) && pe.Code == "23505" {
		return uerr{Msg: "اكو فقرة فعّالة بنفس الاسم"}
	}
	return err
}

func (s *Service) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (s *Service) Add(ctx context.Context, a core.Actor, in ItemIn) (string, error) {
	if err := check(&in); err != nil {
		return "", err
	}
	br, _ := json.Marshal(in.Brackets)
	var id string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `INSERT INTO cost_network_items (label, unit, mode, base_price, included_qty, extra_per_unit, brackets, note, sort_order, updated_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7,NULLIF($8,''),$9,$10) RETURNING id`, in.Label, in.Unit, in.Mode, in.BasePrice, in.IncludedQty, in.ExtraPerUnit, br, in.Note, in.SortOrder, a.ID).Scan(&id); err != nil {
			return dup(err)
		}
		return audit.Record(ctx, tx, audit.FromActor(a, audit.Entry{Action: ActPrices, TargetType: "cost_network_item", TargetID: id, Changes: in}))
	})
	return id, err
}

func (s *Service) Update(ctx context.Context, a core.Actor, id string, in ItemIn) error {
	if err := check(&in); err != nil {
		return err
	}
	br, _ := json.Marshal(in.Brackets)
	return s.tx(ctx, func(tx *sql.Tx) error {
		var old Item
		var obr []byte
		if err := tx.QueryRowContext(ctx, `SELECT label, mode, base_price, included_qty, extra_per_unit, brackets FROM cost_network_items WHERE id::text = $1 AND active FOR UPDATE`, id).
			Scan(&old.Label, &old.Mode, &old.BasePrice, &old.IncludedQty, &old.ExtraPerUnit, &obr); err != nil {
			return httpx.NotFound{Msg: "الفقرة مو موجودة أو موقوفة"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE cost_network_items SET label=$2, unit=$3, mode=$4, base_price=$5, included_qty=$6, extra_per_unit=$7, brackets=$8,
			note=NULLIF($9,''), sort_order=$10, updated_by=$11, updated_at=now() WHERE id = $1`, id, in.Label, in.Unit, in.Mode, in.BasePrice, in.IncludedQty, in.ExtraPerUnit, br, in.Note, in.SortOrder, a.ID); err != nil {
			return dup(err)
		}
		return audit.Record(ctx, tx, audit.FromActor(a, audit.Entry{Action: ActPrices, TargetType: "cost_network_item", TargetID: id,
			Changes: map[string]any{"before": map[string]any{"label": old.Label, "mode": old.Mode, "basePrice": old.BasePrice, "includedQty": old.IncludedQty, "extraPerUnit": old.ExtraPerUnit, "brackets": json.RawMessage(obr)}, "after": in}}))
	})
}

func (s *Service) SetActive(ctx context.Context, a core.Actor, id string, active bool, reason string) error {
	reason = strings.TrimSpace(reason)
	if !active && utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "اكتب سبب الإيقاف (3 حروف أو أكثر)"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var cur bool
		if err := tx.QueryRowContext(ctx, `SELECT active FROM cost_network_items WHERE id::text = $1 FOR UPDATE`, id).Scan(&cur); err != nil {
			return httpx.NotFound{Msg: "الفقرة مو موجودة"}
		}
		if cur == active {
			return nil
		}
		q := `UPDATE cost_network_items SET active = false, deactivated_at = now(), deactivated_by = $2, reason = $3 WHERE id = $1`
		args := []any{id, a.ID, reason}
		if active {
			q, args = `UPDATE cost_network_items SET active = true, deactivated_at = NULL, deactivated_by = NULL, reason = NULL, updated_by = $2, updated_at = now() WHERE id = $1`, []any{id, a.ID}
		}
		if _, err := tx.ExecContext(ctx, q, args...); err != nil {
			return dup(err)
		}
		return audit.Record(ctx, tx, audit.FromActor(a, audit.Entry{Action: ActPrices, TargetType: "cost_network_item", TargetID: id, Reason: reason, Changes: map[string]any{"active": active}}))
	})
}
