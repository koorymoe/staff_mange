#!/usr/bin/env bash
# تثبيت خدمة المسح الضوئي لكلية الأسباط على جهاز الموظف (لينكس، عبر SANE).
# يُشغَّل بحساب الموظف نفسه (لا root): الخدمة تعمل بحسابه وتشفّر صفحاتها المؤقتة بمفتاح خاص به.
#
#   ./install.sh --origin "http://<عنوان النظام>:3000"
#   --origin URL    عنوان النظام كما يظهر في المتصفح (يمكن تكراره، أو لاحقاً: .venv/bin/python -m asbat_scanner origins add URL)
#   --no-startup    لا تُشغَّل الخدمة تلقائياً عند تسجيل الدخول (systemd --user)
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ORIGINS=()
STARTUP=1
UNIT="asbat-scanner.service"

usage() { sed -n '2,8p' "$0" | sed 's/^# \{0,1\}//'; }
fail() { echo "خطأ: $*" >&2; exit 1; }

while [ $# -gt 0 ]; do
  case "$1" in
    --origin) [ $# -ge 2 ] || fail "--origin يحتاج عنواناً"; ORIGINS+=("$2"); shift 2 ;;
    --origin=*) ORIGINS+=("${1#--origin=}"); shift ;;
    --no-startup) STARTUP=0; shift ;;
    -h|--help) usage; exit 0 ;;
    *) fail "خيار غير معروف: $1 (استعمل --help)" ;;
  esac
done
[ ${#ORIGINS[@]} -gt 0 ] || ORIGINS=("http://localhost:3000")
for origin in "${ORIGINS[@]}"; do
  case "$origin" in http://*|https://*) ;; *) fail "العنوان يجب أن يبدأ بـ http:// أو https:// — $origin" ;; esac
done

[ "$(uname -s)" = "Linux" ] || fail "هذا المثبّت للينكس. على ويندوز استعمل install.ps1"
[ "$(id -u)" -ne 0 ] || fail "شغّله بحساب الموظف العادي، لا root (الخدمة والمفتاح خاصان بحسابه)."

# --- Python 3.11 أو أحدث ---
PYTHON="$(command -v python3 || true)"
[ -n "$PYTHON" ] || fail "python3 غير منصّب. على Ubuntu/Debian: sudo apt install python3 python3-venv"
"$PYTHON" -c 'import sys; sys.exit(0 if sys.version_info >= (3, 11) else 1)' \
  || fail "يلزم Python 3.11 أو أحدث (الموجود: $("$PYTHON" --version 2>&1))."

# --- بيئة مستقلة للخدمة فقط ---
# .venv منسوخ من ويندوز (فيه Scripts بدل bin) لا يصلح هنا: يُعاد إنشاؤه.
if [ -d "$HERE/.venv" ] && [ ! -x "$HERE/.venv/bin/python" ]; then
  echo "• بيئة .venv الموجودة ليست للينكس، تُعاد."
  rm -rf "$HERE/.venv"
fi
if [ ! -x "$HERE/.venv/bin/python" ]; then
  "$PYTHON" -m venv "$HERE/.venv" 2>/dev/null \
    || fail "تعذّر إنشاء البيئة. على Ubuntu/Debian: sudo apt install python3-venv ثم أعد التشغيل."
fi
VENV="$HERE/.venv/bin/python"
echo "• تثبيت المتطلبات (cryptography)…"
"$VENV" -m pip install --disable-pip-version-check -q -r "$HERE/requirements.txt"

# --- SANE ---
if ! command -v scanimage >/dev/null 2>&1; then
  echo "⚠ الأمر scanimage غير منصّب، والخدمة لن ترى السكنر بدونه."
  echo "  على Ubuntu/Debian: sudo apt install sane-utils   (ولأغلب الطابعات الحديثة أيضاً: sudo apt install sane-airscan)"
fi

# --- المصادر الموثوقة ---
cd "$HERE"
for origin in "${ORIGINS[@]}"; do
  "$VENV" -m asbat_scanner origins add "$origin" >/dev/null
done
echo "• المصادر الموثوقة:"
"$VENV" -m asbat_scanner origins | sed 's/^/    /'

# --- مشغّل «اقتران السكنر» (يعرض رمز الاقتران في نافذة طرفية) ---
chmod +x "$HERE/pair.sh"
APPS="${XDG_DATA_HOME:-$HOME/.local/share}/applications"
mkdir -p "$APPS"
cat > "$APPS/asbat-scanner-pair.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=Asbat Scanner - Pair
Name[ar]=اقتران السكنر
Comment=Show a new Asbat Scanner pairing code
Exec="$HERE/pair.sh"
Path=$HERE
Terminal=true
Icon=scanner
Categories=Utility;
EOF
DESKTOP_DIR="$(command -v xdg-user-dir >/dev/null 2>&1 && xdg-user-dir DESKTOP || echo "$HOME/Desktop")"
if [ -d "$DESKTOP_DIR" ]; then
  cp "$APPS/asbat-scanner-pair.desktop" "$DESKTOP_DIR/"
  chmod +x "$DESKTOP_DIR/asbat-scanner-pair.desktop"
  command -v gio >/dev/null 2>&1 && gio set "$DESKTOP_DIR/asbat-scanner-pair.desktop" metadata::trusted true 2>/dev/null || true
fi

# --- التشغيل التلقائي عند تسجيل الدخول (systemd --user) ---
if [ "$STARTUP" -eq 1 ]; then
  if systemctl --user show-environment >/dev/null 2>&1; then
    UNITS="${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user"
    mkdir -p "$UNITS"
    cat > "$UNITS/$UNIT" <<EOF
[Unit]
Description=Asbat Scanner (local scanning service, 127.0.0.1 only)
After=default.target

[Service]
Type=simple
WorkingDirectory=$HERE
ExecStart="$VENV" -m asbat_scanner run
Restart=on-failure
RestartSec=5
UMask=0077
NoNewPrivileges=true

[Install]
WantedBy=default.target
EOF
    systemctl --user daemon-reload
    systemctl --user enable --quiet "$UNIT"
    systemctl --user restart "$UNIT"
    echo "• الخدمة $UNIT مفعّلة وتعمل عند تسجيل الدخول."
  else
    echo "⚠ systemd --user غير متاح في هذه الجلسة. شغّل الخدمة يدوياً: \"$VENV\" -m asbat_scanner run"
  fi
fi

# --- فحص نهائي ---
sleep 2
echo
echo "• الفحص:"
"$VENV" -m asbat_scanner check | sed 's/^/    /' || true
echo
echo "للاقتران: افتح «اقتران السكنر» من قائمة التطبيقات (أو سطح المكتب)، يظهر الرمز، واكتبه في نافذة «مسح ضوئي» بالنظام."
