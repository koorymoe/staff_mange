from django.test import TestCase

from .. import codes
from ..models import ConfidentialityLevel
from ..services import confidentiality
from .base import ArchiveFixture


class ConfidentialityTests(ArchiveFixture, TestCase):
    def setUp(self):
        self.make_world()
        self.levels = {level.code: level for level in ConfidentialityLevel.objects.all()}

    # --- الصلاحيات التراكمية ---
    def test_each_level_needs_its_code_and_every_lower_one(self):
        self.assertEqual(confidentiality.required_codes(self.levels["normal"]), [])
        self.assertEqual(confidentiality.required_codes(self.levels["confidential"]), [codes.VIEW_CONFIDENTIAL])
        self.assertEqual(confidentiality.required_codes(self.levels["secret"]), [codes.VIEW_CONFIDENTIAL, codes.VIEW_SECRET])

    def test_missing_codes_hide_confidential_levels_even_from_a_superuser(self):
        allowed = {code for code, level in self.levels.items() if confidentiality.may_view_level(self.root, level)}
        self.assertEqual(allowed, {"normal"})

    def test_grants_open_levels_in_order(self):
        self.grant(self.clerk, codes.VIEW_SECRET)
        self.assertFalse(confidentiality.may_view_level(self.clerk, self.levels["secret"]))
        self.grant(self.clerk, codes.VIEW_CONFIDENTIAL)
        self.assertTrue(confidentiality.may_view_level(self.clerk, self.levels["secret"]))

    def test_renaming_or_reranking_does_not_drop_the_requirement(self):
        secret = self.levels["secret"]
        ConfidentialityLevel.objects.filter(pk=secret.pk).update(name_ar="عادي", name_en="Normal")
        secret.refresh_from_db()
        self.assertEqual(confidentiality.required_codes(secret), [codes.VIEW_CONFIDENTIAL, codes.VIEW_SECRET])
        self.assertFalse(confidentiality.may_view_level(self.root, secret))

    def test_an_inactive_level_is_not_viewable(self):
        normal = self.levels["normal"]
        normal.is_active = False
        self.assertFalse(confidentiality.may_view_level(self.root, normal))


class ConfigurationGuardTests(TestCase):

    # --- منع الحجب غير المقصود ---
    def levels(self):
        return list(ConfidentialityLevel.objects.all())

    def test_the_seeded_levels_are_sound(self):
        self.assertEqual(confidentiality.configuration_problems(self.levels()), [])

    def test_guard_catches_settings_that_would_hide_everything(self):
        levels = self.levels()
        levels[0].required_code = codes.VIEW_CONFIDENTIAL
        self.assertEqual(len(confidentiality.configuration_problems(levels)), 2)
        levels = self.levels()
        for level in levels:
            level.is_active = False
        self.assertEqual(len(confidentiality.configuration_problems(levels)), 1)
        levels = self.levels()
        levels[0].is_active = False
        self.assertEqual(len(confidentiality.configuration_problems(levels)), 1)
