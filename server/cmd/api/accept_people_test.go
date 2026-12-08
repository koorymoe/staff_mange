package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// قبول النظام 12-08 — الناس: فحوص الواجهة.

// TestAccept_People_MyLeavesFollowPending (ATTENDANCE ٦.١ «يطلبها ويتابعها») «إجازاتي» چانت تعرض أول 5 بترتيب البداية
// (الأبعد فوگ) وبلا «المزيد»، فالطلب الجديد اللي ينتظر يختفي إذا عنده 5 إجازات أبعد ويا ما يگدر يسحبه.
func TestAccept_People_MyLeavesFollowPending(t *testing.T) {
	src := webFile(t, "pages/MyAttendance.tsx")
	if strings.Contains(src, "requests ?? []).slice(0, 5)") || !strings.Contains(src, "myLeavesShown(") || !strings.Contains(src, "'المزيد (' + more + ')'") {
		t.Error("«إجازاتي» لازم تمشي بـmyLeavesShown وبيها «المزيد»")
	}
	// 6 معتمدة أبعد + وحدة تنتظر بالآخر (ترتيب السيرفر: البداية الأبعد فوگ)
	list := `[{"id":"a1","status":"approved"},{"id":"a2","status":"approved"},{"id":"a3","status":"approved"},{"id":"a4","status":"approved"},{"id":"a5","status":"rejected"},{"id":"a6","status":"approved"},{"id":"p","status":"pending"}]`
	out := nodeRun(t, "UTC", "const { myLeavesShown } = await import('"+webURL(t, "lib/myLeaves.ts")+"'); const l = "+list+
		"; const a = myLeavesShown(l, 5, false), b = myLeavesShown(l, 5, true); console.log(JSON.stringify({ first: a.shown.map(x => x.id), more: a.more, all: b.shown.length, allMore: b.more }))")
	var got struct {
		First   []string `json:"first"`
		More    int      `json:"more"`
		All     int      `json:"all"`
		AllMore int      `json:"allMore"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("خرج node: %q", out)
	}
	if len(got.First) != 5 || got.First[0] != "p" || got.More != 2 || got.All != 7 || got.AllMore != 0 {
		t.Errorf("myLeavesShown: %+v — اللي تنتظر أول وحدة، وبعدها 4، و«المزيد» 2", got)
	}
}

// TestAccept_People_DatesIsolatedInRTL «مرضية: 2026-12-21» چانت تطلع «21-12-2026: مرضية» (الرقم بعد العربي ينقلب).
// كل تاريخ أو وقت ينعزل LTR بعناوين الموافقات والإشعارات وإجازاتي.
func TestAccept_People_DatesIsolatedInRTL(t *testing.T) {
	out := nodeRun(t, "UTC", "const { bidiParts } = await import('"+webURL(t, "lib/bidi.ts")+"'); console.log(JSON.stringify(bidiParts('مرضية: 2026-12-21 ← 2026-12-22 (08:00 – 10:00) · أخذ هالسنة 1 يوم').filter(p => p.ltr).map(p => p.text)))")
	var iso []string
	json.Unmarshal([]byte(out), &iso)
	if strings.Join(iso, "|") != "2026-12-21|2026-12-22|08:00 – 10:00" {
		t.Errorf("bidiParts: %q", out)
	}
	for f, want := range map[string]string{"pages/Approvals.tsx": "<Bidi text={r.title} />", "pages/Notifications.tsx": "<Bidi text={n.title} />", "pages/MyAttendance.tsx": "<Bidi text={leaveWhen(l)} />"} {
		if !strings.Contains(webFile(t, f), want) {
			t.Errorf("%s: ناقص %s", f, want)
		}
	}
}

// TestAccept_People_ProfessionalLists (فجوات احترافية 12-08): جدول الأرصدة وقائمة الدوام بيها بحث وفلتر وفراغ بسبب،
// والعطلة بيوم فات تسأل قبل (تغيّر غياب اللي فات)، و«دوامي» يكتب سنة الرصيد إذا مو هالسنة.
func TestAccept_People_ProfessionalLists(t *testing.T) {
	for f, wants := range map[string][]string{
		"admin/LeaveSettings.tsx":      {`placeholder="🔍 اسم الموظف"`, "rows.map((b) =>", "ماكو رصيد يطابق البحث"},
		"admin/Attendance.tsx":         {`placeholder="🔍 اسم الموظف"`, "كل الوحدات", "rows.map((r) =>", "ماكو موظف يطابق البحث"},
		"admin/AttendanceCalendar.tsx": {"h.day < today() && !(await askConfirm("},
		"pages/MyAttendance.tsx":       {"key={b.typeId + b.year}", "سنة {b.year}"},
	} {
		src := webFile(t, f)
		for _, w := range wants {
			if !strings.Contains(src, w) {
				t.Errorf("%s: ناقص %s", f, w)
			}
		}
	}
}
