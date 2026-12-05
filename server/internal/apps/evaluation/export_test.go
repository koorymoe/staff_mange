package evaluation

import (
	"context"
	"time"
)

// ItemForTest يحسب بند واحد لموظف بشهر — للاختبارات بس.
func ItemForTest(ctx context.Context, s *Service, m time.Time, code, acc string) (*float64, string, error) {
	c, err := s.newCalc(ctx, m)
	if err != nil {
		return nil, "", err
	}
	return c.item(ctx, code, acc, nil)
}
