"""البيانات الوظيفية: تحفظها الموارد البشرية، وتُرفض القيم خارج الحدود، والموظف لا يعدّلها افتراضياً."""

from .test_personal_record import HrFixture, record_url


class EmploymentTests(HrFixture):
    def test_hr_saves_employment_and_limits_apply(self):
        client = self.client_for(self.hr_clerk)
        body = {"job_title": "مبرمج", "employment_type": "permanent", "appointment_date": "2015-03-01", "job_grade": 6, "grade_step": 2}
        saved = client.put(record_url(self.employee), body, format="json")
        self.assertEqual(saved.status_code, 200, saved.data)
        self.assertEqual(saved.data["record"]["job_grade"], 6)
        self.assertEqual(client.put(record_url(self.employee), {"job_grade": 11}, format="json").status_code, 400)
        self.assertEqual(client.put(record_url(self.employee), {"employment_type": "x"}, format="json").status_code, 400)

    def test_employee_cannot_edit_employment_by_default(self):
        response = self.client_for(self.employee).put("/api/hr/me/", {"job_grade": 9}, format="json")
        self.assertIn(response.status_code, (400, 403))
