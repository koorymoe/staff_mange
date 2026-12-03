package gps

import "alamani/internal/platform/db"

// مراجعة 12-04 (ت٣٣): الشريحة تنفك عن الجهاز المنتهي (چانت الـCHECK تمنع الإرجاع)، و«تحتاج حرق» بتاريخها.
func init() {
	db.Register(db.Migration{Version: 50, App: "gps", Name: "sim_release_burn_date", SQL: `
DO $$
DECLARE c text;
BEGIN
	FOR c IN SELECT conname FROM pg_constraint WHERE conrelid = 'gps_devices'::regclass AND contype = 'c' AND pg_get_constraintdef(oid) LIKE '%sim_id IS NOT NULL%' LOOP
		EXECUTE format('ALTER TABLE gps_devices DROP CONSTRAINT %I', c);
	END LOOP;
END $$;
-- الشريحة إجبارية وقت التفعيل (جهاز ويا شريحة)؛ بعد التسليم تنفك لما ترجع متوفرة أو تنحرق
ALTER TABLE gps_devices ADD CONSTRAINT gps_devices_sim_when_active CHECK (kind = 'device_only' OR status <> 'activated' OR sim_id IS NOT NULL);
ALTER TABLE gps_sims ADD COLUMN needs_burn_at timestamptz;
`})
}
