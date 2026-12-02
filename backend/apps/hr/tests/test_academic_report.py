"""تقرير التطوير الأكاديمي: الفترة (آخر 365 يوماً / سنة تقويمية) وحدودها، المتدرّب = دورة موثّقة في الفترة،
الصلاحية والنطاق، فلاتر الوحدة والتخصص، وبلا عدّ مزدوج للموظف أو التخصص."""

import datetime
import shutil
import tempfile

from django.core.files.uploadedfile import SimpleUploadedFile
from django.test import override_settings
from django.utils import timezone

from apps.accounts.models import UserType
from apps.accounts.services.account import create_account
from apps.authorization import services as authorization_services
from apps.hr import codes
from apps.hr.models import PersonalDocument, Qualification, TrainingCourse
from core.system_actor import system_actor

from . import test_scope

REPORT = "/api/hr/academic/report/"
PDF = b"%PDF-1.4\n%test\n"
D = datetime.date


class AcademicReportTests(test_scope.HrScopeTests):
    def setUp(self):
        super().setUp()
        media = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, media, ignore_errors=True)
        self.enterContext(override_settings(MEDIA_ROOT=media))
        setup = system_actor("report setup")
        for code in codes.SECTION_CODES:
            if code not in self.permissions:
                self.permissions[code] = authorization_services.create_permission(actor=setup, code=code, name_en=code)
        kind = UserType.objects.get(code="employee")
        self.today = timezone.localdate()
        self.year = self.today.year - 2  # سنة تقويمية بعيدة عن نافذة آخر 365 يوماً
        # آخر 365 يوماً: [اليوم − 364، اليوم]
        self.accountant = self.person("acc", kind, self.finance, "Computer  Science")
        self.auditor = self.person("aud", kind, self.salaries, "computer science")
        self.coder = self.person("cod", kind, self.it, "Software")
        self.historian = self.person("his", kind, self.root, "History")
        recent = self.today - datetime.timedelta(days=30)
        self.course(self.accountant, "Python", "برمجة", recent, verified=True)
        self.course(self.accountant, "Python", "برمجة", recent)                                     # غير موثّقة
        self.course(self.auditor, "Excel", "مكتبي", self.today - datetime.timedelta(days=364), verified=True)  # أول يوم في النافذة
        self.course(self.auditor, "Too old", "مكتبي", self.today - datetime.timedelta(days=365), verified=True)  # قبلها بيوم
        self.course(self.coder, "Docker", "برمجة", recent)                                           # غير موثّقة
        # السنة التقويمية: حدّاها داخلها، وآخر يوم قبلها خارجها
        self.course(self.historian, "Law", "قانون", D(self.year, 1, 1), verified=True)
        self.course(self.historian, "Ethics", "قانون", D(self.year, 12, 31))
        self.course(self.historian, "Old", "قانون", D(self.year - 1, 12, 31), verified=True)

    def person(self, name, kind, unit, specialization):
        user = create_account(username=name, user_types=[kind])
        self.belong(user, unit)
        Qualification.objects.create(user=user, degree="bachelor", general_specialization=specialization, university="u", graduation_year=2010)
        return user

    def course(self, user, title, field, start, verified=False):
        evidence = None
        if verified:
            evidence = PersonalDocument.objects.create(user=user, kind="training_certificate", verification_status="VERIFIED",
                                                       file=SimpleUploadedFile("c.pdf", PDF), original_name="c.pdf")
        return TrainingCourse.objects.create(user=user, title=title, organiser="o", field=field, start_date=start, evidence=evidence)

    def report(self, account, query=""):
        response = self.client_for(account).get(REPORT + query)
        self.assertEqual(response.status_code, 200, response.content)
        return response.json()

    # ---------- الصلاحية والمعاملات ----------
    def test_unauthorised_and_bad_parameters(self):
        self.assertEqual(self.client_for(self.stranger).get(REPORT).status_code, 403)
        client = self.client_for(self.hr_viewer)
        for query in ("?unit=abc", "?period=x", "?period=calendar", "?period=calendar&year=1800",
                      f"?period=calendar&year={self.today.year + 1}"):
            self.assertEqual(client.get(REPORT + query).status_code, 400, query)

    # ---------- آخر 365 يوماً وحدودها ----------
    def test_last_365_days_is_the_default_with_exact_bounds(self):
        data = self.report(self.hr_viewer)
        self.assertEqual(data["period"], {"mode": "last_365", "year": None,
                                          "start": str(self.today - datetime.timedelta(days=364)), "end": str(self.today)})
        titles = {row["title"] for row in data["top_courses"]}
        self.assertIn("Excel", titles)            # اليوم − 364: داخلها
        self.assertNotIn("Too old", titles)       # اليوم − 365: خارجها
        self.assertNotIn("Law", titles)
        self.assertEqual(data["courses"], {"recorded": 4, "verified": 2})

    # ---------- المتدرّب = دورة موثّقة؛ الموظف مرة واحدة ----------
    def test_trained_means_a_verified_course_and_each_person_counts_once(self):
        data = self.report(self.hr_viewer)
        # المحاسب: دورتان (موثّقة وغير موثّقة) يُعدّ مرة؛ المدقق: موثّقة؛ المبرمج: غير موثّقة فقط فليس متدرّباً
        self.assertEqual((data["trained"], data["with_unverified_only"]), (2, 1))
        python = next(row for row in data["top_courses"] if row["title"] == "Python")
        self.assertEqual((python["count"], python["verified"]), (2, 1))
        coding = next(row for row in data["top_fields"] if row["field"] == "برمجة")
        self.assertEqual((coding["count"], coding["verified"]), (3, 1))
        pending = {(row["title"], row["verification"]) for row in data["unverified_courses"]}
        self.assertEqual(pending, {("Python", "UNVERIFIED"), ("Docker", "UNVERIFIED")})
        needs = {row["specialization"]: (row["staff"], row["untrained"]) for row in data["needs_development"]}
        self.assertEqual(needs.get("Software"), (1, 1))   # دورة غير موثّقة لا تكفي
        self.assertNotIn("Computer Science", needs)        # الاثنان متدرّبان؛ والتخصص بكتابتيه واحد

    # ---------- السنة التقويمية وحدودها، والفترة نفسها على كل الإحصائيات ----------
    def test_calendar_year_bounds_apply_to_every_statistic(self):
        data = self.report(self.hr_viewer, f"?period=calendar&year={self.year}")
        self.assertEqual(data["period"], {"mode": "calendar", "year": self.year,
                                          "start": f"{self.year}-01-01", "end": f"{self.year}-12-31"})
        self.assertEqual({row["title"] for row in data["top_courses"]}, {"Law", "Ethics"})   # 1/1 و31/12 داخلها، 31/12 السابقة خارجها
        self.assertEqual([(row["field"], row["count"], row["verified"]) for row in data["top_fields"]], [("قانون", 2, 1)])
        self.assertEqual((data["courses"], data["trained"]), ({"recorded": 2, "verified": 1}, 1))
        needs = {row["specialization"]: (row["staff"], row["untrained"]) for row in data["needs_development"]}
        self.assertEqual(needs, {"Computer Science": (2, 2), "Software": (1, 1)})   # المؤرّخ متدرّب في تلك السنة
        self.assertEqual([row["title"] for row in data["unverified_courses"]], ["Ethics"])

    # ---------- الفلاتر ----------
    def test_unit_filter_alone_and_with_subtree(self):
        exact = self.report(self.hr_viewer, f"?unit={self.finance.pk}")
        self.assertEqual((exact["people"], exact["courses"]["recorded"], exact["trained"]), (1, 2, 1))
        tree = self.report(self.hr_viewer, f"?unit={self.finance.pk}&subtree=1")
        self.assertEqual((tree["people"], tree["courses"]["recorded"], tree["trained"]), (2, 3, 2))

    def test_specialization_filter_and_combined_filters(self):
        cs = self.report(self.hr_viewer, "?specialization=computer%20science")
        self.assertEqual((cs["people"], cs["courses"]["recorded"]), (2, 3))
        none = self.report(self.hr_viewer, f"?unit={self.finance.pk}&subtree=1&specialization=Software")
        self.assertEqual((none["people"], none["courses"]["recorded"]), (0, 0))
        both = self.report(self.hr_viewer, f"?unit={self.root.pk}&subtree=1&specialization=Software&period=calendar&year={self.year}")
        self.assertEqual((both["people"], both["courses"]["recorded"], both["trained"]), (1, 0, 0))

    # ---------- النطاق ----------
    def test_a_unit_outside_scope_returns_nothing_and_scope_is_never_widened(self):
        finance_hr = create_account(username="hr.finance")
        self.grant_in(finance_hr, codes.VIEW_RECORD, "SUBTREE", self.finance)
        mine = self.report(finance_hr)
        self.assertEqual((mine["people"], mine["courses"]["recorded"]), (2, 3))
        self.assertNotIn("Docker", {row["title"] for row in mine["top_courses"]})
        self.assertNotIn("Docker", {row["title"] for row in mine["unverified_courses"]})
        other = self.report(finance_hr, f"?unit={self.it.pk}")
        self.assertEqual((other["people"], other["courses"]["recorded"], other["top_courses"]), (0, 0, []))
        self.assertEqual(self.report(finance_hr, "?unit=999999")["people"], 0)


for _name in [name for name in vars(test_scope.HrScopeTests) if name.startswith("test_")]:
    setattr(AcademicReportTests, _name, None)
