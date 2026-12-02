"""استيراد حسابات من ملف (CSV أو xlsx). الإلزامي الاسم فقط؛ أي نقص آخر ملاحظة لا خطأ، ويُكمَّل يدوياً لاحقاً.

لكل صف: حساب بنوعه (موظف افتراضياً)، وكلمة مرور تُولَّد إن لم تُكتب، ويجب تغييرها أول دخول،
وانتماء «أساسي» لوحدته إن كُتبت ووُجدت. الموجود (نفس الرقم الوظيفي أو البريد أو اسم المستخدم) يُتخطّى ولا يُعدَّل.
الدخول بالرقم الوظيفي أو البريد أو اسم المستخدم: من ليس له رقم ولا بريد يدخل باسم المستخدم.
"""

import csv
import io
import re
import secrets
import string

from django.core.exceptions import ValidationError
from django.db import transaction
from django.utils import timezone

from ..models import User, UserType
from .management import create_user

COLUMNS = {
    "name": ("الاسم الكامل", "الاسم", "الإسم الرباعي", "الاسم الرباعي", "الاسم الثلاثي", "name"),
    "number": ("الرقم الوظيفي", "employee_number"),
    "email": ("البريد الإلكتروني", "البريد", "الايميل", "الإيميل", "email"),
    "phone": ("الموبايل", "الهاتف", "رقم الموبايل", "phone"),
    "types": ("النوع", "نوع الحساب", "type"),
    "unit": ("الوحدة", "القسم", "الشعبة", "unit"),
    "username": ("اسم المستخدم", "username"),
    "password": ("كلمة المرور", "password"),
}
TEMPLATE_HEADERS = ["الاسم الكامل", "الرقم الوظيفي", "البريد الإلكتروني", "الموبايل", "النوع", "الوحدة"]
CLEAR = [c for c in string.ascii_letters + string.digits if c not in "O0Il1"]


def new_password():
    return "".join(secrets.choice(CLEAR) for _ in range(10))


def _clean(value):
    value = " ".join(str(value or "").split())
    return value[:-2] if re.fullmatch(r"\d+\.0", value) else value


def read_table(upload_name, data):
    """صفوف الملف (CSV بأي ترميز شائع، أو xlsx) قوائم نصوص."""
    if upload_name.lower().endswith(".xlsx"):
        from ..xlsx_read import read_rows

        return read_rows(io.BytesIO(data))
    for encoding in ("utf-8-sig", "cp1256", "utf-16"):
        try:
            text = data.decode(encoding)
            break
        except UnicodeDecodeError:
            continue
    else:
        raise ValidationError({"file": "تعذّرت قراءة الملف؛ احفظه بصيغة CSV UTF-8."})
    dialect = csv.Sniffer().sniff(text[:2048], delimiters=",;\t") if text.strip() else csv.excel
    return [[_clean(cell) for cell in row] for row in csv.reader(io.StringIO(text), dialect)]


def _types(text, by_code):
    """نوع واحد لكل حساب (توجيه الكلية): فيه «تدريس» ← تدريسي، وإلا موظف."""
    code = "teaching_staff" if "تدريس" in text else "employee"
    return [by_code[code]] if code in by_code else []


def _unit_index():
    from apps.organisation.models import OrganisationUnit

    units = list(OrganisationUnit.objects.filter(is_active=True, structure_version__effective_to__isnull=True))
    by_name = {}
    for unit in units:
        by_name.setdefault(" ".join((unit.name_ar or "").split()), []).append(unit)
    return by_name, {unit.code: unit for unit in units}


def _username(base, taken):
    name, n = base, 1
    while name.lower() in taken:
        n += 1
        name = f"{base}{n}"
    taken.add(name.lower())
    return name


def plan_import(rows):
    """يفحص الصفوف دون كتابة. يعيد [{line, name, number, email, ..., status, notes}]؛ status: ready أو skip."""
    head_at = next((i for i, row in enumerate(rows) if any(cell in COLUMNS["name"] for cell in row)), None)
    if head_at is None:
        raise ValidationError({"file": "لم أجد صف العناوين (فيه «الاسم الكامل»)."})
    header = rows[head_at]
    index = {key: next((i for i, cell in enumerate(header) if cell in names), None) for key, names in COLUMNS.items()}
    by_name, by_code = _unit_index()
    types = {row.code: row for row in UserType.objects.filter(is_active=True)}
    numbers = {n.lower() for n in User.objects.exclude(employee_number="").values_list("employee_number", flat=True)}
    emails = {e.lower() for e in User.objects.exclude(email="").values_list("email", flat=True)}
    usernames = {u.lower() for u in User.objects.values_list("username", flat=True)}
    from apps.profile.models import Profile

    # من بلا رقم ولا بريد يُعرف باسمه: لا يُنشأ مرتين إن رُفع الملف ثانية
    names = {" ".join(n.split()) for n in Profile.objects.exclude(display_name="").values_list("display_name", flat=True)}
    plan, seen = [], set()
    for line, row in enumerate(rows[head_at + 1:], start=head_at + 2):
        def get(key):
            i = index[key]
            return _clean(row[i]) if i is not None and i < len(row) else ""

        item = {key: get(key) for key in COLUMNS}
        if not any(item.values()):
            continue
        item.update(line=line, notes=[], status="ready", unit_obj=None)
        if not item["name"]:
            item.update(status="skip", notes=["بلا اسم"])
            plan.append(item)
            continue
        number, email = item["number"].lower(), item["email"].lower()
        if (number and (number in numbers or ("n", number) in seen)) or (email and (email in emails or ("e", email) in seen)) \
                or (item["username"] and item["username"].lower() in usernames) \
                or (not number and not email and item["name"] in names):
            item.update(status="skip", notes=["موجود مسبقاً — لم يُعدَّل"])
            plan.append(item)
            continue
        seen |= {("n", number)} if number else set()
        seen |= {("e", email)} if email else set()
        item["type_objs"] = _types(item["types"], types)
        item["types"] = " + ".join(t.name or t.code for t in item["type_objs"])
        if item["unit"]:
            found = [by_code[item["unit"]]] if item["unit"] in by_code else by_name.get(item["unit"], [])
            if len(found) == 1:
                item["unit_obj"] = found[0]
            else:
                item["notes"].append(f"الوحدة «{item['unit']}» " + ("غير موجودة" if not found else "مكررة بالاسم") + " — أضفها يدوياً")
        else:
            item["notes"].append("بلا وحدة")
        if not item["number"]:
            item["notes"].append("بلا رقم وظيفي")
        if not item["email"]:
            item["notes"].append("بلا بريد")
        base = item["username"] or (f"emp.{item['number']}" if item["number"] else (item["email"].split("@")[0] if item["email"] else "user"))
        item["username"] = _username(re.sub(r"[^\w.@+-]", "", base) or "user", usernames)
        plan.append(item)
    return plan


def run_import(*, actor, plan, request=None):
    """ينشئ الصفوف الجاهزة. يعيد الخطة نفسها مع password وstatus (created/failed/skip) وlogin (بماذا يدخل)."""
    from apps.organisation.memberships import add_membership
    from apps.organisation.models import MembershipType

    if not (actor.is_active and actor.is_superuser):
        raise ValidationError({"detail": "الاستيراد للمدير العام فقط."})
    primary = MembershipType.objects.filter(is_primary=True, is_active=True).first()
    today = timezone.localdate()
    def create(item, password, phone):
        with transaction.atomic():
            user = create_user(actor=actor, request=request, username=item["username"], password=password,
                               email=item["email"], user_types=item["type_objs"], display_name=item["name"],
                               employee_number=item["number"], phone=phone or None)
            if item["unit_obj"] is not None and primary is not None:
                add_membership(actor=actor, profile=user.profile, organisation_unit=item["unit_obj"],
                               membership_type=primary, start_date=today, request=request)

    for item in plan:
        if item["status"] != "ready":
            continue
        password = item["password"] or new_password()
        try:
            try:
                create(item, password, item["phone"])
            except ValidationError:
                if not item["phone"]:
                    raise
                create(item, password, "")  # موبايل غير صالح: يُهمل بدل رفض الموظف كله
                item["notes"].append(f"الموبايل «{item['phone']}» غير صالح — أُهمل")
            item.update(status="created", password=password)
        except ValidationError as error:
            messages = error.message_dict if hasattr(error, "error_dict") else {"": error.messages}
            item.update(status="failed", notes=item["notes"] + [" ".join(m for ms in messages.values() for m in ms)])
        except Exception as error:  # noqa: BLE001 — صف واحد لا يوقف الباقي
            item.update(status="failed", notes=item["notes"] + [str(error)])
    for item in plan:
        logins = [value for value in (item["number"], item["email"]) if value] or [item["username"]]
        item["login"] = " أو ".join(logins)
    return plan


def public_rows(plan, with_passwords=False):
    labels = {"ready": "جاهز", "skip": "تُخطّي", "created": "أُنشئ", "failed": "لم يُنشأ"}
    return [{"line": item["line"], "name": item["name"], "number": item["number"], "email": item["email"],
             "types": item.get("types", ""), "unit": item["unit_obj"].name_ar if item.get("unit_obj") else item["unit"],
             "username": item["username"], "login": item.get("login") or " أو ".join(
                 [value for value in (item["number"], item["email"]) if value] or [item["username"]]), "status": item["status"],
             "status_label": labels[item["status"]], "notes": "، ".join(item["notes"]),
             **({"password": item.get("password", "") if item["status"] == "created" else ""} if with_passwords else {})}
            for item in plan]
