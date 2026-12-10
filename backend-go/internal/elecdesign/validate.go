package elecdesign

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"
)

// UserErr خطأ يطلع للموظف كما هو (رسالة عربية).
func UserErr(msg string) error { return errors.New(msg) }

var keyRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9]{0,30}$`)

// Validate حدود منطقية للمدخلات والأرقام اليدوية — قبل الحفظ.
func Validate(in Inputs, ov Overrides) error {
	bad := func(ok bool, msg string) error {
		if !ok {
			return UserErr(msg)
		}
		return nil
	}
	if len(in.Loads.Items) > 200 || len(in.Cables.Runs) > 60 {
		return UserErr("الأجهزة حتى 200 والكابلات حتى 60")
	}
	for _, a := range in.Loads.Items {
		if utf8.RuneCountInString(a.Name) > 100 || a.Watts < 0 || a.Watts > 1e6 || a.Qty < 0 || a.Qty > 1000 ||
			a.DayHours < 0 || a.NightHours < 0 || a.DayHours+a.NightHours > 24 || a.Surge < 0 || a.Surge > 10 {
			return UserErr("جهاز «" + a.Name + "»: الواط والعدد موجبان، والساعات (نهار + ليل) حتى 24، والإقلاع حتى 10")
		}
	}
	for _, r := range in.Cables.Runs {
		if utf8.RuneCountInString(r.Name) > 100 || r.Current < 0 || r.Length < 0 || r.Length > 2000 || r.Voltage < 0 || r.MaxDrop < 0 || r.MaxDrop > 20 ||
			(r.Kind != "" && r.Kind != "dc" && r.Kind != "ac1" && r.Kind != "ac3") || (r.Material != "" && r.Material != "cu" && r.Material != "al") {
			return UserErr("كابل «" + r.Name + "»: النوع dc/ac1/ac3، والمادة نحاس/ألمنيوم، والأرقام موجبة")
		}
	}
	l, p, b, e := in.Loads, in.PV, in.Battery, in.Earthing
	for _, err := range []error{
		bad(l.Diversity >= 0 && l.Diversity <= 1, "معامل التزامن بين 0 و1"),
		bad(l.GridHours >= 0 && l.GridHours <= 24, "ساعات الوطنية حتى 24"),
		bad(l.Phases == 0 || l.Phases == 1 || l.Phases == 3, "الفاز 1 أو 3"),
		bad(l.SystemType == "" || l.SystemType == "auto" || SysTypeAr[l.SystemType] != "", "نوع المنظومة غير معروف"),
		bad(p.PR >= 0 && p.PR <= 1, "نسبة الأداء بين 0 و1"),
		bad(p.SunHours >= 0 && p.SunHours <= 12, "ساعات الشمس حتى 12"),
		bad(p.CoefVoc <= 0 && p.CoefVoc > -2, "معامل حرارة Voc سالب (مثلاً −0.28)"),
		bad(p.TMin >= -40 && p.TMin <= 40 && p.TCellMax >= 0 && p.TCellMax <= 100, "درجات الحرارة غير منطقية"),
		bad(p.MpptCount >= 0 && p.MpptCount <= 12, "عدد الـMPPT حتى 12"),
		bad(in.Inverters.UnitPhases == 0 || in.Inverters.UnitPhases == 1 || in.Inverters.UnitPhases == 3, "فاز الإنفرتر 1 أو 3"),
		bad(in.Inverters.MaxParallel >= 0 && in.Inverters.MaxParallel <= 16, "التوازي حتى 16"),
		bad(in.Dist.Levels == 0 || in.Dist.Levels == 1 || in.Dist.Levels == 2, "البورد مرحلة وحدة أو مرحلتين"),
		bad(in.Dist.SubBoards >= 0 && in.Dist.SubBoards <= 12, "البوردات الفرعية حتى 12"),
		bad(in.Dist.FeederLen >= 0 && in.Dist.FeederLen <= 500, "طول التغذية حتى 500 m"),
		bad(in.Dist.Spare >= 0 && in.Dist.Spare <= 1, "الاحتياط بين 0 و1"),
		bad(in.Dist.Phases == 0 || in.Dist.Phases == 1 || in.Dist.Phases == 3, "فاز البورد 1 أو 3"),
		bad(len(in.Dist.Sources) <= 3, "المصادر حتى 3"),
		bad(e.System == "" || e.System == "TT" || e.System == "TN-S" || e.System == "TN-C-S", "نظام التأريض TT أو TN-S أو TN-C-S"),
		bad(e.Resistivity >= 0 && e.Resistivity <= 10000 && e.RodLength >= 0 && e.RodLength <= 30, "مقاومة التربة أو طول القضيب غير منطقي"),
		bad(b.DoD >= 0 && b.DoD <= 1 && b.Efficiency >= 0 && b.Efficiency <= 1, "عمق التفريغ والكفاءة بين 0 و1"),
		bad(b.Autonomy >= 0 && b.Autonomy <= 7, "أيام الاستقلال حتى 7"),
		bad(b.Chemistry == "" || b.Chemistry == "lifepo4" || b.Chemistry == "lead", "نوع البطارية ليثيوم أو رصاص"),
	} {
		if err != nil {
			return err
		}
	}
	for _, src := range in.Dist.Sources {
		if SourceAr[src] == "" {
			return UserErr("مصدر غير معروف: " + src)
		}
	}
	secs := map[string]bool{}
	for _, k := range SectionKeys {
		secs[k.Key] = true
	}
	if len(ov) > 200 {
		return UserErr("الأرقام اليدوية حتى 200")
	}
	for k, v := range ov {
		sec, key, found := strings.Cut(k, ".")
		if !found || !secs[sec] || !keyRe.MatchString(key) {
			return UserErr("رقم يدوي على حقل غير معروف: " + k)
		}
		if v < 0 || v > 1e7 {
			return UserErr("الرقم اليدوي لازم موجب: " + k)
		}
	}
	return nil
}

// Fill يخلي القوائم الفاضية [] بدل null — تصميم قديم انحفظ قبل 12-10 بيه null وكان يطيّح الشاشة.
func (in *Inputs) Fill() {
	if in.Loads.Items == nil {
		in.Loads.Items = []Appliance{}
	}
	if in.Cables.Runs == nil {
		in.Cables.Runs = []CableRun{}
	}
}
