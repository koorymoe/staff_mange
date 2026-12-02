"""سيناريوهات الدكتور كلها: الكل يعدّل، أو حقول محددة، أو الصلاحية يمنا فقط — بالسياسة والصلاحيات لا بالكود."""

from apps.authorization import services as authorization_services
from apps.hr import codes, policy
from apps.hr.models import PersonalRecord, RecordChangeRequest, SectionPolicy

from .test_personal_record import HrFixture

ME = "/api/hr/me/"


class PolicyCase(HrFixture):
    def setUp(self):
        super().setUp()
        for code in (policy.MANAGE_POLICY, *codes.SECTION_CODES):
            self.permissions[code] = authorization_services.create_permission(actor=SETUP_ACTOR, code=code, name_en=code)
        self.approver = self._account("hr.approver")
        self.grant(self.approver, codes.APPROVE_RECORD)
        self.root = self._account("root", superuser=True)

    def _account(self, name, superuser=False):
        from apps.accounts.services.account import create_account
        return create_account(username=name, is_superuser=superuser, is_staff=superuser, actor=SETUP_ACTOR)

    def set_mode(self, section, mode):
        return self.client_for(self.root).put("/api/hr/policy/", {"modes": {section: mode}}, format="json")

    def me(self, user=None):
        return self.client_for(user or self.employee)



class ProfilePolicyTests(PolicyCase):
    # --- «الصلاحية يمنا فقط»: الافتراضي — الموظف يرى ولا يعدّل ---
    def test_default_is_view_only_for_the_record(self):
        data = self.me().get(ME).json()
        self.assertEqual(data["sections"]["names"], "view")
        self.assertFalse(data["can_edit"])
        self.assertEqual(self.me().put(ME, {"first_name_ar": "علي"}, format="json").status_code, 403)

    # --- «نعطي الكل صلاحية التعديل» على قسم: يعدّل مباشرة ---
    def test_direct_mode_saves_at_once_and_is_audited(self):
        self.assertEqual(self.set_mode("names", "direct").status_code, 200)
        saved = self.me().put(ME, {"first_name_ar": "علي", "surname_ar": "الربيعي"}, format="json")
        self.assertEqual(saved.status_code, 200, saved.content)
        self.assertEqual(PersonalRecord.objects.get(user=self.employee).first_name_ar, "علي")
        # قسم آخر بقي «يرى فقط»: مرفوض
        self.assertEqual(self.me().put(ME, {"mother_first_name_ar": "زينب"}, format="json").status_code, 403)

    # --- «بموافقة»: يصير طلباً، والملف لا يتغير حتى يوافق صاحب صلاحية الموافقة ---
    def test_request_mode_waits_for_approval_and_nobody_approves_their_own(self):
        PersonalRecord.objects.create(user=self.employee, first_name_ar="قديم")
        self.set_mode("names", "request")
        response = self.me().put(ME, {"first_name_ar": "جديد"}, format="json").json()
        self.assertEqual(PersonalRecord.objects.get(user=self.employee).first_name_ar, "قديم")
        self.assertEqual(response["pending"]["changes"], {"first_name_ar": "جديد"})
        inbox = self.client_for(self.approver).get("/api/hr/changes/").json()
        self.assertEqual((len(inbox["results"]), inbox["counts"]["PENDING"]), (1, 1))
        self.assertTrue(inbox["results"][0]["self_request"])
        change = RecordChangeRequest.objects.get(user=self.employee)
        # الموظف لا يوافق على طلبه ولا يملك الموافقة أصلاً
        self.assertEqual(self.me().get("/api/hr/changes/").status_code, 403)
        url = f"/api/hr/staff/{self.employee.pk}/record/changes/{change.pk}/approve/"
        self.assertEqual(self.client_for(self.approver).post(url).status_code, 200)
        self.assertEqual(PersonalRecord.objects.get(user=self.employee).first_name_ar, "جديد")
        done = self.client_for(self.approver).get("/api/hr/changes/?status=approved").json()
        self.assertEqual((done["counts"]["APPROVED"], done["results"][0]["reviewed_by"]["id"]), (1, self.approver.pk))
        self.assertEqual(self.client_for(self.approver).get("/api/hr/changes/?status=x").status_code, 400)

    def test_a_request_never_merges_into_someone_elses_pending_request(self):
        PersonalRecord.objects.create(user=self.employee, first_name_ar="قديم")
        self.client_for(self.hr_clerk).put(f"/api/hr/staff/{self.employee.pk}/record/", {"first_name_ar": "من الموارد"}, format="json")
        self.set_mode("names", "request")
        self.assertEqual(self.me().put(ME, {"second_name_ar": "حسن"}, format="json").status_code, 400)

    # --- مخفي: لا تُرسل قيمه للموظف أصلاً ---
    def test_hidden_section_is_not_sent(self):
        PersonalRecord.objects.create(user=self.employee, health_notes="سري")
        self.set_mode("health", "hidden")
        record = self.me().get(ME).json()["record"]
        self.assertNotIn("health_notes", record)
        self.assertEqual(self.me().get("/api/hr/me/documents/").status_code, 200)
        self.set_mode("documents", "hidden")
        self.assertEqual(self.me().get("/api/hr/me/documents/").status_code, 403)

    # --- «صلاحية حقل محدد» لموظف موارد بشرية: قسم واحد بنطاقه ---
    def test_section_code_lets_hr_edit_that_section_only(self):
        clerk = self._account("hr.health")
        self.grant(clerk, "hr.change_health")
        url = f"/api/hr/staff/{self.employee.pk}/record/"
        ok = self.client_for(clerk).put(url, {"health_notes": "متابعة"}, format="json")
        self.assertEqual(ok.status_code, 200, ok.content)
        self.assertTrue(ok.json()["sections_editable"]["health"])
        self.assertFalse(ok.json()["sections_editable"]["names"])
        self.assertEqual(self.client_for(clerk).put(url, {"first_name_ar": "x"}, format="json").status_code, 403)

    # --- العناصر: «يعدّل مباشرة» يتيح للموظف إضافة شهاداته؛ وإلا مرفوض ---
    def test_items_follow_the_policy(self):
        body = {"degree": "bachelor", "general_specialization": "حاسوب", "graduation_year": 2015, "university": "جامعة بغداد"}
        self.assertEqual(self.me().post("/api/hr/me/qualifications/", body, format="json").status_code, 403)
        self.set_mode("qualifications", "direct")
        made = self.me().post("/api/hr/me/qualifications/", body, format="json")
        self.assertEqual(made.status_code, 201, made.content.decode())
        self.assertEqual(self.set_mode("qualifications", "request").status_code, 400)

    # --- السياسة نفسها: المدير العام أو صاحب صلاحية إدارتها فقط، ومدقَّقة ---
    def test_only_managers_change_the_policy(self):
        self.assertEqual(self.client_for(self.hr_clerk).put("/api/hr/policy/", {"modes": {"names": "direct"}}, format="json").status_code, 403)
        manager = self._account("policy.manager")
        self.grant(manager, policy.MANAGE_POLICY)
        self.assertEqual(self.client_for(manager).put("/api/hr/policy/", {"modes": {"names": "direct"}}, format="json").status_code, 200)
        self.assertEqual(SectionPolicy.objects.get(section="names").self_mode, "direct")
        self.assertEqual(self.client_for(manager).put("/api/hr/policy/", {"modes": {"names": "bogus"}}, format="json").status_code, 400)

    # --- العنوان بموافقة: يُطبَّق على الملف التفصيلي عند الموافقة ---
    def test_profile_sections_in_request_mode(self):
        from apps.profile.models import Profile

        self.set_mode("personal", "request")
        saved = self.me().put("/api/profile/me/", {"gender": "MALE"}, format="json")
        self.assertEqual(saved.status_code, 200, saved.content)
        self.assertFalse(Profile.objects.filter(user=self.employee, gender="MALE").exists())
        change = RecordChangeRequest.objects.get(user=self.employee)
        self.assertEqual(change.changes, {"profile.gender": "MALE"})
        url = f"/api/hr/staff/{self.employee.pk}/record/changes/{change.pk}/approve/"
        self.assertEqual(self.client_for(self.approver).post(url).status_code, 200)
        self.assertTrue(Profile.objects.filter(user=self.employee, gender="MALE").exists())

    # --- حقل واحد داخل قسم: استثناء عن خيار القسم ---
    def test_a_single_field_can_differ_from_its_section(self):
        PersonalRecord.objects.create(user=self.employee, first_name_ar="علي", surname_ar="قديم")
        root = self.client_for(self.root)
        saved = root.put("/api/hr/policy/", {"modes": {"field:names.surname_ar": "direct"}}, format="json")
        self.assertEqual(saved.status_code, 200, saved.content)
        field = next(row for row in saved.json()["fields"]["names"] if row["name"] == "surname_ar")
        self.assertEqual(field["mode"], "direct")
        # اللقب مسموح، والاسم الأول (خيار القسم: يرى فقط) مرفوض
        self.assertEqual(self.me().put(ME, {"surname_ar": "الجديد"}, format="json").status_code, 200)
        self.assertEqual(PersonalRecord.objects.get(user=self.employee).surname_ar, "الجديد")
        self.assertEqual(self.me().put(ME, {"first_name_ar": "x"}, format="json").status_code, 403)
        self.assertTrue(self.me().get(ME).json()["can_edit"])
        # حقل مخفي لا يُرسل
        root.put("/api/hr/policy/", {"modes": {"field:names.first_name_ar": "hidden"}}, format="json")
        self.assertNotIn("first_name_ar", self.me().get(ME).json()["record"])
        # العودة لخيار القسم
        root.put("/api/hr/policy/", {"modes": {"field:names.surname_ar": "inherit"}}, format="json")
        self.assertEqual(self.me().put(ME, {"surname_ar": "ثالث"}, format="json").status_code, 403)
        self.assertEqual(root.put("/api/hr/policy/", {"modes": {"field:names.nope": "direct"}}, format="json").status_code, 400)
        self.assertEqual(root.put("/api/hr/policy/", {"modes": {"field:documents.kind": "direct"}}, format="json").status_code, 400)

    def test_address_field_alone_goes_for_approval(self):
        from apps.profile.models import Profile

        self.set_mode("address", "view")
        self.client_for(self.root).put("/api/hr/policy/", {"modes": {"field:address.house_number": "request",
                                                                     "field:mother.mother_second_name_en": "direct"}}, format="json")
        me = self.me().get("/api/profile/me/").json()
        self.assertEqual(me["sections"]["address"], "partial")
        sent = self.me().put("/api/profile/me/", {"address": {"house_number": "12"}}, format="json")
        self.assertEqual(sent.status_code, 200, sent.content)
        self.assertEqual(RecordChangeRequest.objects.get(user=self.employee).changes, {"address.house_number": "12"})
        self.assertEqual(self.me().put("/api/profile/me/", {"address": {"street": "x"}}, format="json").status_code, 403)
        self.assertFalse(Profile.objects.filter(user=self.employee, address__house_number="12").exists())

    # --- قاعدة لوحدة بعينها: تسري على موظفيها (وما تحت الوحدة إن شملته) وتتقدّم على قاعدة الكلية ---
    def test_unit_rule_applies_only_to_its_members(self):
        import datetime

        from apps.organisation.models import OrganisationUnit
        from apps.organisation.tests import make_organisation, make_structure_version, make_unit_type, member_of

        version = make_structure_version(make_organisation())
        kind = make_unit_type()
        college = OrganisationUnit.objects.create(structure_version=version, unit_type=kind, name_en="College", code="college")
        it = OrganisationUnit.objects.create(structure_version=version, unit_type=kind, name_en="IT", code="it", parent=college)
        finance = OrganisationUnit.objects.create(structure_version=version, unit_type=kind, name_en="Finance", code="fin", parent=college)
        since = datetime.date(2020, 1, 1)
        member_of(self.employee.profile, it, since)
        member_of(self.teacher.profile, finance, since)
        root = self.client_for(self.root)

        saved = root.put("/api/hr/policy/", {"unit": it.pk, "modes": {"names": "direct"}}, format="json")
        self.assertEqual(saved.status_code, 200, saved.content)
        self.assertEqual(saved.json()["modes"]["names"], "direct")
        self.assertEqual(saved.json()["modes"]["mother"], "inherit")
        self.assertEqual([row["id"] for row in saved.json()["units"]], [it.pk])
        self.assertEqual(self.me().put(ME, {"first_name_ar": "علي"}, format="json").status_code, 200)
        self.assertEqual(self.me(self.teacher).put(ME, {"first_name_ar": "علي"}, format="json").status_code, 403)
        # قاعدة الكلية لا تُلغي قاعدة الوحدة
        root.put("/api/hr/policy/", {"modes": {"names": "hidden"}}, format="json")
        self.assertEqual(self.me().get(ME).json()["sections"]["names"], "direct")
        self.assertEqual(self.me(self.teacher).get(ME).json()["sections"]["names"], "hidden")
        # قاعدة على الوحدة الأم تشمل ما تحتها، إلا إذا أُلغي الشمول
        root.put("/api/hr/policy/", {"unit": college.pk, "modes": {"mother": "direct"}}, format="json")
        self.assertEqual(self.me(self.teacher).get(ME).json()["sections"]["mother"], "direct")
        root.put("/api/hr/policy/", {"unit": college.pk, "include_children": False, "modes": {"mother": "direct"}}, format="json")
        self.assertEqual(self.me(self.teacher).get(ME).json()["sections"]["mother"], "view")
        # «مثل الكلية» يحذف قاعدة الوحدة
        root.put("/api/hr/policy/", {"unit": it.pk, "modes": {"names": "inherit"}}, format="json")
        self.assertEqual(self.me().get(ME).json()["sections"]["names"], "hidden")
        self.assertEqual(root.put("/api/hr/policy/", {"modes": {"names": "inherit"}}, format="json").status_code, 400)

    def test_completeness_is_reported(self):
        data = self.me().get(ME).json()["completeness"]
        self.assertEqual(data["percent"], 0)
        self.assertTrue(any(row["key"] == "names" for row in data["missing"]))


from core.system_actor import system_actor  # noqa: E402

SETUP_ACTOR = system_actor("hr policy test setup")


class PersonPolicyTests(PolicyCase):
    """منح فردي: نختار موظفاً بعينه ونحدد ما يعدّله هو وحده؛ يتقدّم على وحدته وعلى الكلية."""

    def put_for(self, user, modes):
        return self.client_for(self.root).put("/api/hr/policy/", {"user": user.pk, "modes": modes}, format="json")

    def test_a_person_rule_opens_a_section_for_that_employee_only(self):
        saved = self.put_for(self.employee, {"names": "direct"})
        self.assertEqual(saved.status_code, 200, saved.content)
        body = saved.json()
        self.assertEqual((body["user"], body["modes"]["names"], body["modes"]["mother"]), (self.employee.pk, "direct", "inherit"))
        self.assertEqual([row["id"] for row in body["people"]], [self.employee.pk])
        self.assertEqual(self.me().put(ME, {"first_name_ar": "علي"}, format="json").status_code, 200)
        # موظف آخر بقي على قاعدة الكلية (يرى فقط)
        self.assertEqual(self.me(self.teacher).put(ME, {"first_name_ar": "علي"}, format="json").status_code, 403)

    def test_a_person_rule_beats_the_college_rule(self):
        self.set_mode("names", "hidden")
        self.put_for(self.employee, {"names": "direct"})
        self.assertEqual(self.me().get(ME).json()["sections"]["names"], "direct")
        self.assertEqual(self.me(self.teacher).get(ME).json()["sections"]["names"], "hidden")

    def test_inherit_removes_the_person_rule(self):
        self.put_for(self.employee, {"names": "direct"})
        self.put_for(self.employee, {"names": "inherit"})
        self.assertFalse(SectionPolicy.objects.filter(user=self.employee).exists())
        self.assertEqual(self.me().get(ME).json()["sections"]["names"], "view")

    def test_only_staff_and_never_unit_and_person_together(self):
        self.assertEqual(self.put_for(self.student, {"names": "direct"}).status_code, 400)
        both = self.client_for(self.root).put("/api/hr/policy/", {"user": self.employee.pk, "unit": 1, "modes": {"names": "direct"}},
                                              format="json")
        self.assertEqual(both.status_code, 400)

    def test_only_policy_managers_grant_it(self):
        response = self.client_for(self.employee).put("/api/hr/policy/", {"user": self.employee.pk, "modes": {"names": "direct"}},
                                                      format="json")
        self.assertEqual(response.status_code, 403)
        self.assertFalse(SectionPolicy.objects.filter(user=self.employee).exists())


class MyChangesTests(PolicyCase):
    """الموظف يرى طلبات تعديل ملفه وحالتها: جاري المصادقة، معتمد، مرفوض وسببه، والقديم مقابل الجديد."""

    URL = "/api/hr/me/changes/"

    def review(self, change, decision, reason=""):
        url = f"/api/hr/staff/{self.employee.pk}/record/changes/{change.pk}/{decision}/"
        return self.client_for(self.approver).post(url, {"reason": reason}, format="json")

    def test_pending_then_approved_shows_old_and_new_in_words(self):
        PersonalRecord.objects.create(user=self.employee, first_name_ar="قديم")
        self.set_mode("names", "request")
        self.me().put(ME, {"first_name_ar": "جديد"}, format="json")
        data = self.me().get(self.URL).json()
        self.assertEqual(data["counts"]["PENDING"], 1)
        row = data["results"][0]
        self.assertEqual((row["status"], row["status_label"], row["self_request"]), ("PENDING", "بانتظار الموافقة", True))
        self.assertEqual(row["fields"][0]["old"], "قديم")
        self.assertEqual(row["fields"][0]["new"], "جديد")
        self.assertTrue(row["fields"][0]["label"])
        self.assertEqual(self.review(RecordChangeRequest.objects.get(user=self.employee), "approve").status_code, 200)
        row = self.me().get(self.URL).json()["results"][0]
        self.assertEqual((row["status"], row["reviewed_by"] is not None), ("APPROVED", True))

    def test_rejected_shows_the_reason_and_keeps_the_old_value(self):
        PersonalRecord.objects.create(user=self.employee, first_name_ar="قديم")
        self.set_mode("names", "request")
        self.me().put(ME, {"first_name_ar": "جديد"}, format="json")
        self.assertEqual(self.review(RecordChangeRequest.objects.get(user=self.employee), "reject", "أرفق الوثيقة الرسمية").status_code, 200)
        row = self.me().get(self.URL).json()["results"][0]
        self.assertEqual((row["status"], row["rejection_reason"]), ("REJECTED", "أرفق الوثيقة الرسمية"))
        self.assertEqual(PersonalRecord.objects.get(user=self.employee).first_name_ar, "قديم")

    def test_profile_fields_are_named_and_choices_are_words(self):
        SectionPolicy.objects.create(section="personal", self_mode=SectionPolicy.Mode.REQUEST)
        self.client_for(self.employee).put("/api/profile/me/", {"marital_status": "MARRIED"}, format="json")
        field = self.me().get(self.URL).json()["results"][0]["fields"][0]
        self.assertEqual((field["label"], field["new"]), ("الحالة الاجتماعية", "متزوج"))

    def test_a_field_hidden_by_policy_is_not_sent(self):
        PersonalRecord.objects.create(user=self.employee, health_notes="قديم")
        self.set_mode("health", "request")
        self.me().put(ME, {"health_notes": "سري"}, format="json")
        self.set_mode("health", "hidden")
        row = self.me().get(self.URL).json()["results"][0]
        self.assertEqual(row["fields"], [])

    def test_only_staff_have_it(self):
        self.assertIn(self.client_for(self.student).get(self.URL).status_code, (403, 404))


class EditOpenedNotificationTests(PolicyCase):
    """من تُفتح له صلاحية تعديل (منح فردي) يصله إشعار بما انفتح، ورابط إلى مكانه في ملفه."""

    def open_for(self, modes):
        with self.captureOnCommitCallbacks(execute=True):
            response = self.client_for(self.root).put("/api/hr/policy/", {"user": self.employee.pk, "modes": modes}, format="json")
        self.assertEqual(response.status_code, 200, response.content)

    def notices(self):
        from apps.notifications.models import Notification
        return Notification.objects.filter(deliveries__recipient=self.employee, source="hr").order_by("pk")

    def test_opening_a_section_notifies_with_a_link_to_the_personal_tab(self):
        self.open_for({"names": "direct"})
        notice = self.notices().get()
        self.assertEqual(notice.link, "/profile?tab=personal")
        self.assertIn("الاسم الرباعي واللقب (مباشرة)", notice.body)
        self.assertNotIn("بموافقة", notice.body)

    def test_a_single_field_with_approval_is_named_and_marked(self):
        self.open_for({"field:names.first_name_ar": "request"})
        body = self.notices().get().body
        self.assertIn("بموافقة الموارد البشرية", body)
        self.assertNotIn("الاسم الرباعي واللقب", body)

    def test_documents_link_to_their_tab_and_nothing_repeats(self):
        self.open_for({"documents": "direct"})
        self.open_for({"documents": "direct"})
        self.assertEqual([row.link for row in self.notices()], ["/profile?tab=documents"])

    def test_no_notice_when_it_was_already_open_or_is_closed(self):
        self.set_mode("names", "direct")
        self.open_for({"names": "direct"})
        self.open_for({"mother": "view"})
        self.assertFalse(self.notices().exists())

    def test_moving_from_approval_to_direct_is_announced(self):
        self.set_mode("names", "request")
        self.open_for({"field:names.first_name_ar": "direct"})
        self.assertIn("(مباشرة)", self.notices().get().body)
