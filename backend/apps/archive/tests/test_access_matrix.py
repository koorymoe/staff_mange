import datetime

from django.test import TestCase
from django.utils import timezone

from apps.accounts.services.account import create_account
from apps.authorization import engine
from apps.authorization import services as authorization_services
from apps.organisation.tests import make_structure_version, make_unit_type, unit

from .. import codes
from ..models import ArchiveLetter, ConfidentialityLevel
from ..services import confidentiality
from .base import SETUP, ArchiveFixture

D = datetime.date
SCOPES = ("SUPERUSER", "GLOBAL", "ORGANISATION", "SUBTREE", "UNIT", "SELF", "NONE")


class AccessMatrixTests(ArchiveFixture, TestCase):

    # --- الهيكل والمنح ---
    def setUp(self):
        self.make_world()
        self.version = make_structure_version(self.organisation)
        kind = make_unit_type()
        self.college = unit(self.version, kind, "college", "College", "الكلية")
        self.dept = unit(self.version, kind, "dept", "Department", "القسم", self.college)
        self.other = unit(self.version, kind, "other", "Other", "وحدة أخرى", self.college)
        self.levels = {level.code: level for level in ConfidentialityLevel.objects.all()}
        for code in (codes.VIEW_LETTER, codes.VIEW_CONFIDENTIAL, codes.VIEW_SECRET):
            self.permission(code)
        self.actors = {"SUPERUSER": self.root}
        anchors = {"GLOBAL": {}, "ORGANISATION": {"organisation": self.organisation},
                   "SUBTREE": {"organisation_unit": self.college}, "UNIT": {"organisation_unit": self.dept},
                   "SELF": {}}
        for scope_type, anchor in anchors.items():
            account = create_account(username=f"scope.{scope_type.lower()}")
            self.grant_scoped(account, scope_type, anchor, codes.VIEW_LETTER, codes.VIEW_CONFIDENTIAL, codes.VIEW_SECRET)
            self.actors[scope_type] = account
        self.actors["NONE"] = self.clerk

    def grant_scoped(self, account, scope_type, anchor, *codes_):
        self.roles += 1
        role = authorization_services.create_role(actor=SETUP, code=f"matrix-{self.roles}", name_en="Matrix")
        for code in codes_:
            authorization_services.grant_role_permission(actor=SETUP, role=role, permission=self.permission(code))
        scope = authorization_services.get_or_create_scope(actor=SETUP, scope_type=scope_type, **anchor)[0]
        authorization_services.assign_role(actor=SETUP, profile=account.profile, role=role, scope=scope,
                                           valid_from=D(2026, 1, 1))

    def letter(self, owning_unit, level="normal"):
        self.serial = getattr(self, "serial", 0) + 1
        return ArchiveLetter.objects.create(
            direction="IN", state="REGISTERED", registry_number=f"M-{self.serial}", manual_number=True,
            subject="s", confidentiality=self.levels[level], organisation=self.organisation, owning_unit=owning_unit,
            created_by=self.clerk, registered_by=self.clerk, registered_at=timezone.now(),
        )

    def access(self, letter):
        return {
            scope: engine.authorize(actor, codes.VIEW_LETTER, letter).allowed
            and confidentiality.may_view_level(actor, letter.confidentiality, letter)
            for scope, actor in self.actors.items()
        }

    def expect(self, letter, *allowed):
        self.assertEqual(self.access(letter), {scope: scope in allowed for scope in SCOPES})
        visible = {scope for scope, actor in self.actors.items()
                   if engine.scope_queryset(actor, codes.VIEW_LETTER, ArchiveLetter.objects.filter(pk=letter.pk)).exists()}
        self.assertLessEqual({scope for scope in allowed}, visible)

    # --- المصفوفة ---
    def test_letter_inside_the_granted_unit(self):
        for level in ("normal", "confidential", "secret"):
            with self.subTest(level=level):
                self.expect(self.letter(self.dept, level), "SUPERUSER", "GLOBAL", "ORGANISATION", "SUBTREE", "UNIT")

    def test_letter_in_a_sibling_unit(self):
        self.expect(self.letter(self.other), "SUPERUSER", "GLOBAL", "ORGANISATION", "SUBTREE")

    def test_letter_without_a_unit_is_reached_by_global_only(self):
        for level in ("normal", "confidential", "secret"):
            with self.subTest(level=level):
                self.expect(self.letter(None, level), "SUPERUSER", "GLOBAL")

    def test_no_scope_gives_anything_implicitly(self):
        letter = self.letter(None)
        self.assertFalse(engine.authorize(self.actors["SELF"], codes.VIEW_LETTER, letter).allowed)
        self.assertFalse(engine.authorize(self.actors["NONE"], codes.VIEW_LETTER, letter).allowed)
        self.assertFalse(engine.scope_queryset(self.actors["ORGANISATION"], codes.VIEW_LETTER,
                                               ArchiveLetter.objects.filter(pk=letter.pk)).exists())

    # --- السرية فوق النطاق ---
    def test_confidentiality_is_checked_against_the_letter_scope(self):
        reader = self.actors["UNIT"]
        partial = self.clerk
        self.grant_scoped(partial, "UNIT", {"organisation_unit": self.dept}, codes.VIEW_LETTER, codes.VIEW_CONFIDENTIAL)
        self.grant_scoped(partial, "GLOBAL", {}, codes.VIEW_SECRET)
        for level, expected in (("normal", True), ("confidential", True), ("secret", True)):
            with self.subTest(level=level):
                self.assertEqual(self.access(self.letter(self.dept, level))["UNIT"], expected)
        self.assertTrue(confidentiality.may_view_level(partial, self.levels["secret"], self.letter(self.dept, "secret")))
        self.assertFalse(confidentiality.may_view_level(partial, self.levels["secret"], self.letter(self.other, "secret")))
        self.assertTrue(confidentiality.may_view_level(reader, self.levels["normal"], self.letter(None)))

    def test_a_reader_without_level_codes_still_sees_normal_letters(self):
        reader = self.clerk
        self.grant_scoped(reader, "UNIT", {"organisation_unit": self.dept}, codes.VIEW_LETTER)
        results = {level: engine.authorize(reader, codes.VIEW_LETTER, self.letter(self.dept, level)).allowed
                   and confidentiality.may_view_level(reader, self.levels[level], self.letter(self.dept, level))
                   for level in ("normal", "confidential", "secret")}
        self.assertEqual(results, {"normal": True, "confidential": False, "secret": False})

    # --- حالة نسخة الهيكل ---
    def test_units_of_a_non_active_structure_version(self):
        kind = make_unit_type("section")
        draft = make_structure_version(self.organisation, is_active=False, code_suffix="v2")
        draft_unit = unit(draft, kind, "draft-root", "Draft", "مسودة")
        archived = make_structure_version(self.organisation, is_active=False, code_suffix="v0",
                                          effective_from=D(2025, 1, 1))
        archived_unit = unit(archived, kind, "old-root", "Old", "قديمة")
        archived.effective_to = D(2025, 12, 31)
        archived.save()
        self.expect(self.letter(draft_unit), "SUPERUSER")
        self.expect(self.letter(archived_unit), "SUPERUSER", "GLOBAL")
        self.grant_scoped(self.actors["GLOBAL"], "GLOBAL", {}, codes.CHANGE_LETTER)
        self.assertFalse(engine.authorize(self.actors["GLOBAL"], codes.CHANGE_LETTER, self.letter(archived_unit)).allowed)
