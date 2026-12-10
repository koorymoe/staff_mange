package orgdesk

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 102, App: "orgdesk", Name: "issues_comments_authority", SQL: `
-- مكتب الإدارة (نقل من القديم OrgIssueReport/OrgComment/OrgAuthority — 12-09)
CREATE TABLE org_issues (
	id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	unit_id       uuid NOT NULL REFERENCES org_units(id),
	title         text NOT NULL CHECK (length(btrim(title)) BETWEEN 3 AND 200),
	problem       text NOT NULL CHECK (length(btrim(problem)) BETWEEN 10 AND 4000),
	impact        text NOT NULL DEFAULT '' CHECK (length(impact) <= 2000),
	scope         text NOT NULL DEFAULT 'specific' CHECK (scope IN ('specific','general')),
	clause_id     uuid REFERENCES regulation_clauses(id),
	severity      text NOT NULL DEFAULT 'medium' CHECK (severity IN ('low','medium','high')),
	status        text NOT NULL DEFAULT 'open' CHECK (status IN ('open','in_progress','resolved')),
	resolution    text CHECK (resolution IS NULL OR length(resolution) <= 4000),
	resolved_at   timestamptz,
	solution_plan text CHECK (solution_plan IS NULL OR length(btrim(solution_plan)) BETWEEN 10 AND 4000),
	created_by    uuid NOT NULL REFERENCES accounts(id),
	created_at    timestamptz NOT NULL DEFAULT now(),
	updated_at    timestamptz NOT NULL DEFAULT now(),
	CHECK ((status = 'resolved') = (resolved_at IS NOT NULL)),
	CHECK (status <> 'resolved' OR length(btrim(resolution)) >= 5)
);
CREATE INDEX org_issues_unit ON org_issues (unit_id, created_at DESC);

CREATE TABLE org_issue_comments (
	id         bigserial PRIMARY KEY,
	issue_id   uuid NOT NULL REFERENCES org_issues(id),
	author_id  uuid NOT NULL REFERENCES accounts(id),
	body       text NOT NULL CHECK (length(btrim(body)) BETWEEN 2 AND 2000),
	created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX org_issue_comments_issue ON org_issue_comments (issue_id, id);

CREATE TABLE org_authority (
	id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	unit_id        uuid NOT NULL REFERENCES org_units(id),
	decision       text NOT NULL CHECK (length(btrim(decision)) BETWEEN 2 AND 300),
	mode           text NOT NULL CHECK (mode IN ('decide','escalate')),
	limit_iqd      numeric(14,0) CHECK (limit_iqd IS NULL OR limit_iqd >= 0),
	sort           integer NOT NULL CHECK (sort >= 0),
	created_by     uuid NOT NULL REFERENCES accounts(id),
	created_at     timestamptz NOT NULL DEFAULT now(),
	active         boolean NOT NULL DEFAULT true,
	deactivated_at timestamptz,
	deactivated_by uuid REFERENCES accounts(id),
	reason         text,
	CHECK (active OR (deactivated_at IS NOT NULL AND deactivated_by IS NOT NULL AND length(btrim(reason)) >= 2))
);
CREATE UNIQUE INDEX org_authority_sort ON org_authority (unit_id, sort) WHERE active;

CREATE FUNCTION orgdesk_no_delete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'orgdesk: ماكو حذف'; END $$;
CREATE TRIGGER org_issues_no_delete BEFORE DELETE ON org_issues FOR EACH ROW EXECUTE FUNCTION orgdesk_no_delete();
CREATE TRIGGER org_issue_comments_no_delete BEFORE DELETE ON org_issue_comments FOR EACH ROW EXECUTE FUNCTION orgdesk_no_delete();
CREATE TRIGGER org_authority_no_delete BEFORE DELETE ON org_authority FOR EACH ROW EXECUTE FUNCTION orgdesk_no_delete();
`})
	db.Register(db.Migration{Version: 103, App: "orgdesk", Name: "directives", SQL: `
-- التوجيهات (نقل من القديم OrgDirective/OrgDirectiveAck — 12-10): مدير يصدر توجيه لإدارته أو وحدة تحتها
-- (أو المالك/الشركة كلها)، وكل واحد بالنطاق يقرّ إنه قراه. ماكو حذف: التوجيه يتأرشف بسبب.
CREATE TABLE org_directives (
	id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	unit_id        uuid REFERENCES org_units(id), -- NULL = الشركة كلها
	title          text NOT NULL CHECK (length(btrim(title)) BETWEEN 3 AND 200),
	body           text NOT NULL CHECK (length(btrim(body)) BETWEEN 5 AND 4000),
	clause_id      uuid REFERENCES regulation_clauses(id),
	issued_by      uuid NOT NULL REFERENCES accounts(id),
	issued_at      timestamptz NOT NULL DEFAULT now(),
	active         boolean NOT NULL DEFAULT true,
	deactivated_at timestamptz,
	deactivated_by uuid REFERENCES accounts(id),
	reason         text,
	CHECK (active OR (deactivated_at IS NOT NULL AND deactivated_by IS NOT NULL AND length(btrim(reason)) >= 3))
);
CREATE INDEX org_directives_unit ON org_directives (unit_id) WHERE active;
CREATE TABLE org_directive_acks (
	directive_id uuid NOT NULL REFERENCES org_directives(id),
	account_id   uuid NOT NULL REFERENCES accounts(id),
	at           timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (directive_id, account_id)
);
CREATE FUNCTION org_directive_acks_fixed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'orgdesk: الإقرار ما يتغير ولا ينحذف'; END $$;
CREATE TRIGGER org_directives_no_delete BEFORE DELETE ON org_directives FOR EACH ROW EXECUTE FUNCTION orgdesk_no_delete();
CREATE TRIGGER org_directive_acks_fixed BEFORE UPDATE OR DELETE ON org_directive_acks FOR EACH ROW EXECUTE FUNCTION org_directive_acks_fixed();
`})
}
