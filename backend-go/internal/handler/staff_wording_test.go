package handler

import (
	"errors"
	"strings"
	"testing"

	"staffmange-api/internal/service"
)

// (ع 12-19) «اكو كلمات بالغلط تظهر للموظفين العاديين مثل ارفع سقف ماتركس او كمال…
// ميصير يطلعن بالواجهات»: أي رسالة توصل لموظف عادي ما بيها كلام إدارة الخادم.
var adminWords = []string{"السقف", "سقف", "$", "دولار", "الصرف", "مفتاح", "الخادم", "السيرفر",
	"هايكو", "Gemini", "Anthropic", "Claude", "ElevenLabs", "إعدادات", ".env", "المجاني"}

func TestStaffMessagesHideAdminWording(t *testing.T) {
	msgs := map[string]string{
		"ماتركس خلص حده":          chatFailMsg(service.ErrAIBudget, false),
		"ماتركس خلص حده (مغلّف)":  chatFailMsg(errors.Join(errors.New("x"), service.ErrAIBudget), false),
		"ماتركس مطفي":             chatOffMsg(false),
		"خطأ عام":                 chatFailMsg(errors.New("POST https://api.anthropic.com: 401"), false),
		"مسودة الفويس":            voiceDraftUserMsg(errors.New("لا يوجد مفتاح هايكو")),
		"مسودة الفويس (المزوّد)":  voiceDraftUserMsg(errors.New("Gemini: quota exceeded")),
		"المساعد مطفي":            service.ErrAssistantNotConfigured.Error(),
		"المساعد خلص حده":         service.ErrAssistantDailyCapReached.Error(),
		"مسودة المعادلة":          service.ErrFormulaDraftFailed.Error(),
		"حد الوكيل (err.Error())": service.ErrAIBudget.Error(),
		"حد ماتركس للموظف":        service.AIBudgetTextFor(false),
	}
	for name, m := range msgs {
		for _, w := range adminWords {
			if strings.Contains(m, w) {
				t.Errorf("%s: الرسالة %q بيها %q — هذا كلام إدارة ما لازم يشوفه الموظف", name, m, w)
			}
		}
	}
	// الرسالة الي يگدر الموظف يسوي بيها شي تبقى كما هي
	if got := voiceDraftUserMsg(errors.New("ما انسمع كلام بالفويس — سجّل مرة ثانية")); !strings.HasPrefix(got, "ما انسمع كلام") {
		t.Errorf("رسالة «ما انسمع كلام» لازم توصل كما هي، طلعت %q", got)
	}
}

func TestTopRoleStillSeesTheReason(t *testing.T) {
	// المالك والمدير يحتاجون السبب حتى يصلّحونه
	if !strings.Contains(chatOffMsg(true), "مفتاح") {
		t.Errorf("المالك لازم يشوف إن مفتاح الذكاء ناقص: %q", chatOffMsg(true))
	}
	if !strings.Contains(chatFailMsg(service.ErrAIBudget, true), "السقف") {
		t.Errorf("المالك لازم يشوف شلون يرفع السقف: %q", chatFailMsg(service.ErrAIBudget, true))
	}
}
