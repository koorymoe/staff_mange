from io import StringIO

from django.core.management import CommandError, call_command
from django.test import TestCase

from apps.accounts.services.account import create_account
from apps.geo.tests.helpers import continent, country, division, division_type
from apps.institution.management.commands.load_iraq_universities import rows
from apps.institution.models import Institution
from core.system_actor import system_actor


class LoadIraqUniversitiesTests(TestCase):
    def setUp(self):
        iraq = country(continent("AS", "آسيا"), "IQ", "العراق")
        kind = division_type("governorate", "محافظة")
        for code in {row["governorate"] for _line, row in rows()}:
            division(iraq, code, code, kind=kind)
        create_account(username="root", is_superuser=True, is_staff=True, actor=system_actor("t"))

    def run_command(self, *args):
        out = StringIO()
        call_command("load_iraq_universities", *args, stdout=out)
        return out.getvalue()

    def test_dry_run_writes_nothing_then_confirm_loads_each_in_its_governorate_once(self):
        self.assertIn("عرض فقط", self.run_command())
        self.assertFalse(Institution.objects.exists())
        self.run_command("--confirm", "--actor", "root")
        total = sum(1 for _ in rows())
        self.assertEqual(Institution.objects.count(), total)
        baghdad = Institution.objects.get(name_ar="جامعة بغداد")
        self.assertEqual((baghdad.administrative_division.code, baghdad.country.code, baghdad.institution_type.code),
                         ("IQG08", "IQ", "government_university"))
        self.assertEqual(Institution.objects.get(name_ar="جامعة الكفيل").administrative_division.code, "IQG04")
        # الكليات تحت جامعاتها: «كلية الطب» في جامعتين مؤسستان، وتأخذ محافظة جامعتها
        medicine = Institution.objects.filter(name_ar="كلية الطب")
        self.assertGreater(medicine.count(), 1)
        kerbala = medicine.get(parent__name_ar="جامعة كربلاء")
        self.assertEqual((kerbala.administrative_division.code, kerbala.institution_type.code), ("IQG12", "college"))
        # فرع في محافظة أخرى تحت جامعته الأم
        branch = Institution.objects.get(name_ar="الجامعة الإسلامية - فرع بغداد")
        self.assertEqual((branch.parent.name_ar, branch.administrative_division.code), ("الجامعة الإسلامية", "IQG08"))
        # التكرار لا يضيف شيئاً
        self.run_command("--confirm", "--actor", "root")
        self.assertEqual(Institution.objects.count(), total)

    def test_confirm_needs_a_superuser(self):
        with self.assertRaises(CommandError):
            self.run_command("--confirm")
        self.assertFalse(Institution.objects.exists())
