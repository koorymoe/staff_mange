"""تشفير الصفحات المؤقتة على لينكس (AES-GCM بمفتاح المستخدم). تعمل على أي نظام: تستدعي مسار لينكس مباشرة.

تشغيل:  python -m unittest discover -s tests -t .   (من مجلد scanner-service)
"""

import base64
import os
import shutil
import tempfile
import unittest
from unittest import mock

from asbat_scanner import protect

JPEG_PAGE = b"\xff\xd8\xff\xe0" + b"page" * 64

try:
    import cryptography  # noqa: F401
    HAVE_CRYPTO = True
except ImportError:
    HAVE_CRYPTO = False


class FakeKeyring:
    """يحاكي secret-tool: store يحفظ، وlookup يعيد ما حُفظ."""

    def __init__(self, works=True):
        self.secret = None
        self.works = works

    def __call__(self, args, stdin=None):
        if not self.works:
            return None
        result = mock.Mock(returncode=0, stdout=b"")
        if args[0] == "store":
            self.secret = stdin
        elif args[0] == "lookup":
            if self.secret is None:
                result.returncode = 1
            else:
                result.stdout = self.secret + b"\n"
        return result


@unittest.skipUnless(HAVE_CRYPTO, "cryptography غير منصّبة")
class LinuxProtectionTests(unittest.TestCase):

    def setUp(self):
        self.home = tempfile.mkdtemp(prefix="asbat-protect-test-")
        self.addCleanup(shutil.rmtree, self.home, ignore_errors=True)
        env = mock.patch.dict(os.environ, {"ASBAT_SCANNER_HOME": self.home})
        env.start()
        self.addCleanup(env.stop)
        protect._key_cache.clear()
        self.addCleanup(protect._key_cache.clear)

    def keyring(self, works=True):
        fake = FakeKeyring(works)
        patcher = mock.patch.object(protect, "_secret_tool", fake)
        patcher.start()
        self.addCleanup(patcher.stop)
        return fake

    def restart(self):
        """كأن الخدمة أُعيد تشغيلها: المفتاح يُقرأ من مصدره من جديد."""
        protect._key_cache.clear()

    def test_round_trip_and_nothing_readable_on_disk(self):
        self.keyring(works=False)
        stored = protect._linux_protect(JPEG_PAGE)
        self.assertTrue(stored.startswith(protect.MAGIC))
        self.assertNotIn(b"\xff\xd8", stored[:16])
        self.assertNotIn(b"page" * 4, stored)
        self.assertNotEqual(protect._linux_protect(JPEG_PAGE), stored)  # nonce جديد كل مرة
        self.restart()
        self.assertEqual(protect._linux_unprotect(stored), JPEG_PAGE)

    def test_without_a_keyring_the_key_is_a_private_file(self):
        self.keyring(works=False)
        protect._linux_protect(JPEG_PAGE)
        self.assertEqual(protect.key_source(), "file")
        key_file = os.path.join(self.home, protect.KEY_FILE)
        with open(key_file, "rb") as handle:
            self.assertEqual(len(base64.b64decode(handle.read())), protect.KEY_SIZE)
        if os.name == "posix":
            self.assertEqual(os.stat(key_file).st_mode & 0o777, 0o600)

    def test_with_a_keyring_no_key_file_is_written(self):
        fake = self.keyring()
        stored = protect._linux_protect(JPEG_PAGE)
        self.assertEqual(protect.key_source(), "keyring")
        self.assertIsNotNone(fake.secret)
        self.assertFalse(os.path.exists(os.path.join(self.home, protect.KEY_FILE)))
        self.restart()
        self.assertEqual(protect._linux_unprotect(stored), JPEG_PAGE)

    def test_a_pinned_keyring_that_is_locked_refuses_instead_of_switching(self):
        fake = self.keyring()
        protect._linux_protect(JPEG_PAGE)
        self.restart()
        fake.works = False
        with self.assertRaises(protect.ProtectionUnavailable):
            protect._linux_protect(JPEG_PAGE)
        self.assertFalse(os.path.exists(os.path.join(self.home, protect.KEY_FILE)))

    def test_a_deleted_key_file_refuses_instead_of_making_a_new_key(self):
        self.keyring(works=False)
        protect._linux_protect(JPEG_PAGE)
        os.remove(os.path.join(self.home, protect.KEY_FILE))
        self.restart()
        with self.assertRaises(protect.ProtectionUnavailable):
            protect._linux_protect(JPEG_PAGE)

    def test_modified_or_foreign_data_is_refused(self):
        self.keyring(works=False)
        stored = bytearray(protect._linux_protect(JPEG_PAGE))
        stored[-1] ^= 1
        with self.assertRaises(protect.ProtectionUnavailable):
            protect._linux_unprotect(bytes(stored))
        with self.assertRaises(protect.ProtectionUnavailable):
            protect._linux_unprotect(JPEG_PAGE)

    def test_another_users_key_cannot_read_the_pages(self):
        self.keyring(works=False)
        stored = protect._linux_protect(JPEG_PAGE)
        other = tempfile.mkdtemp(prefix="asbat-protect-other-")
        self.addCleanup(shutil.rmtree, other, ignore_errors=True)
        with mock.patch.dict(os.environ, {"ASBAT_SCANNER_HOME": other}):
            self.restart()
            protect._linux_protect(b"x")  # مفتاح جديد لمستخدم آخر
            with self.assertRaises(protect.ProtectionUnavailable):
                protect._linux_unprotect(stored)


class UnsupportedPlatformTests(unittest.TestCase):

    def test_no_silent_plain_text_without_the_explicit_test_flag(self):
        with mock.patch.object(protect.sys, "platform", "darwin"), mock.patch.dict(os.environ, {}, clear=False):
            os.environ.pop("ASBAT_SCANNER_INSECURE_TEST", None)
            with self.assertRaises(protect.ProtectionUnavailable):
                protect.protect(b"data")


if __name__ == "__main__":
    unittest.main()
