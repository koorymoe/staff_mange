package accounts

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 2, App: "accounts", Name: "accounts_sessions", SQL: `
CREATE TABLE accounts (
	id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	kind           text NOT NULL CHECK (kind IN ('staff','customer','agent','partner')),
	username       text NOT NULL UNIQUE CHECK (username ~ '^[a-z0-9_.]{3,40}$'),
	display_name   text NOT NULL CHECK (length(btrim(display_name)) BETWEEN 2 AND 80),
	phone          text CHECK (phone ~ '^07[0-9]{9}$'),
	email          text CHECK (email = lower(email) AND email ~ '^[^@[:space:]]+@[^@[:space:]]+\.[^@[:space:]]+$'),
	password_hash  text,
	is_owner       boolean NOT NULL DEFAULT false,
	active         boolean NOT NULL DEFAULT true,
	deactivated_at timestamptz,
	deactivated_by uuid REFERENCES accounts(id),
	deactivation_reason text,
	failed_logins  integer NOT NULL DEFAULT 0 CHECK (failed_logins >= 0),
	locked_until   timestamptz,
	last_login_at  timestamptz,
	created_at     timestamptz NOT NULL DEFAULT now(),
	updated_at     timestamptz NOT NULL DEFAULT now(),
	-- المالك موظف، وواحد بس بالنظام كله
	CHECK (NOT is_owner OR kind = 'staff'),
	-- الموقوف لازم إله وقت وسبب
	CHECK (active OR (deactivated_at IS NOT NULL AND length(btrim(deactivation_reason)) >= 3)),
	CHECK (NOT active OR (deactivated_at IS NULL AND deactivated_by IS NULL AND deactivation_reason IS NULL)),
	-- الموظف والزبون يدخلون بكلمة سر؛ الوكيل والشريك بمفاتيح (تطبيقاتهم)
	CHECK (kind IN ('agent','partner') OR password_hash IS NOT NULL),
	CHECK (NOT is_owner OR active)
);
CREATE UNIQUE INDEX accounts_single_owner ON accounts ((true)) WHERE is_owner;
CREATE UNIQUE INDEX accounts_phone_per_kind ON accounts (kind, phone) WHERE phone IS NOT NULL;
CREATE UNIQUE INDEX accounts_email_per_kind ON accounts (kind, email) WHERE email IS NOT NULL;

CREATE TABLE sessions (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	account_id  uuid NOT NULL REFERENCES accounts(id),
	token_hash  text NOT NULL UNIQUE CHECK (length(token_hash) = 64),
	created_at  timestamptz NOT NULL DEFAULT now(),
	expires_at  timestamptz NOT NULL,
	revoked_at  timestamptz,
	ip          text,
	user_agent  text,
	CHECK (expires_at > created_at),
	CHECK (revoked_at IS NULL OR revoked_at >= created_at)
);
CREATE INDEX sessions_live ON sessions (account_id) WHERE revoked_at IS NULL;
`})
}

// مراجعة الهجوم C25، C36 (الجولة ٤): الأسطر القديمة چان بيها الاسم المجرّب واضح (ممكن كلمة سر).
// نبدله ببصمة بمفتاح عشوائي ينرمي بعد الترحيل — نفس الاسم = نفس البصمة بين الأسطر القديمة، وما يرجع نص.
// ما ينحذف شي: بس الحقل يتبدل، والسجل يرجع للقفل بنفس المعاملة.
const redactLoginNamesSQL = `
ALTER TABLE audit_log DISABLE TRIGGER audit_log_no_change;
WITH k AS (SELECT gen_random_uuid()::text || gen_random_uuid()::text AS v)
UPDATE audit_log a
	SET changes = (a.changes - 'username') || jsonb_build_object('usernameTag',
		'o:' || left(encode(sha256(convert_to(k.v || coalesce(a.changes->>'username', ''), 'UTF8')), 'hex'), 16))
	FROM k
	WHERE a.action = 'accounts.login' AND a.actor_kind = 'anonymous' AND a.changes ? 'username';
ALTER TABLE audit_log ENABLE TRIGGER audit_log_no_change;
`

func init() {
	db.Register(db.Migration{Version: 90, App: "accounts", Name: "redact_login_usernames", SQL: redactLoginNamesSQL})
}
