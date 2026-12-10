package service

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"staffmange-api/internal/timeutil"
	"strconv"
	"strings"
	"time"

	"staffmange-api/internal/model"
	"staffmange-api/internal/repository"
)

type SmartKpiService struct {
	repo *repository.SmartKpiRepository
}

func NewSmartKpiService(repo *repository.SmartKpiRepository) *SmartKpiService {
	return &SmartKpiService{repo: repo}
}

// (دازاي 11-28) الشهر = شهر الشركة (٢٦ ← ٢٥): «2026-12» = من 26/11 لحد 25/12.
func getMonthRange(month string) (start, end time.Time, year, mon int) {
	if month != "" {
		parts := strings.Split(month, "-")
		if len(parts) == 2 {
			y, err1 := strconv.Atoi(parts[0])
			m, err2 := strconv.Atoi(parts[1])
			if err1 == nil && err2 == nil {
				year, mon = y, m
			}
		}
	}
	if year == 0 {
		p, _ := time.Parse("2006-01", timeutil.ThisPeriod())
		year, mon = p.Year(), int(p.Month())
	}
	s0, e0, _ := timeutil.PeriodStart(fmt.Sprintf("%04d-%02d", year, mon))
	start = time.Date(s0.Year(), s0.Month(), s0.Day(), 0, 0, 0, 0, time.UTC)
	end = time.Date(e0.Year(), e0.Month(), e0.Day(), 0, 0, 0, 0, time.UTC)
	return start, end, year, mon
}

// getWorkingDaysSoFar أيام الدوام (كل الأيام — ماكو عطلة أسبوعية) بالفترة لحد اليوم — بنص الفترة
// الموظف الملتزم ياخذ العلامة كاملة، مو نسبة من فترة بعدها ما خلصت.
func getWorkingDaysSoFar(start, end, today time.Time) int {
	d := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	if d.Before(start) || !d.Before(end) {
		return getWorkingDays(start, end)
	}
	return int(d.Sub(start).Hours()/24) + 1 // قرار (ع) 10-08: ماكو عطلة أسبوعية
}

func getWorkingDays(start, end time.Time) int {
	return int(end.Sub(start).Hours()/24 + 0.5)
}

func (s *SmartKpiService) CalculateTechnicianKpi(employeeID, month string) (*model.SmartKpiResult, error) {
	start, end, year, mon := getMonthRange(month)
	// حدود الشهر بتوقيت بغداد: أعمدة الوقت مخزونة UTC، فالشهر يبدي ٢١:٠٠
	// من آخر يوم بالشهر الي قبله. (عمود date بالحضور تاريخ بغداد أصلاً.)
	tsStart, tsEnd := start.Add(-3*time.Hour), end.Add(-3*time.Hour)

	employee, err := s.repo.GetEmployeeForKpi(employeeID)
	if err != nil {
		return nil, errors.New("الموظف غير موجود")
	}
	if employee.Role != "TECHNICIAN" {
		return nil, errors.New("الموظف ليس فنياً")
	}

	// 1. Completed bookings via assignments
	bCreated, bCompleted, err := s.repo.CompletedBookingTimes(employeeID, tsStart, tsEnd)
	if err != nil {
		return nil, err
	}
	completedCount := len(bCreated)
	completedBookingsPoints := completedCount * 10

	// 2. Completion speed
	totalMinutes := 0.0
	speedEntries := 0
	mAssigned, mCompleted, err := s.repo.MissionTimes(employeeID, tsStart, tsEnd)
	if err != nil {
		return nil, err
	}
	speedBasis := "BOOKING"
	if len(mAssigned) > 0 {
		speedBasis = "MISSION"
		for i := range mAssigned {
			totalMinutes += mCompleted[i].Sub(mAssigned[i]).Minutes()
			speedEntries++
		}
	} else {
		for i := range bCreated {
			totalMinutes += bCompleted[i].Sub(bCreated[i]).Minutes()
			speedEntries++
		}
	}

	avgMinutes := 0
	if speedEntries > 0 {
		avgMinutes = int(math.Round(totalMinutes / float64(speedEntries)))
	}
	speedPoints := 0
	if speedEntries > 0 {
		if avgMinutes <= 120 {
			speedPoints = 20
		} else if avgMinutes <= 240 {
			speedPoints = 10
		} else {
			speedPoints = 5
		}
	}

	// 3. Work reports
	fullReports, totalReports, err := s.repo.WorkReportFlags(employeeID, tsStart, tsEnd)
	if err != nil {
		return nil, err
	}
	reconcile, _ := s.repo.ReportsReconcile(employeeID, tsStart, tsEnd)
	partialReports := totalReports - fullReports
	workReportPoints := fullReports*10 + partialReports*5

	// 4. Attendance
	daysPresent, err := s.repo.AttendanceDaysPresent(employeeID, start, end)
	if err != nil {
		return nil, err
	}
	totalDays := getWorkingDaysSoFar(start, end, time.Now().In(debriefLoc))
	attendanceRatio := 0.0
	if totalDays > 0 {
		attendanceRatio = float64(daysPresent) / float64(totalDays)
	}
	var attendancePoints int
	if attendanceRatio >= 1 {
		attendancePoints = 20
	} else {
		attendancePoints = int(math.Round(attendanceRatio * 20))
	}

	// 5. Complaints
	complaintsCount, err := s.repo.ComplaintsCount(employeeID, tsStart, tsEnd)
	if err != nil {
		return nil, err
	}
	complaintsPoints := 15
	if complaintsCount > 0 {
		complaintsPoints = -(complaintsCount * 10)
	}

	// 6. Manual KPI deductions
	manualDeductionPoints, manualDeductionCount, err := s.repo.ManualDeductionPoints(employeeID, tsStart, tsEnd)
	if err != nil {
		return nil, err
	}

	// ⚠️ نجمع مو نطرح: التقييم اليدوي مخزون بإشارته (الخصم سالب).
	// الطرح كان يقلب المعنى — الخصم يزيد النقاط والمكافأة تنقصها.
	totalPoints := completedBookingsPoints + speedPoints + workReportPoints + attendancePoints + complaintsPoints + manualDeductionPoints

	return &model.SmartKpiResult{
		EmployeeID:   employee.ID,
		EmployeeName: employee.Name,
		Period:       fmt.Sprintf("%d-%02d", year, mon),
		Breakdown: model.SmartKpiBreakdown{
			CompletedBookings: model.SmartKpiBreakdownEntry{Count: completedCount, Points: completedBookingsPoints},
			CompletionSpeed:   model.CompletionSpeedEntry{AvgMinutes: avgMinutes, Points: speedPoints, Entries: speedEntries, Basis: speedBasis},
			WorkReports: model.WorkReportsEntry{Count: totalReports, FullReports: fullReports, Points: workReportPoints,
				Bookings: reconcile.Bookings, ExtraVisits: reconcile.ExtraVisits, MultiBookings: reconcile.MultiBookings,
				OutsideMonth: reconcile.OutsideMonth, NoReport: reconcile.NoReport},
			Attendance:       model.AttendanceEntry{DaysPresent: daysPresent, TotalDays: totalDays, Points: attendancePoints},
			Complaints:       model.SmartKpiBreakdownEntry{Count: complaintsCount, Points: complaintsPoints},
			ManualDeductions: model.SmartKpiBreakdownEntry{Count: manualDeductionCount, Points: manualDeductionPoints},
		},
		TotalPoints: totalPoints,
	}, nil
}

func (s *SmartKpiService) Leaderboard(month string) ([]model.SmartKpiResult, error) {
	ids, err := s.repo.ListActiveTechnicianIDs()
	if err != nil {
		return nil, err
	}

	results := make([]model.SmartKpiResult, 0, len(ids))
	for _, id := range ids {
		r, err := s.CalculateTechnicianKpi(id, month)
		if err != nil {
			continue
		}
		results = append(results, *r)
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].TotalPoints > results[j].TotalPoints
	})
	return results, nil
}
