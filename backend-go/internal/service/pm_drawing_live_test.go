package service

import (
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
)

// TestPmDrawingLive سجل المخططات: التحقق، والمراجعات وأحدثها، وكتب الإرسال والاستلام، والمراجعة
// القديمة بكتاب، والإنذارات، والسحب والإلغاء، وحماية القاعدة.
func TestPmDrawingLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("بلا DATABASE_URL")
	}
	db := sqlx.MustConnect("postgres", url)
	defer db.Close()
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	a := uuid.NewString()
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'مسؤول مخططات', $2, 'ADMIN', 'ACTIVE')`, a, "dw_"+a[:6])
	s := NewPmService(db)
	day := func(n int) string { return s.Today().AddDate(0, 0, n).Format("2006-01-02") }
	str := func(v string) *string { return &v }
	mk := func(name string) string {
		id, err := s.CreateProject(a, PmProjectInput{Name: name, Kind: "construction", Status: "tender", ClientName: "زبون"})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	p1, p2 := mk("مشروع مخططات أول"), mk("مشروع مخططات ثاني")
	defer func() {
		for _, p := range []string{p1, p2} {
			db.Exec(`DELETE FROM "PmTransmittalItem" WHERE "transmittalId" IN (SELECT id FROM "PmTransmittal" WHERE "projectId"=$1)`, p) //nolint:errcheck
			db.Exec(`DELETE FROM "PmTransmittal" WHERE "projectId"=$1`, p)                                                               //nolint:errcheck
			db.Exec(`DELETE FROM "PmDrawingRev" WHERE "drawingId" IN (SELECT id FROM "PmDrawing" WHERE "projectId"=$1)`, p)               //nolint:errcheck
			db.Exec(`DELETE FROM "PmDrawing" WHERE "projectId"=$1`, p)                                                                   //nolint:errcheck
			db.Exec(`DELETE FROM "PmEvent" WHERE "projectId"=$1`, p)                                                                     //nolint:errcheck
			db.Exec(`DELETE FROM "PmProject" WHERE id=$1`, p)                                                                            //nolint:errcheck
		}
		db.Exec(`DELETE FROM "Employee" WHERE id=$1`, a) //nolint:errcheck
	}()

	first := func(rev, purpose string, n int) *PmDrawingRevInput {
		return &PmDrawingRevInput{Rev: rev, Purpose: purpose, IssuedOn: day(n)}
	}
	for _, bad := range []PmDrawingInput{
		{Number: "", Discipline: "architectural", Title: "المسقط الأرضي"},
		{Number: "A-101", Discipline: "magic", Title: "المسقط الأرضي"},
		{Number: "A-101", Discipline: "architectural", Title: "مس"},
		{Number: "A-101", Discipline: "architectural", Title: "المسقط الأرضي", First: first("", "construction", 0)},
		{Number: "A-101", Discipline: "architectural", Title: "المسقط الأرضي", First: first("A", "magic", 0)},
		{Number: "A-101", Discipline: "architectural", Title: "المسقط الأرضي", First: first("A", "construction", 3)},
	} {
		if _, err := s.AddDrawing(a, p1, bad); err == nil {
			t.Fatalf("مخطط غلط مر %+v", bad)
		}
	}
	arch, err := s.AddDrawing(a, p1, PmDrawingInput{Number: " a-101 ", Discipline: "architectural", Title: "المسقط الأرضي", Scale: str("1:100"), First: first("a", "review", -30)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddDrawing(a, p1, PmDrawingInput{Number: "A-101", Discipline: "architectural", Title: "تكرار الرقم"}); err == nil || !strings.Contains(err.Error(), "مسجّل") {
		t.Fatalf("رقم مكرر مر: %v", err)
	}
	elec, err := s.AddDrawing(a, p1, PmDrawingInput{Number: "E-201", Discipline: "electrical", Title: "مخطط الإنارة", First: first("0", "construction", -10)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddDrawing(a, p1, PmDrawingInput{Number: "S-301", Discipline: "structural", Title: "مخطط الأساسات"}); err != nil {
		t.Fatal(err)
	}
	other, _ := s.AddDrawing(a, p2, PmDrawingInput{Number: "A-101", Discipline: "architectural", Title: "مشروع ثاني بنفس الرقم", First: first("A", "construction", -1)})
	if other == "" {
		t.Fatal("نفس الرقم بمشروع ثاني لازم يمر")
	}

	// المراجعات: الرمز ما يتكرر، والتاريخ ما يرجع لورا.
	if err := s.AddDrawingRev(a, arch, PmDrawingRevInput{Rev: "A", Purpose: "construction", IssuedOn: day(-5)}); err == nil {
		t.Fatal("رمز مراجعة مكرر مر")
	}
	if err := s.AddDrawingRev(a, arch, PmDrawingRevInput{Rev: "B", Purpose: "construction", IssuedOn: day(-31)}); err == nil {
		t.Fatal("مراجعة قبل السابقة مرت")
	}
	if err := s.AddDrawingRev(a, arch, PmDrawingRevInput{Rev: "B", Purpose: "construction", IssuedOn: day(-20), Note: str("تعديل الأبواب")}); err != nil {
		t.Fatal(err)
	}

	d, err := s.Drawings(p1)
	if err != nil {
		t.Fatal(err)
	}
	find := func(d *PmDrawings, id string) PmDrawing {
		for _, x := range d.Drawings {
			if x.ID == id {
				return x
			}
		}
		t.Fatalf("المخطط %s مو بالسجل", id)
		return PmDrawing{}
	}
	ad := find(d, arch)
	if ad.Number != "A-101" || len(ad.Revs) != 2 || ad.Latest == nil || ad.Latest.Rev != "B" || !ad.Revs[0].Latest || ad.Revs[1].Latest {
		t.Fatalf("مراجعات A-101 غلط: %+v", ad)
	}
	if sm := d.Summary; sm.Drawings != 3 || sm.NoRev != 1 || sm.Construction != 2 || sm.Unsent != 2 || sm.Transmittals != 0 {
		t.Fatalf("ملخص أول غلط %+v", sm)
	}
	al, err := drawingAlerts(db, p1, s.Today())
	if err != nil {
		t.Fatal(err)
	}
	if len(al) != 1 || !strings.Contains(al[0].Text, "2 مخطط") {
		t.Fatalf("إنذار المراجعات غير المرسلة غلط %+v", al)
	}

	// كتاب الإرسال.
	revA := ad.Revs[1].ID // A (قديمة)
	revB := ad.Revs[0].ID
	revE := find(d, elec).Latest.ID
	otherRev := ""
	if od, _ := s.Drawings(p2); od != nil && len(od.Drawings) == 1 && od.Drawings[0].Latest != nil {
		otherRev = od.Drawings[0].Latest.ID
	}
	for _, bad := range []PmTransmittalInput{
		{Recipient: "س", Purpose: "construction", SentOn: day(0), Items: []PmTransmittalLine{{RevisionID: revB}}},
		{Recipient: "الاستشاري", Purpose: "magic", SentOn: day(0), Items: []PmTransmittalLine{{RevisionID: revB}}},
		{Recipient: "الاستشاري", Purpose: "construction", SentOn: day(1), Items: []PmTransmittalLine{{RevisionID: revB}}},
		{Recipient: "الاستشاري", Purpose: "construction", SentOn: day(0)},
		{Recipient: "الاستشاري", Purpose: "construction", SentOn: day(0), Items: []PmTransmittalLine{{RevisionID: revB}, {RevisionID: revB}}},
		{Recipient: "الاستشاري", Purpose: "construction", SentOn: day(0), Items: []PmTransmittalLine{{RevisionID: revB, Copies: 101}}},
		{Recipient: "الاستشاري", Purpose: "construction", SentOn: day(0), Items: []PmTransmittalLine{{RevisionID: otherRev}}},
		{Recipient: "الاستشاري", Purpose: "construction", SentOn: day(0), Items: []PmTransmittalLine{{RevisionID: uuid.NewString()}}},
		{Recipient: "الاستشاري", Purpose: "construction", SentOn: day(-25), Items: []PmTransmittalLine{{RevisionID: revB}}}, // قبل إصدارها
	} {
		if _, err := s.AddTransmittal(a, p1, bad); err == nil {
			t.Fatalf("كتاب غلط مر %+v", bad)
		}
	}
	tr1, err := s.AddTransmittal(a, p1, PmTransmittalInput{Recipient: "المكتب الاستشاري", Purpose: "review", SentOn: day(-28), Items: []PmTransmittalLine{{RevisionID: revA, Copies: 2}}})
	if err != nil {
		t.Fatal(err)
	}
	tr2, err := s.AddTransmittal(a, p1, PmTransmittalInput{Recipient: "مهندس الموقع", Purpose: "construction", SentOn: day(-2), Items: []PmTransmittalLine{{RevisionID: revB}, {RevisionID: revE, Copies: 3}}})
	if err != nil {
		t.Fatal(err)
	}
	d, _ = s.Drawings(p1)
	if sm := d.Summary; sm.Unsent != 0 || sm.Transmittals != 2 || sm.Unacked != 2 || sm.Stale != 1 {
		t.Fatalf("ملخص بعد الإرسال غلط %+v", sm)
	}
	if len(d.Transmittals) != 2 || d.Transmittals[0].Code != "TR-002" || len(d.Transmittals[0].Items) != 2 || d.Transmittals[1].Items[0].Superseded != true || d.Transmittals[1].Items[0].Copies != 2 {
		t.Fatalf("كتب الإرسال غلط %+v", d.Transmittals)
	}
	if w := d.Transmittals[1].WaitDays; w == nil || *w != 28 {
		t.Fatalf("أيام الانتظار غلط %v", w)
	}
	al, _ = drawingAlerts(db, p1, s.Today())
	if len(al) != 1 || !strings.Contains(al[0].Text, "1 كتاب") {
		t.Fatalf("إنذار الاستلام غلط %+v", al)
	}

	// الاستلام.
	if err := s.AckTransmittal(a, tr1, PmTransmittalAck{AckOn: day(-29)}); err == nil {
		t.Fatal("استلام قبل الإرسال مر")
	}
	if err := s.AckTransmittal(a, tr1, PmTransmittalAck{AckOn: day(1)}); err == nil {
		t.Fatal("استلام بالمستقبل مر")
	}
	if err := s.AckTransmittal(a, tr1, PmTransmittalAck{AckOn: day(-27), AckBy: str("م. سعد")}); err != nil {
		t.Fatal(err)
	}
	if err := s.AckTransmittal(a, tr1, PmTransmittalAck{AckOn: day(-26)}); err == nil {
		t.Fatal("استلام مكرر مر")
	}
	if al, _ = drawingAlerts(db, p1, s.Today()); len(al) != 0 {
		t.Fatalf("الإنذارات لازم تختفي %+v", al)
	}

	// الإلغاء: المراجعة المرسلة ما تتلغى قبل كتابها.
	if err := s.VoidDrawingRev(a, revB, "غلط"); err == nil {
		t.Fatal("مراجعة مرسلة انلغت")
	}
	if err := s.VoidTransmittal(a, tr2, "انرسل للجهة الغلط"); err != nil {
		t.Fatal(err)
	}
	if err := s.VoidTransmittal(a, tr2, "مرة ثانية"); err == nil {
		t.Fatal("إلغاء مكرر مر")
	}
	if err := s.AckTransmittal(a, tr2, PmTransmittalAck{AckOn: day(0)}); err == nil {
		t.Fatal("استلام كتاب ملغى مر")
	}
	if err := s.VoidDrawingRev(a, revB, "انسجلت غلط"); err != nil {
		t.Fatal(err)
	}
	d, _ = s.Drawings(p1)
	ad = find(d, arch)
	if ad.Latest == nil || ad.Latest.ID != revA {
		t.Fatalf("بعد إلغاء B الأحدث لازم A: %+v", ad.Latest)
	}
	if d.Summary.Stale != 0 {
		t.Fatalf("الكتاب القديم ما بقى بيه مراجعة قديمة %+v", d.Summary)
	}
	// الرمز الملغى يرجع متاحاً.
	if err := s.AddDrawingRev(a, arch, PmDrawingRevInput{Rev: "B", Purpose: "construction", IssuedOn: day(0)}); err != nil {
		t.Fatal(err)
	}

	// السحب.
	if err := s.RetireDrawing(a, elec, "ا"); err == nil {
		t.Fatal("سحب بلا سبب مر")
	}
	if err := s.RetireDrawing(a, elec, "اندمج بمخطط E-200"); err != nil {
		t.Fatal(err)
	}
	if err := s.AddDrawingRev(a, elec, PmDrawingRevInput{Rev: "1", Purpose: "construction", IssuedOn: day(0)}); err == nil {
		t.Fatal("مراجعة لمخطط مسحوب مرت")
	}
	d, _ = s.Drawings(p1)
	if sm := d.Summary; sm.Drawings != 2 || d.Drawings[len(d.Drawings)-1].ID != elec {
		t.Fatalf("المسحوب لازم ينحسب برا وبالأخير %+v", sm)
	}
	if _, err := s.AddTransmittal(a, p1, PmTransmittalInput{Recipient: "الموقع", Purpose: "info", SentOn: day(0), Items: []PmTransmittalLine{{RevisionID: revE}}}); err == nil {
		t.Fatal("إرسال مخطط مسحوب مر")
	}

	var n int
	db.Get(&n, `SELECT count(*) FROM "PmEvent" WHERE "projectId"=$1 AND (action LIKE 'drawing.%' OR action LIKE 'transmittal.%')`, p1) //nolint:errcheck
	if n != 11 {
		t.Fatalf("أحداث المشروع %d", n)
	}

	// القاعدة تحمي نفسها.
	if _, err := db.Exec(`UPDATE "PmTransmittal" SET "ackOn"="sentOn" - 1 WHERE id=$1`, tr1); err == nil {
		t.Fatal("القاعدة قبلت استلام قبل الإرسال")
	}
	if _, err := db.Exec(`UPDATE "PmDrawingRev" SET "voidedAt"=now() WHERE id=$1`, revA); err == nil {
		t.Fatal("القاعدة قبلت إلغاء بلا سبب")
	}
	if _, err := db.Exec(`INSERT INTO "PmDrawingRev" ("drawingId", rev, ord, purpose, "issuedOn", "createdById") VALUES ($1,'A',99,'info',now(),$2)`, arch, a); err == nil {
		t.Fatal("القاعدة قبلت رمز مراجعة مكرر")
	}
}
