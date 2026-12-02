#!/usr/bin/env bash
# «اقتران السكنر» على لينكس: يطلب من الخدمة رمز اقتران جديداً ويعرضه، ثم ينتظر Enter حتى لا تُغلق النافذة.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$HERE" || exit 1
"$HERE/.venv/bin/python" -m asbat_scanner pair
echo
read -r -p "اضغط Enter للإغلاق… " _
