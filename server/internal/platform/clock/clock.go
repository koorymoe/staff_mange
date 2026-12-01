// Package clock — التاريخ بتوقيت بغداد. أي «اليوم» بالنظام يجي من هنا.
package clock

import (
	"time"
	_ "time/tzdata" // حتى ما نعتمد على ملفات التوقيت بالسيرفر
)

var Baghdad = func() *time.Location {
	l, err := time.LoadLocation("Asia/Baghdad")
	if err != nil {
		panic(err)
	}
	return l
}()

// Day تاريخ (بلا وقت) بتوقيت بغداد.
func Day(t time.Time) time.Time {
	y, m, d := t.In(Baghdad).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// ParseDay يقرا "2026-12-01". غلط = خطأ.
func ParseDay(s string) (time.Time, error) { return time.Parse("2006-01-02", s) }

func Format(d time.Time) string { return d.Format("2006-01-02") }
