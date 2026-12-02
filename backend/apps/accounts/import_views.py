"""استيراد الحسابات من ملف (للمدير العام فقط). POST file [+confirm=1]: بلا confirm فحص فقط؛ معه إنشاء،
ويعود كل صف بكلمة مروره مرة واحدة (لا تُحفظ في أي مكان). GET template: قالب CSV فارغ."""

import base64
import csv
import io

from django.core.exceptions import ValidationError as DjangoValidationError
from django.http import HttpResponse
from rest_framework.exceptions import PermissionDenied, ValidationError
from rest_framework.parsers import MultiPartParser
from rest_framework.response import Response
from rest_framework.views import APIView

from .services.importing import TEMPLATE_HEADERS, plan_import, public_rows, read_table, run_import

MAX_BYTES = 5 * 1024 * 1024


def _superuser(request):
    if not (request.user.is_active and request.user.is_superuser):
        raise PermissionDenied("الاستيراد للمدير العام فقط.")


class ImportTemplateView(APIView):
    def get(self, request):
        _superuser(request)
        out = io.StringIO()
        writer = csv.writer(out)
        writer.writerow(TEMPLATE_HEADERS)
        writer.writerow(["علي حسن محمد", "1001", "ali@alasbat.edu.iq", "07701234567", "تدريسي", "شعبة تقنيات المعلومات"])
        response = HttpResponse("﻿" + out.getvalue(), content_type="text/csv; charset=utf-8")
        response["Content-Disposition"] = 'attachment; filename="employees-template.csv"'
        return response


class ImportAccountsView(APIView):
    parser_classes = [MultiPartParser]

    def post(self, request):
        _superuser(request)
        upload = request.FILES.get("file")
        if upload is None:
            raise ValidationError({"file": ["أرفق الملف."]})
        if upload.size > MAX_BYTES:
            raise ValidationError({"file": ["الملف أكبر من 5 ميغابايت."]})
        try:
            plan = plan_import(read_table(upload.name, upload.read()))
            confirm = request.data.get("confirm") in ("1", "true", "True")
            if confirm:
                plan = run_import(actor=request.user, plan=plan, request=request._request)
        except DjangoValidationError as error:
            raise ValidationError(error.message_dict if hasattr(error, "error_dict") else {"file": error.messages}) from error
        rows = public_rows(plan, with_passwords=confirm)
        counts = {}
        for row in rows:
            counts[row["status"]] = counts.get(row["status"], 0) + 1
        body = {"confirmed": confirm, "counts": counts, "rows": rows}
        if confirm:
            # ملف Excel بكلمات المرور يُرسل مع الرد نفسه مرة واحدة (لا يُحفظ في أي مكان)
            body["file"] = base64.b64encode(results_workbook(rows)).decode()
        return Response(body)


# الرقم الوظيفي والبريد كلٌّ في عمود: يدخل بأيهما. اسم المستخدم لمن ليس له أحدهما.
RESULT_COLUMNS = [("name", "الاسم", 34), ("number", "الرقم الوظيفي", 18), ("email", "البريد الإلكتروني", 36),
                  ("password", "كلمة المرور", 18), ("login_username", "اسم المستخدم (لمن بلا رقم ولا بريد)", 24),
                  ("types", "النوع", 16), ("unit", "الوحدة", 26), ("status_label", "النتيجة", 12), ("notes", "ملاحظات", 34)]


def results_workbook(rows):
    from apps.leaves.xlsx import workbook

    return workbook([("الحسابات", "حسابات الدخول — سرّي: فيه كلمات المرور، يجب تغييرها أول دخول",
                      [label for _key, label, _width in RESULT_COLUMNS],
                      [[_cell(row, key) for key, _label, _width in RESULT_COLUMNS] for row in rows],
                      [width for _key, _label, width in RESULT_COLUMNS])])


def _cell(row, key):
    if key == "login_username":
        return "" if row.get("number") or row.get("email") else row.get("username", "")
    return row.get(key, "")
