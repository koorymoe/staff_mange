package legacy_test

import (
	"fmt"
	"strings"
	"testing"

	"alamani/internal/apps/files"
	"alamani/internal/apps/legacy"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// مراجعة الأمان والصحة المستقلة (12-07):
//   - صف مرفوض بعد ما انحفظت صورته: الأرشيف ما ياخذ معرّف ملف انمسح ويا الـSAVEPOINT (چان ملف ضايع ساكت).
//   - إعادة النقل ما ترجّع حساب وقّفه المالك بالجديد.
//   - credentials_message (يوزر/باسورد منصة التتبع) ما ينحفظ بالأرشيف حتى لو تصدير قديم طلّعه.
func TestLegacyReview2(t *testing.T) {
	dir := t.TempDir()
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		legacy.Mount(rt, legacy.New(e.DB, files.New(e.DB, dir)))
	})
	O := e.Owner
	_, staffTok := e.Staff("rv2staff", "موظف عادي")
	empHdr := []string{"old_id", "name", "username", "phone", "email", "status", "photo_file_old_id", "shift", "shift_start", "shift_end", "flexible_hours", "old_job_title"}
	pkg := func(job string) pkgB {
		return pkgB{
			bins: map[string][]byte{"files/employees/r1.jpg": jpeg, "files/employees/r2.jpg": jpeg2},
			csvs: map[string][][]string{
				"00_files.csv": {
					{"old_id", "owner_table", "owner_old_id", "folder", "zip_path", "original_name", "content_type", "size_bytes", "sha256", "taken_at", "by_old_id", "source", "missing"},
					{"Employee:r1:photo", "Employee", "r1", "employees", "files/employees/r1.jpg", "r1.jpg", "image/jpeg", fmt.Sprint(len(jpeg)), shaHex(jpeg), "", "", "r2", "false"},
					{"Employee:r2:photo", "Employee", "r2", "employees", "files/employees/r2.jpg", "r2.jpg", "image/jpeg", fmt.Sprint(len(jpeg2)), shaHex(jpeg2), "", "", "r2", "false"},
				},
				"03_employees.csv": {
					empHdr,
					// r1: الصورة تنحفظ وبعدها ساعة الدوام الغلط ترفض الصف
					{"r1", "كرار سعد جاسم", "karrar_rv", "07801112233", "", "ACTIVE", "Employee:r1:photo", "MORNING", "99:99", "17:00", "false", job},
					{"r2", "يوسف رعد علي", "yousif_rv", "07801112244", "", "ACTIVE", "Employee:r2:photo", "MORNING", "09:00", "17:00", "false", job},
				},
				"33_gps_devices.csv": {
					{"old_id", "scope", "customer_old_id", "sold_by_old_id", "purchase_type", "subscription_type", "status", "gps_number", "sim_old_id", "subscription_start", "subscription_end", "subscription_status", "residence_card_number", "credentials_message"},
					{"gx1", "history", "", "", "DEVICE_SIM", "YEARLY", "REJECTED", "TK-1", "", "", "", "", "RC-9", "user: zabon77 / pass: S3cret!x"},
				},
			},
		}
	}
	// غير المالك 404 حتى على الرفع
	upload(t, e, staffTok, 404, map[string][]byte{"all.zip": pkg("فني").zip(t)})

	rep := upload(t, e, O, 201, map[string][]byte{"all.zip": pkg("فني").zip(t)})
	e.Must(O, 200, "POST", "/api/v1/legacy/batches/"+rep["id"].(string)+"/apply", nil)

	// (١) r1 انرفض وانحفظ بالأرشيف — كل معرّف بـfile_ids لازم موجود بجدول files
	var archived int
	e.DB.QueryRow(`SELECT count(*) FROM legacy_records WHERE entity = 'employees' AND old_id = 'r1'`).Scan(&archived)
	if archived != 1 {
		t.Fatalf("TestReview2_RejectedArchived: %d", archived)
	}
	if n := count(t, e, `SELECT count(*) FROM legacy_records r, unnest(r.file_ids) fid WHERE NOT EXISTS (SELECT 1 FROM files f WHERE f.id::text = fid::text)`); n != 0 {
		t.Errorf("TestReview2_NoDanglingFiles: %d معرّف ملف بالأرشيف مو موجود", n)
	}
	if n := count(t, e, `SELECT count(*) FROM legacy_records WHERE entity = 'employees' AND old_id = 'r1' AND cardinality(file_ids) = 1`); n != 1 {
		t.Errorf("TestReview2_RejectedKeepsPhoto: صورة الصف المرفوض ما انحفظت ويا الأرشيف")
	}
	if n := count(t, e, `SELECT count(*) FROM legacy_map m WHERE m.entity = 'files' AND NOT EXISTS (SELECT 1 FROM files f WHERE f.id::text = m.new_id)`); n != 0 {
		t.Errorf("TestReview2_MapFiles: %d", n)
	}

	// (٣) ولا مكان بالقاعدة بيه الباسورد
	for _, q := range []string{
		`SELECT count(*) FROM legacy_records WHERE data::text LIKE '%S3cret%' OR data::text LIKE '%zabon77%'`,
		`SELECT count(*) FROM legacy_issues WHERE message_ar LIKE '%S3cret%'`,
	} {
		if n := count(t, e, q); n != 0 {
			t.Errorf("TestReview2_NoCredentials: %s = %d", q, n)
		}
	}
	if n := count(t, e, `SELECT count(*) FROM legacy_records WHERE entity = 'gps_devices' AND old_id = 'gx1' AND data->>'residence_card_number' = 'RC-9' AND NOT (data ? 'credentials_message')`); n != 1 {
		t.Errorf("TestReview2_GpsArchived: %d", n)
	}

	// (٢) المالك يوقف يوسف بالجديد، والقديم يتغيّر بشي ثاني (البصمة تتغير) ← إعادة النقل ما ترجّعه
	if _, err := e.DB.Exec(`UPDATE accounts SET active = false, deactivated_at = now(), deactivation_reason = 'فصل بالجديد' WHERE username = 'yousif_rv'`); err != nil {
		t.Fatal(err)
	}
	rep2 := upload(t, e, O, 201, map[string][]byte{"all.zip": pkg("فني أول").zip(t)})
	ap2 := e.Must(O, 200, "POST", "/api/v1/legacy/batches/"+rep2["id"].(string)+"/apply", nil)
	if n := count(t, e, `SELECT count(*) FROM accounts WHERE username = 'yousif_rv' AND NOT active AND deactivation_reason = 'فصل بالجديد'`); n != 1 {
		t.Errorf("TestReview2_NoSilentReactivate: الحساب رجع شغال")
	}
	todos, _ := ap2["todos"].(map[string]any)
	if todos == nil || todos["staff_reactivate"] == nil {
		t.Errorf("TestReview2_ReactivateTodo: %v", todos)
	}
	if n := count(t, e, `SELECT count(*) FROM legacy_issues WHERE batch_id = $1 AND phase = 'apply' AND code = 'W_REACTIVATE_MANUAL'`, rep2["id"]); n != 1 {
		t.Errorf("TestReview2_ReactivateWarn: %d", n)
	}
	// إعادة نفس الحزمة: ماكو تكرار بالحسابات ولا بالملفات
	if n := count(t, e, `SELECT count(*) FROM accounts WHERE username IN ('karrar_rv', 'yousif_rv')`); n != 1 {
		t.Errorf("TestReview2_NoDup: %d", n)
	}
	if n := count(t, e, `SELECT count(*) FROM profile_photos`); n != 1 {
		t.Errorf("TestReview2_NoDupPhoto: %d", n)
	}
	_ = strings.Contains
}
