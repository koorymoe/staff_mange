from django.urls import re_path
from rest_framework.routers import SimpleRouter

from .api.views import (
    CATALOG_KINDS, DIRECTIONS, AttachmentPolicyView, CatalogItemView, CatalogView, FileViewSet, LetterViewSet,
    NumberingPolicyListView, NumberingPublishView, NumberPreviewView, OptionsView,
)

from .api.referral_views import (
    LetterReferralsView, LetterTrackingView, RecipientsView, ReferralActionView, ReferralCountView, ReferralFileView,
    ReferralInboxView, SimilarLettersView, TrackingSettingsView,
)

from .api.policy_views import (
    AccessView, DisposeView, PrintLayoutsView, PrintLayoutView, HoldView, QrView, SuggestView, TemplateView, TemplatesView, ThreadView, DueForDisposalView, InsightsView, PrintView, RestrictView, RetentionRuleView, RetentionRulesView,
    RetentionView,
)

router = SimpleRouter()
router.register("letters", LetterViewSet, basename="archive-letter")
router.register("files", FileViewSet, basename="archive-file")

urlpatterns = [
    re_path(r"^insights/$", InsightsView.as_view(), name="archive-insights"),
    re_path(r"^letters/(?P<letter_id>[0-9]{1,18})/restrict/$", RestrictView.as_view(), name="archive-letter-restrict"),
    re_path(r"^letters/(?P<letter_id>[0-9]{1,18})/access/$", AccessView.as_view(), name="archive-letter-access"),
    re_path(r"^letters/(?P<letter_id>[0-9]{1,18})/print/$", PrintView.as_view(), name="archive-letter-print"),
    re_path(r"^letters/(?P<letter_id>[0-9]{1,18})/retention/$", RetentionView.as_view(), name="archive-letter-retention"),
    re_path(r"^letters/(?P<letter_id>[0-9]{1,18})/dispose/$", DisposeView.as_view(), name="archive-letter-dispose"),
    re_path(r"^letters/(?P<letter_id>[0-9]{1,18})/hold/$", HoldView.as_view(), name="archive-letter-hold"),
    re_path(r"^letters/(?P<letter_id>[0-9]{1,18})/thread/$", ThreadView.as_view(), name="archive-letter-thread"),
    re_path(r"^letters/(?P<letter_id>[0-9]{1,18})/qr/$", QrView.as_view(), name="archive-letter-qr"),
    re_path(r"^settings/print-layouts/$", PrintLayoutsView.as_view(), name="archive-print-layouts"),
    re_path(r"^settings/print-layouts/(?P<layout_id>[0-9]{1,18})/$", PrintLayoutView.as_view(), name="archive-print-layout"),
    re_path(r"^letters/suggest/$", SuggestView.as_view(), name="archive-suggest"),
    re_path(r"^templates/$", TemplatesView.as_view(), name="archive-templates"),
    re_path(r"^templates/(?P<template_id>[0-9]{1,18})/$", TemplateView.as_view(), name="archive-template"),
    re_path(r"^retention/due/$", DueForDisposalView.as_view(), name="archive-retention-due"),
    re_path(r"^settings/retention/$", RetentionRulesView.as_view(), name="archive-retention-rules"),
    re_path(r"^settings/retention/(?P<rule_id>[0-9]{1,18})/$", RetentionRuleView.as_view(), name="archive-retention-rule"),
    re_path(r"^letters/(?P<letter_id>[0-9]{1,18})/referrals/$", LetterReferralsView.as_view(), name="archive-letter-referrals"),
    re_path(r"^letters/(?P<letter_id>[0-9]{1,18})/(?P<action>reply|close|reopen|deadline)/$", LetterTrackingView.as_view(),
            name="archive-letter-tracking"),
    re_path(r"^referrals/$", ReferralInboxView.as_view(), name="archive-referrals"),
    re_path(r"^letters/similar/$", SimilarLettersView.as_view(), name="archive-similar"),
    re_path(r"^settings/tracking/$", TrackingSettingsView.as_view(), name="archive-tracking-settings"),
    re_path(r"^referrals/count/$", ReferralCountView.as_view(), name="archive-referral-count"),
    re_path(r"^referrals/recipients/$", RecipientsView.as_view(), name="archive-referral-recipients"),
    re_path(r"^referrals/(?P<referral_id>[0-9]{1,18})/files/$", ReferralFileView.as_view(), name="archive-referral-files"),
    re_path(r"^referrals/(?P<referral_id>[0-9]{1,18})/(?P<action>acknowledge|answer|withdraw|forward|escalate)/$",
            ReferralActionView.as_view(), name="archive-referral-action"),
    re_path(r"^options/$", OptionsView.as_view(), name="archive-options"),
    re_path(rf"^numbering/(?P<direction>{DIRECTIONS})/preview/$", NumberPreviewView.as_view(),
            name="archive-number-preview"),
    re_path(r"^settings/attachments/$", AttachmentPolicyView.as_view(), name="archive-attachment-policy"),
    re_path(r"^settings/numbering/$", NumberingPolicyListView.as_view(), name="archive-numbering-policies"),
    re_path(rf"^settings/numbering/(?P<direction>{DIRECTIONS})/$", NumberingPublishView.as_view(),
            name="archive-numbering-publish"),
    re_path(rf"^settings/(?P<kind>{CATALOG_KINDS})/$", CatalogView.as_view(), name="archive-catalog"),
    re_path(rf"^settings/(?P<kind>{CATALOG_KINDS})/(?P<row_id>[0-9]{{1,18}})/$", CatalogItemView.as_view(),
            name="archive-catalog-item"),
    *router.urls,
]
