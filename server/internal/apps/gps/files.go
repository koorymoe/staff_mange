package gps

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"time"

	"alamani/internal/apps/files"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"

	"github.com/lib/pq"
)

// ═══ ١.٢–١.٣ المستمسكات و٢.٢ الفاتورة (قبول النظام — assets) ═══
//
// ملفات خاصة: يرفعها البايع ويا طلبه (المستمسكات) أو مسؤول الـGPS (المستمسكات والفاتورة)، و**يشوفها مسؤول
// الـGPS والمالك بس** — البايع يشوف إنها انرفعت بس. كل فتح ينسجل بالتدقيق (منو وإمتى وأي ملف).
// مستمسكات الزبون تطلع ويا كل أجهزته (نفس الزبون ما يعيد الرفع)، والفاتورة لجهازها بس.

var FileKindAr = map[string]string{"id_front": "الهوية/بطاقة السكن — الوجه", "id_back": "الهوية/بطاقة السكن — الظهر", "invoice": "الفاتورة"}

type DevFile struct {
	ID     string    `json:"id"`
	Kind   string    `json:"kind"`
	KindAr string    `json:"kindAr"`
	By     string    `json:"by"`
	At     time.Time `json:"at"`
}

// AddFile manager = مسؤول الـGPS (أي نوع، أي جهاز مو ملغي)؛ غيره = البايع على طلبه (المستمسكات بس).
// الفاتورة من بعد الفحص (ويا التفعيل أو التسليم).
func (s *Service) AddFile(ctx context.Context, by core.Actor, device, kind string, manager bool, name string, body io.Reader) (string, error) {
	if FileKindAr[kind] == "" {
		return "", uerr{Msg: "نوع الملف: وجه الهوية، ظهرها، أو الفاتورة"}
	}
	if kind == "invoice" && !manager {
		return "", uerr{Msg: "صورة الفاتورة يرفعها مسؤول الـGPS ويا التفعيل أو التسليم"}
	}
	if s.Files == nil {
		return "", errors.New("gps: ماكو خدمة ملفات")
	}
	act := ActRequest
	if manager {
		act = ActManage
	}
	var id string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var st, seller string
		err := tx.QueryRowContext(ctx, `SELECT status, sold_by FROM gps_devices WHERE id::text = $1 FOR UPDATE`, device).Scan(&st, &seller)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && !manager && seller != by.ID) {
			return httpx.NotFound{Msg: "الجهاز مو موجود"}
		}
		if err != nil {
			return err
		}
		if st == "cancelled" {
			return uerr{Msg: "الطلب ملغي"}
		}
		if kind == "invoice" && st == "new" {
			return uerr{Msg: "الفاتورة بعد الفحص — ويا التفعيل أو التسليم"}
		}
		purpose := "id_card"
		if kind == "invoice" {
			purpose = "invoice"
		}
		ref, err := s.Files.Save(ctx, tx, by, files.Upload{App: "gps", Purpose: purpose, Action: act, Name: name, Body: body, Kinds: files.ImagesPDFs})
		if err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO gps_files (device_id, kind, file_id, by_id) VALUES ($1, $2, $3, $4) RETURNING id`, device, kind, ref.ID, by.ID).Scan(&id); err != nil {
			return err
		}
		return record(ctx, tx, by, act, "gps_device", device, map[string]any{"file": FileKindAr[kind]}, "")
	})
	return id, err
}

// OpenFile مسؤول الـGPS أو المالك (المسار بـgps.manage) — يرجع رقم الملف بالخزن بعد ما يسجّل الفتح.
func (s *Service) OpenFile(ctx context.Context, by core.Actor, device, id string) (string, error) {
	var file string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var kind string
		err := tx.QueryRowContext(ctx, `SELECT f.file_id, f.kind FROM gps_files f JOIN gps_devices d ON d.id = f.device_id JOIN gps_devices me ON me.id::text = $1
			WHERE f.id::text = $2 AND (f.device_id = me.id OR (f.kind <> 'invoice' AND d.customer_id = me.customer_id))`, device, id).Scan(&file, &kind)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.NotFound{Msg: "الملف مو موجود"}
		}
		if err != nil {
			return err
		}
		// ١.٣ كل فتح ينسجل
		return record(ctx, tx, by, ActManage, "gps_device", device, map[string]any{"opened": FileKindAr[kind], "fileId": id}, "")
	})
	return file, err
}

// attachFiles يعبّي Files لكل جهاز: مستمسكات زبونه (من أي جهاز إله) وفاتورته هو. الأحدث أول.
func (s *Service) attachFiles(ctx context.Context, list []Device) error {
	if len(list) == 0 {
		return nil
	}
	ids, custs := make([]string, len(list)), make([]string, len(list))
	for i, d := range list {
		ids[i], custs[i] = d.ID, d.CustomerID
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT f.id, f.kind, f.device_id, d.customer_id, a.display_name, f.at
		FROM gps_files f JOIN gps_devices d ON d.id = f.device_id JOIN accounts a ON a.id = f.by_id
		WHERE f.device_id::text = ANY($1) OR (f.kind <> 'invoice' AND d.customer_id::text = ANY($2))
		ORDER BY f.at DESC`, pq.Array(ids), pq.Array(custs))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var f DevFile
		var dev, cust string
		if err := rows.Scan(&f.ID, &f.Kind, &dev, &cust, &f.By, &f.At); err != nil {
			return err
		}
		f.KindAr = FileKindAr[f.Kind]
		for i := range list {
			if list[i].ID == dev || (f.Kind != "invoice" && list[i].CustomerID == cust) {
				list[i].Files = append(list[i].Files, f)
			}
		}
	}
	return rows.Err()
}
