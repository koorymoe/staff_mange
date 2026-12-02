// Package settings — القوائم المرجعية. كل قائمة يسجّلها تطبيقها بالكود.
package settings

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

var (
	ActView   = core.Define(core.ActionDef{Code: "settings.view", LabelAr: "يشوف القوائم المرجعية (للاختيار بالفورمات)", Authenticated: true})
	ActManage = core.Define(core.ActionDef{Code: "settings.manage", LabelAr: "يدير القوائم المرجعية: يضيف، يعدّل الاسم والترتيب، يوقف (بسبب)", GlobalOnly: true})
)

// List قائمة يسجلها تطبيق.
type List struct {
	Kind    string `json:"kind"`
	App     string `json:"app"`
	LabelAr string `json:"label"`
}

var (
	mu    sync.RWMutex
	lists = map[string]List{}
	kRe   = regexp.MustCompile(`^[a-z][a-z0-9_]{1,40}$`)
	cRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9_]{0,40}$`)
)

// RegisterList ينادى من init() بالتطبيق صاحب القائمة. غلط = panic وقت التشغيل.
func RegisterList(l List) {
	if !kRe.MatchString(l.Kind) || l.App == "" || l.LabelAr == "" {
		panic("settings: قائمة ناقصة أو بصيغة غلط: " + l.Kind)
	}
	mu.Lock()
	defer mu.Unlock()
	if _, dup := lists[l.Kind]; dup {
		panic("settings: قائمة مسجلة مرتين: " + l.Kind)
	}
	lists[l.Kind] = l
}

func Lists() []List {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]List, 0, len(lists))
	for _, l := range lists {
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].App+out[i].Kind < out[j].App+out[j].Kind })
	return out
}

func known(kind string) bool {
	mu.RLock()
	defer mu.RUnlock()
	_, ok := lists[kind]
	return ok
}

type Item struct {
	ID        string    `json:"id"`
	Code      string    `json:"code"`
	NameAr    string    `json:"nameAr"`
	SortOrder int       `json:"sortOrder"`
	Active    bool      `json:"active"`
	Reason    *string   `json:"reason,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type Service struct{ DB *sql.DB }

type uerr = httpx.UserError

var errNoList = httpx.NotFound{Msg: "القائمة مو موجودة"}

type querier interface {
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
}

// Check (للتطبيقات) العنصر id من القائمة kind وفعال — وإلا خطأ للمستخدم.
func Check(ctx context.Context, q querier, kind, id string) error {
	var ok bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM settings_items WHERE id::text = $1 AND kind = $2 AND active)`, id, kind).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return uerr{Msg: "الاختيار مو موجود بالقائمة أو موقوف"}
	}
	return nil
}

func (s *Service) Items(ctx context.Context, kind string, all bool) ([]Item, error) {
	if !known(kind) {
		return nil, errNoList
	}
	q := `SELECT id, code, name_ar, sort_order, active, reason, updated_at FROM settings_items WHERE kind = $1`
	if !all {
		q += ` AND active`
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY active DESC, sort_order, name_ar`, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.ID, &it.Code, &it.NameAr, &it.SortOrder, &it.Active, &it.Reason, &it.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

type NewItem struct {
	Code      string `json:"code"`
	NameAr    string `json:"nameAr"`
	SortOrder int    `json:"sortOrder"`
}

func (s *Service) Create(ctx context.Context, by core.Actor, kind string, in NewItem) (string, error) {
	if !known(kind) {
		return "", errNoList
	}
	in.Code, in.NameAr = strings.TrimSpace(in.Code), strings.TrimSpace(in.NameAr)
	if !cRe.MatchString(in.Code) {
		return "", uerr{Msg: "الرمز: حروف إنكليزية صغيرة وأرقام و_ (مثل sick_leave)"}
	}
	if n := utf8.RuneCountInString(in.NameAr); n < 2 || n > 80 {
		return "", uerr{Msg: "الاسم من 2 لـ80 حرف"}
	}
	if in.SortOrder < 0 || in.SortOrder > 10000 {
		return "", uerr{Msg: "الترتيب من 0 لـ10000"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var id string
	err = tx.QueryRowContext(ctx, `INSERT INTO settings_items (kind, code, name_ar, sort_order, created_by, updated_by) VALUES ($1, $2, $3, $4, $5, $5) RETURNING id`,
		kind, in.Code, in.NameAr, in.SortOrder, by.ID).Scan(&id)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return "", uerr{Msg: "الرمز أو الاسم موجود بهاي القائمة"}
		}
		return "", err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "settings_item", TargetID: id,
		Changes: map[string]any{"kind": kind, "code": in.Code, "nameAr": in.NameAr, "sortOrder": in.SortOrder}})); err != nil {
		return "", err
	}
	return id, tx.Commit()
}

type Update struct {
	NameAr    string `json:"nameAr"`
	SortOrder int    `json:"sortOrder"`
}

func (s *Service) Update(ctx context.Context, by core.Actor, kind, id string, in Update) error {
	if !known(kind) {
		return errNoList
	}
	in.NameAr = strings.TrimSpace(in.NameAr)
	if n := utf8.RuneCountInString(in.NameAr); n < 2 || n > 80 {
		return uerr{Msg: "الاسم من 2 لـ80 حرف"}
	}
	if in.SortOrder < 0 || in.SortOrder > 10000 {
		return uerr{Msg: "الترتيب من 0 لـ10000"}
	}
	return s.change(ctx, by, kind, id, func(tx *sql.Tx, old Item) (map[string]any, error) {
		_, err := tx.ExecContext(ctx, `UPDATE settings_items SET name_ar = $2, sort_order = $3, updated_by = $4, updated_at = now() WHERE id = $1`, id, in.NameAr, in.SortOrder, by.ID)
		if err != nil && strings.Contains(err.Error(), "duplicate key") {
			return nil, uerr{Msg: "الاسم موجود بهاي القائمة"}
		}
		return map[string]any{"nameAr": []any{old.NameAr, in.NameAr}, "sortOrder": []any{old.SortOrder, in.SortOrder}}, err
	})
}

// SetActive يوقف (بسبب) أو يرجّع عنصر.
func (s *Service) SetActive(ctx context.Context, by core.Actor, kind, id string, active bool, reason string) error {
	if !known(kind) {
		return errNoList
	}
	reason = strings.TrimSpace(reason)
	if !active && utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "اكتب سبب الإيقاف"}
	}
	return s.change(ctx, by, kind, id, func(tx *sql.Tx, old Item) (map[string]any, error) {
		var err error
		if active {
			_, err = tx.ExecContext(ctx, `UPDATE settings_items SET active = true, deactivated_at = NULL, deactivated_by = NULL, reason = NULL, updated_by = $2, updated_at = now() WHERE id = $1`, id, by.ID)
		} else {
			_, err = tx.ExecContext(ctx, `UPDATE settings_items SET active = false, deactivated_at = now(), deactivated_by = $2, reason = $3, updated_by = $2, updated_at = now() WHERE id = $1`, id, by.ID, reason)
		}
		if err != nil && strings.Contains(err.Error(), "duplicate key") {
			return nil, uerr{Msg: "اكو عنصر فعال بنفس الاسم"}
		}
		return map[string]any{"active": []any{old.Active, active}, "reason": reason}, err
	})
}

func (s *Service) change(ctx context.Context, by core.Actor, kind, id string, do func(*sql.Tx, Item) (map[string]any, error)) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var old Item
	err = tx.QueryRowContext(ctx, `SELECT id, code, name_ar, sort_order, active FROM settings_items WHERE id::text = $1 AND kind = $2 FOR UPDATE`, id, kind).
		Scan(&old.ID, &old.Code, &old.NameAr, &old.SortOrder, &old.Active)
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.NotFound{Msg: "العنصر مو موجود"}
	}
	if err != nil {
		return err
	}
	ch, err := do(tx, old)
	if err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "settings_item", TargetID: id, Changes: ch})); err != nil {
		return err
	}
	return tx.Commit()
}

func Mount(rt *core.Router, s *Service) {
	actor := func(r *http.Request) core.Actor { return core.ActorFrom(r.Context()) }
	reply := func(w http.ResponseWriter, err error, status int, v any) {
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, status, v)
	}
	rt.Handle("GET /api/v1/settings/lists", ActView, func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, 200, Lists())
	})
	rt.Handle("GET /api/v1/settings/lists/{kind}", ActView, func(w http.ResponseWriter, r *http.Request) {
		it, err := s.Items(r.Context(), r.PathValue("kind"), false)
		reply(w, err, 200, it)
	})
	rt.Handle("GET /api/v1/settings/manage/{kind}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		it, err := s.Items(r.Context(), r.PathValue("kind"), true)
		reply(w, err, 200, it)
	})
	rt.Handle("POST /api/v1/settings/manage/{kind}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in NewItem
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		id, err := s.Create(r.Context(), actor(r), r.PathValue("kind"), in)
		reply(w, err, 201, map[string]string{"id": id})
	})
	rt.Handle("PUT /api/v1/settings/manage/{kind}/{id}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in Update
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		reply(w, s.Update(r.Context(), actor(r), r.PathValue("kind"), r.PathValue("id"), in), 200, map[string]bool{"ok": true})
	})
	rt.Handle("POST /api/v1/settings/manage/{kind}/{id}/active", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Active bool   `json:"active"`
			Reason string `json:"reason"`
		}
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		reply(w, s.SetActive(r.Context(), actor(r), r.PathValue("kind"), r.PathValue("id"), in.Active, in.Reason), 200, map[string]bool{"ok": true})
	})
}
