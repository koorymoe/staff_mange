package handler

// ═══ 📥 مركز القيادة ← استيراد الجدول الزمني وجدول الكميات (الموجة الثانية ٣٩) ═══

import (
	"net/http"

	"staffmange-api/internal/service"
)

// ImportProject يرجع 200 ويا قائمة الأخطاء بسطورها (المعاينة أو الرفض)، أو saved=true بعد الحفظ.
func (h *PmHandler) ImportProject(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmImportInput](w, r); ok {
		out, err := h.svc.ImportProject(pmMe(r), r.PathValue("id"), in)
		if err != nil {
			pmFail(w, "pm.import", err)
			return
		}
		WriteJSON(w, http.StatusOK, out)
	}
}
