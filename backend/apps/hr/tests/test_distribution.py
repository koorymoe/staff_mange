import datetime

from apps.hr.models import PersonalDocument, PersonalRecord, Qualification

from .test_personal_record import HrFixture

URL = "/api/hr/distribution/"
BIRTH = {"basis": "birth"}


class DistributionTests(HrFixture):
    def setUp(self):
        super().setUp()
        PersonalRecord.objects.create(
            user=self.employee, first_name_ar="علي", second_name_ar="حسن", third_name_ar="كاظم", surname_ar="الربيعي",
            mother_first_name_ar="زينب", mother_second_name_ar="محمد", birth_date=datetime.date(1990, 1, 1),
            birth_governorate=self.baghdad, birth_district=self.karkh, has_chronic_disease=True, chronic_disease_name="سري",
        )
        PersonalRecord.objects.create(user=self.teacher, first_name_ar="سارة", birth_governorate=self.baghdad)

    def test_counts_by_governorate(self):
        response = self.client_for(self.hr_viewer).get(URL, BIRTH)
        self.assertEqual(response.status_code, 200, response.data)
        self.assertEqual(response.data["level"], "governorate")
        baghdad = next(row for row in response.data["regions"] if row["id"] == self.baghdad.pk)
        self.assertEqual((baghdad["total"], baghdad["employees"], baghdad["teaching"], baghdad["complete"], baghdad["incomplete"]),
                         (2, 1, 1, 1, 1))
        basra = next(row for row in response.data["regions"] if row["id"] == self.basra.pk)
        self.assertEqual(basra["total"], 0)
        self.assertEqual(response.data["totals"]["total"], 2)
        self.assertEqual(response.data["totals"]["no_record"], 0)

    def test_drill_into_districts(self):
        response = self.client_for(self.hr_clerk).get(URL, {**BIRTH, "governorate": self.baghdad.pk})
        self.assertEqual(response.status_code, 200)
        self.assertEqual(response.data["level"], "district")
        self.assertEqual([row["name_ar"] for row in response.data["regions"]], ["الكرخ"])
        self.assertEqual(response.data["regions"][0]["total"], 1)
        self.assertEqual(response.data["unplaced"]["total"], 1)
        self.assertEqual(response.data["area"]["total"], 2)

    def test_no_personal_or_health_data(self):
        body = str(self.client_for(self.hr_viewer).get(URL).data)
        for secret in ("علي", "سري", "emp.one", "chronic", "landmark"):
            self.assertNotIn(secret, body)

    def test_permissions_and_validation(self):
        self.assertEqual(self.client_for(self.stranger).get(URL).status_code, 403)
        self.assertEqual(self.client_for(self.employee).get(URL).status_code, 403)
        self.assertEqual(self.client_for(self.hr_viewer).get(URL, {"governorate": "x"}).status_code, 400)
        self.assertEqual(self.client_for(self.hr_viewer).get(URL, {"governorate": self.karkh.pk}).status_code, 404)

    def test_insights_for_area_and_district(self):
        Qualification.objects.create(user=self.employee, degree="bachelor", general_specialization="x", university="y", graduation_year=2012)
        Qualification.objects.create(user=self.employee, degree="master", general_specialization="x", university="y", graduation_year=2016)
        PersonalDocument.objects.create(user=self.employee, kind="national_id", expiry_date=datetime.date(2000, 1, 1))
        client = self.client_for(self.hr_viewer)
        whole = client.get(URL, BIRTH).data["insights"]
        self.assertEqual((whole["people"], whole["completion_rate"]), (2, 50))
        self.assertEqual((whole["degrees"]["master"], whole["degrees"]["bachelor"], whole["degrees"]["none"]), (1, 0, 1))
        self.assertEqual((whole["documents"]["national_id"], whole["documents"]["expired"], whole["documents"]["none"]), (1, 1, 1))
        self.assertEqual(whole["ages"]["unknown"], 1)
        karkh = client.get(URL, {**BIRTH, "governorate": self.baghdad.pk, "district": self.karkh.pk}).data
        self.assertEqual((karkh["area"]["total"], karkh["insights"]["people"]), (1, 1))
        self.assertEqual(client.get(URL, {"district": self.karkh.pk}).status_code, 404)
        self.assertEqual(client.get(URL, {"governorate": self.basra.pk, "district": self.karkh.pk}).status_code, 404)

    def test_residence_basis_uses_home_address(self):
        from apps.profile.models import Profile, ProfileAddress

        ProfileAddress.objects.create(profile=Profile.objects.get(user=self.teacher), administrative_division=self.zubair)
        data = self.client_for(self.hr_viewer).get(URL).data
        self.assertEqual(data["basis"], "residence")
        basra = next(row for row in data["regions"] if row["id"] == self.basra.pk)
        baghdad = next(row for row in data["regions"] if row["id"] == self.baghdad.pk)
        self.assertEqual((basra["total"], basra["teaching"], baghdad["total"]), (1, 1, 0))
        drill = self.client_for(self.hr_viewer).get(URL, {"governorate": self.basra.pk}).data
        self.assertEqual(drill["regions"][0]["name_ar"], "الزبير")
        self.assertEqual(drill["regions"][0]["total"], 1)
        self.assertEqual(self.client_for(self.hr_viewer).get(URL, {"basis": "x"}).status_code, 400)
