package service

// ═══ 🏘️ مركز القيادة ← بيع الوحدات: التنازل، عمولة الوسيط، وتذكير الأقساط (12-10، المرحلة و) ═══

import (
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

func pmCommission(price, pct float64) float64 { return float64(int64(price*pct/100 + 0.5)) }

// PayCommission يصرف عمولة الوسيط ككلفة على المشروع — بس لمن المقبوض يوصل نسبة الاستحقاق.
func (s *PmService) PayCommission(actor, saleID string) error {
	pid, err := s.saleProject("PmSale", saleID)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "sale.commission", "", func(tx *sqlx.Tx) error {
		var sl struct {
			Code      string     `db:"code"`
			Status    string     `db:"status"`
			Price     float64    `db:"price"`
			Broker    *string    `db:"brokerName"`
			Pct       float64    `db:"brokerPct"`
			DuePct    float64    `db:"brokerDuePct"`
			PaidAt    *time.Time `db:"brokerPaidAt"`
			Collected float64    `db:"collected"`
		}
		if err := tx.Get(&sl, `SELECT s.code, s.status, s.price::float8 AS price, s."brokerName", s."brokerPct"::float8 AS "brokerPct", s."brokerDuePct"::float8 AS "brokerDuePct", s."brokerPaidAt",
			COALESCE((SELECT SUM(r.amount) FROM "PmSaleReceipt" r JOIN "PmSaleInstallment" i ON i.id = r."installmentId" WHERE i."saleId" = s.id AND r."voidedAt" IS NULL AND i."voidedAt" IS NULL), 0)::float8 AS collected
			FROM "PmSale" s WHERE s.id = $1 FOR UPDATE`, saleID); err != nil {
			return ErrPmNotFound
		}
		amt := pmCommission(sl.Price, sl.Pct)
		switch {
		case sl.Status != "active":
			return PmUserErr("العقد مفسوخ")
		case sl.Broker == nil || amt <= 0:
			return PmUserErr("هذا البيع بلا وسيط")
		case sl.PaidAt != nil:
			return PmUserErr("العمولة مصروفة مسبقاً")
		case sl.Collected < sl.Price*sl.DuePct/100:
			return PmUserErr(fmt.Sprintf("تستحق العمولة عندما يبلغ المقبوض %.0f%% من السعر — الآن %.0f%%", sl.DuePct, sl.Collected/sl.Price*100))
		}
		var costID string
		if err := tx.Get(&costID, `INSERT INTO "PmCost" ("projectId", "spentOn", category, description, amount, vendor, "createdById") VALUES ($1, $2, 'other', $3, $4, $5, $6) RETURNING id`,
			pid, s.Today(), "عمولة وسيط بيع "+sl.Code, amt, *sl.Broker, actor); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE "PmSale" SET "brokerPaidAt"=now(), "brokerPaidById"=$2, "brokerCostId"=$3, "updatedAt"=now() WHERE id=$1`, saleID, actor, costID)
		return err
	})
}

type PmTransferInput struct {
	ToName  string  `json:"toName"`
	ToPhone *string `json:"toPhone"`
	Fee     float64 `json:"fee"`
	On      string  `json:"on"`
	Note    *string `json:"note"`
}

// TransferSale تنازل المشتري لغيره: العقد والأقساط تبقى، والمشتري يتبدل، والسجل يحفظ منو لمنو.
func (s *PmService) TransferSale(actor, saleID string, in PmTransferInput) error {
	in.ToName, in.ToPhone, in.Note, in.Fee = strings.TrimSpace(in.ToName), trim(in.ToPhone), trim(in.Note), float64(int64(in.Fee))
	d, err := pdate(&in.On, "تاريخ التنازل")
	switch {
	case err != nil:
		return err
	case d == nil || d.After(s.Today()):
		return PmUserErr("تاريخ التنازل اليوم أو قبله")
	case runes(in.ToName) < 2 || runes(in.ToName) > 200:
		return PmUserErr("اسم المتنازَل له")
	case in.Fee < 0 || in.Fee > 1e13:
		return PmUserErr("رسم التنازل")
	}
	pid, err := s.saleProject("PmSale", saleID)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "sale.transfer", in.ToName+" · رسم "+pmMoney(in.Fee), func(tx *sqlx.Tx) error {
		var from string
		var phone *string
		var st string
		var sd time.Time
		if err := tx.QueryRow(`SELECT "buyerName", "buyerPhone", status, "saleDate" FROM "PmSale" WHERE id=$1 FOR UPDATE`, saleID).Scan(&from, &phone, &st, &sd); err != nil {
			return ErrPmNotFound
		}
		if st != "active" {
			return PmUserErr("العقد مفسوخ")
		}
		if d.Before(sd) {
			return PmUserErr("التنازل قبل تاريخ البيع")
		}
		if strings.TrimSpace(from) == in.ToName {
			return PmUserErr("نفس المشتري")
		}
		if _, err := tx.Exec(`INSERT INTO "PmSaleTransfer" ("saleId", "fromName", "fromPhone", "toName", "toPhone", fee, "transferredOn", note, "createdById") VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
			saleID, from, phone, in.ToName, in.ToPhone, in.Fee, d, in.Note, actor); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE "PmSale" SET "buyerName"=$2, "buyerPhone"=$3, "customerId"=NULL, "updatedAt"=now() WHERE id=$1`, saleID, in.ToName, in.ToPhone)
		return err
	})
}

// PmDueRow قسط مستحق قريباً أو متأخر — لتذكير المحاسب بالاتصال (بلا غرامات).
type PmDueRow struct {
	ProjectID   string  `db:"projectId" json:"projectId"`
	ProjectCode string  `db:"projectCode" json:"projectCode"`
	SaleCode    string  `db:"saleCode" json:"saleCode"`
	UnitCode    string  `db:"unitCode" json:"unitCode"`
	BuyerName   string  `db:"buyerName" json:"buyerName"`
	BuyerPhone  *string `db:"buyerPhone" json:"buyerPhone"`
	Label       string  `db:"label" json:"label"`
	DueDate     string  `db:"dueDate" json:"dueDate"`
	Left        float64 `db:"left" json:"left"`
	LateDays    int     `db:"lateDays" json:"lateDays"`
}

// SalesDue الأقساط المتأخرة والمستحقة خلال 14 يوم بكل المشاريع، الأقدم أول.
func (s *PmService) SalesDue() ([]PmDueRow, error) {
	out := []PmDueRow{}
	err := s.db.Select(&out, `SELECT x."projectId", x."projectCode", x."saleCode", x."unitCode", x."buyerName", x."buyerPhone", x.label, x."dueDate", x."left", x."lateDays" FROM (
		SELECT p.id AS "projectId", p.code AS "projectCode", s.code AS "saleCode", u.code AS "unitCode", s."buyerName", s."buyerPhone", i.label,
			to_char(`+pmInstDue+`, 'YYYY-MM-DD') AS "dueDate",
			(i.amount - COALESCE((SELECT SUM(r.amount) FROM "PmSaleReceipt" r WHERE r."installmentId" = i.id AND r."voidedAt" IS NULL), 0))::float8 AS "left",
			GREATEST(0, $1::date - `+pmInstDue+`)::int AS "lateDays", `+pmInstDue+` AS due
		FROM "PmSaleInstallment" i JOIN "PmSale" s ON s.id = i."saleId" AND s.status = 'active' JOIN "PmSaleUnit" u ON u.id = s."unitId"
		JOIN "PmProject" p ON p.id = u."projectId" AND p."archivedAt" IS NULL LEFT JOIN "PmTask" t ON t.id = i."taskId"
		WHERE i."voidedAt" IS NULL) x
		WHERE x."left" > 0 AND x.due IS NOT NULL AND x.due <= $1::date + 14 ORDER BY x.due LIMIT 300`, s.Today())
	return out, err
}
