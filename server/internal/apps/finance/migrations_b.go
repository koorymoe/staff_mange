package finance

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 40, App: "finance", Name: "finance_expenses_petty_vouchers", SQL: `
-- السقوف (من الصفحة): فوگها ترفع للإدارة
ALTER TABLE finance_config
	ADD COLUMN expense_limit bigint NOT NULL DEFAULT 500000 CHECK (expense_limit >= 0),  -- ٣.٢ رئيس الحسابات لحد هنا
	ADD COLUMN voucher_limit bigint NOT NULL DEFAULT 1000000 CHECK (voucher_limit >= 0); -- ٥.٢ الحسابات لحد هنا

-- ═══ ٣ المصاريف: الموظف يرفع بإيصال ← المحاسب يدقق ← الموافقة بحدود القرار ═══
CREATE TABLE expense_counters (year integer PRIMARY KEY, last integer NOT NULL);
CREATE TABLE expenses (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code        text NOT NULL UNIQUE,
	account_id  uuid NOT NULL REFERENCES accounts(id),
	type_id     uuid NOT NULL REFERENCES settings_items(id),
	amount      bigint NOT NULL CHECK (amount > 0),
	description text NOT NULL CHECK (length(btrim(description)) BETWEEN 3 AND 1000),
	spent_on    date NOT NULL,
	receipt_id  uuid NOT NULL REFERENCES files(id),  -- ٣.١ إجباري
	-- submitted = ينتظر تدقيق المحاسب · returned = ناقص (يرجع للموظف) · approval · approved · rejected · withdrawn
	status      text NOT NULL DEFAULT 'submitted' CHECK (status IN ('submitted','returned','approval','approved','rejected','withdrawn')),
	reason      text,
	checked_by  uuid REFERENCES accounts(id),
	checked_at  timestamptz,
	created_at  timestamptz NOT NULL DEFAULT now(),
	decided_at  timestamptz,
	CHECK (status NOT IN ('returned','rejected','withdrawn') OR length(btrim(reason)) >= 3),
	CHECK (status NOT IN ('approval','approved') OR (checked_by IS NOT NULL AND checked_by <> account_id))
);
CREATE INDEX expenses_status ON expenses (status, created_at);
CREATE INDEX expenses_account ON expenses (account_id, created_at DESC);
CREATE TABLE expense_events (
	id         bigserial PRIMARY KEY,
	expense_id uuid NOT NULL REFERENCES expenses(id),
	kind       text NOT NULL,
	note       text,
	file_id    uuid REFERENCES files(id),
	by_id      uuid REFERENCES accounts(id),
	at         timestamptz NOT NULL DEFAULT now()
);

-- ═══ ٤ الصندوق الدوّار: الرصيد من الحركات، ما ينزل تحت الصفر ═══
CREATE TABLE petty_boxes (
	id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	name_ar    text NOT NULL CHECK (length(btrim(name_ar)) BETWEEN 2 AND 80),
	holder_id  uuid NOT NULL REFERENCES accounts(id),
	ceiling    bigint NOT NULL CHECK (ceiling > 0),          -- ٤.١ يحدده رئيس الحسابات
	status     text NOT NULL DEFAULT 'active' CHECK (status IN ('active','closing','closed')),
	created_by uuid NOT NULL REFERENCES accounts(id),
	created_at timestamptz NOT NULL DEFAULT now(),
	closed_at  timestamptz
);
CREATE UNIQUE INDEX petty_boxes_holder_once ON petty_boxes (holder_id) WHERE status <> 'closed';
CREATE TABLE petty_moves (
	id          bigserial PRIMARY KEY,
	box_id      uuid NOT NULL REFERENCES petty_boxes(id),
	kind        text NOT NULL CHECK (kind IN ('spend','topup','close')),
	amount      bigint NOT NULL CHECK (amount <> 0),   -- موجب للتعبئة، سالب للصرف والتصفية
	booking_id  uuid REFERENCES bookings(id),
	statement   text,
	review      text CHECK (review IN ('pending','approved','rejected')), -- للصرف بس (التسوية)
	review_note text,
	reviewed_by uuid REFERENCES accounts(id),
	reviewed_at timestamptz,
	by_id       uuid NOT NULL REFERENCES accounts(id),
	at          timestamptz NOT NULL DEFAULT now(),
	CHECK ((kind = 'spend') = (amount < 0 AND review IS NOT NULL) OR kind = 'close'),
	CHECK (kind <> 'topup' OR amount > 0),
	CHECK (kind <> 'close' OR amount < 0),
	CHECK (kind <> 'spend' OR booking_id IS NOT NULL OR length(btrim(statement)) >= 5),  -- ٤.١ البيان إجباري
	CHECK (review IS DISTINCT FROM 'rejected' OR length(btrim(review_note)) >= 3),
	CHECK (reviewed_by IS NULL OR reviewed_by <> by_id)
);
CREATE INDEX petty_moves_box ON petty_moves (box_id, id);

CREATE FUNCTION petty_moves_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE bal bigint;
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'finance: ماكو حذف'; END IF;
	IF TG_OP = 'UPDATE' THEN
		-- بس المراجعة تتغير، ومرة وحدة
		IF OLD.review IS DISTINCT FROM 'pending' OR (NEW.box_id, NEW.kind, NEW.amount, NEW.booking_id, NEW.statement, NEW.by_id, NEW.at)
			IS DISTINCT FROM (OLD.box_id, OLD.kind, OLD.amount, OLD.booking_id, OLD.statement, OLD.by_id, OLD.at) THEN
			RAISE EXCEPTION 'finance: حركة الصندوق ما تتغير';
		END IF;
		RETURN NEW;
	END IF;
	PERFORM 1 FROM petty_boxes WHERE id = NEW.box_id FOR UPDATE;
	SELECT COALESCE(sum(amount), 0) + NEW.amount INTO bal FROM petty_moves WHERE box_id = NEW.box_id;
	IF bal < 0 THEN RAISE EXCEPTION 'finance: رصيد الصندوق ما يكفي'; END IF;
	IF NEW.kind = 'topup' AND bal > (SELECT ceiling FROM petty_boxes WHERE id = NEW.box_id) THEN RAISE EXCEPTION 'finance: التعبئة تعبر مبلغ الصندوق'; END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER petty_moves_guard BEFORE INSERT OR UPDATE OR DELETE ON petty_moves FOR EACH ROW EXECUTE FUNCTION petty_moves_guard();

-- ═══ ٥ سندات الصرف ═══
CREATE TABLE voucher_counters (year integer PRIMARY KEY, last integer NOT NULL);
CREATE TABLE vouchers (
	id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code          text NOT NULL UNIQUE,
	target        text NOT NULL CHECK (target IN ('project','booking','external')),
	project_id    uuid REFERENCES projects(id),
	booking_id    uuid REFERENCES bookings(id),
	external_name text CHECK (external_name IS NULL OR length(btrim(external_name)) BETWEEN 2 AND 160),
	amount        bigint NOT NULL CHECK (amount > 0),
	recipient     text NOT NULL CHECK (length(btrim(recipient)) BETWEEN 2 AND 120),
	paid_at       timestamptz NOT NULL,
	note          text CHECK (note IS NULL OR length(note) <= 1000),
	status        text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','issued','cancelled')),
	reason        text,
	created_by    uuid NOT NULL REFERENCES accounts(id),
	created_at    timestamptz NOT NULL DEFAULT now(),
	issued_at     timestamptz,
	CHECK ((target = 'project') = (project_id IS NOT NULL)),
	CHECK ((target = 'booking') = (booking_id IS NOT NULL)),
	CHECK ((target = 'external') = (external_name IS NOT NULL)),
	CHECK (status <> 'cancelled' OR length(btrim(reason)) >= 3),
	CHECK ((status = 'issued') = (issued_at IS NOT NULL) OR status = 'cancelled')
);
CREATE INDEX vouchers_paid ON vouchers (paid_at);

CREATE FUNCTION finance_b_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'finance: ماكو حذف — إلغاء بسبب'; END IF;
	IF TG_TABLE_NAME = 'expense_events' THEN RAISE EXCEPTION 'finance: السجل ينضاف بس'; END IF;
	IF TG_TABLE_NAME = 'expenses' THEN
		IF OLD.status IN ('approved','rejected','withdrawn') THEN RAISE EXCEPTION 'finance: المصروف المحسوم ما ينعاد'; END IF;
		IF NEW.account_id <> OLD.account_id OR NEW.code <> OLD.code OR NEW.amount <> OLD.amount THEN RAISE EXCEPTION 'finance: المبلغ والصاحب ثابتين'; END IF;
	ELSIF TG_TABLE_NAME = 'vouchers' THEN
		IF OLD.status = 'cancelled' THEN RAISE EXCEPTION 'finance: السند الملغي ما ينعاد'; END IF;
		IF (NEW.code, NEW.target, NEW.project_id, NEW.booking_id, NEW.external_name, NEW.amount, NEW.recipient, NEW.paid_at)
			IS DISTINCT FROM (OLD.code, OLD.target, OLD.project_id, OLD.booking_id, OLD.external_name, OLD.amount, OLD.recipient, OLD.paid_at) THEN
			RAISE EXCEPTION 'finance: السند ما يتعدل — ألغه بسبب وسوّي غيره';
		END IF;
	ELSIF TG_TABLE_NAME = 'petty_boxes' THEN
		IF OLD.status = 'closed' THEN RAISE EXCEPTION 'finance: الصندوق المصفّى ما ينعاد'; END IF;
		IF NEW.holder_id <> OLD.holder_id THEN RAISE EXCEPTION 'finance: ماسك الصندوق ثابت — صفّيه وسوّي غيره'; END IF;
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER expenses_guard BEFORE UPDATE OR DELETE ON expenses FOR EACH ROW EXECUTE FUNCTION finance_b_guard();
CREATE TRIGGER expense_events_guard BEFORE UPDATE OR DELETE ON expense_events FOR EACH ROW EXECUTE FUNCTION finance_b_guard();
CREATE TRIGGER vouchers_guard BEFORE UPDATE OR DELETE ON vouchers FOR EACH ROW EXECUTE FUNCTION finance_b_guard();
CREATE TRIGGER petty_boxes_guard BEFORE UPDATE OR DELETE ON petty_boxes FOR EACH ROW EXECUTE FUNCTION finance_b_guard();

-- ═══ المسارات المرسومة (الأدمن يگدر يرسم غيرها) ═══
INSERT INTO workflow_definitions (flow, code, version, name_ar, steps, status, published_at) VALUES
('finance.expense', 'default', 1, 'مصروف — رئيس الحسابات', '[{"name": "موافقة الحسابات", "seat": "unit", "unit": "admin_accounts"}]', 'active', now()),
('finance.expense', 'over_limit', 1, 'مصروف فوگ السقف — الحسابات ثم الإدارة',
	'[{"name": "موافقة الحسابات", "seat": "unit", "unit": "admin_accounts"}, {"name": "موافقة الإدارة", "seat": "unit", "unit": "admin"}]', 'active', now()),
('finance.voucher', 'default', 1, 'سند صرف فوگ السقف — الإدارة', '[{"name": "موافقة الإدارة", "seat": "unit", "unit": "admin"}]', 'active', now()),
('finance.petty_close', 'default', 1, 'تصفية صندوق دوّار — الإدارة', '[{"name": "موافقة الإدارة", "seat": "unit", "unit": "admin"}]', 'active', now());
`})
}
