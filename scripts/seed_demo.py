"""بيانات تجريبية لعرض النظام على العميد: حسابات، ومخزن ومواد، وذمم، ومسار إجازة، ومهمة.

يعمل من خلال واجهة النظام البرمجية (API) كأي مستخدم، فتسري كل قواعد الصلاحيات والتدقيق.
آمن للتكرار: ما أُنشئ سابقاً يُترك ولا يُكرَّر.

قبل التشغيل يجب أن يكون في النظام (كما هو في نظامنا الفعلي):
  الهيكل التنظيمي المعتمد (load_structure)، ونوع انتماء «أساسي»، وأدوار المخزن (setup_inventory_roles)،
  ورموز الصلاحيات، وحساب مدير عام (superuser) برقم وظيفي.

التشغيل (والخادم يعمل):
  python scripts/seed_demo.py --admin <الرقم الوظيفي للمدير العام>
  اختياري: --url http://localhost:8000   --password-for-demo <كلمة مرور الحسابات التجريبية>
كلمة مرور المدير تُطلب ولا تُكتب في أي مكان.
"""

import argparse
import datetime
import getpass
import json
import sys
import time
import urllib.error
import urllib.request

TODAY = datetime.date.today()
YEAR_START = f"{TODAY.year}-01-01"

# الحسابات التجريبية: (الرقم الوظيفي، الاسم الأول، اللقب، الاسم الظاهر، رمز الوحدة)
PEOPLE = [
    ("7001", "شاكر", "(تجريبي)", "د. شاكر — العميد (تجريبي)", "ASBAT-DEAN"),
    ("7002", "همام", "(تجريبي)", "د. همام — رئيس شعبة تقنيات المعلومات (تجريبي)", "ASBAT-ADM-IT"),
    ("7003", "علي", "الساعدي", "علي الساعدي — أمين المخزن", "ASBAT-ADM-IT"),
    ("7004", "مصطفى", "الشمري", "مصطفى الشمري — الموارد البشرية", "ASBAT-ADM-HR"),
    ("7005", "زينب", "الربيعي", "زينب الربيعي", "ASBAT-ADM-IT"),
    ("7006", "حسين", "التميمي", "حسين التميمي", "ASBAT-ADM-IT"),
    ("7007", "نور", "الخفاجي", "نور الخفاجي", "ASBAT-ADM-HR"),
    ("7008", "علاء", "(تجريبي)", "د. علاء — معاون العميد للشؤون العلمية (تجريبي)", "ASBAT-SCI"),
    ("7009", "رنا", "الحسيني", "رنا الحسيني — موظفة الصادرة والواردة", "ASBAT-MAIL"),
]
DEAN, IT_HEAD, KEEPER, HR, ZAINAB, HUSSEIN, NOOR, SCI, ARCHIVE = (row[0] for row in PEOPLE)

# المواد: (الاسم، رمز الفئة القائمة، حد إعادة الطلب، الكمية الداخلة، الكلفة)
ITEMS = [
    ("حاسوب محمول Dell Latitude (تجريبي)", "13403", 2, 5, 1150000),
    ("حاسوب مكتبي HP ProDesk (تجريبي)", "13403", 2, 4, 950000),
    ("شاشة 24 بوصة (تجريبي)", "13403", 3, 6, 175000),
    ("طابعة ليزرية HP (تجريبي)", "13404", 1, 3, 320000),
    ("كرسي مكتب دوّار (تجريبي)", "13401", 4, 10, 120000),
    ("مكتب موظف خشبي (تجريبي)", "13401", 2, 6, 250000),
    ("ورق طباعة A4 (تجريبي)", "13405", 30, 80, 7500),
    ("أقلام جاف زرقاء (تجريبي)", "13405", 10, 25, 6000),
    ("حبر طابعة HP (تجريبي)", "13405", 4, 8, 55000),
]


class Api:
    def __init__(self, url, number, password):
        self.url, self.token = url.rstrip("/"), None
        status, body = self.call("POST", "/api/auth/token/", {
            "login_method": "identifier", "user_type": "employee", "identifier": number, "password": password})
        if status != 200:
            sys.exit(f"تعذّر دخول {number}: {body}")
        self.token = body["access"]
        pending = self.call("GET", "/api/auth/policies/")[1] or []
        if pending:  # الحساب التجريبي يوافق على سياسات الاستخدام كما يفعل المستخدم عند أول دخول
            self.call("POST", "/api/auth/policies/accept/", {"policies": [row["id"] for row in pending]})

    def call(self, method, path, body=None):
        headers = {"Content-Type": "application/json"}
        if self.token:
            headers["Authorization"] = "Bearer " + self.token
        data = json.dumps(body).encode() if body is not None else None
        for _attempt in range(30):
            request = urllib.request.Request(self.url + path, data=data, headers=headers, method=method)
            try:
                with urllib.request.urlopen(request) as response:
                    return response.status, json.loads(response.read() or b"null")
            except urllib.error.HTTPError as error:
                if error.code == 429:  # الدخول المتكرر يُبطَّأ عمداً؛ ننتظر ونعيد
                    time.sleep(4)
                    continue
                text = error.read().decode()
                try:
                    return error.code, json.loads(text)
                except ValueError:
                    return error.code, text[:300]
        return 429, "throttled"

    def rows(self, path):
        status, body = self.call("GET", path)
        if status != 200:
            return []
        return body["results"] if isinstance(body, dict) and "results" in body else body


def workflow(admin, code, subject, name, steps, transitions, positions=None):
    """Draft, fill and publish a workflow unless one with this code exists. steps: (code, name, type, strategy, unit)."""
    if any(row.get("code") == code for row in admin.rows("/api/workflow/manage/definitions/")):
        return
    definition = step(f"مسار «{name}»", admin.call("POST", "/api/workflow/manage/definitions/", {
        "code": code, "subject_type": subject, "name_en": code, "name_ar": name, "withdraw_policy": "BEFORE_WORK"}))
    if not definition:
        return
    base = f"/api/workflow/manage/definitions/{definition['id']}"
    for order, (key, label, kind, strategy, unit) in enumerate(steps):
        body = {"code": key, "name_en": key, "name_ar": label, "step_type": kind, "assignment_strategy": strategy, "order": order}
        if unit:
            body["unit"] = unit
        if positions and key in positions:
            body["position"] = positions[key]
        admin.call("POST", f"{base}/steps/", body)
    ids = {row["code"]: row["id"] for row in admin.call("GET", f"{base}/")[1]["steps"]}
    for source, target, action in transitions:
        admin.call("POST", f"{base}/transitions/", {"from_step": ids[source], "to_step": ids[target], "action": action,
                                                    "requires_comment": action in ("REJECT", "RETURN")})
    step(f"نشر «{name}»", admin.call("POST", f"{base}/publish/"))


def step(label, result, ok=(200, 201)):
    status, body = result
    if status in (200, 201) and status in ok:
        print(f"  ✓ {label}")
        return body
    if status in ok:  # 400 مقبول هنا: غالباً موجود مسبقاً؛ نطبع السبب حتى لا يُخفى رفضٌ حقيقي
        print(f"  • {label}: لم يُنفَّذ — {json.dumps(body, ensure_ascii=False)[:200]}")
        return None
    print(f"  ✗ {label}: {status} {json.dumps(body, ensure_ascii=False)[:300]}")
    return None


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--admin", required=True, help="الرقم الوظيفي للمدير العام")
    parser.add_argument("--url", default="http://localhost:8000")
    parser.add_argument("--password-for-demo", default="Asbat#Demo2026", help="كلمة مرور الحسابات التجريبية")
    args = parser.parse_args()
    demo_password = args.password_for_demo
    admin = Api(args.url, args.admin, getpass.getpass("كلمة مرور المدير العام: "))

    units = {row["code"]: row["id"] for row in admin.rows("/api/organisation/units/?page_size=500")}
    missing = {row[4] for row in PEOPLE} - set(units)
    if missing or "ASBAT-ADM" not in units:
        sys.exit(f"الهيكل التنظيمي ناقص (الوحدات: {sorted(missing)}). حمّله أولاً بـ load_structure.")

    print("1) الحسابات")
    users = {row["employee_number"]: row["id"] for row in admin.rows("/api/accounts/users/?page_size=500")
             if row.get("employee_number")}
    for index, (number, first, last, shown, _unit) in enumerate(PEOPLE):
        if number not in users:
            body = step(f"حساب {shown} ({number})", admin.call("POST", "/api/accounts/users/", {
                "username": f"demo.{number}", "password": demo_password, "first_name": first, "last_name": last,
                "display_name": shown, "employee_number": number, "user_types": ["employee"],
                "phone": "0770200%04d" % (index + 1)}))
            if body:
                users[number] = body["id"]
    if len(users.keys() & {row[0] for row in PEOPLE}) < len(PEOPLE):
        sys.exit("لم تُنشأ كل الحسابات؛ راجع الأخطاء أعلاه.")

    print("2) الانتماء للوحدات والمناصب")
    primary = [row["id"] for row in admin.rows("/api/organisation/membership-types/") if row.get("is_primary")]
    if not primary:
        sys.exit("لا يوجد نوع انتماء أساسي؛ أضفه من لوحة الإدارة أولاً.")
    for number, *_rest, unit_code in PEOPLE:
        step(f"انتماء {number}", admin.call("POST", "/api/organisation/memberships/", {
            "user": users[number], "organisation_unit": units[unit_code], "membership_type": primary[0],
            "start_date": YEAR_START}), ok=(200, 201, 400))
    positions = admin.rows("/api/organisation/positions/?page_size=500")

    def leadership(unit_code):
        return next((row for row in positions if row.get("unit") == units[unit_code] and row.get("is_leadership")), None)

    if leadership("ASBAT-ADM-IT") is None:
        step("منصب رئيس شعبة تقنيات المعلومات", admin.call("POST", "/api/organisation/positions/", {
            "code": "ASBAT-ADM-IT-HEAD", "name_en": "Head of IT Division", "name_ar": "رئيس شعبة تقنيات المعلومات",
            "unit": units["ASBAT-ADM-IT"], "is_leadership": True,
            "parent": (leadership("ASBAT-ADM") or {}).get("id")}))
        positions = admin.rows("/api/organisation/positions/?page_size=500")
    for number, unit_code in ((DEAN, "ASBAT-DEAN"), (IT_HEAD, "ASBAT-ADM-IT"), (SCI, "ASBAT-SCI")):
        seat = leadership(unit_code)
        if seat:
            step(f"تكليف {number} بمنصب {seat.get('name_ar')}", admin.call("POST", "/api/organisation/assignments/", {
                "user": users[number], "position": seat["id"], "start_date": str(TODAY)}), ok=(200, 201, 400))

    print("3) الأدوار والصلاحيات")
    roles = {row["code"]: row["id"] for row in admin.rows("/api/authorization/roles/?page_size=500")}
    permissions = {row["code"]: row["id"] for row in admin.rows("/api/authorization/permissions/?page_size=1000")}
    organisation = admin.rows("/api/organisation/organisations/")[0]["id"]
    # أدوار المعاملات (مسارات العمل) غير موجودة كنماذج جاهزة، فتُنشأ هنا باسم تجريبي
    for code, name, codes in (
        ("demo-requester", "مقدّم معاملات (تجريبي)", ["workflow.start", "workflow.act", "workflow.view"]),
        ("demo-handler", "معالج معاملات (تجريبي)", ["workflow.act", "workflow.view", "leaves.view_request"]),
    ):
        if code not in roles:
            body = step(f"دور {name}", admin.call("POST", "/api/authorization/roles/", {
                "code": code, "name_en": code, "name_ar": name}))
            if body:
                roles[code] = body["id"]
                for permission in codes:
                    admin.call("POST", f"/api/authorization/roles/{body['id']}/grant/", {"permission": permissions[permission]})
    it_unit = units["ASBAT-ADM-IT"]
    grants = [
        (KEEPER, "inventory-keeper", "UNIT", it_unit),
        (IT_HEAD, "inventory-head", "SUBTREE", it_unit),
        (IT_HEAD, "procurement-officer", "SUBTREE", it_unit),
        (IT_HEAD, "demo-handler", "SUBTREE", it_unit),
        (DEAN, "inventory-viewer", "ORGANISATION", None),
        (DEAN, "demo-handler", "ORGANISATION", None),
        (HR, "hr-viewer", "SUBTREE", units["ASBAT-ADM"]),
        (KEEPER, "demo-handler", "UNIT", it_unit),  # خطوة «المخزن» في طلب صرف مادة
        (SCI, "demo-handler", "SUBTREE", units["ASBAT-SCI"]),  # خطوة «المعاون العلمي» في طلب التجهيز
        (HR, "hr-clerk", "SUBTREE", units["ASBAT-ADM"]),  # موظف الموارد البشرية يعدّل الملفات (وتعتمدها جهة أخرى)
        (ARCHIVE, "archive-clerk", "SUBTREE", units["ASBAT-MAIL"]),  # تسجيل الصادر والوارد
        (DEAN, "archive-reader", "ORGANISATION", None),  # العميد يطّلع على الأرشيف
        (DEAN, "hr-viewer", "ORGANISATION", None),  # العميد يطّلع على ملفات الموظفين (قراءة فقط)
        (HR, "demo-handler", "UNIT", units["ASBAT-ADM-HR"]),  # خطوة «الموارد البشرية» في طلبات الموارد البشرية
    ]
    grants += [(number, "demo-requester", "SELF", None) for number, *_rest in PEOPLE]
    grants += [(number, "procurement-requester", "ORGANISATION", None) for number, *_rest in PEOPLE]
    for number, role, scope, unit in grants:
        if role not in roles:
            print(f"  ✗ الدور {role} غير موجود؛ شغّل أوامر setup_* أولاً")
            continue
        body = {"role": roles[role], "user": users[number], "scope_type": scope}
        if scope == "ORGANISATION":
            body["organisation"] = organisation
        if unit:
            body["organisation_unit"] = unit
        step(f"{role} ← {number} ({scope})", admin.call("POST", "/api/authorization/assignments/", body), ok=(200, 201, 400))

    print("4) المخزن والمواد")
    categories = {row["code"]: row["id"] for row in admin.rows("/api/inventory/categories/?page_size=500")}
    piece = next((row["id"] for row in admin.rows("/api/inventory/units/?page_size=200") if row["code"] == "PIECE"), None)
    warehouses = {row["code"]: row["id"] for row in admin.rows("/api/inventory/warehouses/?page_size=200")}
    if "WH-DEMO" not in warehouses:
        keeper_profile = next(row["id"] for row in admin.rows(f"/api/inventory/people/?search=demo.{KEEPER}"))
        body = step("مخزن شعبة تقنيات المعلومات (تجريبي)", admin.call("POST", "/api/inventory/warehouses/", {
            "code": "WH-DEMO", "name_ar": "مخزن شعبة تقنيات المعلومات (تجريبي)", "organisation_unit": it_unit,
            "keeper": keeper_profile, "is_approved": True}))
        warehouses["WH-DEMO"] = body["id"]
    warehouse = warehouses["WH-DEMO"]
    existing = {row["name_ar"]: row["id"] for row in admin.rows("/api/inventory/items/?page_size=1000")}
    items = {}
    for name, category, reorder, _qty, _cost in ITEMS:
        if name in existing:
            items[name] = existing[name]
            continue
        body = step(f"مادة {name}", admin.call("POST", "/api/inventory/items/", {
            "name_ar": name, "category": categories[category], "unit": piece, "reorder_level": str(reorder),
            "is_approved": True}))
        if body:
            items[name] = body["id"]
    supplier = next((row["id"] for row in admin.rows("/api/inventory/suppliers/?page_size=200") if row["code"] == "SUP-DEMO"), None)
    if supplier is None:
        supplier = step("مورد تجريبي", admin.call("POST", "/api/inventory/suppliers/", {
            "code": "SUP-DEMO", "name_ar": "شركة الرافدين للحاسبات (تجريبية)", "phone": "07800000000",
            "is_approved": True}))["id"]
    method = next(row["id"] for row in admin.rows("/api/inventory/receipt-methods/") if row["code"] == "PURCHASE")

    keeper, head = Api(args.url, KEEPER, demo_password), Api(args.url, IT_HEAD, demo_password)
    documents = admin.rows(f"/api/inventory/documents/?warehouse={warehouse}&page_size=200")
    if not documents:
        print("5) إدخال المواد للمخزن (أمين المخزن يكتب، رئيس الشعبة يعتمد)")
        body = step("سند إدخال", keeper.call("POST", "/api/inventory/documents/", {
            "doc_type": "RECEIPT", "date": str(TODAY), "warehouse": warehouse, "receipt_method": method,
            "supplier": supplier, "reference_number": "DEMO-INV-1", "reference_date": str(TODAY),
            "lines": [{"item": items[name], "quantity": str(qty), "unit_cost": str(cost)}
                      for name, _c, _r, qty, cost in ITEMS]}))
        if body:
            step("اعتماد سند الإدخال", head.call("POST", f"/api/inventory/documents/{body['id']}/approve/"))

        print("6) تسليم مواد على ذمة الموظفين")
        people = {row["username"]: row["id"] for row in keeper.rows("/api/inventory/people/?page_size=500")}
        for holder, lines in (
            (ZAINAB, [("حاسوب محمول Dell Latitude (تجريبي)", 1), ("كرسي مكتب دوّار (تجريبي)", 1)]),
            (HUSSEIN, [("حاسوب مكتبي HP ProDesk (تجريبي)", 1), ("شاشة 24 بوصة (تجريبي)", 1), ("مكتب موظف خشبي (تجريبي)", 1)]),
            (IT_HEAD, [("حاسوب محمول Dell Latitude (تجريبي)", 1), ("طابعة ليزرية HP (تجريبي)", 1)]),
        ):
            body = step(f"سند صرف على ذمة {holder}", keeper.call("POST", "/api/inventory/documents/", {
                "doc_type": "ISSUE", "date": str(TODAY), "warehouse": warehouse,
                "lines": [{"item": items[name], "quantity": str(qty), "holder": people[f"demo.{holder}"]}
                          for name, qty in lines]}))
            if body:
                step("اعتماد الصرف", head.call("POST", f"/api/inventory/documents/{body['id']}/approve/"))

    print("7) مسار الإجازة")
    types = admin.call("GET", "/api/leaves/types/")[1] or []
    annual = next((row for row in types if row.get("code") == "ANNUAL"), None)
    if annual and not annual.get("workflow_code"):
        definition = step("مسار «موافقة رئيس الوحدة» (تجريبي)", admin.call("POST", "/api/workflow/manage/definitions/", {
            "code": "leave-demo", "subject_type": "leaves.leaverequest", "name_en": "Leave approval (demo)",
            "name_ar": "موافقة رئيس الوحدة على الإجازة (تجريبي)", "withdraw_policy": "BEFORE_WORK"}))
        if definition:
            base = f"/api/workflow/manage/definitions/{definition['id']}"
            for code, name, kind, strategy, order in (("start", "التقديم", "START", "NONE", 0),
                                                      ("head", "موافقة رئيس الوحدة", "APPROVAL", "SUBJECT_HEAD", 1),
                                                      ("ok", "مُعتمدة", "END", "NONE", 2), ("no", "مرفوضة", "END", "NONE", 3)):
                admin.call("POST", f"{base}/steps/", {"code": code, "name_en": code, "name_ar": name, "step_type": kind,
                                                       "assignment_strategy": strategy, "order": order})
            steps = {row["code"]: row["id"] for row in admin.call("GET", f"{base}/")[1]["steps"]}
            for source, target, action in (("start", "head", "SUBMIT"), ("head", "ok", "APPROVE"),
                                           ("head", "no", "REJECT"), ("head", "start", "RETURN")):
                admin.call("POST", f"{base}/transitions/", {"from_step": steps[source], "to_step": steps[target],
                                                            "action": action, "requires_comment": action in ("REJECT", "RETURN")})
            step("نشر المسار", admin.call("POST", f"{base}/publish/"))
            step("ربط الإجازة الاعتيادية بالمسار", admin.call("PATCH", f"/api/leaves/types/{annual['id']}/", {"workflow_code": "leave-demo"}))
    employee_type = next((row["id"] for row in admin.rows("/api/accounts/user-types/") if row["code"] == "employee"), None)
    for number, *_rest in PEOPLE:
        admin.call("PUT", f"/api/leaves/employees/{users[number]}/profile/", {
            "user_type": employee_type, "service_start": f"{TODAY.year - 3}-01-01", "source_note": "بيانات تجريبية"})
        if annual:
            admin.call("POST", "/api/leaves/balances/opening/", {
                "leave_type": annual["id"], "year": TODAY.year, "user": users[number], "amount": "30",
                "reference": "DEMO", "note": "رصيد تجريبي"})
    print("  ✓ فئة إجازة ورصيد 30 يوماً لكل حساب تجريبي")

    print("8) طلبات إدارية: صرف مادة من المخزن، وطلب للموارد البشرية (الموظف ← مسؤوله ← الجهة المنفّذة)")
    root = next(row["id"] for row in admin.rows("/api/organisation/units/?page_size=500") if row.get("parent") is None)
    request_types = {row["code"]: row["id"] for row in admin.rows("/api/requests/manage/types/")}
    for code, name, unit_code, unit_label in (
        ("store-issue-demo", "طلب صرف مادة من المخزن (تجريبي)", "ASBAT-ADM-IT", "المخزن: صرف المادة"),
        ("hr-request-demo", "طلب إلى الموارد البشرية (تجريبي)", "ASBAT-ADM-HR", "الموارد البشرية: التنفيذ"),
    ):
        workflow(admin, code, "requests.administrativerequest", name,
                 [("start", "التقديم", "START", "NONE", None), ("head", "موافقة المسؤول المباشر", "APPROVAL", "SUBJECT_HEAD", None),
                  ("do", unit_label, "NORMAL", "UNIT", units[unit_code]), ("ok", "منجز", "END", "NONE", None),
                  ("no", "مرفوض", "END", "NONE", None)],
                 [("start", "head", "SUBMIT"), ("head", "do", "APPROVE"), ("head", "no", "REJECT"), ("head", "start", "RETURN"),
                  ("do", "ok", "COMPLETE"), ("do", "no", "REJECT")])
        if code not in request_types:
            step(f"نوع الطلب «{name}»", admin.call("POST", "/api/requests/manage/types/", {
                "code": code, "name_en": code, "name_ar": name, "workflow_code": code, "is_active": True,
                "allowed_user_types": [employee_type], "allowed_units": [root], "include_descendants": True}))

    print("8ب) طلب تجهيز: الموظف يختار المواد ← مسؤوله ← المعاون العلمي ← أمين المخزن")
    sci_seat = leadership("ASBAT-SCI")
    if sci_seat is None:
        print("  ✗ لا يوجد منصب «معاون العميد للشؤون العلمية»؛ شغّل setup_leadership أولاً")
    else:
        workflow(admin, "supply-demo", "requests.administrativerequest", "طلب تجهيز (تجريبي)",
                 [("start", "التقديم", "START", "NONE", None), ("head", "موافقة المسؤول المباشر", "APPROVAL", "SUBJECT_HEAD", None),
                  ("sci", "موافقة المعاون العلمي", "APPROVAL", "POSITION", None), ("store", "المخزن: تجهيز المواد", "NORMAL", "UNIT", it_unit),
                  ("ok", "جُهّز", "END", "NONE", None), ("no", "مرفوض", "END", "NONE", None)],
                 [("start", "head", "SUBMIT"), ("head", "sci", "APPROVE"), ("head", "no", "REJECT"), ("head", "start", "RETURN"),
                  ("sci", "store", "APPROVE"), ("sci", "no", "REJECT"), ("sci", "start", "RETURN"),
                  ("store", "ok", "COMPLETE"), ("store", "no", "REJECT")],
                 positions={"sci": sci_seat["id"]})
        if "supply-demo" not in request_types:
            step("نوع الطلب «طلب تجهيز (تجريبي)» (يختار المواد من الكتالوج)", admin.call("POST", "/api/requests/manage/types/", {
                "code": "supply-demo", "name_en": "supply-demo", "name_ar": "طلب تجهيز (تجريبي)", "workflow_code": "supply-demo",
                "is_active": True, "asks_for_items": True, "allowed_user_types": [employee_type], "allowed_units": [root],
                "include_descendants": True}))

    print("9) معاملات قائمة يراها المسؤول")
    zainab = Api(args.url, ZAINAB, demo_password)
    if annual and not zainab.call("GET", "/api/leaves/requests/?box=mine")[1]:
        start = TODAY + datetime.timedelta(days=10)
        step("زينب تطلب إجازة يومين (بانتظار رئيس الشعبة)", zainab.call("POST", "/api/leaves/requests/", {
            "leave_type": annual["id"], "organisation_unit": it_unit, "start_date": str(start),
            "end_date": str(start + datetime.timedelta(days=1)), "reason": "ظرف عائلي (تجريبي)"}))
    if not zainab.rows("/api/procurement/requests/?mine=true"):
        step("زينب تطلب شراء حبر (بانتظار المراجعة)", zainab.call("POST", "/api/procurement/requests/", {
            "warehouse": warehouse, "reason": "نفاد حبر الطابعة (تجريبي)",
            "lines": [{"item": items["حبر طابعة HP (تجريبي)"], "quantity": "4"}]}))

    print(f"\nتم. الحسابات التجريبية تدخل بنوع «موظف» والرقم الوظيفي وكلمة المرور: {demo_password}")
    for number, _f, _l, shown, _u in PEOPLE:
        print(f"  {number}  {shown}")


if __name__ == "__main__":
    main()
