package notifications_test

import (
	"context"
	"testing"

	"alamani/internal/apps/notifications"
	"alamani/internal/apps/profile"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

func setup(t *testing.T) (*apptest.Env, *notifications.Service) {
	var svc *notifications.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		svc = notifications.NewService(e.DB)
		notifications.Mount(rt, svc)
		profile.Mount(rt, profile.New(e.DB, e.Eng))
	})
	return e, svc
}

func TestInboxFlow(t *testing.T) {
	e, _ := setup(t)
	ctx := context.Background()
	ali, aliTok := e.Staff("ali", "علي")
	_, saraTok := e.Staff("sara", "سارة")

	// التبليغ داخل معاملة: إذا المعاملة رجعت، التبليغ ما يطلع
	tx, _ := e.DB.BeginTx(ctx, nil)
	if err := notifications.Notify(ctx, tx, notifications.New{AccountID: ali, Category: "test", Title: "ما لازم يطلع"}); err != nil {
		t.Fatal(err)
	}
	tx.Rollback()
	if l := e.Must(aliTok, 200, "GET", "/api/v1/me/notifications", nil); l["unread"].(float64) != 0 {
		t.Errorf("تبليغ من معاملة راجعة طلع: %v", l)
	}

	// تبليغين، واحد مكرر بنفس المفتاح = ينحسب مرة
	for i := 0; i < 2; i++ {
		if err := notifications.Notify(ctx, e.DB, notifications.New{AccountID: ali, Category: "workflow", Title: "عندك طلب للموافقة", Link: "/tasks/1", EventKey: "task:1"}); err != nil {
			t.Fatal(err)
		}
	}
	notifications.Notify(ctx, e.DB, notifications.New{AccountID: ali, Category: "system", Title: "مرحبا", High: true})
	out := e.Must(aliTok, 200, "GET", "/api/v1/me/notifications", nil)
	if out["unread"].(float64) != 2 || len(out["list"].([]any)) != 2 {
		t.Fatalf("صندوق علي: %v", out)
	}
	first := out["list"].([]any)[0].(map[string]any)["id"].(string)

	// سارة ما تشوف تبليغات علي ولا تگدر تأشرها
	if o := e.Must(saraTok, 200, "GET", "/api/v1/me/notifications", nil); len(o["list"].([]any)) != 0 {
		t.Errorf("سارة تشوف تبليغات غيرها: %v", o)
	}
	e.Expect(saraTok, 404, "POST", "/api/v1/me/notifications/"+first+"/read", nil, "سارة تأشر تبليغ علي")
	e.Expect(saraTok, 404, "POST", "/api/v1/me/notifications/not-a-uuid/read", nil, "رقم غلط")

	// علي يقرا واحد، وبعدين الكل
	e.Must(aliTok, 200, "POST", "/api/v1/me/notifications/"+first+"/read", nil)
	e.Must(aliTok, 200, "POST", "/api/v1/me/notifications/"+first+"/read", nil) // مرتين = عادي
	if o := e.Must(aliTok, 200, "GET", "/api/v1/me/notifications?unread=1", nil); o["unread"].(float64) != 1 || len(o["list"].([]any)) != 1 {
		t.Errorf("بعد قراءة واحد: %v", o)
	}
	if o := e.Must(aliTok, 200, "POST", "/api/v1/me/notifications/read-all", nil); o["marked"].(float64) != 1 {
		t.Errorf("قراءة الكل: %v", o)
	}
	e.Expect("", 401, "GET", "/api/v1/me/notifications", nil, "بلا دخول")

	// «إشعاراتي» بالقائمة الدائرية
	if !hasMenu(e, aliTok, "notifications") {
		t.Error("«إشعاراتي» ما طلعت بالقائمة الدائرية")
	}
}

func hasMenu(e *apptest.Env, tok, key string) bool {
	for _, m := range e.Must(tok, 200, "GET", "/api/v1/me/menu", nil)["list"].([]any) {
		if m.(map[string]any)["key"] == key {
			return true
		}
	}
	return false
}

func TestDBGuards(t *testing.T) {
	e, _ := setup(t)
	ctx := context.Background()
	ali, _ := e.Staff("ali", "علي")
	if err := notifications.Notify(ctx, e.DB, notifications.New{AccountID: ali, Category: "x", Title: "ب"}); err == nil {
		t.Error("عنوان حرف واحد عبر")
	}
	if err := notifications.Notify(ctx, e.DB, notifications.New{AccountID: ali, Category: "test", Title: "رابط غلط", Link: "http://x"}); err == nil {
		t.Error("رابط برّا النظام عبر")
	}
	notifications.Notify(ctx, e.DB, notifications.New{AccountID: ali, Category: "test", Title: "تبليغ"})
	var id string
	e.DB.QueryRow(`SELECT id FROM notifications WHERE account_id = $1`, ali).Scan(&id)
	for why, q := range map[string]string{
		"حذف":           `DELETE FROM notifications WHERE id = $1`,
		"تعديل العنوان": `UPDATE notifications SET title = 'غيره' WHERE id = $1`,
	} {
		if _, err := e.DB.Exec(q, id); err == nil {
			t.Errorf("القاعدة قبلت %s", why)
		}
	}
	e.DB.Exec(`UPDATE notifications SET read_at = now() WHERE id = $1`, id)
	if _, err := e.DB.Exec(`UPDATE notifications SET read_at = NULL WHERE id = $1`, id); err == nil {
		t.Error("المقروء رجع غير مقروء")
	}
}
