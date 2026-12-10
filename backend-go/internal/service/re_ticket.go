package service

// ═══ 🔧 مركز القيادة ← طلبات صيانة العقارات المُدارة (12-10، المرحلة ز) ═══
//
// تذكرة برقم (TKT-001 لكل عقار) ← قيد المعالجة ← تسكير بملاحظة وكلفة:
//   على المالك أو الشركة = مصروف صيانة بالعقار (يدخل بكشف المالك إذا عليه)
//   على المستأجر = مطالبة «خدمة» على عقده الفعّال (تنحصّل ويا الإيجار)
// بنفس المعاملة. ماكو حذف: إلغاء بسبب. ماكو غرامات.

import (
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

type ReTicket struct {
	ID          string     `db:"id" json:"id"`
	Code        string     `db:"code" json:"code"`
	UnitID      *string    `db:"unitId" json:"unitId"`
	UnitCode    *string    `db:"unitCode" json:"unitCode"`
	LeaseID     *string    `db:"leaseId" json:"leaseId"`
	TenantName  *string    `db:"tenantName" json:"tenantName"`
	Title       string     `db:"title" json:"title"`
	Description *string    `db:"description" json:"description"`
	ReportedBy  *string    `db:"reportedBy" json:"reportedBy"`
	Priority    string     `db:"priority" json:"priority"`
	Status      string     `db:"status" json:"status"`
	Assignee    *string    `db:"assignee" json:"assignee"`
	ChargeTo    *string    `db:"chargeTo" json:"chargeTo"`
	Cost        *float64   `db:"cost" json:"cost"`
	CloseNote   *string    `db:"closeNote" json:"closeNote"`
	ClosedAt    *time.Time `db:"closedAt" json:"closedAt"`
	ClosedBy    *string    `db:"closedByName" json:"closedByName"`
	CreatedBy   string     `db:"createdByName" json:"createdByName"`
	CreatedAt   time.Time  `db:"createdAt" json:"createdAt"`
	AgeDays     int        `db:"ageDays" json:"ageDays"`
}

func (s *ReService) tickets(propertyID string) ([]ReTicket, error) {
	out := []ReTicket{}
	err := s.db.Select(&out, `SELECT t.id, 'TKT-' || lpad(t.seq::text, 3, '0') AS code, t."unitId", u.code AS "unitCode", t."leaseId", l."tenantName", t.title, t.description, t."reportedBy",
		t.priority, t.status, t.assignee, t."chargeTo", t.cost::float8 AS cost, t."closeNote", t."closedAt", ce.name AS "closedByName", e.name AS "createdByName", t."createdAt",
		($2::date - t."createdAt"::date)::int AS "ageDays"
		FROM "ReTicket" t LEFT JOIN "ReUnit" u ON u.id = t."unitId" LEFT JOIN "ReLease" l ON l.id = t."leaseId"
		JOIN "Employee" e ON e.id = t."createdById" LEFT JOIN "Employee" ce ON ce.id = t."closedById"
		WHERE t."propertyId" = $1
		ORDER BY (t.status IN ('open', 'in_progress')) DESC, (t.priority = 'urgent') DESC, t."createdAt" DESC LIMIT 300`, propertyID, s.Today())
	return out, err
}

type ReTicketInput struct {
	UnitID      *string `json:"unitId"`
	Title       string  `json:"title"`
	Description *string `json:"description"`
	ReportedBy  *string `json:"reportedBy"`
	Priority    string  `json:"priority"`
	Assignee    *string `json:"assignee"`
}

func (s *ReService) AddTicket(actor, propertyID string, in ReTicketInput) (string, error) {
	in.Title, in.UnitID, in.Description, in.ReportedBy, in.Assignee = strings.TrimSpace(in.Title), trim(in.UnitID), trim(in.Description), trim(in.ReportedBy), trim(in.Assignee)
	if in.Priority == "" {
		in.Priority = "normal"
	}
	switch {
	case runes(in.Title) < 3 || runes(in.Title) > 200:
		return "", PmUserErr("وصف المشكلة من 3 لحد 200 حرف")
	case !oneOf(in.Priority, "low", "normal", "urgent"):
		return "", PmUserErr("الأولوية")
	}
	var id string
	err := s.tx(propertyID, actor, "ticket.add", in.Title, func(tx *sqlx.Tx) error {
		var lease *string
		if in.UnitID != nil {
			var ok bool
			if err := tx.Get(&ok, `SELECT true FROM "ReUnit" WHERE id=$1 AND "propertyId"=$2`, *in.UnitID, propertyID); err != nil {
				return PmUserErr("الوحدة مو من هالعقار")
			}
			// عقد الوحدة الفعّال (إن وجد) — حتى الكلفة تكدر تنكتب على المستأجر
			var l string
			if err := tx.Get(&l, `SELECT id FROM "ReLease" WHERE "unitId"=$1 AND status='active'`, *in.UnitID); err == nil {
				lease = &l
			}
		}
		return tx.Get(&id, `INSERT INTO "ReTicket" ("propertyId", "unitId", "leaseId", seq, title, description, "reportedBy", priority, assignee, "createdById")
			VALUES ($1,$2,$3,(SELECT COALESCE(MAX(seq), 0) + 1 FROM "ReTicket" WHERE "propertyId" = $1),$4,$5,$6,$7,$8,$9) RETURNING id`,
			propertyID, in.UnitID, lease, in.Title, in.Description, in.ReportedBy, in.Priority, in.Assignee, actor)
	})
	return id, err
}

func (s *ReService) ticketProperty(id string) (string, error) {
	var pid string
	if err := s.db.Get(&pid, `SELECT "propertyId" FROM "ReTicket" WHERE id=$1`, id); err != nil {
		return "", ErrPmNotFound
	}
	return pid, nil
}

func (s *ReService) StartTicket(actor, id string, assignee *string) error {
	assignee = trim(assignee)
	pid, err := s.ticketProperty(id)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "ticket.start", "", func(tx *sqlx.Tx) error {
		r, err := tx.Exec(`UPDATE "ReTicket" SET status='in_progress', assignee=COALESCE($2, assignee), "updatedAt"=now() WHERE id=$1 AND status='open'`, id, assignee)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return PmUserErr("التذكرة مو مفتوحة")
		}
		return nil
	})
}

type ReTicketClose struct {
	Note     string  `json:"note"`
	Cost     float64 `json:"cost"`
	ChargeTo *string `json:"chargeTo"`
	Vendor   *string `json:"vendor"`
}

// CloseTicket يسكّر التذكرة، والكلفة (إن وجدت) تنكتب مصروف أو مطالبة بنفس المعاملة.
func (s *ReService) CloseTicket(actor, id string, in ReTicketClose) error {
	in.Note, in.ChargeTo, in.Vendor, in.Cost = strings.TrimSpace(in.Note), trim(in.ChargeTo), trim(in.Vendor), float64(int64(in.Cost))
	switch {
	case runes(in.Note) < 3:
		return PmUserErr("اكتب شنو انعمل")
	case in.Cost < 0 || in.Cost > 1e12:
		return PmUserErr("الكلفة")
	case in.Cost > 0 && (in.ChargeTo == nil || !oneOf(*in.ChargeTo, "owner", "company", "tenant")):
		return PmUserErr("الكلفة على منو؟ المالك أو الشركة أو المستأجر")
	}
	if in.Cost == 0 {
		in.ChargeTo = nil
	}
	pid, err := s.ticketProperty(id)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "ticket.close", in.Note, func(tx *sqlx.Tx) error {
		var t struct {
			Seq    int     `db:"seq"`
			Title  string  `db:"title"`
			Status string  `db:"status"`
			Unit   *string `db:"unitId"`
			Lease  *string `db:"leaseId"`
		}
		if err := tx.Get(&t, `SELECT seq, title, status, "unitId", "leaseId" FROM "ReTicket" WHERE id=$1 FOR UPDATE`, id); err != nil {
			return ErrPmNotFound
		}
		if t.Status != "open" && t.Status != "in_progress" {
			return PmUserErr("التذكرة مسكّرة من قبل")
		}
		desc := fmt.Sprintf("صيانة TKT-%03d: %s", t.Seq, t.Title)
		if runes(desc) > 300 {
			desc = string([]rune(desc)[:300])
		}
		var expenseID, chargeID *string
		if in.Cost > 0 {
			if *in.ChargeTo == "tenant" {
				var active bool
				if t.Lease == nil || tx.Get(&active, `SELECT status = 'active' FROM "ReLease" WHERE id=$1`, *t.Lease) != nil || !active {
					return PmUserErr("الوحدة ما عليها عقد إيجار فعّال — الكلفة على المالك أو الشركة")
				}
				var cid string
				if err := tx.Get(&cid, `INSERT INTO "ReCharge" ("leaseId", kind, "dueDate", amount, note, "createdById") VALUES ($1,'service',$2,$3,$4,$5) RETURNING id`,
					*t.Lease, s.Today(), in.Cost, desc, actor); err != nil {
					return err
				}
				chargeID = &cid
			} else {
				var eid string
				if err := tx.Get(&eid, `INSERT INTO "ReExpense" ("propertyId", "unitId", "spentOn", category, description, amount, "chargeTo", vendor, "createdById")
					VALUES ($1,$2,$3,'maintenance',$4,$5,$6,$7,$8) RETURNING id`, pid, t.Unit, s.Today(), desc, in.Cost, *in.ChargeTo, in.Vendor, actor); err != nil {
					return err
				}
				expenseID = &eid
			}
		}
		var cost *float64
		if in.Cost > 0 {
			cost = &in.Cost
		}
		_, err := tx.Exec(`UPDATE "ReTicket" SET status='done', "closeNote"=$2, cost=$3, "chargeTo"=$4, "expenseId"=$5, "chargeId"=$6, "closedAt"=now(), "closedById"=$7, "updatedAt"=now() WHERE id=$1`,
			id, in.Note, cost, in.ChargeTo, expenseID, chargeID, actor)
		return err
	})
}

func (s *ReService) CancelTicket(actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return PmUserErr("اكتب سبب الإلغاء")
	}
	pid, err := s.ticketProperty(id)
	if err != nil {
		return err
	}
	return s.tx(pid, actor, "ticket.cancel", reason, func(tx *sqlx.Tx) error {
		r, err := tx.Exec(`UPDATE "ReTicket" SET status='cancelled', "closeNote"=$2, "closedAt"=now(), "closedById"=$3, "updatedAt"=now() WHERE id=$1 AND status IN ('open', 'in_progress')`, id, reason, actor)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return PmUserErr("التذكرة مسكّرة من قبل")
		}
		return nil
	})
}
