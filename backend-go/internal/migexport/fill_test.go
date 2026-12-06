package migexport

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
)

// sourceTables كل جدول يقراه المصدّر.
var sourceTables = strings.Fields(`Attendance AttendanceAuto Booking BookingAssignment BookingProgressReport BookingService BookingStageProof
	BookingSurveyReport BookingVisit BookingVisitCrew Complaint ComplaintEvent CostConfig CostEmployee CostExpense CreditPayment CreditSale
	CrewRating Customer CustomerBookingPhoto CustomerGpsInfo DailyWorkReport DecorRate DeviceMaintenanceTicket DowntimePeriod Employee
	EmployeeSkill Expense ExpensePurchase ExtraTask GpsCustomer GpsDeviceRequest GpsMaintenanceRequest GpsRenewalFollowUp GpsRenewalRequest
	GpsSubscriptionPrice ItAsset ItAssetLog LateExcuse LeaderInvoice LeaderInvoiceAdjustment LeaderInvoiceMaterialItem LeaveRequest
	MaintenanceContract Material MoneySplitConfig NetworkPriceItem OnDemandTool OrgAssignment OrgDivision OrgUnit PaymentVoucher PersonalTool
	PersonalToolTemplateItem Product Project ProjectContractValue ProjectDelayReason ProjectPayment ProjectStageLog QualityFollowUp Quotation
	QuotationItem RemoteHoursPlan RemoteWorkEntry RevolvingFund RevolvingFundTxn Service ServiceInvoiceOption ServiceInvoiceRule
	ServiceStandardTime SimCard Skill StaffRating StandardPrice Supplier SupplierContact SupplierRating SurveyPhoto SystemPriceCatalog
	TeamInventoryToolCatalog TechSupplier ToolRequest Vehicle VehicleBooking VehicleDailyRating VehicleDocument VehicleIncident
	VehicleIncidentAttachment VehicleLog VehicleMission VehiclePart VehicleWashLog VipCustomer WorkPhoto WorkReport`)

// fillOverrides قيم تعبر قيود CHECK أو تربط ابن بأبوه (تعبير SQL).
var fillOverrides = map[string]map[string]string{
	"CostExpense":         {"kind": `'FUEL'`, "month": `'2026-11'`},
	"OrgAssignment":       {"position": `'MEMBER'`},
	"PaymentVoucher":      {"targetKind": `'EXTERNAL'`, "recipientKind": `'CASHIER'`},
	"ServiceStandardTime": {"minutes": `30`},
	"SurveyPhoto":         {"projectId": `NULL`, "bookingId": `(SELECT id FROM "Booking" ORDER BY "createdAt" DESC LIMIT 1)`},
	"SystemPriceCatalog":  {"category": `'install'`},
	"WorkPhoto":           {"phase": `'AFTER'`},
	"ToolRequest":         {"toolId": `(SELECT id FROM "OnDemandTool" ORDER BY "createdAt" DESC LIMIT 1)`},
	"QuotationItem":       {"quotationId": `(SELECT id FROM "Quotation" ORDER BY "createdAt" DESC LIMIT 1)`},
	"BookingVisitCrew":    {"visitId": `(SELECT id FROM "BookingVisit" ORDER BY "createdAt" DESC LIMIT 1)`},
	"Attendance":          {"checkIn": `now()`},
	"CostConfig":          {"id": `1`},
	"MoneySplitConfig":    {"id": `1`},
}

// fillAll يحط صف بكل جدول بكل عمود معبّى (قيم تجربة حسب النوع) حتى كل مسار
// تحويل بالمصدّر يشتغل على قيمة حقيقية. المفاتيح الأجنبية والـtriggers
// معطّلة لهالاتصال بس (قاعدة الاختبار) — المهم هنا القراءة مو الترابط.
func fillAll(t *testing.T, db *sqlx.DB) (skipped []string) {
	t.Helper()
	ctx := context.Background()
	conn, err := db.Connx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `SET session_replication_role = replica`); err != nil {
		t.Skip("يحتاج superuser: " + err.Error())
	}
	defer conn.ExecContext(ctx, `SET session_replication_role = DEFAULT`) //nolint:errcheck
	tag := fmt.Sprint(time.Now().UnixNano() % 1e9)
	type colInfo struct {
		Name     string  `db:"column_name"`
		Type     string  `db:"data_type"`
		UDT      string  `db:"udt_name"`
		Nullable string  `db:"is_nullable"`
		Default  *string `db:"column_default"`
	}
	for _, tbl := range sourceTables {
		var cs []colInfo
		if err := conn.SelectContext(ctx, &cs, `SELECT column_name, data_type, udt_name, is_nullable, column_default
			FROM information_schema.columns WHERE table_schema = 'public' AND table_name = $1 ORDER BY ordinal_position`, tbl); err != nil {
			t.Fatal(err)
		}
		build := func(all bool) (string, []any) {
			var names, ph []string
			var args []any
			for _, c := range cs {
				if c.Default != nil && !all && c.Name != "id" {
					continue
				}
				if c.Nullable == "YES" && !all {
					continue
				}
				var v any
				cast := ""
				switch {
				case c.Type == "USER-DEFINED":
					var lbl string
					_ = conn.GetContext(ctx, &lbl, `SELECT enumlabel FROM pg_enum e JOIN pg_type t ON t.oid = e.enumtypid WHERE t.typname = $1 ORDER BY enumsortorder LIMIT 1`, c.UDT)
					v, cast = lbl, `::"`+c.UDT+`"`
				case c.Type == "ARRAY":
					v, cast = "{أ,ب}", "::"+strings.TrimPrefix(c.UDT, "_")+"[]"
				case c.Type == "jsonb" || c.Type == "json":
					v, cast = `{"k": "قيمة", "n": [1, 2]}`, "::jsonb"
				case strings.HasPrefix(c.Type, "timestamp"):
					v, cast = "2026-11-15 10:30:00", "::timestamp"
				case c.Type == "date":
					v, cast = "2026-11-15", "::date"
				case c.Type == "boolean":
					v = true
				case c.Type == "integer" || c.Type == "bigint" || c.Type == "smallint":
					v = 3
				case c.Type == "numeric" || c.Type == "double precision" || c.Type == "real":
					v = 1234.5
				case c.Type == "bytea":
					v = []byte("x")
				default:
					v = "تجربة, \"" + tbl + "\" " + c.Name + "-" + tag
				}
				if c.Default != nil && strings.Contains(*c.Default, "nextval(") {
					continue
				}
				if ov, ok := fillOverrides[tbl][c.Name]; ok {
					names = append(names, `"`+c.Name+`"`)
					ph = append(ph, ov)
					continue
				}
				names = append(names, `"`+c.Name+`"`)
				args = append(args, v)
				ph = append(ph, fmt.Sprintf("$%d%s", len(args), cast))
			}
			return fmt.Sprintf(`INSERT INTO "%s" (%s) VALUES (%s) ON CONFLICT DO NOTHING`, tbl, strings.Join(names, ", "), strings.Join(ph, ", ")), args
		}
		ok := false
		var lastErr error
		for _, all := range []bool{true, false} {
			q, args := build(all)
			if _, err := conn.ExecContext(ctx, q, args...); err != nil {
				lastErr = err
				continue
			}
			ok = true
			break
		}
		if !ok {
			skipped = append(skipped, tbl+": "+lastErr.Error())
		}
	}
	return skipped
}

func TestExportEveryFileFilled_Live(t *testing.T) {
	db := liveDB(t)
	skipped := fillAll(t, db)
	for _, s := range skipped {
		t.Errorf("ما انعبّى: %s", s)
	}
	e := &Exporter{DB: db}
	var buf bytes.Buffer
	if _, err := e.WriteZip(context.Background(), &buf, Options{Salaries: true, Binaries: true}); err != nil {
		t.Fatal(err)
	}
	u := readZip(t, buf.Bytes())
	for _, fe := range u.m.Files {
		recs := readCSV(t, fe.Name, u.files[fe.Name])
		if fe.Rows == 0 {
			t.Errorf("%s فاضي بعد التعبئة", fe.Name)
		}
		for _, r := range recs[1:] {
			if len(r) != len(recs[0]) {
				t.Errorf("%s: صف بعدد أعمدة غلط", fe.Name)
			}
		}
	}
}
