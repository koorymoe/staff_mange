# مقترح الأدوار (docs/ROLES-PROPOSAL.md) — اعتمده دازاي 12-10 للبروفة.
# ينشئ الأدوار ويربطها بمناصب الهيكل المفعّل (بالوحدة ونوع المنصب) من شاشات المالك (API) — ولا كتابة مباشرة بالقاعدة.
# «نطاق الشركة» بالمقترح = «وحدته وما تحتها» هنا، لأن المنصب ما ياخذ نطاق الشركة (المنح المباشرة بس).
# التشغيل: BASE=http://localhost:8090/api/v1 python3 roles.py
import sys, os; sys.argv = ['x']
exec(open(os.path.join(os.path.dirname(os.path.abspath(__file__)), 'client.py')).read())
if os.environ.get('BASE'): BASE = os.environ['BASE']
o = S('owner', os.environ.get('OWNER_PASSWORD', 'Amani-try-2026'))

BASIC = ['services.view', 'stock.catalog', 'geo.view', 'quality.report', 'org.view']
COORD = ['bookings.coordinate', 'bookings.manage', 'bookings.view', 'customers.view', 'customers.manage', 'customers.request_merge', 'quotations.create']
SALES = ['bookings.manage', 'bookings.view', 'customers.view', 'customers.manage', 'customers.request_vip', 'quotations.create', 'quotations.own']
ACCT = ['finance.audit', 'finance.vouchers', 'projects.confirm_payments', 'payroll.totals']
ACCT_HEAD = ACCT + ['finance.approve', 'finance.petty', 'finance.revenue']
QUAL = ['quality.handle', 'quality.view', 'bookings.view', 'customers.view']
QUAL_HEAD = QUAL + ['quality.reassign', 'quality.manage_settings']
STORE = ['tools.store', 'tools.kits', 'stock.view', 'stock.move', 'stock.products', 'purchasing.handle']
PURCH = ['purchasing.handle', 'purchasing.suppliers_company', 'purchasing.reports', 'stock.view']
TECH = ['bookings.technicians', 'purchasing.suppliers_tech']
MONITOR = ['finance.monitor', 'purchasing.monitor', 'projects.monitor', 'evaluation.monitor', 'quality.view', 'bookings.view']
PROJ_ENG = ['projects.own', 'quotations.create', 'quotations.own']
PROJ_CREW = ['projects.crew']
SUPER = ['attendance.view', 'leaves.view', 'leaves.request_for', 'evaluation.team', 'profile.view', 'workflow.decide', 'workflow.monitor']
DIV = SUPER + ['attendance.manage_schedules', 'evaluation.confirm', 'evaluation.view', 'org.view_history', 'org.assign_position']
OPS = DIV + ['bookings.reopen', 'bookings.settings', 'projects.all', 'quotations.all', 'customers.undo_merge']
GM = ['finance.revenue', 'evaluation.view', 'purchasing.reports', 'projects.all']

ROLES = {
    'p_basic': ('أساسي لكل موظف', BASIC), 'p_coord_sales': ('المنسّق والمبيعات', sorted(set(COORD + SALES))),
    'p_acct': ('المحاسب', ACCT), 'p_acct_head': ('رئيس الحسابات', ACCT_HEAD), 'p_quality': ('الجودة', QUAL), 'p_quality_head': ('رئيس الجودة', QUAL_HEAD),
    'p_store': ('المخازن', STORE), 'p_purchasing': ('المشتريات', PURCH), 'p_store_purch': ('المشتريات والمخزن', sorted(set(STORE + PURCH))),
    'p_tech': ('التقنيين', TECH), 'p_monitor': ('المراقب', MONITOR),
    'p_proj_eng': ('مهندس المشاريع', PROJ_ENG), 'p_proj_head': ('رئيس المشاريع', sorted(set(PROJ_ENG + PROJ_CREW))),
    'p_super': ('المسؤول المباشر', SUPER), 'p_div': ('مدير الإدارة ونائبه', DIV), 'p_ops': ('مدير العمليات', OPS), 'p_gm': ('الإدارة العامة', GM),
}
MEMBER, HEADS = ['unit_member'], ['unit_manager', 'unit_deputy']
# (الوحدة، أنواع المناصب، الدور، النطاق)
LINKS = [
    ('الحجوزات والتنسيق', MEMBER + HEADS, 'p_coord_sales', 'subtree'),
    ('الحسابات', MEMBER, 'p_acct', 'subtree'), ('الحسابات', HEADS, 'p_acct_head', 'subtree'),
    ('متابعة الجودة والشكاوي', MEMBER, 'p_quality', 'subtree'), ('متابعة الجودة والشكاوي', HEADS, 'p_quality_head', 'subtree'),
    ('الجودة', ['division_manager', 'deputy_division_manager'], 'p_quality_head', 'subtree'),
    ('المشتريات والمخزن', MEMBER + HEADS, 'p_store_purch', 'subtree'),
    ('العُدد والمركبات', MEMBER + HEADS, 'p_store', 'subtree'),
    ('التقنيين والخدمات', MEMBER + HEADS, 'p_tech', 'subtree'),
    ('مراقبة الوحدات', MEMBER + HEADS, 'p_monitor', 'subtree'), ('الرقابة', MEMBER + HEADS, 'p_monitor', 'subtree'),
    ('إدارة المشاريع', MEMBER, 'p_proj_eng', 'subtree'), ('إدارة المشاريع', HEADS, 'p_proj_head', 'subtree'),
    ('العمليات', ['division_manager', 'deputy_division_manager'], 'p_ops', 'subtree'),
    ('الإدارة', ['division_manager', 'deputy_division_manager'], 'p_gm', 'subtree'),
]
KIND_LINKS = [  # بنوع المنصب (كل الوحدات)
    (['unit_member', 'unit_deputy', 'unit_manager', 'division_manager', 'deputy_division_manager'], 'p_basic', 'unit'),
    (['unit_manager', 'unit_deputy'], 'p_super', 'unit'),
    (['division_manager', 'deputy_division_manager'], 'p_div', 'subtree'),
]

c, acts = o.call('GET', '/authz/actions')
known = {a['code'] for a in acts}
c, rl = o.call('GET', '/authz/roles')
have = {r['code']: r['id'] for r in rl if r.get('active')}
ids, skipped = {}, {}
for code, (name, actions) in ROLES.items():
    good = [a for a in actions if not known or a in known]
    miss = sorted(set(actions) - set(good))
    if miss: skipped[code] = miss
    if code in have: ids[code] = have[code]; continue
    while True:
        c, r = o.call('POST', '/authz/roles', {'code': code, 'nameAr': name, 'actions': good})
        if c == 201: ids[code] = r['id']; break
        err = str(r.get('error', ''))
        bad = [a for a in good if a in err]
        if not bad: print('دور', code, c, err); break
        good = [a for a in good if a not in bad]; skipped.setdefault(code, []).extend(bad)

c, tree = o.call('GET', '/org/tree')
units = [tree['root']]
pos = []  # (unit name, kind, id)
def walk(us):
    for u in us:
        for p in u.get('positions') or []:
            pos.append((u.get('nameAr'), p.get('kindCode'), p['id']))
        walk(u.get('children') or [])
walk(units)
c, pr = o.call('GET', '/authz/position-roles')
linked = {(x.get('positionId'), x.get('kindCode'), x.get('roleId')) for x in pr}
n = 0
for unit, kinds, role, scope in LINKS:
    for un, k, pid in pos:
        if un == unit and k in kinds and role in ids and (pid, None, ids[role]) not in linked:
            c, r = o.call('POST', '/authz/position-roles', {'positionId': pid, 'roleId': ids[role], 'scope': scope})
            n += c == 201
            if c != 201: print('ربط', unit, k, role, c, r)
for kinds, role, scope in KIND_LINKS:
    for k in kinds:
        if role in ids and (None, k, ids[role]) not in linked:
            c, r = o.call('POST', '/authz/position-roles', {'kindCode': k, 'roleId': ids[role], 'scope': scope})
            n += c == 201
            if c != 201: print('ربط نوع', k, role, c, r)
print('أدوار', len(ids), 'روابط جديدة', n, 'مناصب', len(pos))
for k, v in skipped.items(): print('ما انحطت بالدور', k, v)
