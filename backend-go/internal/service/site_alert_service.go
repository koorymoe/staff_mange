package service

import (
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"staffmange-api/internal/model"
	"staffmange-api/internal/repository"
)

// ═══ 📸 ماتركس يراقب الميدان (ع 12-16) ═══
//
// «لازم ماتركس يدز اشعارات صوتيه واشعارات بارزة… يبلغ الموظف المعني انو هذا الكادر حاليا طالع
// يشتغل مشروع لهذا الحجز الان هوه بالموقع اطلب منهم صور… حته الموظف المعني يتواصل وي الكادر
// ويطلب منهم صور للشغل مالتهم». و«ماتركس يقيم الحجوزات… الي اسمائهن تبدا كلية او جامعه او
// مؤسسه او شركة او سوق… لازم يفرزهن النظام وايضا يدز بيهن اشعار».
//
// كل دقيقة:
//   ١) الحجوزات الي كادرها وصل للموقع (أو بدأ) اليوم ← تنبيه ON_SITE مرة وحدة للحجز باليوم.
//   ٢) الحجوزات الجديدة الي اسم زبونها يبدي بكلمة فرز ← تنبيه BIG_CLIENT مرة وحدة للحجز.
// والمستلمين = كل موظف نشط عنده صلاحية «تنبيهات الميدان» وقت التنبيه (من القاعدة، بلا أسماء
// ثابتة) — إلا كادر الحجز نفسه. الصوت والتنبيه البارز بالواجهة (SiteAlertsPopup)، والجرس
// والموبايل (Web Push) من جدول الإشعارات نفسه.
//
// ⚠️ كله قواعد على الجداول — ماكو ذكاء خارجي، فاسم الزبون والكادر ما يطلع برّا النظام.

type SiteAlertService struct {
	repo *repository.SiteAlertRepository
	now  func() time.Time
}

func NewSiteAlertService(repo *repository.SiteAlertRepository) *SiteAlertService {
	return &SiteAlertService{repo: repo, now: time.Now}
}

// Start الحلقة بالخلفية — أول دورة بعد دقيقة من التشغيل (حتى الترحيلات والبذور تخلص).
func (s *SiteAlertService) Start() {
	go func() {
		time.Sleep(time.Minute)
		for {
			if n, b, err := s.Scan(); err != nil {
				log.Printf("[site-alerts] %v", err)
			} else if n+b > 0 {
				log.Printf("[site-alerts] 📸 %d كادر بالموقع · 🏢 %d حجز جهة كبيرة", n, b)
			}
			time.Sleep(time.Minute)
		}
	}()
}

// Scan دورة وحدة: يرجّع كم تنبيه «بالموقع» وكم «جهة كبيرة» انبعث.
func (s *SiteAlertService) Scan() (onSite, big int, err error) {
	keywords, err := s.repo.Keywords()
	if err != nil {
		return 0, 0, err
	}
	cands, err := s.repo.OnSiteCandidates()
	if err != nil {
		return 0, 0, err
	}
	for _, c := range cands {
		kw := ""
		if c.Customer != nil {
			kw = model.MatchBigClient(*c.Customer, keywords)
		}
		at := c.SignalAt
		_, ok, err := s.repo.Insert(c.ID, model.SiteAlertOnSite, &at, c.Crew, c.LeaderID, siteNonEmpty(kw))
		if err != nil {
			return onSite, big, err
		}
		if !ok {
			continue
		}
		onSite++
		_, _ = s.repo.NotifyHolders(c.ID, repository.SiteNotifOnSite, OnSiteMessage(c.Code, derefStr(c.Customer), derefStr(c.Crew), kw, c.SiteService.Label()))
	}

	bigs, err := s.repo.BigCandidates()
	if err != nil {
		return onSite, big, err
	}
	for _, c := range bigs {
		kw := model.MatchBigClient(c.Customer, keywords)
		if kw == "" {
			continue
		}
		created := c.CreatedAt
		_, ok, err := s.repo.Insert(c.ID, model.SiteAlertBigClient, &created, nil, nil, &kw)
		if err != nil {
			return onSite, big, err
		}
		if !ok {
			continue
		}
		big++
		_, _ = s.repo.NotifyHolders(c.ID, repository.SiteNotifBigClient, BigClientMessage(c.Code, c.Customer, kw, c.ScheduledAt))
	}
	return onSite, big, nil
}

// OnSiteMessage نص التنبيه — رمز الحجز بين «» حتى «طلبت الصور» يعلّم إشعاراته مقروءة عند الكل.
// والخدمة (ع 12-18) «اريد اعرف الخدمه الي طالعين يشتغلوها كامرات شبكات طاقه شمسيه… خليها تضاف
// الى الاشعار» — بسطر واضح قبل الطلب، والفارغة (حجز بلا خدمة) ما تنكتب.
func OnSiteMessage(code, customer, crew, keyword, service string) string {
	who := "الكادر"
	if strings.TrimSpace(crew) != "" {
		who = "الكادر (" + crew + ")"
	}
	where := "«" + code + "»"
	if strings.TrimSpace(customer) != "" {
		where += " — " + customer
	}
	prefix := "📸 ماتركس: "
	if keyword != "" {
		prefix = "📸🏢 ماتركس (جهة كبيرة): "
	}
	msg := prefix + who + " الآن في موقع الحجز " + where + "."
	if s := strings.TrimSpace(service); s != "" {
		msg += " 🛠️ الخدمة: " + s + "."
	}
	return msg + " تواصل معهم واطلب صور العمل."
}

// BigClientMessage نص تنبيه الحجز الكبير.
func BigClientMessage(code, customer, keyword string, scheduledAt *time.Time) string {
	msg := fmt.Sprintf("🏢 ماتركس: حجز جديد لجهة كبيرة «%s» — %s (فُرز بكلمة «%s»)", code, customer, keyword)
	if scheduledAt != nil {
		msg += " · موعده " + scheduledAt.In(BaghdadLoc()).Format("01-02 15:04")
	}
	return msg + ". تجده في «📸 الكادر بالموقع ← الحجوزات الكبيرة»."
}

func siteNonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}


// ListDay تنبيهات يوم (YYYY-MM-DD، الفارغ = اليوم ببغداد).
func (s *SiteAlertService) ListDay(day string) ([]model.SiteAlert, error) {
	if day == "" {
		day = s.now().In(BaghdadLoc()).Format("2006-01-02")
	}
	if _, err := time.Parse("2006-01-02", day); err != nil {
		return nil, ErrSiteAlertBadDay
	}
	return s.repo.ListDay(day)
}

// Live التنبيه البارز (الي ما انعالج اليوم).
func (s *SiteAlertService) Live() ([]model.SiteAlert, error) { return s.repo.Live() }

// ErrSiteAlertBadDay تاريخ مو بصيغة YYYY-MM-DD.
var ErrSiteAlertBadDay = errors.New("التاريخ غير صالح")

// HasAlertFor الحجز عليه تنبيه — صور الشغل تنفتح لصاحب الصلاحية بس على حجوزات التنبيهات.
func (s *SiteAlertService) HasAlertFor(bookingID string) bool { return s.repo.HasAlertFor(bookingID) }

// ErrSiteAlertNotFound التنبيه مو موجود.
var ErrSiteAlertNotFound = errors.New("التنبيه غير موجود")

// ErrSiteAlertHandled التنبيه انعالج قبل — زميل سبقك.
var ErrSiteAlertHandled = errors.New("هذا التنبيه انعالج قبل — زميلك سبقك")

// Handle «تواصلت وطلبت الصور».
func (s *SiteAlertService) Handle(id, byID string, note string) error {
	note = strings.TrimSpace(note)
	if r := []rune(note); len(r) > 300 {
		note = string(r[:300])
	}
	ok, err := s.repo.Handle(id, byID, siteNonEmpty(note))
	if err != nil {
		return err
	}
	if !ok {
		if !s.repo.Exists(id) {
			return ErrSiteAlertNotFound
		}
		return ErrSiteAlertHandled
	}
	return nil
}

// BigBookings الحجوزات الكبيرة مفروزة: الي كادرها بالموقع اليوم أول، وبعدين حسب الموعد.
func (s *SiteAlertService) BigBookings(scope string) ([]model.BigBooking, []string, error) {
	keywords, err := s.repo.Keywords()
	if err != nil {
		return nil, nil, err
	}
	rows, err := s.repo.BookingsForSort(scope)
	if err != nil {
		return nil, nil, err
	}
	out := []model.BigBooking{}
	for _, b := range rows {
		if kw := model.MatchBigClient(b.Customer, keywords); kw != "" {
			b.Keyword = kw
			out = append(out, b)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].OnSiteToday && !out[j].OnSiteToday })
	return out, keywords, nil
}

// Keywords كلمات الفرز.
func (s *SiteAlertService) Keywords() ([]string, error) { return s.repo.Keywords() }

// SetKeywords يحفظ القائمة (بلا تكرار بعد التوحيد: «جامعة» و«جامعه» وحدة).
func (s *SiteAlertService) SetKeywords(words []string, byID string) ([]string, error) {
	if len(words) > 50 {
		return nil, errors.New("أقصى شي ٥٠ كلمة")
	}
	seen := map[string]bool{}
	clean := []string{}
	for _, w := range words {
		w = model.CleanBigClientKeyword(w)
		n := model.NormalizeArabicName(w)
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		clean = append(clean, w)
	}
	if err := s.repo.SetKeywords(clean, byID); err != nil {
		return nil, err
	}
	return s.repo.Keywords()
}
