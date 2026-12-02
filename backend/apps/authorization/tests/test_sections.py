from django.test import SimpleTestCase

from apps.notifications import services as notifications

from ..codes import BUSINESS_CODES
from ..sections import SECTION_LABELS, section_of


class SectionLabelTests(SimpleTestCase):
    def test_every_permission_section_has_an_arabic_label(self):
        missing = {section_of(entry.code) for entry in BUSINESS_CODES} - set(SECTION_LABELS)
        self.assertEqual(missing, set(), "أضف اسمًا عربيًا لهذا القسم في authorization/sections.py")

    def test_notification_codes_have_an_arabic_section_too(self):
        # رموز التبليغات معرّفة بخدمة التبليغات، مو بالكتالوج، فنفحصها هنا بالاسم
        for code in (notifications.SEND, notifications.REPORT, notifications.WITHDRAW):
            self.assertIn(section_of(code), SECTION_LABELS, code)
