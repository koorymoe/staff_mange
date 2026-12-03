package workflow

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/core"
	"alamani/internal/platform/db"
	"alamani/internal/platform/httpx"
)

// ═══ تعريف المسار (مثل نظام الجامعة — دازاي 12-02) ═══
// المسار = خطوات بالترتيب، كل خطوة كرسي لازم يوافق. يرسمه الأدمن: مسودة ← منشور (ما يتعدل) ← مؤرشف.
// التطبيق يختار المسار بالرمز (مثلاً كل نوع إجازة إله مساره)؛ بلا مسار = السلسلة التلقائية.

func init() {
	db.Register(db.Migration{Version: 15, App: "workflow", Name: "paths", SQL: `
CREATE TABLE workflow_definitions (
	id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	flow         text NOT NULL CHECK (flow ~ '^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$'),
	code         text NOT NULL CHECK (code ~ '^[a-z][a-z0-9_]{1,40}$'),
	version      integer NOT NULL CHECK (version >= 1),
	name_ar      text NOT NULL CHECK (length(btrim(name_ar)) BETWEEN 2 AND 120),
	steps        jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(steps) = 'array'),
	status       text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','active','archived','discarded')),
	created_by   uuid REFERENCES accounts(id), -- NULL = النظام (مسار افتراضي يزرعه تطبيق)
	created_at   timestamptz NOT NULL DEFAULT now(),
	published_by uuid REFERENCES accounts(id),
	published_at timestamptz,
	archived_at  timestamptz,
	discard_reason text,
	UNIQUE (flow, code, version),
	CHECK (status IN ('draft','discarded') OR (published_at IS NOT NULL AND jsonb_array_length(steps) BETWEEN 1 AND 10)),
	CHECK ((status = 'archived') = (archived_at IS NOT NULL)),
	CHECK (status <> 'discarded' OR length(btrim(discard_reason)) >= 3)
);
CREATE UNIQUE INDEX workflow_def_one_active ON workflow_definitions (flow, code) WHERE status = 'active';
CREATE UNIQUE INDEX workflow_def_one_draft ON workflow_definitions (flow, code) WHERE status = 'draft';

-- ماكو حذف. المسودة تتعدل (الاسم والخطوات بس). المنشور ما يتغير إلا ينأرشف، والمؤرشف والمطروح ما يتغيرون.
CREATE FUNCTION workflow_definitions_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'workflow: ماكو حذف للمسار — اطرح المسودة أو انشر نسخة جديدة'; END IF;
	IF (NEW.flow, NEW.code, NEW.version, NEW.created_by, NEW.created_at) IS DISTINCT FROM (OLD.flow, OLD.code, OLD.version, OLD.created_by, OLD.created_at) THEN
		RAISE EXCEPTION 'workflow: هوية المسار ما تتغير';
	END IF;
	IF OLD.status IN ('archived','discarded') THEN RAISE EXCEPTION 'workflow: المسار المؤرشف أو المطروح ما يتغير'; END IF;
	IF OLD.status = 'active' AND (NEW.status <> 'archived' OR (NEW.name_ar, NEW.steps, NEW.published_by, NEW.published_at)
		IS DISTINCT FROM (OLD.name_ar, OLD.steps, OLD.published_by, OLD.published_at)) THEN
		RAISE EXCEPTION 'workflow: المسار المنشور ما يتعدل — سوّي نسخة جديدة';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER workflow_definitions_guard BEFORE UPDATE OR DELETE ON workflow_definitions FOR EACH ROW EXECUTE FUNCTION workflow_definitions_guard();

-- الطلب يعرف مساره وخطوته فيه (NULL = السلسلة التلقائية). الخطوة اللي بعد آخر خطوة = صعود بالحد.
ALTER TABLE workflow_requests
	ADD COLUMN definition_id uuid REFERENCES workflow_definitions(id),
	ADD COLUMN def_step smallint CHECK (def_step >= 1),
	ADD CONSTRAINT workflow_requests_path CHECK ((definition_id IS NULL) = (def_step IS NULL));
CREATE OR REPLACE FUNCTION workflow_requests_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'workflow: ماكو حذف للطلب — اسحبه أو ارفضه'; END IF;
	IF OLD.status <> 'pending' THEN RAISE EXCEPTION 'workflow: الطلب مسكّر وما يتغير'; END IF;
	IF (NEW.flow, NEW.subject_type, NEW.subject_id, NEW.unit_id, NEW.title, NEW.link, NEW.amount, NEW.requested_by, NEW.created_at, NEW.definition_id)
		IS DISTINCT FROM (OLD.flow, OLD.subject_type, OLD.subject_id, OLD.unit_id, OLD.title, OLD.link, OLD.amount, OLD.requested_by, OLD.created_at, OLD.definition_id) THEN
		RAISE EXCEPTION 'workflow: تفاصيل الطلب ما تتعدل — اسحبه وافتح غيره';
	END IF;
	RETURN NEW;
END $$;
ALTER TABLE workflow_steps DROP CONSTRAINT workflow_steps_event_check;
ALTER TABLE workflow_steps ADD CONSTRAINT workflow_steps_event_check
	CHECK (event IN ('opened','assigned','skipped','raised','approved','rejected','withdrawn','returned'));
`})
}

var ActPaths = core.Define(core.ActionDef{Code: "workflow.manage_paths", LabelAr: "يرسم مسارات الموافقة: خطوات بكراسي، مسودة ← منشور", GlobalOnly: true})

// كراسي الخطوة — نسبةً لوحدة الطلب، أو منصب محدد.
const (
	SeatDivisionHead = "division_head" // مدير الإدارة اللي بيها وحدة الطلب
	SeatUnitHead     = "unit_head"     // أعلى كرسي بوحدة الطلب
	SeatKind         = "kind"          // منصب من نوع معيّن بوحدة الطلب (أو أقرب وحدة فوگها)
	SeatPosition     = "position"      // منصب محدد
	SeatUnit         = "unit"          // أعلى كرسي بوحدة محددة برمزها (مثل admin_monitoring) — يعبر نسخ الهيكل لأن الرمز ثابت
	SeatOwner        = "owner"         // المالك نفسه (مثل المورد الجديد — المشتريات ٣.١٢)
)

var SeatLabels = map[string]string{
	SeatDivisionHead: "مدير إدارة صاحب الطلب",
	SeatUnitHead:     "رئيس وحدة صاحب الطلب",
	SeatKind:         "منصب من نوع معيّن بوحدته",
	SeatPosition:     "منصب محدد",
	SeatUnit:         "رئيس وحدة محددة",
	SeatOwner:        "المالك",
}

type PathStep struct {
	Name     string `json:"name"`
	Seat     string `json:"seat"`
	Kind     string `json:"kind,omitempty"`
	Position string `json:"position,omitempty"`
	Unit     string `json:"unit,omitempty"` // رمز الوحدة (للكرسي unit)
}

type Path struct {
	ID          string     `json:"id"`
	Flow        string     `json:"flow"`
	Code        string     `json:"code"`
	Version     int        `json:"version"`
	NameAr      string     `json:"nameAr"`
	Steps       []PathStep `json:"steps"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"createdAt"`
	PublishedAt *time.Time `json:"publishedAt"`
	Reason      *string    `json:"reason,omitempty"`
}

var pathCodeRe = regexp.MustCompile(`^[a-z][a-z0-9_]{1,40}$`)

// checkSteps يتأكد من الخطوات: 1–10، كل وحدة بكرسي معروف، والنوع أو المنصب موجود وفعال.
func checkSteps(ctx context.Context, x q, steps []PathStep, publishing bool) ([]PathStep, error) {
	if len(steps) > 10 {
		return nil, uerr{Msg: "المسار أكثر من 10 خطوات"}
	}
	if publishing && len(steps) == 0 {
		return nil, uerr{Msg: "المسار بلا خطوات"}
	}
	out := make([]PathStep, len(steps))
	for i, st := range steps {
		n := strconv.Itoa(i + 1)
		st.Name = strings.Join(strings.Fields(st.Name), " ")
		if l := utf8.RuneCountInString(st.Name); l < 2 || l > 80 {
			return nil, uerr{Msg: "الخطوة " + n + ": الاسم من 2 لـ80 حرف"}
		}
		switch st.Seat {
		case SeatDivisionHead, SeatUnitHead, SeatOwner:
			st.Kind, st.Position, st.Unit = "", "", ""
		case SeatUnit:
			st.Kind, st.Position = "", ""
			var ok bool
			if err := x.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM org_units u JOIN org_structure_versions v ON v.id = u.version_id AND v.status = 'active' WHERE u.code = $1 AND u.active)`, st.Unit).Scan(&ok); err != nil {
				return nil, err
			}
			if !ok {
				return nil, uerr{Msg: "الخطوة " + n + ": الوحدة لازم فعالة بالهيكل الفعال"}
			}
		case SeatKind:
			st.Position, st.Unit = "", ""
			var ok bool
			if err := x.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM org_position_kinds WHERE code = $1 AND active)`, st.Kind).Scan(&ok); err != nil {
				return nil, err
			}
			if !ok {
				return nil, uerr{Msg: "الخطوة " + n + ": نوع المنصب مو موجود أو موقوف"}
			}
		case SeatPosition:
			st.Kind, st.Unit = "", ""
			p, err := onePos(ctx, x, `p.id::text = $1`, st.Position)
			if err != nil {
				return nil, err
			}
			if p == nil {
				return nil, uerr{Msg: "الخطوة " + n + ": المنصب لازم يكون فعال بالهيكل الفعال"}
			}
		default:
			return nil, uerr{Msg: "الخطوة " + n + ": الكرسي مو معروف"}
		}
		out[i] = st
	}
	return out, nil
}

// seatFor يحدد كرسي الخطوة لطلب بوحدة unit. nil = ما لگينا (يروح للمالك وينسجل).
func seatFor(ctx context.Context, x q, st PathStep, unit string) (*pos, error) {
	switch st.Seat {
	case SeatUnitHead:
		return topFrom(ctx, x, unit)
	case SeatDivisionHead:
		for u := unit; u != ""; {
			var typ string
			var parent sql.NullString
			if err := x.QueryRowContext(ctx, `SELECT type_code, parent_id FROM org_units WHERE id = $1`, u).Scan(&typ, &parent); err != nil {
				return nil, err
			}
			if typ == "division" {
				return onePos(ctx, x, `p.unit_id = $1`, u)
			}
			u = parent.String
		}
		return nil, nil
	case SeatKind:
		for u := unit; u != ""; {
			p, err := onePos(ctx, x, `p.unit_id = $1 AND p.kind_code = $2`, u, st.Kind)
			if err != nil || p != nil {
				return p, err
			}
			if u, err = parentUnit(ctx, x, u); err != nil {
				return nil, err
			}
		}
		return nil, nil
	case SeatPosition:
		return onePosAny(ctx, x, st.Position)
	case SeatOwner:
		return nil, nil // nil = المالك
	case SeatUnit:
		var u string
		err := x.QueryRowContext(ctx, `SELECT u.id FROM org_units u JOIN org_structure_versions v ON v.id = u.version_id AND v.status = 'active' WHERE u.code = $1 AND u.active`, st.Unit).Scan(&u)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil // الوحدة مو بالهيكل الفعال ← المالك وينسجل
		}
		if err != nil {
			return nil, err
		}
		return topFrom(ctx, x, u)
	}
	return nil, errors.New("workflow: كرسي مو معروف: " + st.Seat)
}

// activePath المسار المنشور لمسار ورمز. nil = ماكو.
func activePath(ctx context.Context, x q, flow, code string) (*Path, error) {
	var p Path
	var raw []byte
	err := x.QueryRowContext(ctx, `SELECT id, version, name_ar, steps FROM workflow_definitions WHERE flow = $1 AND code = $2 AND status = 'active'`, flow, code).
		Scan(&p.ID, &p.Version, &p.NameAr, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p.Flow, p.Code = flow, code
	return &p, json.Unmarshal(raw, &p.Steps)
}

func pathSteps(ctx context.Context, x q, id string) ([]PathStep, error) {
	var raw []byte
	if err := x.QueryRowContext(ctx, `SELECT steps FROM workflow_definitions WHERE id = $1`, id).Scan(&raw); err != nil {
		return nil, err
	}
	var out []PathStep
	return out, json.Unmarshal(raw, &out)
}

// openStep يوصّل الطلب لخطوة k من مساره (الكرسي الشاغر أو اللي صاحب الطلب ماسكه يصعد للي فوگه).
func (s *Service) openStep(ctx context.Context, x q, r row, steps []PathStep, k int, by string) error {
	if _, err := x.ExecContext(ctx, `UPDATE workflow_requests SET def_step = $2 WHERE id = $1`, r.ID, k); err != nil {
		return err
	}
	seat, err := seatFor(ctx, x, steps[k-1], r.Unit)
	if err != nil {
		return err
	}
	// مراجعة 12-04: الكراسي النسبية (رئيس الوحدة/مدير الإدارة/نوع) تنحسب من وحدة الطلب — إذا صاحب الطلب أعلى منها أو بمستواها
	// (مدير إدارة يطلب على وحدة تحته) نصعد فوگه، وإلا مرؤوسه يوافق على طلب مديره
	if st := steps[k-1].Seat; st == SeatUnitHead || st == SeatDivisionHead || st == SeatKind {
		for seat != nil {
			var outranks bool
			if err := x.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM org_effective_assignments($1) e JOIN org_positions p ON p.id = e.position_id
				WHERE e.account_id::text = $2 AND p.authority_rank >= $3 AND $4::uuid IN (SELECT id FROM org_subtree(e.unit_id)))`, s.today(), r.RequestedBy, seat.Rank, seat.Unit).Scan(&outranks); err != nil {
				return err
			}
			if !outranks {
				break
			}
			if seat, err = next(ctx, x, seat); err != nil {
				return err
			}
		}
	}
	if seat == nil && steps[k-1].Seat != SeatOwner {
		if err := step(ctx, x, r.ID, r.StepNo, nil, "skipped", "", "الخطوة «"+steps[k-1].Name+"»: ما لگينا الكرسي بالهيكل — للمالك", false); err != nil {
			return err
		}
	}
	return s.settle(ctx, x, r, seat, by, false)
}

// PathsFor المسارات المنشورة لمسار (للتطبيقات: مثلاً شاشة أنواع الإجازات تختار منها).
func (s *Service) PathsFor(ctx context.Context, flow string) ([]Path, error) {
	return s.paths(ctx, `flow = $1 AND status = 'active'`, flow)
}

func (s *Service) paths(ctx context.Context, where string, args ...any) ([]Path, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, flow, code, version, name_ar, steps, status, created_at, published_at, discard_reason
		FROM workflow_definitions WHERE `+where+` ORDER BY flow, code, version DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Path{}
	for rows.Next() {
		var p Path
		var raw []byte
		if err := rows.Scan(&p.ID, &p.Flow, &p.Code, &p.Version, &p.NameAr, &raw, &p.Status, &p.CreatedAt, &p.PublishedAt, &p.Reason); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &p.Steps); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

type NewPath struct {
	Flow   string     `json:"flow"`
	Code   string     `json:"code"`
	NameAr string     `json:"nameAr"`
	Steps  []PathStep `json:"steps"`
}

func cleanPathName(n string) (string, error) {
	n = strings.Join(strings.Fields(n), " ")
	if l := utf8.RuneCountInString(n); l < 2 || l > 120 {
		return "", uerr{Msg: "اسم المسار من 2 لـ120 حرف"}
	}
	return n, nil
}

// CreatePath مسودة جديدة (نسخة أولى، أو النسخة اللي بعد آخر وحدة لنفس الرمز).
func (s *Service) CreatePath(ctx context.Context, by core.Actor, in NewPath) (string, error) {
	if _, ok := flowOf(in.Flow); !ok {
		return "", uerr{Msg: "المسار (التطبيق) مو موجود"}
	}
	if !pathCodeRe.MatchString(in.Code) {
		return "", uerr{Msg: "الرمز: حروف إنكليزية صغيرة وأرقام و_ (مثل leave_default)"}
	}
	name, err := cleanPathName(in.NameAr)
	if err != nil {
		return "", err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	steps, err := checkSteps(ctx, tx, in.Steps, false)
	if err != nil {
		return "", err
	}
	raw, _ := json.Marshal(steps)
	var id string
	err = tx.QueryRowContext(ctx, `INSERT INTO workflow_definitions (flow, code, version, name_ar, steps, created_by)
		VALUES ($1, $2, (SELECT COALESCE(max(version), 0) + 1 FROM workflow_definitions WHERE flow = $1 AND code = $2), $3, $4, $5) RETURNING id`,
		in.Flow, in.Code, name, raw, by.ID).Scan(&id)
	if err != nil {
		if strings.Contains(err.Error(), "workflow_def_one_draft") {
			return "", uerr{Msg: "اكو مسودة لنفس الرمز — عدّلها أو اطرحها"}
		}
		return "", err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActPaths, TargetType: "workflow_definition", TargetID: id,
		Changes: map[string]any{"flow": in.Flow, "code": in.Code, "name": name, "steps": steps}})); err != nil {
		return "", err
	}
	return id, tx.Commit()
}

func lockDraft(ctx context.Context, tx *sql.Tx, id string) (flow, code string, err error) {
	var st string
	err = tx.QueryRowContext(ctx, `SELECT flow, code, status FROM workflow_definitions WHERE id::text = $1 FOR UPDATE`, id).Scan(&flow, &code, &st)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", httpx.NotFound{Msg: "المسار مو موجود"}
	}
	if err == nil && st != "draft" {
		return "", "", uerr{Msg: "المسار منشور أو مؤرشف — سوّي نسخة جديدة"}
	}
	return flow, code, err
}

// UpdatePath يعدّل مسودة (الاسم والخطوات).
func (s *Service) UpdatePath(ctx context.Context, by core.Actor, id, nameAr string, steps []PathStep) error {
	name, err := cleanPathName(nameAr)
	if err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, _, err := lockDraft(ctx, tx, id); err != nil {
		return err
	}
	steps, err = checkSteps(ctx, tx, steps, false)
	if err != nil {
		return err
	}
	raw, _ := json.Marshal(steps)
	if _, err := tx.ExecContext(ctx, `UPDATE workflow_definitions SET name_ar = $2, steps = $3 WHERE id = $1`, id, name, raw); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActPaths, TargetType: "workflow_definition", TargetID: id,
		Changes: map[string]any{"name": name, "steps": steps}})); err != nil {
		return err
	}
	return tx.Commit()
}

// PublishPath ينشر المسودة: المنشور القديم لنفس الرمز ينأرشف، والطلبات المفتوحة تكمل على نسختها.
func (s *Service) PublishPath(ctx context.Context, by core.Actor, id string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	flow, code, err := lockDraft(ctx, tx, id)
	if err != nil {
		return err
	}
	steps, err := pathSteps(ctx, tx, id)
	if err != nil {
		return err
	}
	if _, err := checkSteps(ctx, tx, steps, true); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE workflow_definitions SET status = 'archived', archived_at = now() WHERE flow = $1 AND code = $2 AND status = 'active'`, flow, code); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE workflow_definitions SET status = 'active', published_by = $2, published_at = now() WHERE id = $1`, id, by.ID); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActPaths, TargetType: "workflow_definition", TargetID: id,
		Changes: map[string]any{"published": flow + "/" + code}})); err != nil {
		return err
	}
	return tx.Commit()
}

// DiscardPath يطرح مسودة (بسبب) — تبقى بالسجل.
func (s *Service) DiscardPath(ctx context.Context, by core.Actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "اكتب سبب الطرح"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, _, err := lockDraft(ctx, tx, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE workflow_definitions SET status = 'discarded', discard_reason = $2 WHERE id = $1`, id, reason); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActPaths, TargetType: "workflow_definition", TargetID: id,
		Changes: map[string]any{"status": "discarded"}, Reason: reason})); err != nil {
		return err
	}
	return tx.Commit()
}

// PathOptions اللي تحتاجه شاشة رسم المسار: الكراسي، وأنواع المناصب، والمناصب الفعالة.
func (s *Service) PathOptions(ctx context.Context) (map[string]any, error) {
	type opt struct {
		Code  string `json:"code"`
		Label string `json:"label"`
	}
	seats := []opt{}
	for _, k := range []string{SeatDivisionHead, SeatUnitHead, SeatKind, SeatPosition, SeatUnit, SeatOwner} {
		seats = append(seats, opt{k, SeatLabels[k]})
	}
	kinds := []opt{}
	rows, err := s.DB.QueryContext(ctx, `SELECT code, name_ar FROM org_position_kinds WHERE active ORDER BY name_ar`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var o opt
		if err := rows.Scan(&o.Code, &o.Label); err != nil {
			rows.Close()
			return nil, err
		}
		kinds = append(kinds, o)
	}
	rows.Close()
	positions := []opt{}
	rows, err = s.DB.QueryContext(ctx, `SELECT p.id, p.name_ar || ' — ' || u.name_ar FROM org_positions p
		JOIN org_structure_versions v ON v.id = p.version_id AND v.status = 'active'
		JOIN org_units u ON u.id = p.unit_id AND u.active WHERE p.active ORDER BY u.name_ar, p.authority_rank DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var o opt
		if err := rows.Scan(&o.Code, &o.Label); err != nil {
			return nil, err
		}
		positions = append(positions, o)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	units := []opt{}
	rows2, err := s.DB.QueryContext(ctx, `SELECT u.code, u.name_ar FROM org_units u JOIN org_structure_versions v ON v.id = u.version_id AND v.status = 'active'
		WHERE u.active ORDER BY u.sort_order, u.name_ar`)
	if err != nil {
		return nil, err
	}
	defer rows2.Close()
	for rows2.Next() {
		var o opt
		if err := rows2.Scan(&o.Code, &o.Label); err != nil {
			return nil, err
		}
		units = append(units, o)
	}
	return map[string]any{"seats": seats, "kinds": kinds, "positions": positions, "units": units, "flows": Flows()}, rows2.Err()
}

func mountPaths(rt *core.Router, s *Service) {
	actor := func(r *http.Request) core.Actor { return core.ActorFrom(r.Context()) }
	reply := func(w http.ResponseWriter, err error, status int, v any) {
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, status, v)
	}
	ok := map[string]bool{"ok": true}
	rt.Handle("GET /api/v1/workflow/paths", ActPaths, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.paths(r.Context(), `true`)
		reply(w, err, 200, list)
	})
	rt.Handle("GET /api/v1/workflow/paths/options", ActPaths, func(w http.ResponseWriter, r *http.Request) {
		o, err := s.PathOptions(r.Context())
		reply(w, err, 200, o)
	})
	rt.Handle("POST /api/v1/workflow/paths", ActPaths, func(w http.ResponseWriter, r *http.Request) {
		var in NewPath
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		id, err := s.CreatePath(r.Context(), actor(r), in)
		reply(w, err, 201, map[string]string{"id": id})
	})
	rt.Handle("PUT /api/v1/workflow/paths/{id}", ActPaths, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			NameAr string     `json:"nameAr"`
			Steps  []PathStep `json:"steps"`
		}
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		reply(w, s.UpdatePath(r.Context(), actor(r), r.PathValue("id"), in.NameAr, in.Steps), 200, ok)
	})
	rt.Handle("POST /api/v1/workflow/paths/{id}/publish", ActPaths, func(w http.ResponseWriter, r *http.Request) {
		reply(w, s.PublishPath(r.Context(), actor(r), r.PathValue("id")), 200, ok)
	})
	rt.Handle("POST /api/v1/workflow/paths/{id}/discard", ActPaths, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Reason string `json:"reason"`
		}
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		reply(w, s.DiscardPath(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
	})
}
