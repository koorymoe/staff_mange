package bookings

// المرحلة ب (قواعد الحجوزات ٤–٥): مراحل الميدان، الصور، تقرير العمل، «منجز»، الورق، إعادة الفتح.

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lib/pq"

	"alamani/internal/apps/files"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

// Stages (٤.١) بالترتيب.
var Stages = []string{"received", "materials", "departed", "arrived", "started", "finished"}

var StageAr = map[string]string{"received": "استلام", "materials": "المواد", "departed": "انطلاق", "arrived": "وصول", "started": "بدء", "finished": "إنجاز"}
var OriginAr = map[string]string{"company": "من الشركة", "previous": "من حجز سابق", "outside": "من خارج"}

// OtherAccount (مراجعة الهجوم C31): حركة طابور الجهاز تجي باسم صاحبها (?as=رقم حسابه). إذا الجلسة هسه لحساب ثاني
// (طلع ودخل غيره بتبويب ثاني) ما تنكتب باسم الغلط ولا تنرفض رفض نهائي — 412 والحركة تبقى لصاحبها.
func OtherAccount(as string, by core.Actor) bool { return as != "" && as != by.ID }

const OtherAccountMsg = "الجلسة هسه لحساب ثاني — الحركة تبقى بالجهاز لصاحبها"

// lead (٨.٢) يقفل الحجز ويتأكد إن اللي ينادي هو الليدر الفعال. غيره = «مو موجود».
// المرحّل للمشاريع ما ينشغل من هنا (مراجعة الهجوم C5).
func lead(ctx context.Context, tx *sql.Tx, id, account string) (status, code string, round int, err error) {
	var holder string
	err = tx.QueryRowContext(ctx, `SELECT b.status, b.code, b.round, b.holder FROM bookings b
		JOIN booking_crew c ON c.booking_id = b.id AND c.role = 'leader' AND c.removed_at IS NULL AND c.account_id::text = $2
		WHERE b.id::text = $1 FOR UPDATE OF b`, id, account).Scan(&status, &code, &round, &holder)
	if errors.Is(err, sql.ErrNoRows) {
		err = httpx.NotFound{Msg: "الحجز مو موجود أو مو أنت ليدره"}
	}
	if err == nil && holder == "projects" {
		err = toProjectsErr
	}
	return
}

// nextStage المرحلة الجاية بالجولة. بعد إعادة الفتح (جولة > 1) الشغل بادي، فالباقي «إنجاز» بس.
func nextStage(ctx context.Context, tx *sql.Tx, id string, round int) (string, *time.Time, error) {
	var last sql.NullString
	var at sql.NullTime
	err := tx.QueryRowContext(ctx, `SELECT stage, at FROM booking_stages WHERE booking_id::text = $1 AND round = $2 ORDER BY id DESC LIMIT 1`, id, round).Scan(&last, &at)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", nil, err
	}
	var prev *time.Time
	if at.Valid {
		prev = &at.Time
	}
	if round > 1 {
		if last.Valid {
			return "", prev, nil
		}
		return "finished", prev, nil
	}
	if !last.Valid {
		return Stages[0], nil, nil
	}
	for i, st := range Stages {
		if st == last.String && i+1 < len(Stages) {
			return Stages[i+1], prev, nil
		}
	}
	return "", prev, nil
}

// meters المسافة بين نقطتين (هافرساين).
func meters(lat1, lng1, lat2, lng2 float64) int {
	const r = 6371000.0
	rad := math.Pi / 180
	dlat, dlng := (lat2-lat1)*rad, (lng2-lng1)*rad
	a := math.Sin(dlat/2)*math.Sin(dlat/2) + math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dlng/2)*math.Sin(dlng/2)
	return int(math.Round(2 * r * math.Asin(math.Sqrt(a))))
}

// MaxAccuracy أكبر دقة GPS تنخزن (متر) — فوگها قراءة خربانة ما إلها معنى.
const MaxAccuracy = 100000

type StageIn struct {
	Stage    string   `json:"stage"`
	At       string   `json:"at"` // RFC3339 من الجهاز (٤.٣ بلا نت يرتفع بعدين بوقته)
	Lat      *float64 `json:"lat"`
	Lng      *float64 `json:"lng"`
	Accuracy *float64 `json:"accuracy"` // أمتار — الجهاز يرجعها بكسور
	Origin   string   `json:"origin"`   // للانطلاق
}

// Stage (٤) الليدر يضغط المرحلة الجاية — تنسجل للفريق كله. «بدء» يحوّل «بالشغل»، و«إنجاز» يحتاج التقرير والصور ويحوّل «منجز».
// نفس الضغطة مرتين (الجهاز يعيد الرفع) = تمام بلا تكرار.
func (s *Service) Stage(ctx context.Context, by core.Actor, id string, in StageIn) error {
	at, err := time.Parse(time.RFC3339, in.At)
	if err != nil {
		return uerr{Msg: "وقت الضغطة لازم بصيغة RFC3339"}
	}
	if StageAr[in.Stage] == "" {
		return uerr{Msg: "مرحلة مو معروفة"}
	}
	if (in.Lat == nil) != (in.Lng == nil) {
		return uerr{Msg: "الموقع ناقص"}
	}
	// مراجعة الهجوم L34: موقع أو دقة برّا الحدود (جهاز خربان) تنشال والضغطة تنسجل — الموقع اختياري، وچان يطلع 500
	if in.Lat != nil && (math.IsNaN(*in.Lat) || math.IsNaN(*in.Lng) || *in.Lat < -90 || *in.Lat > 90 || *in.Lng < -180 || *in.Lng > 180) {
		in.Lat, in.Lng = nil, nil
	}
	// والدقة: سالبة أو أكبر من MaxAccuracy (أو ما تنخزن بالعمود — چانت 400 فالطابور يشيل الضغطة) تنشال
	var acc *int
	if in.Accuracy != nil && in.Lat != nil && *in.Accuracy >= 0 && *in.Accuracy <= MaxAccuracy {
		v := int(math.Round(*in.Accuracy))
		acc = &v
	}
	if in.Stage == "departed" && OriginAr[in.Origin] == "" {
		return uerr{Msg: "منين انطلقتوا؟ من الشركة، من حجز سابق، أو من خارج"}
	}
	if in.Stage != "departed" {
		in.Origin = ""
	}
	if at.After(s.now().Add(5 * time.Minute)) {
		return uerr{Msg: "وقت الضغطة بالمستقبل — ساعة الجهاز غلط"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		st, _, round, err := lead(ctx, tx, id, by.ID)
		if err != nil {
			return err
		}
		// إعادة رفع نفس الضغطة (بلا نت) = تمام
		var dupAt sql.NullTime
		if err := tx.QueryRowContext(ctx, `SELECT at FROM booking_stages WHERE booking_id::text = $1 AND round = $2 AND stage = $3`, id, round, in.Stage).Scan(&dupAt); err == nil {
			if dupAt.Time.Equal(at) {
				return nil
			}
			return uerr{Msg: "«" + StageAr[in.Stage] + "» انسجلت قبل"}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if st != "confirmed" && st != "in_progress" {
			return uerr{Msg: "الحجز " + StatusAr[st] + " — المراحل للمثبّت أو بالشغل"}
		}
		next, prev, err := nextStage(ctx, tx, id, round)
		if err != nil {
			return err
		}
		if next == "" {
			return uerr{Msg: "المراحل خلصت"}
		}
		if in.Stage != next {
			return uerr{Msg: "المرحلة الجاية «" + StageAr[next] + "» — بالترتيب"} // ٤.١
		}
		if prev != nil && at.Before(*prev) {
			return uerr{Msg: "وقت الضغطة قبل المرحلة اللي قبلها"}
		}
		var created time.Time
		var blat, blng sql.NullFloat64
		if err := tx.QueryRowContext(ctx, `SELECT created_at, lat, lng FROM bookings WHERE id::text = $1`, id).Scan(&created, &blat, &blng); err != nil {
			return err
		}
		if at.Before(created) {
			return uerr{Msg: "وقت الضغطة قبل تسجيل الحجز"}
		}
		var dist any
		if in.Lat != nil && blat.Valid {
			dist = meters(*in.Lat, *in.Lng, blat.Float64, blng.Float64)
		}
		crew, err := crewOf(ctx, tx, id)
		if err != nil {
			return err
		}
		if in.Stage == "departed" && s.ToolsCheck != nil {
			missing, err := s.ToolsCheck(ctx, tx, crew, clock.Day(at))
			if err != nil {
				return err
			}
			if len(missing) > 0 {
				return uerr{Msg: "قبل «انطلاق» لازم جرد العدة اليوم: " + strings.Join(missing, "، ")} // المخزن ١.٢
			}
		}
		if in.Stage == "finished" {
			if err := readyToFinish(ctx, tx, id, round); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO booking_stages (booking_id, round, stage, at, lat, lng, accuracy_m, distance_m, origin, crew, by_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`, id, round, in.Stage, at, in.Lat, in.Lng, acc, dist, nz(in.Origin), pq.Array(crew), by.ID); err != nil {
			return err
		}
		// مراجعة 12-04 (الحضور ٢.٥): أول شغلة ميدانية باليوم = حضور الكادر (المكرر ما يأثر)
		if s.Presence != nil {
			for _, a := range crew {
				if err := s.Presence.MarkFieldAt(ctx, tx, a, "booking:"+id, at); err != nil {
					return err
				}
			}
		}
		data := map[string]any{"stage": in.Stage, "at": at, "distance": dist, "origin": in.Origin, "crew": len(crew)}
		to := ""
		switch in.Stage {
		case "started":
			to = "in_progress"
			if _, err := tx.ExecContext(ctx, `UPDATE bookings SET status = 'in_progress', updated_at = now() WHERE id::text = $1`, id); err != nil {
				return err
			}
		case "finished":
			to = "done"
			if _, err := tx.ExecContext(ctx, `UPDATE bookings SET status = 'done', done_at = $2, updated_at = now() WHERE id::text = $1`, id, at); err != nil {
				return err
			}
		}
		from := ""
		if to != "" {
			from = st
		}
		if err := event(ctx, tx, id, "stage", from, to, data, "", by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActField, id, data, "")
	})
}

// minPhotos (٥.١ + الخدمات ٢.٤) أكبر «أقل عدد صور» بين خدمات الحجز.
func minPhotos(ctx context.Context, tx *sql.Tx, id string) (int, error) {
	var n int
	err := tx.QueryRowContext(ctx, `SELECT COALESCE(max(s.min_photos), 0) FROM booking_lines l JOIN services s ON s.id = l.service_id
		WHERE l.booking_id::text = $1 AND l.removed_at IS NULL`, id).Scan(&n)
	return n, err
}

// readyToFinish (٥.١) تقرير العمل بالجولة + أقل عدد صور بالجولة.
func readyToFinish(ctx context.Context, tx *sql.Tx, id string, round int) error {
	var report bool
	var photos int
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM booking_reports WHERE booking_id::text = $1 AND round = $2),
		(SELECT count(*) FROM booking_photos WHERE booking_id::text = $1 AND round = $2)`, id, round).Scan(&report, &photos); err != nil {
		return err
	}
	need, err := minPhotos(ctx, tx, id)
	if err != nil {
		return err
	}
	var missing []string
	if photos < need {
		missing = append(missing, "صور «بعد الشغل» ("+strconv.Itoa(photos)+" من "+strconv.Itoa(need)+")")
	}
	if !report {
		missing = append(missing, "تقرير العمل")
	}
	if len(missing) > 0 {
		return uerr{Msg: "قبل «إنجاز» ناقص: " + strings.Join(missing, " و")}
	}
	return nil
}

// Photo (٥.١) الليدر يرفع صورة «بعد الشغل» (ويا وقت التصوير من الجهاز). بعد «بدء» وقبل «منجز».
func (s *Service) Photo(ctx context.Context, by core.Actor, id, name, takenAt string, body io.Reader) (string, error) {
	t, err := time.Parse(time.RFC3339, takenAt)
	if err != nil {
		return "", uerr{Msg: "وقت التصوير لازم بصيغة RFC3339"}
	}
	if t.After(s.now().Add(5 * time.Minute)) {
		return "", uerr{Msg: "وقت التصوير بالمستقبل — ساعة الجهاز غلط"}
	}
	var fid string
	err = s.tx(ctx, func(tx *sql.Tx) error {
		st, _, round, err := lead(ctx, tx, id, by.ID)
		if err != nil {
			return err
		}
		if st != "in_progress" {
			return uerr{Msg: "الصور بعد «بدء» وقبل «إنجاز»"}
		}
		// مراجعة الهجوم L38: صورة «بعد الشغل» ما تسبق بداية الجولة — «بدء» (وقت الجهاز نفسه)، وبعد إعادة الفتح وقتها (ساعة السيرفر، بسماحية 5 دقايق)
		var since time.Time
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(
			(SELECT at FROM booking_stages WHERE booking_id::text = $1 AND round = $2 AND stage = 'started'),
			(SELECT max(at) - interval '5 minutes' FROM booking_events WHERE booking_id::text = $1 AND kind = 'status' AND to_status = 'in_progress'),
			(SELECT created_at FROM bookings WHERE id::text = $1))`, id, round).Scan(&since); err != nil {
			return err
		}
		if t.Before(since) {
			return uerr{Msg: "وقت التصوير قبل بداية الشغل — ساعة الجهاز غلط"}
		}
		ref, err := s.Files.Save(ctx, tx, by, files.Upload{App: "bookings", Purpose: "after_photo", Action: ActField, Name: name, Body: body, Kinds: files.Images})
		if err != nil {
			return err
		}
		fid = ref.ID
		if _, err := tx.ExecContext(ctx, `INSERT INTO booking_photos (booking_id, round, file_id, taken_at, by_id) VALUES ($1, $2, $3, $4, $5)`, id, round, ref.ID, t, by.ID); err != nil {
			return err
		}
		return event(ctx, tx, id, "photo", "", "", map[string]any{"file": ref.ID}, "", by.ID)
	})
	return fid, err
}

type ReportIn struct {
	Outcome          string `json:"outcome"` // complete · stopped
	StopReason       string `json:"stopReason"`
	Problems         string `json:"problems"`
	ExtraRequests    string `json:"extraRequests"`
	SiteCleaned      bool   `json:"siteCleaned"`
	CustomerInformed bool   `json:"customerInformed"`
}

// Report (٥.١) تقرير العمل — يتعاد قبل «إنجاز» (الأخير بالجولة هو المعتمد، والقديم يبقى).
func (s *Service) Report(ctx context.Context, by core.Actor, id string, in ReportIn) error {
	in.StopReason, in.Problems, in.ExtraRequests = strings.TrimSpace(in.StopReason), strings.TrimSpace(in.Problems), strings.TrimSpace(in.ExtraRequests)
	switch in.Outcome {
	case "complete":
		in.StopReason = ""
	case "stopped":
		if utf8.RuneCountInString(in.StopReason) < 3 {
			return uerr{Msg: "اكتب سبب التوقف"}
		}
	default:
		return uerr{Msg: "الشغل مكتمل لو متوقف؟"}
	}
	if utf8.RuneCountInString(in.Problems) > 2000 || utf8.RuneCountInString(in.ExtraRequests) > 2000 {
		return uerr{Msg: "التقرير طويل"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		st, _, round, err := lead(ctx, tx, id, by.ID)
		if err != nil {
			return err
		}
		if st != "in_progress" {
			return uerr{Msg: "التقرير بعد «بدء» وقبل «إنجاز»"}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO booking_reports (booking_id, round, outcome, stop_reason, problems, extra_requests, site_cleaned, customer_informed, by_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`, id, round, in.Outcome, nz(in.StopReason), nz(in.Problems), nz(in.ExtraRequests), in.SiteCleaned, in.CustomerInformed, by.ID); err != nil {
			return err
		}
		if err := event(ctx, tx, id, "report", "", "", map[string]any{"outcome": in.Outcome}, in.StopReason, by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActField, id, in, "")
	})
}

// Paperwork (٥.٢) الورق كامل برقم الفاتورة ← «مسكّر». لحد تطبيق الأموال، عضو الحجوزات يأكده.
func (s *Service) Paperwork(ctx context.Context, by core.Actor, id, invoice string) error {
	invoice = strings.TrimSpace(invoice)
	if l := utf8.RuneCountInString(invoice); l < 1 || l > 60 {
		return uerr{Msg: "اكتب رقم الفاتورة"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		st, _, _, _, err := lockBooking(ctx, tx, id)
		if err != nil {
			return err
		}
		if st != "done" {
			return uerr{Msg: "الورق للحجز المنجز"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE bookings SET status = 'closed', invoice_no = $2, closed_by = $3, updated_at = now() WHERE id::text = $1`, id, invoice, by.ID); err != nil {
			return err
		}
		if err := event(ctx, tx, id, "status", "done", "closed", map[string]any{"invoice": invoice}, "", by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActManage, id, map[string]any{"status": "closed", "invoice": invoice}, "")
	})
}

// CloseFromAudit (٥.٢ «لحد تطبيق الأموال» — مراجعة الهجوم C43) اعتماد الأموال = الورق كامل: المنجز يتسكّر بنفس معاملة الاعتماد،
// فيطلع من «الورق الناقص» ومن فحص «منجز بلا فاتورة». برقم فاتورة ← بالرقم. الآجل والمجاني (الأموال ١.٢ يتعتمدون بلا رقم)
// ← مسكّر «بالحسابات» (resolution = finance) بلا رقم مزيّف. المسكّر قبل يبقى مثل ما هو.
func CloseFromAudit(ctx context.Context, tx *sql.Tx, id, invoice, by string) error {
	invoice = strings.TrimSpace(invoice)
	st, _, _, _, err := lockBooking(ctx, tx, id)
	if err != nil || st != "done" {
		return err
	}
	data := map[string]any{"by": "finance"}
	if invoice != "" {
		data["invoice"] = invoice
		_, err = tx.ExecContext(ctx, `UPDATE bookings SET status = 'closed', invoice_no = $2, closed_by = $3, updated_at = now() WHERE id::text = $1`, id, invoice, by)
	} else {
		data["resolution"] = "finance"
		_, err = tx.ExecContext(ctx, `UPDATE bookings SET status = 'closed', resolution = 'finance', closed_by = $2, updated_at = now() WHERE id::text = $1`, id, by)
	}
	if err != nil {
		return err
	}
	return event(ctx, tx, id, "status", "done", "closed", data, "", by)
}

// Reopen (٥.٤) التدقيق يرجّع المنجز/المسكّر «بالشغل» بجولة جديدة: تقرير وصور و«إنجاز» من جديد. الورق ينشال.
func (s *Service) Reopen(ctx context.Context, by core.Actor, id, reason string) error {
	reason, err := reasonOK(reason)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		st, code, _, _, err := lockBooking(ctx, tx, id)
		if err != nil {
			return err
		}
		if st != "done" && st != "closed" {
			return uerr{Msg: "إعادة الفتح للمنجز أو المسكّر"}
		}
		if st == "closed" { // مراجعة 12-04: المسكّر بالتلفون (بلا شغل ولا موعد) ما ينفتح «بالشغل»
			// جولة ٤ (C43): المسكّر بالحسابات (آجل/مجاني بلا رقم) ينفتح مثل المسكّر بالفاتورة — الاعتماد القديم يصير «جولة قديمة» بالأموال
			var phone bool
			if err := tx.QueryRowContext(ctx, `SELECT resolution IS NOT DISTINCT FROM 'phone' FROM bookings WHERE id::text = $1`, id).Scan(&phone); err != nil {
				return err
			}
			if phone {
				return uerr{Msg: "الحجز تسكّر بالتلفون (ما انشغل) — ما ينعاد فتحه بالشغل؛ سجّل حجز جديد"}
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE bookings SET status = 'in_progress', round = round + 1, done_at = NULL, invoice_no = NULL, resolution = NULL, closed_by = NULL, updated_at = now() WHERE id::text = $1`, id); err != nil {
			return err
		}
		if err := event(ctx, tx, id, "status", st, "in_progress", map[string]any{"reopen": true}, reason, by.ID); err != nil {
			return err
		}
		people, err := crewOf(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := notify(ctx, tx, people, id, "انفتح حجز "+code+" من جديد: "+reason, "", true); err != nil {
			return err
		}
		return record(ctx, tx, by, ActReopen, id, map[string]any{"status": "in_progress", "from": st}, reason)
	})
}

type LocationIn struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

// SetLocation موقع الزبون على الخريطة (للبعد بالمراحل ٤.٢).
func (s *Service) SetLocation(ctx context.Context, by core.Actor, id string, in LocationIn) error {
	if in.Lat < 29 || in.Lat > 38 || in.Lng < 38 || in.Lng > 49 {
		return uerr{Msg: "الموقع لازم داخل العراق"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		st, _, _, _, err := lockBooking(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := editable(st); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE bookings SET lat = $2, lng = $3, updated_at = now() WHERE id::text = $1`, id, in.Lat, in.Lng); err != nil {
			return err
		}
		if err := event(ctx, tx, id, "location", "", "", in, "", by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, ActManage, id, in, "")
	})
}

// ═══ القراءة للفني والتفاصيل ═══

// LateUploadAfter (مراجعة الهجوم L38) فرق وقت الجهاز عن وصوله للسيرفر أكثر من هذا = «رفع متأخر» يبين للمكتب والمحاسب.
// بلا نت مسموح (٤.٣) — بس لازم يبين، حتى الوقت المرجوع لورا ما يمر بلا أثر.
const LateUploadAfter = 30 * time.Minute

type StageRow struct {
	Round      int       `json:"round"`
	Stage      string    `json:"stage"`
	At         time.Time `json:"at"`
	ReceivedAt time.Time `json:"receivedAt"` // وصولها للسيرفر
	LateUpload bool      `json:"lateUpload"`
	Distance   *int      `json:"distance"`
	Origin     *string   `json:"origin"`
	By         string    `json:"by"`
}

type Photo struct {
	ID         string    `json:"id"` // رقم الملف
	Round      int       `json:"round"`
	TakenAt    time.Time `json:"takenAt"`
	ReceivedAt time.Time `json:"receivedAt"`
	LateUpload bool      `json:"lateUpload"`
}

func lateUpload(at, received time.Time) bool { return received.Sub(at) > LateUploadAfter }

type Report struct {
	Round            int       `json:"round"`
	Outcome          string    `json:"outcome"`
	StopReason       *string   `json:"stopReason"`
	Problems         *string   `json:"problems"`
	ExtraRequests    *string   `json:"extraRequests"`
	SiteCleaned      bool      `json:"siteCleaned"`
	CustomerInformed bool      `json:"customerInformed"`
	By               string    `json:"by"`
	At               time.Time `json:"at"`
}

type Field struct {
	Round     int        `json:"round"`
	Next      string     `json:"next"` // المرحلة الجاية (فاضي = خلصت)
	MinPhotos int        `json:"minPhotos"`
	Stages    []StageRow `json:"stages"`
	Photos    []Photo    `json:"photos"`
	Report    *Report    `json:"report"` // آخر تقرير بالجولة
	Timeline  Timeline   `json:"timeline"`
}

// Timeline (٤.٥) التأخيرات من مراحل الجولة الحالية — عرض بس بلا غرامة؛ اللي ما ينطبق (مرحلة ناقصة أو بلا موعد) = nil مو صفر.
type Timeline struct {
	ArriveLateMin *int `json:"arriveLateMin"` // الوصول − بداية الموعد (سالب = قبل الموعد)
	TravelMin     *int `json:"travelMin"`     // الانطلاق ← الوصول
	WorkMin       *int `json:"workMin"`       // البدء ← الإنجاز
	OverrunMin    *int `json:"overrunMin"`    // الشغل − المدة المخططة
	TotalMin      *int `json:"totalMin"`      // الاستلام ← الإنجاز
}

func timeline(stages []StageRow, round int, appointment *time.Time, startMin, durMin *int) Timeline {
	at := map[string]time.Time{}
	for _, st := range stages {
		if st.Round == round {
			if _, ok := at[st.Stage]; !ok {
				at[st.Stage] = st.At
			}
		}
	}
	span := func(a, b string) *int {
		x, ok1 := at[a]
		y, ok2 := at[b]
		if !ok1 || !ok2 {
			return nil
		}
		m := int(y.Sub(x).Round(time.Minute) / time.Minute)
		return &m
	}
	var t Timeline
	t.TravelMin = span("departed", "arrived")
	t.WorkMin = span("started", "finished")
	t.TotalMin = span("received", "finished")
	if a, ok := at["arrived"]; ok && appointment != nil && startMin != nil {
		y, mo, d := appointment.Date()
		start := time.Date(y, mo, d, 0, 0, 0, 0, clock.Baghdad).Add(time.Duration(*startMin) * time.Minute)
		m := int(a.Sub(start).Round(time.Minute) / time.Minute)
		t.ArriveLateMin = &m
	}
	if t.WorkMin != nil && durMin != nil {
		m := *t.WorkMin - *durMin
		t.OverrunMin = &m
	}
	return t
}

// FieldOf: نفس عرض الميدان لتطبيقات ثانية (المحاسب بالتدقيق — FINANCE ١.٤) بلا ما تحمل Service.
func FieldOf(ctx context.Context, db *sql.DB, id string) (Field, error) {
	return (&Service{DB: db}).field(ctx, id)
}

// PhotoIn: الصورة من صور هالحجز؟ (غيرها = 404)
func PhotoIn(ctx context.Context, db *sql.DB, booking, file string) error {
	return (&Service{DB: db}).PhotoOf(ctx, booking, file)
}

func (s *Service) field(ctx context.Context, id string) (Field, error) {
	f := Field{Stages: []StageRow{}, Photos: []Photo{}}
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return f, err
	}
	defer tx.Rollback()
	var appt *time.Time
	var startMin, durMin *int
	if err := tx.QueryRowContext(ctx, `SELECT round, appointment, start_min, duration_minutes FROM bookings WHERE id::text = $1`, id).Scan(&f.Round, &appt, &startMin, &durMin); err != nil {
		return f, err
	}
	if f.Next, _, err = nextStage(ctx, tx, id, f.Round); err != nil {
		return f, err
	}
	if f.MinPhotos, err = minPhotos(ctx, tx, id); err != nil {
		return f, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT s.round, s.stage, s.at, s.received_at, s.distance_m, s.origin, a.display_name FROM booking_stages s JOIN accounts a ON a.id = s.by_id
		WHERE s.booking_id::text = $1 ORDER BY s.id`, id)
	if err != nil {
		return f, err
	}
	for rows.Next() {
		var r StageRow
		if err := rows.Scan(&r.Round, &r.Stage, &r.At, &r.ReceivedAt, &r.Distance, &r.Origin, &r.By); err != nil {
			rows.Close()
			return f, err
		}
		r.LateUpload = lateUpload(r.At, r.ReceivedAt)
		f.Stages = append(f.Stages, r)
	}
	rows.Close()
	rows, err = tx.QueryContext(ctx, `SELECT file_id, round, taken_at, at FROM booking_photos WHERE booking_id::text = $1 ORDER BY id`, id)
	if err != nil {
		return f, err
	}
	for rows.Next() {
		var p Photo
		if err := rows.Scan(&p.ID, &p.Round, &p.TakenAt, &p.ReceivedAt); err != nil {
			rows.Close()
			return f, err
		}
		p.LateUpload = lateUpload(p.TakenAt, p.ReceivedAt)
		f.Photos = append(f.Photos, p)
	}
	rows.Close()
	f.Timeline = timeline(f.Stages, f.Round, appt, startMin, durMin)
	var r Report
	err = tx.QueryRowContext(ctx, `SELECT r.round, r.outcome, r.stop_reason, r.problems, r.extra_requests, r.site_cleaned, r.customer_informed, a.display_name, r.at
		FROM booking_reports r JOIN accounts a ON a.id = r.by_id WHERE r.booking_id::text = $1 AND r.round = $2 ORDER BY r.id DESC LIMIT 1`, id, f.Round).
		Scan(&r.Round, &r.Outcome, &r.StopReason, &r.Problems, &r.ExtraRequests, &r.SiteCleaned, &r.CustomerInformed, &r.By, &r.At)
	if err == nil {
		f.Report = &r
	} else if !errors.Is(err, sql.ErrNoRows) {
		return f, err
	}
	return f, nil
}

// Mine (٨.٢) حجوزات الفني: اللي هو بكادرها — المثبّتة وبالشغل، والمنجزة آخر 7 أيام.
func (s *Service) Mine(ctx context.Context, account string) ([]Booking, error) {
	rows, err := s.DB.QueryContext(ctx, listSQL+`WHERE EXISTS (SELECT 1 FROM booking_crew c WHERE c.booking_id = b.id AND c.removed_at IS NULL AND c.account_id::text = $1)
		AND b.holder <> 'projects' AND (b.status IN ('confirmed','in_progress') OR (b.status IN ('done','closed') AND b.done_at > now() - interval '7 days'))
		ORDER BY b.appointment, b.shift DESC, b.code`, account)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Booking{}
	for rows.Next() {
		b, err := scanBooking(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// MineOne تفاصيل حجز للفني — بس إذا هو بكادره (غيره = «مو موجود»).
func (s *Service) MineOne(ctx context.Context, account, id string) (Booking, error) {
	var in bool
	// المرحّل للمشاريع طلع من حجوزات الكادر — نفس شرط Mine (مراجعة الهجوم C5)
	if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM booking_crew c JOIN bookings b ON b.id = c.booking_id
		WHERE c.booking_id::text = $1 AND c.account_id::text = $2 AND c.removed_at IS NULL AND b.holder <> 'projects')`, id, account).Scan(&in); err != nil {
		return Booking{}, err
	}
	if !in {
		return Booking{}, httpx.NotFound{Msg: "الحجز مو موجود"}
	}
	b, err := s.Get(ctx, id)
	b.Returns = nil // الرجعات للمكتب
	return b, err
}

// PhotoOf يتأكد إن الملف صورة لهالحجز (حتى ما ينفتح ملف حجز ثاني من مسار هذا).
func (s *Service) PhotoOf(ctx context.Context, booking, file string) error {
	var ok bool
	if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM booking_photos WHERE booking_id::text = $1 AND file_id::text = $2)`, booking, file).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return httpx.NotFound{Msg: "الصورة مو موجودة"}
	}
	return nil
}
