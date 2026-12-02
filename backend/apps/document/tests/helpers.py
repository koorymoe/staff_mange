import io
import shutil
import tempfile
from pathlib import Path

from django.core.files.uploadedfile import SimpleUploadedFile
from django.test import TestCase, override_settings
from PIL import Image

from apps.accounts.services.account import create_account
from apps.authorization import services as authorization_services
from apps.authorization.codes import BUSINESS_CODES
from apps.authorization.models import Permission, Role, Scope
from apps.document import codes
from apps.document.codes import DOCUMENT_CODES
from apps.document.models import DocumentType
from core.system_actor import system_actor

SETUP = system_actor("document test setup")

PDF_BYTES = b"%PDF-1.4\n1 0 obj << /Type /Catalog >> endobj\ntrailer << /Root 1 0 R >>\n%%EOF\n"


def pdf_file(name="certificate.pdf", content=PDF_BYTES):
    return SimpleUploadedFile(name, content, content_type="application/pdf")


def image_file(name="scan.png", image_format="PNG"):
    buffer = io.BytesIO()
    Image.new("RGB", (8, 8), "white").save(buffer, format=image_format)
    return SimpleUploadedFile(name, buffer.getvalue(), content_type=f"image/{image_format.lower()}")


def document_type(code="passport", name_ar="جواز سفر", name_en="Passport"):
    return DocumentType.objects.create(code=code, name_ar=name_ar, name_en=name_en)


class MediaTestCase(TestCase):
    def setUp(self):
        self.media_root = tempfile.mkdtemp(prefix="document-tests-")
        self.addCleanup(shutil.rmtree, self.media_root, ignore_errors=True)
        media_override = override_settings(MEDIA_ROOT=self.media_root)
        media_override.enable()
        self.addCleanup(media_override.disable)
        self.owner = create_account(username="document.owner")
        self.profile = self.owner.profile
        self.passport = document_type()
        grant(self.owner, DOCUMENT_CODES)
        self.checker = create_account(username="document.checker")
        grant(self.checker, [codes.VERIFY, codes.REJECT], Scope.Type.GLOBAL)

    def grant(self, account, codes, scope_type=Scope.Type.SELF):
        return grant(account, codes, scope_type)

    def stored_files(self):
        root = Path(self.media_root)
        return sorted(str(path.relative_to(root)).replace("\\", "/") for path in root.rglob("*") if path.is_file())


def document_permissions():
    names = {entry.code: entry.name_en for entry in BUSINESS_CODES}
    return {
        code: Permission.objects.filter(code=code).first()
        or authorization_services.create_permission(actor=SETUP, code=code, name_en=names[code])
        for code in DOCUMENT_CODES
    }


def grant(account, codes, scope_type=Scope.Type.SELF):
    permissions = document_permissions()
    role = authorization_services.create_role(actor=SETUP, code=f"role-{Role.objects.count() + 1}", name_en="Test role")
    for code in codes:
        authorization_services.grant_role_permission(actor=SETUP, role=role, permission=permissions[code])
    scope = authorization_services.get_or_create_scope(actor=SETUP, scope_type=scope_type)[0]
    return authorization_services.assign_role(actor=SETUP, profile=account.profile, role=role, scope=scope)
