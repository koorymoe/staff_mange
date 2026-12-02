from django.core.exceptions import PermissionDenied, ValidationError
from django.test import SimpleTestCase, TestCase
from django.urls import resolve
from django.urls.exceptions import Resolver404
from rest_framework.test import APIRequestFactory, force_authenticate
from rest_framework.views import APIView

from apps.accounts.services.account import create_account

from ..api.base import ArchiveAPIMixin
from ..api.errors import NOT_FOUND, UploadTooLarge
from ..models import ArchiveLetter
from ..services.files import AttachmentNotFound, StoredFileMissing
from ..services.letters import LetterNotFound
from ..services.settings import NOT_CONFIGURED, PolicyNotConfigured


def raising(error):
    class Probe(ArchiveAPIMixin, APIView):
        def get(self, request):
            raise error

    return Probe.as_view()


class Listing(ArchiveAPIMixin, APIView):
    def get(self, request):
        paginator = self.pagination_class()
        page = paginator.paginate_queryset(list(range(250)), request, view=self)
        return paginator.get_paginated_response(page)


class ErrorTranslationTests(TestCase):
    def setUp(self):
        self.factory = APIRequestFactory()
        self.user = create_account(username="api.probe")

    def call(self, view, path="/probe/", authenticate=True):
        request = self.factory.get(path)
        if authenticate:
            force_authenticate(request, user=self.user)
        response = view(request)
        response.render()
        return response

    # --- غير موجود موحّد ---
    def test_hidden_missing_and_unknown_records_share_one_404(self):
        bodies = set()
        for error in (LetterNotFound(5), AttachmentNotFound(7), ArchiveLetter.DoesNotExist()):
            with self.subTest(error=type(error).__name__):
                response = self.call(raising(error))
                self.assertEqual(response.status_code, 404)
                self.assertEqual(response.data, {"detail": NOT_FOUND})
                bodies.add(response.content)
        self.assertEqual(len(bodies), 1)

    # --- بقية الترجمات ---
    def test_validation_errors_keep_their_fields(self):
        response = self.call(raising(ValidationError({"subject": ["الموضوع مطلوب."]})))
        self.assertEqual((response.status_code, response.data), (400, {"subject": ["الموضوع مطلوب."]}))
        response = self.call(raising(ValidationError("رسالة عامة")))
        self.assertEqual((response.status_code, response.data), (400, {"detail": ["رسالة عامة"]}))

    def test_an_unconfigured_policy_is_a_conflict_not_a_bad_request(self):
        response = self.call(raising(PolicyNotConfigured({"file": NOT_CONFIGURED})))
        self.assertEqual((response.status_code, response.data), (409, {"file": [NOT_CONFIGURED]}))

    def test_missing_storage_is_gone_without_details(self):
        response = self.call(raising(StoredFileMissing(9)))
        self.assertEqual(response.status_code, 410)
        self.assertNotIn("9", str(response.data))

    def test_refusal_and_upload_size_keep_their_codes(self):
        self.assertEqual(self.call(raising(PermissionDenied())).status_code, 403)
        self.assertEqual(self.call(raising(UploadTooLarge())).status_code, 413)

    def test_unauthenticated_requests_are_401(self):
        self.assertEqual(self.call(raising(LetterNotFound(1)), authenticate=False).status_code, 401)

    def test_unexpected_errors_are_not_hidden_as_404(self):
        with self.assertRaises(RuntimeError):
            self.call(raising(RuntimeError("bug")))

    # --- التقسيم إلى صفحات ---
    def test_pagination_defaults_to_20_and_caps_at_100(self):
        view = Listing.as_view()
        first = self.call(view)
        self.assertEqual((first.data["count"], len(first.data["results"])), (250, 20))
        self.assertEqual(len(self.call(view, "/probe/?page_size=500").data["results"]), 100)
        self.assertEqual(self.call(view, "/probe/?page=99").status_code, 404)


class RoutingTests(SimpleTestCase):

    # --- الربط بالمشروع ---
    def test_the_archive_prefix_is_mounted_once(self):
        from config import urls

        mounted = [entry for entry in urls.urlpatterns if str(entry.pattern) == "api/archive/"]
        self.assertEqual(len(mounted), 1)
        self.assertEqual(mounted[0].urlconf_name.__name__, "apps.archive.urls")
        self.assertEqual(resolve("/api/archive/letters/").url_name, "archive-letter-list")
        with self.assertRaises(Resolver404):
            resolve("/api/archive/settings/unknown/")
