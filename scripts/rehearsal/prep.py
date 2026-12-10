# تجهيز الجديد قبل استيراد بيانات القديم (محلياً) — نفس خطوات البروفة، من شاشات المالك (API) بس، ولا كتابة بالقاعدة.
# التشغيل: BASE=http://localhost:8080/api/v1 python3 scripts/rehearsal/prep.py ~/Downloads/avg-export-….zip
# يسوي: يفعّل الهيكل الجديد (إذا ماكو هيكل مفعّل)، أنواع الحجز (install, maint)، نوع الشكوى «أخرى»،
# وكل خدمة من 12_services.csv بالـZIP ما إلها مقابل بالجديد ← تنضاف بنفس الاسم (الأسعار ما تنشأ — تنعرّف بعدين).
# يتكرر بأمان: الموجود ما ينعاد.
import sys, os, csv, io, zipfile
zpath = sys.argv[1] if len(sys.argv) > 1 else ''
if not zpath or not os.path.exists(zpath):
    sys.exit('اكتب مسار ملف التصدير: python3 prep.py <avg-export.zip>')
sys.argv = ['x']
exec(open(os.path.join(os.path.dirname(os.path.abspath(__file__)), 'client.py')).read())
if os.environ.get('BASE'): BASE = os.environ['BASE']
o = S('owner', os.environ.get('OWNER_PASSWORD', 'Amani-try-2026'))
if o.code != 200:
    sys.exit('ما گدرت أدخل بحساب المالك (%s) — تأكد من OWNER_PASSWORD والسيرفر شغال' % o.code)

# ١) الهيكل
c, vs = o.call('GET', '/org/versions')
vs = vs if isinstance(vs, list) else vs.get('versions', [])
if any(v.get('status') == 'active' for v in vs):
    print('✓ الهيكل: أكو هيكل مفعّل')
else:
    c, r = o.call('POST', '/org/versions/blueprint', {'name': 'الهيكل الجديد'})
    vid = r.get('id') or r.get('versionId') or (r.get('version') or {}).get('id')
    c2, r2 = o.call('POST', '/org/versions/%s/activate' % vid, {})
    print('✓ الهيكل: انبنى وانفعّل' if c2 == 200 else '✗ الهيكل: %s %s / %s %s' % (c, str(r)[:120], c2, str(r2)[:120]))

# ٢) القوائم
for kind, items in [('booking_kinds', [('install', 'تنصيب'), ('maint', 'صيانة')]), ('complaint_types', [('other', 'أخرى')])]:
    for code, name in items:
        c, r = o.call('POST', '/settings/manage/' + kind, {'code': code, 'nameAr': name})
        print(('✓' if c in (200, 201, 409) else '✗'), kind, code, '' if c in (200, 201, 409) else str(r)[:120])

# ٣) الخدمات بنفس أسماء القديم
with zipfile.ZipFile(zpath) as z:
    f = next((n for n in z.namelist() if n.endswith('12_services.csv')), None)
    rows = list(csv.DictReader(io.StringIO(z.read(f).decode('utf-8-sig')))) if f else []
c, have = o.call('GET', '/services')
have = have if isinstance(have, list) else have.get('services', have.get('items', []))
names = {(s.get('nameAr') or s.get('name_ar') or '').strip().lower() for s in have}
codes = {(s.get('code') or '') for s in have}
added, n = 0, 0
for row in rows:
    nm = ' '.join((row.get('name') or '').split())
    if not nm or nm.lower() in names or (row.get('v2_service_code') or '').lower() in codes - {''}:
        continue
    while True:
        n += 1
        code = 'old%02d' % n
        if code not in codes: break
    cat = 'network' if 'شبك' in nm else 'other'
    c, r = o.call('POST', '/services', {'code': code, 'nameAr': nm, 'category': cat})
    if c in (200, 201):
        added += 1; names.add(nm.lower()); codes.add(code)
    else:
        print('✗ خدمة', nm, c, str(r)[:120])
print('✓ الخدمات: انضافت %d من %d (الباقي موجود)' % (added, len(rows)))
print('\nهسه ارجع لـ«استيراد البيانات»، ارفع نفس الـZIP واضغط «افحص».')
