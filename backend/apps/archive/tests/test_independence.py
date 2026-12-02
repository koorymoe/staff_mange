import ast
from pathlib import Path

from django.conf import settings
from django.test import SimpleTestCase

APPS = Path(settings.BASE_DIR) / "apps"
ARCHIVE = APPS / "archive"
# apps.notifications: الاستثناء الوحيد (بموافقة صريحة) لإشعار المُحال إليهم؛ يُستورد داخل الدوال فقط.
ALLOWED = {"apps.accounts", "apps.archive", "apps.audit", "apps.authorization", "apps.notifications",
           "apps.organisation"}


def imported_modules(path):
    tree = ast.parse(path.read_text(encoding="utf-8"))
    for node in ast.walk(tree):
        if isinstance(node, ast.ImportFrom) and node.module and node.level == 0:
            yield node.module
        elif isinstance(node, ast.Import):
            yield from (alias.name for alias in node.names)


class IndependenceTests(SimpleTestCase):

    # --- اتجاه الاعتماد ---
    def test_no_other_app_imports_archive(self):
        offenders = [
            str(path.relative_to(APPS)) for path in APPS.rglob("*.py")
            if ARCHIVE not in path.parents and any(module.startswith("apps.archive") for module in imported_modules(path))
        ]
        self.assertEqual(offenders, [])

    def test_archive_only_reaches_the_shared_apps(self):
        reached = {
            ".".join(module.split(".")[:2])
            for path in ARCHIVE.rglob("*.py") if "tests" not in path.parts
            for module in imported_modules(path) if module.startswith("apps.")
        }
        self.assertLessEqual(reached, ALLOWED)
        self.assertNotIn("apps.correspondence", reached)
        self.assertNotIn("apps.document", reached)
        self.assertNotIn("apps.workflow", reached)
