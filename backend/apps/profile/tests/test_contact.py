from apps.accounts.models import PhoneNumber, User
from apps.accounts.services.account import create_account
from apps.hr import codes
from apps.hr.models import RecordChangeRequest, SectionPolicy
from apps.hr.tests.test_personal_record import HrFixture

ME = "/api/profile/me/"
STAFF = "/api/profile/staff/{}/"


def email_of(user):
    return User.objects.get(pk=user.pk).email


def phone_of(user):
    row = PhoneNumber.objects.filter(user=user, is_active=True, is_primary=True).first()
    return row.normalized_number if row else ""


class ContactSectionTests(HrFixture):
    """معلومات التواصل (البريد ورقم الهاتف) قسم في سياسة الملف كبقية الأقسام."""

    def rule(self, mode, section="contact", **scope):
        return SectionPolicy.objects.create(section=section, self_mode=mode, **scope)

    def test_default_is_view_only_and_values_are_shown(self):
        self.employee.email = "emp@college.edu"
        self.employee.save(update_fields=["email"])
        data = self.client_for(self.employee).get(ME).json()
        self.assertEqual(data["sections"]["contact"], "view")
        self.assertEqual(data["contact"]["email"], "emp@college.edu")
        refused = self.client_for(self.employee).put(ME, {"contact": {"email": "new@college.edu"}}, format="json")
        self.assertEqual(refused.status_code, 403)
        self.assertEqual(email_of(self.employee), "emp@college.edu")

    def test_direct_mode_saves_email_and_phone(self):
        self.rule(SectionPolicy.Mode.DIRECT)
        saved = self.client_for(self.employee).put(ME, {"contact": {"email": "me@college.edu", "phone": "07801234567"}}, format="json")
        self.assertEqual(saved.status_code, 200, saved.content)
        self.assertEqual((email_of(self.employee), phone_of(self.employee)), ("me@college.edu", "+9647801234567"))
        # تعديل الرقم يغيّر الرقم الأساسي نفسه، لا يضيف رقماً ثانياً
        self.client_for(self.employee).put(ME, {"contact": {"phone": "07501234567"}}, format="json")
        self.assertEqual(PhoneNumber.objects.filter(user=self.employee, is_active=True).count(), 1)
        self.assertEqual(phone_of(self.employee), "+9647501234567")

    def test_field_override_opens_only_the_phone(self):
        self.rule(SectionPolicy.Mode.DIRECT, section="field:contact.phone")
        client = self.client_for(self.employee)
        self.assertEqual(client.get(ME).json()["sections"]["contact"], "partial")
        self.assertEqual(client.put(ME, {"contact": {"phone": "07801234567"}}, format="json").status_code, 200)
        self.assertEqual(client.put(ME, {"contact": {"email": "x@college.edu"}}, format="json").status_code, 403)

    def test_request_mode_waits_for_hr_approval(self):
        self.rule(SectionPolicy.Mode.REQUEST)
        response = self.client_for(self.employee).put(ME, {"contact": {"email": "asked@college.edu"}}, format="json")
        self.assertEqual(response.status_code, 200, response.content)
        self.assertEqual(email_of(self.employee), "")
        pending = RecordChangeRequest.objects.get(user=self.employee)
        self.assertEqual(pending.changes, {"contact.email": "asked@college.edu"})
        approver = create_account(username="contact.approver")
        self.grant(approver, codes.APPROVE_RECORD)
        url = f"/api/hr/staff/{self.employee.pk}/record/changes/{pending.pk}/approve/"
        self.assertEqual(self.client_for(approver).post(url).status_code, 200)
        self.assertEqual(email_of(self.employee), "asked@college.edu")

    def test_hidden_section_is_not_sent(self):
        self.rule(SectionPolicy.Mode.HIDDEN)
        self.assertIsNone(self.client_for(self.employee).get(ME).json()["contact"])

    def test_a_person_rule_opens_it_for_that_employee_only(self):
        self.rule(SectionPolicy.Mode.DIRECT, user=self.employee)
        self.assertEqual(self.client_for(self.employee).put(ME, {"contact": {"email": "one@college.edu"}}, format="json").status_code, 200)
        self.assertEqual(self.client_for(self.teacher).put(ME, {"contact": {"email": "two@college.edu"}}, format="json").status_code, 403)

    def test_duplicates_are_refused(self):
        self.rule(SectionPolicy.Mode.DIRECT)
        self.teacher.email = "taken@college.edu"
        self.teacher.save(update_fields=["email"])
        refused = self.client_for(self.employee).put(ME, {"contact": {"email": "TAKEN@college.edu"}}, format="json")
        self.assertEqual(refused.status_code, 400)
        self.assertEqual(email_of(self.employee), "")

    def test_hr_edits_with_its_section_permission(self):
        saved = self.client_for(self.hr_clerk).put(STAFF.format(self.employee.pk), {"contact": {"email": "hr.set@college.edu"}}, format="json")
        self.assertEqual(saved.status_code, 200, saved.content)
        self.assertEqual(email_of(self.employee), "hr.set@college.edu")
        viewer = self.client_for(self.hr_viewer).put(STAFF.format(self.employee.pk), {"contact": {"email": "no@college.edu"}}, format="json")
        self.assertEqual(viewer.status_code, 403)
