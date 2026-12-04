package projects

import (
	"context"
	"database/sql"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// SendToMedia ت٦٨ «📸 إعلام» ((ع) 10-05 و10-08): صاحب المشروع يحوّله للإعلام بالتفاصيل — فرع مو مرحلة (المرحلة ما تتغير).
// المرة الثانية تحدّث ملاحظات التحويل المفتوح. المهندس المشرف = صاحب المشروع.
func (s *Service) SendToMedia(ctx context.Context, by core.Actor, id, notes string) error {
	if s.Media == nil {
		return httpx.NotFound{Msg: "الإعلام مو مفعّل"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		h, _, err := s.open(ctx, tx, by, id, manageAccess)
		if err != nil {
			return err
		}
		if err := live(h); err != nil {
			return err
		}
		_, err = s.Media.Request(ctx, tx, by, h.id, h.owner, h.code, notes)
		return err
	})
}
