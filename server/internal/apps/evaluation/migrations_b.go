package evaluation

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 44, App: "evaluation", Name: "groups_weights", SQL: `
-- ═══ قواعد التقييم ٠.٣ / ١ — المجموعات والأوزان (بتاريخ سريان) ومجموعة كل موظف ═══

-- الأوزان: لكل مجموعة من شهر. الجديد ينضاف (المعتمد ما يتعدل) — الساري = آخر valid_from <= الشهر
CREATE TABLE eval_weights (
	id         bigserial PRIMARY KEY,
	group_code text NOT NULL CHECK (group_code ~ '^[a-z][a-z_]{1,30}$'),
	item       text NOT NULL CHECK (item ~ '^[a-z][a-z_]{1,30}$'),
	weight     integer NOT NULL CHECK (weight BETWEEN 0 AND 80),
	valid_from date NOT NULL CHECK (extract(day FROM valid_from) = 1),
	set_by     uuid REFERENCES accounts(id),
	set_at     timestamptz NOT NULL DEFAULT now(),
	UNIQUE (group_code, item, valid_from)
);

-- مجموعة الموظف (المالك يحددها — بلا صف = مقترحة من المنصب)
CREATE TABLE eval_members (
	account_id uuid PRIMARY KEY REFERENCES accounts(id),
	group_code text NOT NULL CHECK (group_code ~ '^[a-z][a-z_]{1,30}$'),
	set_by     uuid NOT NULL REFERENCES accounts(id),
	set_at     timestamptz NOT NULL DEFAULT now()
);

CREATE FUNCTION eval_weights_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'evaluation: الأوزان ما تتعدل ولا تنحذف — حط أوزان جديدة من شهر'; END $$;
CREATE TRIGGER eval_weights_guard BEFORE UPDATE OR DELETE ON eval_weights FOR EACH ROW EXECUTE FUNCTION eval_weights_guard();

-- أوزان دازاي (التقييم-الجديد.md — آخر تحديث 11-21) + المدراء (12-03)
INSERT INTO eval_weights (group_code, item, weight, valid_from) VALUES
	('tech','rating_leader',30,'2026-01-01'),('tech','attendance',20,'2026-01-01'),('tech','tools',15,'2026-01-01'),('tech','tasks',10,'2026-01-01'),('tech','colleagues',5,'2026-01-01'),
	('decor_tech','rating_leader',30,'2026-01-01'),('decor_tech','attendance',20,'2026-01-01'),('decor_tech','tools',15,'2026-01-01'),('decor_tech','tasks',10,'2026-01-01'),('decor_tech','colleagues',5,'2026-01-01'),
	('leader','work_time',20,'2026-01-01'),('leader','rating_boss',20,'2026-01-01'),('leader','paperwork',15,'2026-01-01'),('leader','rated_crew',5,'2026-01-01'),
	('leader','attendance',10,'2026-01-01'),('leader','tools',5,'2026-01-01'),('leader','tasks',3,'2026-01-01'),('leader','colleagues',2,'2026-01-01'),
	('decor_leader','work_time',20,'2026-01-01'),('decor_leader','rating_boss',20,'2026-01-01'),('decor_leader','paperwork',15,'2026-01-01'),('decor_leader','rated_crew',5,'2026-01-01'),
	('decor_leader','attendance',10,'2026-01-01'),('decor_leader','tools',5,'2026-01-01'),('decor_leader','tasks',3,'2026-01-01'),('decor_leader','colleagues',2,'2026-01-01'),
	('coordinator','confirm_speed',25,'2026-01-01'),('coordinator','crew_before',20,'2026-01-01'),('coordinator','postpones',10,'2026-01-01'),('coordinator','rating_boss',15,'2026-01-01'),
	('coordinator','attendance',5,'2026-01-01'),('coordinator','tasks',3,'2026-01-01'),('coordinator','colleagues',2,'2026-01-01'),
	('sales','registration',30,'2026-01-01'),('sales','conversion',25,'2026-01-01'),('sales','complaints_reg',10,'2026-01-01'),('sales','monitor',8,'2026-01-01'),
	('sales','attendance',5,'2026-01-01'),('sales','tasks',1,'2026-01-01'),('sales','colleagues',1,'2026-01-01'),
	('monitor_g','audit_close',25,'2026-01-01'),('monitor_g','coverage',20,'2026-01-01'),('monitor_g','daily_rating',10,'2026-01-01'),('monitor_g','rating_manager',15,'2026-01-01'),
	('monitor_g','attendance',5,'2026-01-01'),('monitor_g','tasks',3,'2026-01-01'),('monitor_g','colleagues',2,'2026-01-01'),
	('accountant','audit_speed',45,'2026-01-01'),('accountant','monitor',15,'2026-01-01'),('accountant','attendance',10,'2026-01-01'),('accountant','tasks',5,'2026-01-01'),('accountant','colleagues',5,'2026-01-01'),
	('quality','customer_call',30,'2026-01-01'),('quality','complaint_contact',15,'2026-01-01'),('quality','complaint_resolve',15,'2026-01-01'),('quality','monitor',10,'2026-01-01'),
	('quality','attendance',7,'2026-01-01'),('quality','tasks',2,'2026-01-01'),('quality','colleagues',1,'2026-01-01'),
	('stores','requests',25,'2026-01-01'),('stores','shortages',20,'2026-01-01'),('stores','cars',20,'2026-01-01'),('stores','monitor',10,'2026-01-01'),('stores','attendance',3,'2026-01-01'),('stores','tasks',2,'2026-01-01'),
	('technicians','tech_stations',25,'2026-01-01'),('technicians','treatment',15,'2026-01-01'),('technicians','coordination',10,'2026-01-01'),('technicians','monitor',15,'2026-01-01'),
	('technicians','attendance',10,'2026-01-01'),('technicians','tasks',3,'2026-01-01'),('technicians','colleagues',2,'2026-01-01'),
	('design','sections',40,'2026-01-01'),('design','monitor',20,'2026-01-01'),('design','attendance',10,'2026-01-01'),('design','tasks',5,'2026-01-01'),('design','colleagues',5,'2026-01-01'),
	('projects_g','project_moves',40,'2026-01-01'),('projects_g','monitor',20,'2026-01-01'),('projects_g','attendance',10,'2026-01-01'),('projects_g','tasks',5,'2026-01-01'),('projects_g','colleagues',5,'2026-01-01'),
	('support','report',30,'2026-01-01'),('support','tasks',20,'2026-01-01'),('support','monitor',15,'2026-01-01'),('support','attendance',10,'2026-01-01'),('support','colleagues',5,'2026-01-01'),
	('managers','approvals_speed',30,'2026-01-01'),('managers','unit_avg',25,'2026-01-01'),('managers','rating_owner',15,'2026-01-01'),('managers','attendance',5,'2026-01-01'),
	('managers','tasks',3,'2026-01-01'),('managers','colleagues',2,'2026-01-01');
`})
}
