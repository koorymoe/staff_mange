from apps.geo.models import Country
from apps.hr.tests.test_personal_record import HrFixture
from apps.hr.models import RecordChangeRequest, SectionPolicy
from apps.profile.models import EmergencyContact, Profile

URL = "/api/profile/staff/{}/"


class ProfileTests(HrFixture):
    def test_one_to_one_with_account(self):
        self.client_for(self.hr_clerk).put(URL.format(self.employee.pk), {"gender": "MALE"}, format="json")
        self.client_for(self.hr_clerk).put(URL.format(self.employee.pk), {"marital_status": "MARRIED"}, format="json")
        self.assertEqual(Profile.objects.filter(user=self.employee).count(), 1)
        self.assertEqual(Profile.objects.get(user=self.employee).gender, "MALE")

    def test_hr_saves_profile_and_address(self):
        iraq = Country.objects.get(code="IQ")
        body = {"gender": "FEMALE", "marital_status": "SINGLE", "nationality": iraq.pk,
                "address": {"country": iraq.pk, "administrative_division": self.karkh.pk, "street": "المنصور", "house_number": "12"}}
        response = self.client_for(self.hr_clerk).put(URL.format(self.employee.pk), body, format="json")
        self.assertEqual(response.status_code, 200, response.data)
        profile = response.data["profile"]
        self.assertEqual((profile["gender_label"], profile["address"]["street"]), ("أنثى", "المنصور"))
        self.assertEqual([step["name_ar"] for step in profile["address"]["path"]], ["بغداد", "الكرخ"])

    def test_address_must_match_country(self):
        other = Country.objects.create(code="JO", name_ar="الأردن", name_en="Jordan", continent=Country.objects.get(code="IQ").continent)
        body = {"address": {"country": other.pk, "administrative_division": self.karkh.pk}}
        self.assertEqual(self.client_for(self.hr_clerk).put(URL.format(self.employee.pk), body, format="json").status_code, 400)

    def test_permissions(self):
        self.assertEqual(self.client_for(self.hr_viewer).put(URL.format(self.employee.pk), {"gender": "MALE"}, format="json").status_code, 403)
        self.assertEqual(self.client_for(self.stranger).get(URL.format(self.employee.pk)).status_code, 403)
        self.assertEqual(self.client_for(self.hr_viewer).get(URL.format(self.employee.pk)).status_code, 200)
        self.assertEqual(self.client_for(self.hr_clerk).get(URL.format(self.student.pk)).status_code, 404)
        self.assertEqual(self.client_for(self.employee).put(URL.format(self.teacher.pk), {"gender": "MALE"}, format="json").status_code, 403)
        self.assertEqual(self.client_for(self.student).get("/api/profile/me/").status_code, 404)

    def test_owner_edits_own_profile(self):
        client = self.client_for(self.employee)
        own = client.get("/api/profile/me/")
        self.assertEqual((own.status_code, own.data["can_edit"]), (200, True))
        saved = client.put("/api/profile/me/", {"gender": "MALE", "address": {"administrative_division": self.zubair.pk}}, format="json")
        self.assertEqual(saved.status_code, 200, saved.data)
        self.assertEqual(saved.data["profile"]["address"]["path"][-1]["name_ar"], "الزبير")
        contact = client.post("/api/profile/me/emergency-contacts/", {"name": "أحمد", "relationship": "PARENT", "phone": "07701234567"}, format="json")
        self.assertEqual(contact.status_code, 201, contact.data)
        off = client.patch(f"/api/profile/me/emergency-contacts/{contact.data['id']}/", {"is_active": False}, format="json")
        self.assertFalse(off.data["is_active"])

    def test_emergency_contacts_single_primary(self):
        client = self.client_for(self.hr_clerk)
        base = URL.format(self.employee.pk) + "emergency-contacts/"
        first = client.post(base, {"name": "أحمد", "relationship": "PARENT", "phone": "07701234567", "is_primary": True}, format="json")
        self.assertEqual(first.status_code, 201, first.data)
        second = client.post(base, {"name": "سارة", "relationship": "SPOUSE", "phone": "07801234567", "is_primary": True}, format="json")
        self.assertEqual(second.status_code, 201, second.data)
        self.assertEqual(list(EmergencyContact.objects.filter(is_primary=True).values_list("name", flat=True)), ["سارة"])
        off = client.patch(f"{base}{first.data['id']}/", {"is_active": False}, format="json")
        self.assertFalse(off.data["is_active"])
        bad = client.post(base, {"name": "x", "relationship": "OTHER", "phone": "12"}, format="json")
        self.assertEqual(bad.status_code, 400)


class ProfileChangeRequestTests(HrFixture):
    """الموظف إذا السياسة «بموافقة الموارد البشرية»: تعديله يصير طلب، والملف ما يتغير لحد الموافقة."""

    def setUp(self):
        super().setUp()
        SectionPolicy.objects.create(section="personal", self_mode=SectionPolicy.Mode.REQUEST)

    def test_employee_edit_becomes_a_pending_request(self):
        response = self.client_for(self.employee).put("/api/profile/me/", {"gender": "MALE"}, format="json")
        self.assertEqual(response.status_code, 200, response.data)
        self.assertNotEqual(Profile.objects.filter(user=self.employee).values_list("gender", flat=True).first(), "MALE")
        pending = RecordChangeRequest.objects.get(user=self.employee)
        self.assertEqual(pending.status, RecordChangeRequest.Status.PENDING)
        self.assertEqual(pending.changes, {"profile.gender": "MALE"})
        self.assertEqual(pending.requested_by, self.employee)

    def test_hr_edit_is_saved_directly(self):
        response = self.client_for(self.hr_clerk).put(URL.format(self.employee.pk), {"gender": "MALE"}, format="json")
        self.assertEqual(response.status_code, 200, response.data)
        self.assertEqual(Profile.objects.get(user=self.employee).gender, "MALE")
        self.assertFalse(RecordChangeRequest.objects.filter(user=self.employee).exists())
