package training

import "alamani/internal/platform/db"

// مراجعة 12-04: «يكدر» يسكّر نقص المهارة لحاله — هذا الإغلاق ما يمنع النقص يرجع إذا صار «ما يكدر» بعدين
// (الإلغاء اليدوي بسبب بس هو اللي يمنع التكرار).
func init() {
	db.Register(db.Migration{Version: 68, App: "training", Name: "skill_gap_auto_close", SQL: `
ALTER TABLE training_needs ADD COLUMN auto_closed boolean NOT NULL DEFAULT false;
UPDATE training_needs SET auto_closed = true WHERE kind = 'skill_gap' AND status = 'dismissed' AND dismiss_note = 'انحددت المهارة «يكدر»';
DROP INDEX training_needs_skill_once;
CREATE UNIQUE INDEX training_needs_skill_once ON training_needs (account_id, skill_id) WHERE kind = 'skill_gap' AND (status IN ('open','in_training') OR (status = 'dismissed' AND NOT auto_closed));
`})
}
