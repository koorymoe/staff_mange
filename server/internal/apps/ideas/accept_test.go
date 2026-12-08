package ideas_test

import (
	"strings"
	"testing"

	"alamani/internal/apps/ideas"
	"alamani/internal/apps/notifications"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// قبول النظام 12-08 (الناس): عنوان تبليغ الفكرة چان ينقص بنص الكلمة («ردّ خلال 4…») فتروح المهلة (IDEAS ٢.١).
// المهلة تجي قبل نص الفكرة، فالقص يصير بنص الفكرة بس.
func TestAccept_People_IdeaNotificationKeepsDeadline(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		notifications.Mount(rt, notifications.NewService(e.DB))
		ideas.Mount(rt, ideas.New(e.DB, e.Eng))
	})
	_, tok := e.Staff("long.name", "عبد الرحمن عبد الستار عبد الكريم العبيدي")
	e.Must(tok, 201, "POST", "/api/v1/me/ideas", map[string]any{"text": strings.Repeat("نجهّز عدّة كل حجز من الليلة اللي قبله ", 3)})
	var title string
	e.DB.QueryRow(`SELECT n.title FROM notifications n JOIN accounts a ON a.id = n.account_id WHERE a.is_owner AND n.category = 'idea'`).Scan(&title)
	if !strings.Contains(title, "ردّ خلال 48 ساعة") {
		t.Errorf("المهلة ضاعت من عنوان التبليغ: %q", title)
	}
}
