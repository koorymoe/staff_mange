package migexport

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

// ═══ المطابقة (العقد القسم ٩): أرقام القديم من نفس اللقطة ═══
// المستورد يحسب نفسها من الجديد بعد التطبيق ويقارن.

// stageNum مراحل المشروع القديمة ← أرقام الجديد (٦.٤٨أ).
const stageNum = `CASE p.stage
	WHEN '1. اتصال بالزبون' THEN '1' WHEN '2. مرحلة الكشف' THEN '2'
	WHEN '3. عرض السعر' THEN '3' WHEN '🔁 إعادة التسعير' THEN '3'
	WHEN '4. العقد' THEN '4' WHEN '📸 الإعلام' THEN '4'
	WHEN '5. تجهيز المنتجات' THEN '5' WHEN '6. البدء بالتنفيذ' THEN '6'
	WHEN '7. التسليم والاستلام' THEN '7' ELSE 'unmapped' END`

func (s *snapshot) checks(ctx context.Context, salaries bool) (map[string]any, error) {
	scalar := map[string]string{
		// (ل) 12-07 بروفة النقل: نفس تعريف الجديد — المالك ما ينحسب (الجديد يستثني is_owner)،
		// والمنصب الساري لموظف شغال بس (الموقوف تعيينه يبقى بالقديم بس حسابه بالجديد مو فعال).
		"employees_active": `SELECT count(*) FROM "Employee" WHERE status::text = 'ACTIVE' AND "suspendedAt" IS NULL AND role::text <> 'OWNER'`,
		"employees_with_position": `SELECT count(DISTINCT a."employeeId") FROM "OrgAssignment" a JOIN "Employee" e ON e.id = a."employeeId"
			WHERE (a."endedAt" IS NULL OR a."endedAt" > {AS_OF}) AND e.status::text = 'ACTIVE' AND e."suspendedAt" IS NULL`,
		"customers": `SELECT count(DISTINCT p) FROM (SELECT ` + np(`phone`) + ` AS p FROM "Customer"
			UNION ALL SELECT ` + np(`phone`) + ` FROM "GpsCustomer") z WHERE p <> ''`,
		"credits_open_count": `SELECT count(*) FROM "CreditSale" c WHERE c.kind = 'BOOKING' AND ` + creditLive("c"),
		"credits_open_remaining": `SELECT COALESCE(sum(round(c.amount - COALESCE((SELECT sum(cp.amount) FROM "CreditPayment" cp WHERE cp."creditId" = c.id), 0))), 0)
			FROM "CreditSale" c WHERE c.kind = 'BOOKING' AND ` + creditLive("c"),
		"credits_open_project_count": `SELECT count(*) FROM "CreditSale" c WHERE c.kind <> 'BOOKING' AND ` + creditLive("c"),
		"project_payments_total": `SELECT COALESCE(sum(round(y.amount)), 0) FROM "ProjectPayment" y JOIN "Project" p ON p.id = y."projectId"
			WHERE y."cancelledAt" IS NULL AND ` + projectLive("p"),
		"quotations_open": `SELECT count(*) FROM "Quotation" q WHERE q.status::text IN ('NEW', 'SENT') AND (q."validUntil" IS NULL OR q."validUntil" >= {TODAY})`,
		"petty_balance":   `SELECT COALESCE(sum(round(balance)), 0) FROM "RevolvingFund" WHERE "isActive"`,
		"tools_store":     `SELECT COALESCE(sum("availableQuantity"), 0) FROM "OnDemandTool"`,
		"tools_out": `SELECT count(*) FROM "ToolRequest" r JOIN "OnDemandTool" o ON o.id = r."toolId"
			WHERE r.status::text = 'APPROVED' AND r."takenAt" IS NOT NULL AND r."returnedAt" IS NULL`,
		// (ل) 12-07: subscriptionStatus افتراضه ACTIVE حتى للطلب المعلّق بلا تواريخ — الفعال = موافق/مسلّم ونهايته ما فاتت
		"gps_active_subscriptions": `SELECT count(*) FROM "GpsDeviceRequest" WHERE "subscriptionStatus"::text = 'ACTIVE' AND status::text IN ('APPROVED', 'DELIVERED')
			AND "subscriptionEnd" IS NOT NULL AND ` + bd(`"subscriptionEnd"`) + ` >= {TODAY}`,
		"vehicles_active":           `SELECT count(*) FROM "Vehicle" WHERE "isActive"`,
		"vehicle_docs_expiring_30d": `SELECT count(*) FROM "VehicleDocument" d JOIN "Vehicle" v ON v.id = d."vehicleId" WHERE v."isActive" AND ` + bd(`d."expiryDate"`) + ` BETWEEN {TODAY} AND {TODAY} + 30`,
		"leaves_pending":            `SELECT count(*) FROM "LeaveRequest" WHERE status IN ('PENDING', 'PRELIMINARY')`,
		"attendance_days_3m":        `SELECT count(DISTINCT ("employeeId", ` + bd(`"checkIn"`) + `)) FROM "Attendance" WHERE ` + bd(`"checkIn"`) + ` >= {ATT_FROM}`,
		"complaints_open":           `SELECT count(*) FROM "Complaint" WHERE status::text IN ('NEW', 'IN_PROGRESS')`,
	}
	if salaries {
		scalar["salaries_total"] = `SELECT COALESCE(sum(round(salary::numeric)), 0) FROM "Employee" WHERE status::text = 'ACTIVE' AND "suspendedAt" IS NULL AND salary > 0`
	}
	grouped := map[string]string{
		// (ل) 12-07 بروفة النقل: PARTIAL (يوم شغل انقفل والحجز ما خلص) يدخل الجديد «بالشغل» (العقد ٦.٤٠أ)
		// فينعد ويا IN_PROGRESS — الجديد ما بيه حالة مقابله، وبلاها المطابقة تطلع ❌ والبيانات مطابقة.
		"bookings_open_by_status": `SELECT CASE WHEN b.status::text = 'PENDING' AND b."waitingSince" IS NOT NULL THEN 'WAITING'
				WHEN b.status::text = 'PARTIAL' THEN 'IN_PROGRESS'
				WHEN b.status::text = 'COMPLETED' THEN 'COMPLETED_UNAUDITED' ELSE b.status::text END AS k, count(*)
			FROM "Booking" b WHERE ` + bookingLive("b") + ` GROUP BY 1`,
		"projects_by_stage": `SELECT ` + stageNum + ` AS k, count(*) FROM "Project" p WHERE ` + projectLive("p") + ` GROUP BY 1`,
		"stock_qty":         `SELECT COALESCE(NULLIF(btrim(code), ''), id), sum("stockQty") FROM "Material" WHERE "stockQty" IS NOT NULL GROUP BY 1`,
	}
	out := map[string]any{}
	for k, q := range scalar {
		var v sql.NullFloat64
		if err := s.tx.GetContext(ctx, &v, s.p.expand(q)); err != nil {
			return nil, fmt.Errorf("فحص %s: %w", k, err)
		}
		out[k] = jsonNum(v.Float64)
	}
	for k, q := range grouped {
		rows, err := s.tx.QueryContext(ctx, s.p.expand(q))
		if err != nil {
			return nil, fmt.Errorf("فحص %s: %w", k, err)
		}
		m := map[string]any{}
		for rows.Next() {
			var key string
			var n sql.NullFloat64
			if err := rows.Scan(&key, &n); err != nil {
				rows.Close()
				return nil, err
			}
			m[key] = jsonNum(n.Float64)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		out[k] = m
	}
	return out, nil
}

// jsonNum عدد صحيح يطلع بلا كسور.
func jsonNum(f float64) json.Number {
	if f == float64(int64(f)) {
		return json.Number(fmt.Sprintf("%d", int64(f)))
	}
	return json.Number(fmt.Sprintf("%g", f))
}
