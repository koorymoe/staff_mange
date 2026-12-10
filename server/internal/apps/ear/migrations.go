package ear

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 101, App: "ear", Name: "voice_lexicon", SQL: `
CREATE TABLE voice_terms (
	id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	term           text NOT NULL CHECK (length(btrim(term)) BETWEEN 2 AND 60),
	meaning        text NOT NULL DEFAULT '' CHECK (length(meaning) <= 200),
	category       text NOT NULL DEFAULT '' CHECK (length(category) <= 80),
	source         text NOT NULL CHECK (source IN ('SEED','SYSTEM','OWNER')),
	created_by     uuid REFERENCES accounts(id),
	created_at     timestamptz NOT NULL DEFAULT now(),
	updated_at     timestamptz NOT NULL DEFAULT now(),
	active         boolean NOT NULL DEFAULT true,
	deactivated_at timestamptz,
	deactivated_by uuid REFERENCES accounts(id),
	reason         text,
	CHECK (active OR (deactivated_at IS NOT NULL AND deactivated_by IS NOT NULL AND length(btrim(reason)) >= 3)),
	CHECK (source <> 'OWNER' OR created_by IS NOT NULL)
);
CREATE UNIQUE INDEX voice_terms_term ON voice_terms (lower(btrim(term)));

CREATE TABLE voice_fixes (
	id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	wrong          text NOT NULL CHECK (length(btrim(wrong)) BETWEEN 2 AND 60),
	"right"        text NOT NULL CHECK (length(btrim("right")) BETWEEN 2 AND 60),
	source         text NOT NULL CHECK (source IN ('SEED','OWNER')),
	created_by     uuid REFERENCES accounts(id),
	created_at     timestamptz NOT NULL DEFAULT now(),
	active         boolean NOT NULL DEFAULT true,
	deactivated_at timestamptz,
	deactivated_by uuid REFERENCES accounts(id),
	reason         text,
	CHECK (lower(btrim(wrong)) <> lower(btrim("right"))),
	CHECK (active OR (deactivated_at IS NOT NULL AND deactivated_by IS NOT NULL AND length(btrim(reason)) >= 3)),
	CHECK (source <> 'OWNER' OR created_by IS NOT NULL)
);
CREATE UNIQUE INDEX voice_fixes_wrong ON voice_fixes (lower(btrim(wrong)));
`})
}
