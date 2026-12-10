#!/bin/bash
# ═══════════════════════════════════════════════════════════════════
# نسخة احتياطية — نظام الأماني v2 (نقل backup-db.sh القديم، 12-10)
# ═══════════════════════════════════════════════════════════════════
# ياخذ قاعدة البيانات (pg_dump بصيغة custom) + الملفات المرفوعة + إعدادات النشر،
# يشفّرها إذا BACKUP_PASSPHRASE مضبوطة، يجرّب يقراها (pg_restore --list)، ينسخها برّا
# السيرفر إذا BACKUP_RCLONE_REMOTE مضبوط، يحذف النسخ الأقدم من BACKUP_KEEP_DAYS،
# ويسجّل النتيجة بجدول backup_runs (يشوفها المالك بصفحة «النسخ الاحتياطية»).
# الفشل يوصل للمالك تبليغ داخل النظام.
#
# التشغيل اليومي (مرة وحدة): crontab -e ← 30 3 * * * /srv/alamani/scripts/backup/backup.sh >> /var/log/alamani-backup.log 2>&1
#
# المتغيرات (من .env جنب docker-compose.yml):
#   DB_CONTAINER (alamani-db-1) · DB_USER (alamani) · DB_NAME (alamani) · FILES_VOLUME_DIR (مجلد الملفات على السيرفر)
#   BACKUP_DIR (./backups) · BACKUP_KEEP_DAYS (14) · BACKUP_PASSPHRASE · BACKUP_RCLONE_REMOTE (مثل b2:alamani-backups)
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
[ -f "$ROOT/.env" ] && { set -a; . "$ROOT/.env" 2>/dev/null; set +a; }
DB_CONTAINER="${DB_CONTAINER:-alamani-db-1}"
DB_USER="${DB_USER:-alamani}"
DB_NAME="${DB_NAME:-alamani}"
BACKUP_DIR="${BACKUP_DIR:-$ROOT/backups}"
KEEP_DAYS="${BACKUP_KEEP_DAYS:-14}"
FILES_DIR="${FILES_VOLUME_DIR:-}"

mkdir -p "$BACKUP_DIR"
TS=$(date +%Y%m%d_%H%M%S)
STARTED=$(date -u +%Y-%m-%dT%H:%M:%SZ)
WORK="$BACKUP_DIR/.work_$TS"
mkdir -p "$WORK"
trap 'rm -rf "$WORK"' EXIT

WARN=()
warn() { echo "⚠️ $*"; WARN+=("$*"); }
esc() { printf '%s' "$1" | sed "s/'/''/g"; }
psql_q() { docker exec -i "$DB_CONTAINER" psql -U "$DB_USER" -d "$DB_NAME" -v ON_ERROR_STOP=1 -q -c "$1" >/dev/null 2>&1; }

record() { # ok file size tables encrypted offsite target has_files kept verified verify_note error
	local w; w=$(IFS='؛ '; echo "${WARN[*]:-}")
	psql_q "INSERT INTO backup_runs (started_at, ok, file_name, size_bytes, table_count, encrypted, offsite, offsite_target, has_files, kept_count, verified, verify_note, warnings, error)
		VALUES ('$STARTED', $1, NULLIF('$(esc "$2")',''), $3, $4, $5, $6, NULLIF('$(esc "$7")',''), $8, $9, ${10}, NULLIF('$(esc "${11}")',''), NULLIF('$(esc "$w")',''), NULLIF('$(esc "${12}")',''))" \
		|| echo "❌ ما گدرت أسجّل النتيجة بالقاعدة"
}
fail() {
	echo "❌ $1"
	record false "" 0 0 false false "" false 0 false "" "$1"
	psql_q "INSERT INTO notifications (account_id, category, title, body, link, priority, event_key)
		SELECT id, 'backups', 'النسخة الاحتياطية فشلت', '$(esc "$1")', '/admin/backups', 'high', 'backup-failed:$TS'
		FROM accounts WHERE is_owner AND active ON CONFLICT DO NOTHING"
	exit 1
}

echo "═══ نسخة احتياطية $TS ═══"
# ١) قاعدة البيانات
docker exec "$DB_CONTAINER" pg_dump -U "$DB_USER" -d "$DB_NAME" -Fc > "$WORK/db.dump" 2>"$WORK/dump.err" || fail "pg_dump فشل: $(head -c 300 "$WORK/dump.err")"
[ -s "$WORK/db.dump" ] || fail "ملف القاعدة طلع فاضي"
# تجربة القراءة: كم جدول بالنسخة
TABLES=$(docker exec -i "$DB_CONTAINER" pg_restore --list < "$WORK/db.dump" 2>/dev/null | grep -c " TABLE DATA " || true)
VERIFIED=false; VNOTE=""
if [ "${TABLES:-0}" -gt 0 ]; then VERIFIED=true; VNOTE="pg_restore --list قرا $TABLES جدول"; else warn "pg_restore ما قرا ولا جدول"; fi

# ٢) الملفات المرفوعة
HAS_FILES=false
if [ -n "$FILES_DIR" ] && [ -d "$FILES_DIR" ]; then
	tar czf "$WORK/files.tar.gz" -C "$FILES_DIR" . && HAS_FILES=true || warn "تعذّر أرشفة الملفات"
else
	warn "FILES_VOLUME_DIR مو مضبوط — الصور والملفات ما انحفظت"
fi
# ٣) إعدادات النشر
for f in docker-compose.yml .env Caddyfile; do [ -f "$ROOT/$f" ] && cp "$ROOT/$f" "$WORK/"; done

NAME="alamani_$TS.tar.gz"
tar czf "$BACKUP_DIR/$NAME" -C "$WORK" --exclude=dump.err . || fail "تعذّر تجميع الأرشيف"
ENC=false
if [ -n "${BACKUP_PASSPHRASE:-}" ]; then
	gpg --batch --yes --pinentry-mode loopback --passphrase "$BACKUP_PASSPHRASE" -c "$BACKUP_DIR/$NAME" && rm -f "$BACKUP_DIR/$NAME" && NAME="$NAME.gpg" && ENC=true || fail "التشفير فشل"
else
	warn "النسخة مو مشفّرة — حط BACKUP_PASSPHRASE بـ.env"
fi
SIZE=$(stat -c %s "$BACKUP_DIR/$NAME")

# ٤) برّا السيرفر
OFF=false; TARGET=""
if [ -n "${BACKUP_RCLONE_REMOTE:-}" ]; then
	if [ "$ENC" != true ]; then warn "ما انرفعت برّا لأنها مو مشفّرة"
	elif rclone copy "$BACKUP_DIR/$NAME" "$BACKUP_RCLONE_REMOTE" >/dev/null 2>&1; then OFF=true; TARGET="$BACKUP_RCLONE_REMOTE"
	else warn "الرفع لـ$BACKUP_RCLONE_REMOTE فشل"; fi
else
	warn "ماكو نسخة برّا السيرفر — حط BACKUP_RCLONE_REMOTE"
fi

# ٥) التنظيف: الأقدم من KEEP_DAYS (النسخ بس، بهالمجلد بس)
find "$BACKUP_DIR" -maxdepth 1 -name 'alamani_*.tar.gz*' -mtime +"$KEEP_DAYS" -delete
KEPT=$(find "$BACKUP_DIR" -maxdepth 1 -name 'alamani_*.tar.gz*' | wc -l)

record true "$NAME" "$SIZE" "${TABLES:-0}" $ENC $OFF "$TARGET" $HAS_FILES "$KEPT" $VERIFIED "$VNOTE" ""
echo "✅ $NAME ($SIZE بايت، $TABLES جدول) — محفوظة $KEPT"
