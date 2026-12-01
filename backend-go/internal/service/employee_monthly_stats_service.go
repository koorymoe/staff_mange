package service

import (
	"fmt"
	"staffmange-api/internal/timeutil"
	"sync"
	"time"

	"staffmange-api/internal/model"
	"staffmange-api/internal/repository"
)

// EmployeeMonthlyStatsService يجمع كل مؤشرات الموظف الشهرية بنداء واحد (صفحة
// إحصائيات الموظفين — OWNER/ADMIN فقط): نقاط الكي بي اي (يعيد استخدام آلية
// KpiEvaluation الموجودة أصلاً)، سرعة العمل (placeholder لغاية ما تنتهي ميزة
// تقدير مدة التنفيذ)، نظافة السيارة (يعيد استخدام "تقييم السائقين بعد المهمة"
// الموجود أصلاً)، الشكاوى، المبيعات، الحجوزات المكتملة، ومجموع العمولات.
type EmployeeMonthlyStatsService struct {
	revenue              *repository.MatrixScoreRepository
	employees            *repository.EmployeeRepository
	kpi                  *repository.KpiRepository
	complaints           *repository.ComplaintRepository
	leaderInvoices       *repository.LeaderInvoiceRepository
	bookings             *repository.BookingRepository
	vehicleMissionRating *repository.VehicleMissionRatingRepository
	commissions          *repository.EmployeeCommissionRepository
	durations            *repository.JobDurationSampleRepository
	// smartKpi يحسب النقاط الكاملة (الستة عناصر) — نفس المصدر الي
	// يقراه المخطط، حتى الرقم بالجدول والرقم بالمخطط يكونون واحد.
	smartKpi *SmartKpiService
}

// SetSmartKpi يربط حاسبة النقاط الكاملة. منفصلة عن الباني حتى ما
// نكسر أي مستدعي موجود.
// SetRevenue (دازاي 11-13) «المبالغ الي دخّلها» بنفس حساب التقييم: كل دور من مصدر شغله
// (البياع من الحجوزات الي سجّلها، الفني من حصته بالشغل…) — چانت فواتير الي كتبها بس،
// فالبياع دائماً صفر.
func (s *EmployeeMonthlyStatsService) SetRevenue(r *repository.MatrixScoreRepository) { s.revenue = r }

func (s *EmployeeMonthlyStatsService) revenueFor(e model.Employee, month string) (float64, string, bool) {
	if s.revenue == nil {
		return 0, "", false
	}
	// (دازاي 11-29، فحص الفلوس) فترة الشركة 26←25 — نفس التقييم والتكاليف. قبل چانت الشهر الميلادي
	// فالإحصائيات تطلع رقم غير التقييم لنفس الموظف.
	from, to, ok := timeutil.PeriodStart(month)
	if !ok {
		return 0, "", false
	}
	kind, ok := revenueKindOf[ScoreGroup(repository.Scorable{Role: string(e.Role), IsLeader: e.IsLeader, Division: e.Division})]
	if !ok {
		return 0, "", true
	}
	rows, err := s.revenue.Revenue(from.UTC(), to.UTC(), e.ID)
	if err != nil {
		return 0, "", false
	}
	sum := 0.0
	for _, r := range rows {
		if r.Kind == kind || r.Kind == "GPS" { // (11-28) ويا تجديد الـGPS
			sum += r.Amount
		}
	}
	return sum, kind, true
}

func (s *EmployeeMonthlyStatsService) SetSmartKpi(k *SmartKpiService) {
	s.smartKpi = k
}

func NewEmployeeMonthlyStatsService(
	employees *repository.EmployeeRepository,
	kpi *repository.KpiRepository,
	complaints *repository.ComplaintRepository,
	leaderInvoices *repository.LeaderInvoiceRepository,
	bookings *repository.BookingRepository,
	vehicleMissionRating *repository.VehicleMissionRatingRepository,
	commissions *repository.EmployeeCommissionRepository,
	durations *repository.JobDurationSampleRepository,
) *EmployeeMonthlyStatsService {
	return &EmployeeMonthlyStatsService{
		employees:            employees,
		kpi:                  kpi,
		complaints:           complaints,
		leaderInvoices:       leaderInvoices,
		bookings:             bookings,
		vehicleMissionRating: vehicleMissionRating,
		commissions:          commissions,
		durations:            durations,
	}
}

// Monthly يبني إحصائيات كل موظف نشط خلال شهر معيّن (month بصيغة "YYYY-MM").
func (s *EmployeeMonthlyStatsService) Monthly(month string) ([]model.EmployeeMonthlyStats, error) {
	if _, err := time.Parse("2006-01", month); err != nil {
		return nil, fmt.Errorf("صيغة الشهر يجب أن تكون YYYY-MM")
	}

	employees, err := s.employees.List()
	if err != nil {
		return nil, err
	}

	// (11-13) ~١٥ استعلام لكل موظف — بالتسلسل چانت الصفحة تاخذ ثانية بـ٥٥ موظف
	// وتكبر ويا الشركة. هسه ٨ موظفين سوة، والترتيب يبقى نفسه.
	result := make([]model.EmployeeMonthlyStats, len(employees))
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i, e := range employees {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, e model.Employee) {
			defer func() { <-sem; wg.Done() }()
			result[i] = s.monthlyFor(e, month)
		}(i, e)
	}
	wg.Wait()
	return result, nil
}

func (s *EmployeeMonthlyStatsService) monthlyFor(e model.Employee, month string) model.EmployeeMonthlyStats {
	{
		stats := model.EmployeeMonthlyStats{
			EmployeeID:   e.ID,
			EmployeeName: e.Name,
			Role:         e.Role,
			Month:        month,
		}

		// ═══ سرعة العمل ═══
		// جانت تطلع «—» دائماً لأن الرقم ما جان ينحسب أبداً — عمود ميّت
		// بالصفحة من يوم ما انبنت. والبيانات موجودة أصلاً: كل إنجاز شغل
		// يسجّل عيّنة زمنية بـ"JobDurationSample".
		//
		// الرقم نسبة: المتوسط العام ÷ زمن هذا الموظف بنفس المنظومة ونفس
		// نوع الشغل. فوق ١ أسرع من المتوسط، تحت ١ أبطأ.
		//
		// يضل nil لو ماكو عيّنات كافية — «ما نعرف» أصدق من رقم مبني على
		// عيّنة وحدة، والمدير راح يبني عليه قرار بحق موظف.
		if s.durations != nil {
			if ratio, samples, derr := s.durations.EmployeeSpeedRatio(e.ID, month); derr == nil && samples > 0 {
				stats.WorkSpeedScore = ratio
				stats.WorkSpeedSamples = samples
			}
		}

		if points, kerr := s.kpi.SumPointsForEmployeeMonth(e.ID, month); kerr == nil {
			stats.KpiPoints = points
			stats.KpiPointsValue = float64(points) * 10000
		}
		// (ل) 11-12 دازاي: «كل واحد يتقيّم حسب شغله» — نقاط الفني الذكية (حجوزات منجزة ×١٠…)
		// للفنيين والليدرية بس؛ غيرهم (مصمم، حسابات…) ما ينحسبون على حجوزات.
		if s.smartKpi != nil && string(e.Role) == "TECHNICIAN" {
			if res, serr := s.smartKpi.CalculateTechnicianKpi(e.ID, month); serr == nil && res != nil {
				stats.SmartKpiPoints = res.TotalPoints
			}
		}

		if avg, count, verr := s.vehicleMissionRating.GetCleanlinessAvgForDriverMonth(e.ID, month); verr == nil {
			stats.VehicleCleanlinessScore = avg
			stats.VehicleRatingsCount = count
		}

		if count, cerr := s.complaints.CountForEmployeeMonth(e.ID, month); cerr == nil {
			stats.ComplaintsCount = count
		}

		if count, serr := s.leaderInvoices.CountForEmployeeMonth(e.ID, month); serr == nil {
			stats.SalesCount = count
		}

		if count, berr := s.bookings.CountCompletedForEmployeeMonth(e.ID, month); berr == nil {
			stats.CompletedBookingsCount = count
		}

		if total, comErr := s.commissions.SumForEmployeeMonth(e.ID, month); comErr == nil {
			stats.TotalCommission = total
		}

		// ═══ الإيراد مقابل الراتب ═══
		// ⚠️ الترتيب مهم: الراتب يُقرأ من الموظف نفسه (قابل للفراغ)،
		// والنسبة **ما تُحسب إلا إذا الراتب موجود وأكبر من صفر** —
		// وإلا تطلع لا نهاية أو صفراً كاذباً.
		if rev, kind, ok := s.revenueFor(e, month); ok {
			stats.RevenueBrought, stats.RevenueSource = rev, kind
		} else if rev, rerr := s.leaderInvoices.SumNetTotalForEmployeeMonth(e.ID, month); rerr == nil {
			stats.RevenueBrought = rev
		}
		stats.Salary = e.Salary
		// دور ما يدخّل فلوس (إداري، محاسب…) ← ماكو تغطية راتب أصلاً.
		if e.Salary != nil && *e.Salary > 0 && (s.revenue == nil || stats.RevenueSource != "") {
			pct := stats.RevenueBrought / *e.Salary * 100
			stats.SalaryCoverage = &pct
		}

		if count, err := s.bookings.CountAssignedForEmployeeMonth(e.ID, month); err == nil {
			stats.TotalBookingsCount = count
		}
		if count, err := s.bookings.CountMaintenanceForEmployeeMonth(e.ID, month); err == nil {
			stats.MaintenanceBookingsCount = count
		}
		if count, err := s.bookings.CountFreeMaintenanceForEmployeeMonth(e.ID, month); err == nil {
			stats.FreeMaintenanceCount = count
		}

		if count, err := s.employees.CountDistinctServicesKnown(e.ID); err == nil {
			stats.ServicesKnownCount = count
		}

		// القائمة تنرسل دائماً — فاضية لو ماكو، حتى الواجهة ما تنكسر
		stats.InHouseWorkTypes = []string{}
		if count, types, err := s.bookings.CountInHouseForEmployeeMonth(e.ID, month); err == nil {
			stats.InHouseWorksCount = count
			if len(types) > 0 {
				stats.InHouseWorkTypes = types
			}
		}

		return stats
	}
}

// Range يبني نفس صفوف Monthly (نقاط الكي بي اي، الشكاوى، المبيعات، الحجوزات،
// العمولة...) لكن لمدى تاريخ حر (from/to بصيغة "YYYY-MM-DD") بدل شهر كامل —
// تُستخدم بالإحصائية الأسبوعية بفلتر من/إلى. لا تحسب ServicesKnownCount عمداً
// (التعديل الخاص بإزالة تكرار نقاط الكي بي اي يخص الشهرية فقط، مو الأسبوعية).
func (s *EmployeeMonthlyStatsService) Range(from, to string) ([]model.EmployeeMonthlyStats, error) {
	if _, err := time.Parse("2006-01-02", from); err != nil {
		return nil, fmt.Errorf("صيغة تاريخ البداية يجب أن تكون YYYY-MM-DD")
	}
	if _, err := time.Parse("2006-01-02", to); err != nil {
		return nil, fmt.Errorf("صيغة تاريخ النهاية يجب أن تكون YYYY-MM-DD")
	}

	employees, err := s.employees.List()
	if err != nil {
		return nil, err
	}

	result := make([]model.EmployeeMonthlyStats, 0, len(employees))
	for _, e := range employees {
		stats := model.EmployeeMonthlyStats{
			EmployeeID: e.ID, EmployeeName: e.Name, Role: e.Role,
			From: &from, To: &to,
		}

		if points, kerr := s.kpi.SumPointsForEmployeeRange(e.ID, from, to); kerr == nil {
			stats.KpiPoints = points
			stats.KpiPointsValue = float64(points) * 10000
		}
		if avg, count, verr := s.vehicleMissionRating.GetCleanlinessAvgForDriverRange(e.ID, from, to); verr == nil {
			stats.VehicleCleanlinessScore = avg
			stats.VehicleRatingsCount = count
		}
		if count, cerr := s.complaints.CountForEmployeeRange(e.ID, from, to); cerr == nil {
			stats.ComplaintsCount = count
		}
		if count, serr := s.leaderInvoices.CountForEmployeeRange(e.ID, from, to); serr == nil {
			stats.SalesCount = count
		}
		if count, berr := s.bookings.CountCompletedForEmployeeRange(e.ID, from, to); berr == nil {
			stats.CompletedBookingsCount = count
		}
		if total, comErr := s.commissions.SumForEmployeeRange(e.ID, from, to); comErr == nil {
			stats.TotalCommission = total
		}
		if count, err := s.bookings.CountAssignedForEmployeeRange(e.ID, from, to); err == nil {
			stats.TotalBookingsCount = count
		}
		if count, err := s.bookings.CountMaintenanceForEmployeeRange(e.ID, from, to); err == nil {
			stats.MaintenanceBookingsCount = count
		}
		if count, err := s.bookings.CountFreeMaintenanceForEmployeeRange(e.ID, from, to); err == nil {
			stats.FreeMaintenanceCount = count
		}

		result = append(result, stats)
	}

	return result, nil
}

// Curve يبني منحنى أداء موظف واحد — نقاط الكي بي اي والعمولات شهرياً لآخر
// monthsCount شهر (6 افتراضياً) — يُستخدم بمنحنى الأداء المتحرك.
// Curve يبني منحنى أداء موظف واحد — نقاط الكي بي اي والعمولات لكل شهر تقويمي
// حقيقي (بدل نافذة متحركة ثابتة) — month (بصيغة "YYYY-MM") يحدد الشهر
// الأخير بالمنحنى، يبقى المستخدم يقدر يتصفح لأي شهر سابق يريده.
func (s *EmployeeMonthlyStatsService) Curve(employeeID string, monthsCount int, month string) (*model.EmployeePerformanceCurve, error) {
	if monthsCount <= 0 {
		monthsCount = 6
	}
	if month == "" {
		month = timeutil.ThisPeriod()
	}
	if _, err := time.Parse("2006-01", month); err != nil {
		return nil, fmt.Errorf("صيغة الشهر يجب أن تكون YYYY-MM")
	}
	endMonth := month + "-01"

	employee, err := s.employees.FindByID(employeeID)
	if err != nil || employee == nil {
		return nil, fmt.Errorf("الموظف غير موجود")
	}
	points, err := s.kpi.MonthlyPointsSeriesForEmployee(employeeID, monthsCount, endMonth)
	if err != nil {
		return nil, err
	}
	commission, err := s.commissions.MonthlyCommissionSeriesForEmployee(employeeID, monthsCount, endMonth)
	if err != nil {
		return nil, err
	}
	return &model.EmployeePerformanceCurve{
		EmployeeID: employee.ID, EmployeeName: employee.Name,
		Points: points, Commission: commission,
	}, nil
}
