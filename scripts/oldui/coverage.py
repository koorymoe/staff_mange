#!/usr/bin/env python3
"""تغطية الواجهة القديمة على v2: كل مسار تطلبه oldweb/src ← محوّل بـoldui / إله تطبيق بـv2 (يحتاج محوّل) / ما إله مقابل.
التشغيل: python3 scripts/oldui/coverage.py > docs/OLD-UI-ON-V2.md (من جذر المستودع)."""
import re, os, collections

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
SRC = os.path.join(ROOT, 'oldweb', 'src')
OLDUI = os.path.join(ROOT, 'server', 'internal', 'apps', 'oldui')

# أول جزء من مسار القديم ← تطبيق v2 اللي يقابله ('' = ما إله مقابل بـv2 هسه — قرار المالك)
APP = {
 'auth': 'accounts', 'me': 'profile', 'employees': 'accounts/employment', 'permissions': 'authz', 'core': 'authz',
 'attendance': 'attendance', 'work-schedule': 'attendance', 'attendance-icon-requests': 'attendance', 'presence': 'attendance', 'late-audit': 'attendance',
 'leaves': 'leaves', 'remote-hours': 'remotehours', 'notifications': 'notifications', 'announcements': 'announcements',
 'org': 'org/orgdesk', 'departments': 'org', 'department-heads': 'org', 'duties': 'org',
 'bookings': 'bookings', 'customers': 'customers', 'vip-customers': 'customers', 'duplicate-candidates': 'customers', 'booking-delete-requests': 'bookings',
 'services': 'services', 'service-prices': 'services', 'skills': 'services', 'service-managers': 'services',
 'inventory': 'tools/stock', 'store-tools': 'tools', 'team-inventory': 'tools', 'products': 'stock', 'materials': 'stock',
 'vehicles': 'fleet', 'vehicle-missions': 'fleet', 'vehicle-bookings': 'fleet', 'vehicle-incidents': 'fleet', 'vehicle-parts': 'fleet', 'car-wash': 'fleet',
 'gps': 'gps', 'projects': 'projects', 'project-payments': 'projects', 'project-work-types': 'projects', 'progress-reports': 'projects',
 'quotations': 'quotations', 'quotation-terms': 'quotations', 'quotation-by-project': 'quotations',
 'funds': 'finance', 'finance': 'finance', 'expenses': 'finance', 'leader-invoices': 'finance', 'audit-issues': 'finance', 'internal-backfill': 'finance', 'credits': 'finance',
 'procurement': 'purchasing', 'product-requests': 'purchasing', 'product-procurements': 'purchasing', 'suppliers': 'purchasing', 'tech-suppliers': 'purchasing',
 'supplier-relations': 'purchasing', 'procurement-standards': 'purchasing', 'procurement-policy': 'purchasing', 'procurement-quotes': 'purchasing',
 'procurement-monthly': 'purchasing', 'procurement-bias': 'purchasing', 'procurement-alerts': 'purchasing',
 'complaints': 'quality', 'quality': 'quality', 'quality-follow-ups': 'quality', 'workplace-issues': 'quality',
 'solar': 'solar', 'training': 'training', 'training-programs': 'training', 'training-center': 'training',
 'kpi': 'evaluation', 'kpi-criteria': 'evaluation', 'staff-score': 'evaluation', 'staff-ratings': 'evaluation', 'performance-reviews': 'evaluation',
 'crew-ratings': 'evaluation', 'smart-kpi': 'evaluation', 'peer': 'evaluation', 'staff-points': 'evaluation', 'employee-stats': 'evaluation',
 'monitor-reviews': 'evaluation', 'justifications': 'evaluation',
 'design-forms': 'design', 'design-form': 'design', 'design-assets': 'design', 'letters': 'letters', 'manager-requests': 'requests', 'staff-requests': 'requests',
 'it': 'itassets', 'device-maintenance': 'repairs', 'media': 'media', 'privacy-policy': 'regulations', 'discipline': 'regulations', 'discipline-record': 'regulations',
 'network-cost': 'costcalc', 'decor-rates': 'costcalc', 'system-price-catalog': 'costcalc', 'geo': 'geo', 'achievements': 'evaluation',
 'dashboard': 'desk', 'stats': 'desk', 'stats-management': 'desk', 'owner': 'desk', 'system': 'system', 'files': 'files',
 'paperwork': 'bookings', 'work-reports': 'bookings', 'missions': 'bookings', 'extra-tasks': 'requests', 'checklists': 'bookings', 'revisits': 'bookings',
 'surveys': 'bookings', 'survey-photos': 'bookings', 'booking-survey-reports': 'bookings', 'service-studies': 'services', 'free-work-reasons': 'bookings',
 'coordination-alerts': 'bookings', 'cart': 'bookings', 'tech-contact': 'bookings', 'location-pings': 'fleet', 'locate': 'fleet', 'field-map': 'bookings',
 'company-location': 'attendance', 'tech-showcase': 'media', 'exhibitions': 'media',
 'action-plans': 'devplans', 'company-network': 'attendance', 'daily-reports': 'bookings', 'design-files': 'design', 'design-sections': 'design',
 'design-sets': 'design', 'plan-sets': 'design', 'plan-files': 'design', 'field-timing': 'bookings', 'fuel-cards': 'fleet', 'vehicle-drivers': 'fleet',
 'ideas': 'ideas', 'late-excuses': 'attendance', 'late-invoices': 'finance', 'vouchers': 'finance', 'maintenance-contracts': 'contracts',
 'maintenance-due': 'contracts', 'meeting-requests': 'requests', 'project-candidates': 'projects', 'project-monitor-actions': 'projects',
 'project-quote-watch': 'projects', 'quotation-templates': 'quotations', 'quotation-annex-templates': 'quotations', 'rework': 'quality',
 'route-plan': 'bookings', 'job-duration-estimate': 'bookings', 'service-invoice-options': 'services', 'sla': 'bookings', 'solar-inquiries': 'solar',
 'tool-custody': 'tools', 'wa': 'whatsapp', 'work-type-images': 'projects', 'score-reviews': 'evaluation', 'negligence': 'evaluation',
 'profile-surveys': 'profile', 'integrity': 'evaluation', 'push': 'notifications',
}
NONE = {'ai': 'الذكاء (ماتركس والوكلاء القدماء)', 'matrix': 'ماتركس', 'matrix-courier': 'ماتركس', 'matrix-selfcheck': 'ماتركس', 'matrix-score': 'ماتركس',
        'secretary': 'السكرتير', 'assistant': 'المساعد', 'telegram-links': 'بوت التلغرام', 'bot-reports': 'بوت التلغرام', 'security': 'الأمان (الأجهزة)',
        'public': 'صفحات عامة', 'drill': 'التمرين', 'monitor': 'مكتب المراقب القديم', 'monitor-desk': 'مكتب المراقب القديم', 'customer-app': 'تطبيق الزبائن القديم (v2 إله customer/ منفصل)', 'voice': 'الأوامر الصوتية'}

head = re.compile(r"""(?:\brequest|\bapiRequest|\bfetchJson)\s*(?:<[^()]*?>)?\(\s*([`'"])""")
meth_re = re.compile(r"""^\s*,\s*\{[^{}]*?method:\s*['"](\w+)['"]""", re.S)

def literal(txt, i, q):
    """يقرا النص من بعد علامة الفتح q لحد سدّها — ويا ${...} المتداخلة (بيها علامات تنصيص)."""
    out, depth = [], 0
    while i < len(txt):
        c = txt[i]
        if depth == 0 and c == q:
            return ''.join(out), i + 1
        if q == '`' and txt.startswith('${', i) and depth == 0:
            depth, i = 1, i + 2
            out.append('{}')
            continue
        if depth:
            if c == '{': depth += 1
            elif c == '}': depth -= 1
            i += 1
            continue
        out.append(c)
        i += 1
    return ''.join(out), i

calls = collections.OrderedDict()
for dp, _, fs in os.walk(SRC):
    for f in fs:
        if not f.endswith(('.ts', '.tsx')) or '.test.' in f:
            continue
        txt = open(os.path.join(dp, f), encoding='utf-8').read()
        for m in head.finditer(txt):
            p, end = literal(txt, m.end(), m.group(1))
            if not p.startswith('/'):
                continue
            mm = meth_re.match(txt[end:end + 400])
            meth = (mm.group(1) if mm else 'GET').upper()
            p = re.sub(r'(\{\})+$', '', p.split('?')[0]) if p.split('?')[0].endswith('{}') and p.split('?')[0].count('/') == 1 else p.split('?')[0]
            p = p.rstrip('/') or '/'
            calls.setdefault((meth, p), set()).add(os.path.relpath(os.path.join(dp, f), SRC))

done = set()
for f in os.listdir(OLDUI):
    if f.endswith('.go'):
        for m in re.finditer(r'"(GET|POST|PUT|DELETE|PATCH) /api/v1/old(/[^"]*)"', open(os.path.join(OLDUI, f), encoding='utf-8').read()):
            done.add((m.group(1), re.sub(r'\{[^}]*\}', '{}', m.group(2))))
# والمسارات المسجّلة بحلقة (مثل مراحل الميدان) — من الخريطة المتولدة من الراوتر نفسه
_map = os.path.join(ROOT, 'docs', 'MAP.md')
if os.path.exists(_map):
    for m in re.finditer(r'(GET|POST|PUT|DELETE|PATCH) /api/v1/old(/[^`<\s]*)', open(_map, encoding='utf-8').read()):
        done.add((m.group(1), re.sub(r'\{[^}]*\}', '{}', m.group(2))))

def first(p):
    return p.strip('/').split('/')[0].split('{')[0]

rows = collections.defaultdict(list)
for (meth, p), files in calls.items():
    k = first(p)
    st = '✅' if (meth, p) in done else ('—' if k in NONE else ('🔧' if k in APP else '❓'))
    rows[k].append((st, meth, p))

tot = collections.Counter(st for v in rows.values() for st, _, _ in v)
print('# الواجهة القديمة على سيرفر v2 — الخطة والتغطية\n')
print('> طلب دازاي 12-10: الواجهة القديمة تبقى نفسها للموظفين، والباك اند يصير v2. **ماكو نشر على برود إلا بكلمته بعد ما يراجع.**')
print('> هذا الملف يتولد: `python3 scripts/oldui/coverage.py > docs/OLD-UI-ON-V2.md`.\n')
print('## كيف يشتغل\n')
print('- `oldweb/` = واجهة `avg` نفسها بتعديلين: `API_URL=/api/v1/old`، والدخول يمر بدخول v2. السيرفر يقدّمها بـ`WEB_DIR=oldweb/dist`.')
print('- تطبيق `oldui` = طبقة توافق: كل مسار قديم يتسجل **على فعل v2 الأصلي** وينادي مسار v2 الأصلي من الداخل (`fwd.go`) ويترجم الشكل بس —')
print('  فالصلاحية والنطاق والتدقيق والكتابة كلها من تطبيق v2 نفسه. التوافق ما يگدر يفتح شي ما يفتحه v2.')
print('- الصلاحيات من المنصب + اليدوي، مترجمة لأسماء القديم (`oldui/perms.go`) — القائمة تخفي الشاشة اللي ما إله.')
print('- الشاشة اللي ما إلها مقابل بـv2 تطلع للمالك بس لحد ما يقرر (تبقى / تنشال / تنبني بـv2).\n')
print('## الأرقام\n')
print(f"- ✅ محوّل: **{tot['✅']}**  ·  🔧 إله تطبيق بـv2 ويحتاج محوّل: **{tot['🔧']}**  ·  — ما إله مقابل بـv2 (قرارك): **{tot['—']}**  ·  ❓ ما مصنّف: **{tot['❓']}**")
print(f"- المجموع: **{sum(tot.values())}** مسار (من `oldweb/src`)\n")
print('## حسب القسم\n')
print('| القسم (القديم) | تطبيق v2 | ✅ | 🔧 | — | ❓ |')
print('|---|---|---|---|---|---|')
for k in sorted(rows, key=lambda k: -len(rows[k])):
    c = collections.Counter(st for st, _, _ in rows[k])
    print(f"| `{k}` | {APP.get(k) or NONE.get(k) or '?'} | {c['✅']} | {c['🔧']} | {c['—']} | {c['❓']} |")
print('\n## كل المسارات\n')
for k in sorted(rows):
    print(f"<details><summary><code>{k}</code> ({len(rows[k])})</summary>\n")
    for st, meth, p in sorted(rows[k], key=lambda x: (x[2], x[1])):
        print(f"- {st} `{meth} {p}`")
    print('\n</details>\n')
