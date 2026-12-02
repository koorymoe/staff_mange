#!/usr/bin/env bash
# فحص السكنر على لينكس (المرحلة 0 من خطة السكنر على لينكس).
# يبحث عن السكنر عبر SANE، ويسجل خياراته، ويسوي مسح تجريبي، ويكتب كل شي في scanner-report.txt.
# لا يغيّر شي بالنظام: التنصيب (apt) يصير بس إذا وافق المستخدم.
#
# التشغيل:  bash check-linux.sh

set -u
REPORT="scanner-report.txt"
: > "$REPORT"

log() { echo "$*" | tee -a "$REPORT"; }
section() { log ""; log "===== $* ====="; }

section "النظام"
log "التاريخ: $(date)"
log "التوزيعة: $( (. /etc/os-release 2>/dev/null && echo "$PRETTY_NAME") || uname -a)"
log "النواة: $(uname -r)"
log "المستخدم: $(id -un)  المجموعات: $(id -Gn)"

section "أجهزة USB (للتأكد إن السكنر موصول)"
if command -v lsusb >/dev/null 2>&1; then
  lsusb 2>&1 | tee -a "$REPORT"
else
  log "lsusb غير موجود (حزمة usbutils)."
fi

section "SANE"
if ! command -v scanimage >/dev/null 2>&1; then
  log "scanimage غير منصّب."
  if command -v apt-get >/dev/null 2>&1; then
    read -r -p "تنصيب sane-utils الآن؟ (يحتاج كلمة مرور sudo) [y/N] " answer
    if [ "${answer:-n}" = "y" ] || [ "${answer:-n}" = "Y" ]; then
      sudo apt-get update && sudo apt-get install -y sane-utils 2>&1 | tail -3 | tee -a "$REPORT"
    fi
  else
    log "نصّب حزمة sane-utils (أو sane) بمدير الحزم الخاص بتوزيعتك، ثم أعد التشغيل."
  fi
fi
if ! command -v scanimage >/dev/null 2>&1; then
  log "النتيجة: لا يمكن المتابعة بدون scanimage."
  exit 1
fi
log "الإصدار: $(scanimage --version 2>&1 | head -1)"

section "البحث عن السكنر (scanimage -L)"
LIST="$(scanimage -L 2>&1)"
echo "$LIST" | tee -a "$REPORT"
DEVICE="$(echo "$LIST" | sed -n "s/^device \`\([^']*\)'.*/\1/p" | head -1)"

if [ -z "$DEVICE" ]; then
  log ""
  log "لم يظهر أي سكنر."
  if command -v apt-get >/dev/null 2>&1 && ! dpkg -s sane-airscan >/dev/null 2>&1; then
    read -r -p "تجربة sane-airscan (تعريف عام لأغلب الطابعات الحديثة)؟ [y/N] " answer
    if [ "${answer:-n}" = "y" ] || [ "${answer:-n}" = "Y" ]; then
      sudo apt-get install -y sane-airscan 2>&1 | tail -3 | tee -a "$REPORT"
      LIST="$(scanimage -L 2>&1)"
      echo "$LIST" | tee -a "$REPORT"
      DEVICE="$(echo "$LIST" | sed -n "s/^device \`\([^']*\)'.*/\1/p" | head -1)"
    fi
  fi
fi

if [ -z "$DEVICE" ]; then
  log "النتيجة: السكنر غير مدعوم حاليًا عبر SANE على هذا الجهاز (يحتاج تعريف خاص)."
  log "أرسل هذا الملف ($REPORT) كما هو."
  exit 2
fi
log "الجهاز المختار: $DEVICE"

section "خيارات الجهاز (الدقة، الألوان، الورق، المصدر، الوجهين)"
scanimage --help -d "$DEVICE" 2>&1 | sed -n '/Options specific to device/,$p' | tee -a "$REPORT"

section "مسح تجريبي (ضع ورقة على الزجاج)"
read -r -p "اضغط Enter للمسح، أو اكتب s للتخطي: " answer
if [ "${answer:-}" != "s" ]; then
  if scanimage -d "$DEVICE" --format=jpeg --resolution 200 -o test.jpg 2>&1 | tee -a "$REPORT"; then
    if [ -s test.jpg ]; then
      log "تم: test.jpg  الحجم: $(du -h test.jpg | cut -f1)"
    else
      log "فشل المسح: لم يُنشأ test.jpg."
    fi
  fi
fi

section "النهاية"
log "أرسل الملف $REPORT (والصورة test.jpg إن وُجدت)."
