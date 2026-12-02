#!/bin/sh
# نسخ احتياطي يومي لقاعدة البيانات والمرفقات، ثم اختبار استعادة فعلي في قاعدة منفصلة (restore_check):
# - تُستعاد النسخة، وتُقارن أعداد الكتب والمرفقات بالقاعدة الحية لحظة النسخ.
# - يُفك أرشيف المرفقات، وتُحسب بصمة كل مرفق حالي (غير متلف) وتُقارن ببصمته المسجّلة في القاعدة المستعادة.
# النتيجة سطر في restore-check.log: OK أو FAILED مع السبب. النسخ الأقدم من BACKUP_KEEP_DAYS تُحذف.
# لا يكتب شيئاً في القاعدة الحية؛ restore_check قاعدة مؤقتة تُحذف وتُنشأ في كل دورة.
set -u

DIR=/backups
KEEP="${BACKUP_KEEP_DAYS:-14}"
EVERY="${BACKUP_EVERY_SECONDS:-86400}"
export PGHOST=db PGUSER="$POSTGRES_USER" PGPASSWORD="$POSTGRES_PASSWORD"
LOG="$DIR/restore-check.log"

log() { echo "$(date '+%Y-%m-%d %H:%M:%S') $*" | tee -a "$LOG"; }

count() { psql -d "$1" -Atc "$2" 2>/dev/null || echo "?"; }

cycle() {
  stamp=$(date +%Y%m%d-%H%M%S)
  db="$DIR/db-$stamp.dump"
  media="$DIR/media-$stamp.tar.gz"
  letters_live=$(count "$POSTGRES_DB" "select count(*) from archive_archiveletter")
  files_live=$(count "$POSTGRES_DB" "select count(*) from archive_archivefile")
  pg_dump -d "$POSTGRES_DB" -Fc -f "$db" || { log "FAILED $stamp pg_dump"; return; }
  tar -C /media -czf "$media" . || { log "FAILED $stamp media tar"; return; }

  # --- اختبار الاستعادة ---
  dropdb --if-exists restore_check && createdb restore_check || { log "FAILED $stamp cannot create restore_check"; return; }
  pg_restore -d restore_check --no-owner --no-privileges "$db" >/dev/null 2>&1
  letters_back=$(count restore_check "select count(*) from archive_archiveletter")
  files_back=$(count restore_check "select count(*) from archive_archivefile")
  if [ "$letters_back" = "?" ] || [ "$letters_back" -lt "$letters_live" ] || [ "$files_back" -lt "$files_live" ]; then
    log "FAILED $stamp counts live=$letters_live/$files_live restored=$letters_back/$files_back"
    return
  fi
  work=$(mktemp -d)
  tar -C "$work" -xzf "$media"
  bad=0; checked=0
  psql -d restore_check -Atc "select file, sha256 from archive_archivefile where purged_at is null and file <> ''" > "$work/.expected"
  while IFS='|' read -r name sum; do
    checked=$((checked + 1))
    actual=$(sha256sum "$work/archive-private/$name" 2>/dev/null | cut -d' ' -f1)
    [ "$actual" = "$sum" ] || bad=$((bad + 1))
  done < "$work/.expected"
  rm -rf "$work"
  dropdb --if-exists restore_check
  if [ "$bad" -gt 0 ]; then
    log "FAILED $stamp files $bad/$checked mismatched or missing"
  else
    log "OK $stamp letters=$letters_back files=$files_back verified=$checked size=$(du -h "$db" | cut -f1)+$(du -h "$media" | cut -f1)"
  fi

  find "$DIR" -name 'db-*.dump' -mtime +"$KEEP" -delete
  find "$DIR" -name 'media-*.tar.gz' -mtime +"$KEEP" -delete
}

until pg_isready -q; do sleep 5; done
while true; do
  cycle
  [ "${BACKUP_ONCE:-}" = "1" ] && exit 0
  sleep "$EVERY"
done
