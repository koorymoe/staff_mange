"""اختبارات إصلاحات ما قبل التفعيل (قاعدة اختبار معزولة؛ الأرقام قيم اختبار اعتباطية، لا سياسة)."""

import datetime
import threading
from decimal import Decimal
from unittest import mock

from django.core.exceptions import PermissionDenied, ValidationError
from django.db import connection
from django.test import TestCase, TransactionTestCase
from rest_framework.test import APIClient

from apps.notifications.models import Notification
from apps.workflow.services.runtime import cancel_instance, take_action

from .. import balance, codes, privacy, rules, services
from ..models import LeaveProfile, LeaveRequest, LeaveRule, LedgerEntry, RuleKey, RuleSource, YearClose
from ..workflow_subject import LEAVE
from .test_leaves import A, D, T, World, pdf

S = RuleSource


def draft(world, kind, key, value, source=S.OPERATIONAL, *, by=None, start=D(2000, 1, 1), supersedes=None, user_type=None):
    return rules.create_rule(actor=by or world.hr, leave_type=kind, key=key, value=Decimal(value), source=source, user_type=user_type,
                             effective_from=start, reference_number="" if source == S.OPERATIONAL else "REF-%s" % value,
                             supersedes=supersedes)


class SelfApprovalTests(World, TestCase):
    def setUp(self):
        self.make_world()
        self.grant(self.hr, self.role("rules-both", [codes.MANAGE_RULES, codes.APPROVE_RULES]), "GLOBAL")
        self.grant(self.bob, self.role("rules-approver", [codes.APPROVE_RULES]), "GLOBAL")

    def test_author_cannot_approve_own_rule_even_holding_both_codes(self):
        rule = draft(self, self.annual, RuleKey.MAX_PER_REQUEST, "3")
        with self.assertRaises(PermissionDenied):
            rules.approve(actor=self.hr, rule=rule)
        rule.refresh_from_db()
        self.assertEqual(rule.status, "DRAFT")

    def test_editor_cannot_approve(self):
        rule = draft(self, self.annual, RuleKey.MAX_PER_REQUEST, "3")
        rules.update_draft(actor=self.bob, rule=rule, value=Decimal(4))
        with self.assertRaises(PermissionDenied):
            rules.approve(actor=self.bob, rule=rule)
        with self.assertRaises(PermissionDenied):
            rules.approve(actor=self.hr, rule=rule)
        self.assertEqual(rules.approve(actor=self.head_approver(), rule=rule).status, "APPROVED")

    def head_approver(self):
        self.grant(self.head, self.role("rules-approver-2", [codes.APPROVE_RULES]), "GLOBAL")
        return self.head

    def test_active_superuser_exemption_is_recorded_and_limited(self):
        from apps.audit.models import AuditLog

        from ..models import RuleEvent

        rule = draft(self, self.annual, RuleKey.MAX_PER_REQUEST, "3", by=self.root_user)
        approved = rules.approve(actor=self.root_user, rule=rule)
        self.assertEqual(approved.status, "APPROVED")
        self.assertTrue(RuleEvent.objects.filter(rule=rule, action="SELF_EXEMPT", actor=self.root_user).exists())
        self.assertTrue(AuditLog.objects.filter(target_object_id=rule.pk, changes__self_approval_exemption=True).exists())
        law = rules.approve(actor=self.hr, rule=draft(self, self.sick, RuleKey.MAX_PER_REQUEST, "9", S.LAW, by=self.root_user))
        with self.assertRaises(ValidationError):  # الاستثناء لا يمتد إلى الإحلال الممنوع
            rules.approve(actor=self.root_user, rule=draft(self, self.sick, RuleKey.MAX_PER_REQUEST, "2", by=self.root_user,
                                                           start=D(2020, 1, 1), supersedes=law))
        with self.assertRaises(ValidationError):  # ولا إلى إيقاف قاعدة ملزمة بلا سند
            rules.retire(actor=self.root_user, rule=law, reason="x")

    def test_superuser_exemption_needs_the_code_in_the_catalog(self):
        from apps.authorization.models import Permission

        rule = draft(self, self.annual, RuleKey.MAX_PER_REQUEST, "3", by=self.root_user)
        Permission.objects.filter(code=codes.APPROVE_RULES).update(is_active=False)
        with self.assertRaises(PermissionDenied):
            rules.approve(actor=self.root_user, rule=rule)

    def test_inactive_superuser_gets_no_exemption(self):
        rule = draft(self, self.annual, RuleKey.MAX_PER_REQUEST, "3", by=self.root_user)
        type(self.root_user).objects.filter(pk=self.root_user.pk).update(is_active=False)
        self.root_user.refresh_from_db()
        with self.assertRaises(PermissionDenied):
            rules.approve(actor=self.root_user, rule=rule)

    def test_another_authorised_person_approves(self):
        rule = draft(self, self.annual, RuleKey.MAX_PER_REQUEST, "3")
        self.assertEqual(rules.approve(actor=self.bob, rule=rule).approved_by, self.bob)

    def test_api_path_enforces_the_same_rule(self):
        client = APIClient()
        client.force_authenticate(self.hr)
        created = client.post("/api/leaves/rules/", {"leave_type": self.annual.pk, "key": RuleKey.MAX_PER_REQUEST, "value": "3",
                                                    "source": S.OPERATIONAL, "effective_from": "2000-01-01"}, format="json")
        self.assertEqual(created.status_code, 201, created.content)
        self.assertEqual(client.post(f"/api/leaves/rules/{created.json()['id']}/approve/", {}, format="json").status_code, 403)
        client.force_authenticate(self.bob)
        self.assertEqual(client.post(f"/api/leaves/rules/{created.json()['id']}/approve/", {}, format="json").status_code, 200)


class ReplacementTests(World, TestCase):
    def setUp(self):
        self.make_world()

    def approve(self, rule):
        return rules.approve(actor=self.root_user, rule=rule)

    def test_operational_cannot_supersede_a_binding_rule(self):
        for binding in (S.LAW, S.INSTRUCTION):
            law = self.approve(draft(self, self.annual, RuleKey.MAX_PER_REQUEST, "9", binding, start=D(2001, 1, 1)))
            attempt = draft(self, self.annual, RuleKey.MAX_PER_REQUEST, "2", start=D(2020, 1, 1), supersedes=law)
            with self.assertRaises(ValidationError):
                self.approve(attempt)
            law.refresh_from_db()
            self.assertIsNone(law.effective_to)
            self.assertEqual(rules.resolve(self.annual, RuleKey.MAX_PER_REQUEST, None, D(2025, 1, 1)).value, 9)
            rules.retire(actor=self.root_user, rule=law, reason="تنظيف الاختبار", reference="X-1")

    def test_decision_cannot_supersede_binding_and_unresolved_pairs_need_review(self):
        law = self.approve(draft(self, self.annual, RuleKey.MAX_PER_REQUEST, "9", S.LAW))
        with self.assertRaises(ValidationError):
            self.approve(draft(self, self.annual, RuleKey.MAX_PER_REQUEST, "5", S.DECISION, start=D(2020, 1, 1), supersedes=law))
        with self.assertRaises(ValidationError):  # ترتيب التشريع والتعليمات غير موثّق: مراجعة لا إحلال تلقائي
            self.approve(draft(self, self.annual, RuleKey.MAX_PER_REQUEST, "6", S.INSTRUCTION, start=D(2020, 1, 1), supersedes=law))

    def test_compatible_replacements_are_allowed(self):
        law = self.approve(draft(self, self.annual, RuleKey.MAX_PER_REQUEST, "9", S.LAW))
        newer = self.approve(draft(self, self.annual, RuleKey.MAX_PER_REQUEST, "10", S.LAW, start=D(2020, 1, 1), supersedes=law))
        law.refresh_from_db()
        self.assertEqual(law.effective_to, D(2019, 12, 31))
        self.assertEqual(newer.status, "APPROVED")
        setting = self.approve(draft(self, self.sick, RuleKey.MAX_PER_REQUEST, "3"))
        self.approve(draft(self, self.sick, RuleKey.MAX_PER_REQUEST, "4", start=D(2020, 1, 1), supersedes=setting))
        later = self.approve(draft(self, self.sick, RuleKey.NOTICE_DAYS, "1"))
        self.approve(draft(self, self.sick, RuleKey.NOTICE_DAYS, "2", S.INSTRUCTION, start=D(2020, 1, 1), supersedes=later))

    def test_retiring_a_binding_rule_needs_its_repeal_reference(self):
        law = self.approve(draft(self, self.annual, RuleKey.MAX_PER_REQUEST, "9", S.LAW))
        with self.assertRaises(ValidationError):
            rules.retire(actor=self.root_user, rule=law, reason="أُلغي")
        retired = rules.retire(actor=self.root_user, rule=law, reason="أُلغي", reference="كتاب 12")
        self.assertIn("كتاب 12", retired.status_reason)

    def test_approved_rule_stays_immutable(self):
        rule = self.approve(draft(self, self.annual, RuleKey.MAX_PER_REQUEST, "9"))
        with self.assertRaises(ValidationError):
            rules.update_draft(actor=self.root_user, rule=rule, value=Decimal(1))
        with self.assertRaises(ValidationError):
            self.approve(rule)


class YearCloseTests(World, TestCase):
    def setUp(self):
        self.make_world()
        self.year = 2031
        balance.set_opening(actor=self.root_user, user=self.alice, balance_type=self.annual, year=self.year, amount=Decimal(10), reference="O")

    def carry_rule(self, value):
        rules.approve(actor=self.root_user, rule=draft(self, self.annual, RuleKey.MAX_CARRYOVER, value))

    def close(self):
        return balance.close_year(actor=self.root_user, balance_type=self.annual, year=self.year, users=[self.alice])

    def state(self, year):
        return balance.summary(self.alice, self.annual, year)

    def test_full_carryover_is_counted_once(self):
        self.carry_rule("20")
        done, refused = self.close()
        self.assertEqual((len(done), refused), (1, []))
        self.assertEqual(self.state(self.year)["available"], 0)
        self.assertEqual(self.state(self.year)["carried_out"], 10)
        self.assertEqual(self.state(self.year + 1)["available"], 10)
        closing = YearClose.objects.get()
        self.assertEqual((closing.carry_out.amount, closing.carry_in.amount, closing.expiry), (-10, 10, None))

    def test_partial_carryover_expires_the_rest(self):
        self.carry_rule("4")
        self.close()
        self.assertEqual(self.state(self.year)["available"], 0)
        self.assertEqual(self.state(self.year)["expired"], 6)
        self.assertEqual(self.state(self.year + 1)["available"], 4)

    def test_repeat_close_is_refused_and_changes_nothing(self):
        self.carry_rule("4")
        self.close()
        count = LedgerEntry.objects.count()
        done, refused = self.close()
        self.assertEqual((done, len(refused)), ([], 1))
        self.assertEqual(LedgerEntry.objects.count(), count)

    def test_without_rule_nothing_is_closed(self):
        done, refused = self.close()
        self.assertEqual((done, len(refused)), ([], 1))
        self.assertFalse(YearClose.objects.exists())

    def test_failure_midway_rolls_back_all_entries_of_that_employee(self):
        self.carry_rule("4")
        before = LedgerEntry.objects.count()
        with mock.patch.object(YearClose.objects, "create", side_effect=RuntimeError("boom")), self.assertRaises(RuntimeError):
            self.close()
        self.assertEqual(LedgerEntry.objects.count(), before)
        self.assertFalse(YearClose.objects.exists())
        self.assertEqual(Decimal(self.close()[0][0]["carried"]), 4)

    def test_closed_year_refuses_new_requests_openings_and_grants_but_allows_documented_adjustment(self):
        self.carry_rule("4")
        self.close()
        old = D(self.year, 3, 3)
        with self.assertRaises(ValidationError):
            balance.reserve(LeaveRequest(requester=self.alice.profile, start_date=old, end_date=old, amount=Decimal(1), round=1),
                            self.annual, self.root_user)
        with self.assertRaises(ValidationError):
            balance.set_opening(actor=self.root_user, user=self.alice, balance_type=self.annual, year=self.year, amount=Decimal(1), reference="O2")
        rules.approve(actor=self.root_user, rule=draft(self, self.annual, RuleKey.ANNUAL_ENTITLEMENT, "12"))
        self.assertEqual(len(balance.grant_annual(actor=self.root_user, balance_type=self.annual, year=self.year, users=[self.alice])[1]), 1)
        balance.adjust(actor=self.root_user, user=self.alice, balance_type=self.annual, year=self.year, amount=Decimal(1), reference="ت-1", note="تصحيح")

    def test_backdated_request_on_closed_year_is_refused(self):
        past = D.today().year - 1
        self.annual.allows_past = True
        self.annual.save()
        self.carry_rule("4")
        balance.set_opening(actor=self.root_user, user=self.alice, balance_type=self.annual, year=past, amount=Decimal(5), reference="O")
        balance.close_year(actor=self.root_user, balance_type=self.annual, year=past, users=[self.alice])
        with self.assertRaises(ValidationError):
            self.submit(start=D(past, 6, 2))
        self.assertFalse(LeaveRequest.objects.exists())

    def test_pending_reservation_blocks_closing(self):
        self.carry_rule("4")
        day = self.workday()
        balance.set_opening(actor=self.root_user, user=self.alice, balance_type=self.annual, year=day.year, amount=Decimal(5), reference="O")
        self.submit(start=day)
        done, refused = balance.close_year(actor=self.root_user, balance_type=self.annual, year=day.year, users=[self.alice])
        self.assertEqual((done, len(refused)), ([], 1))


class EntitlementSemanticsTests(World, TestCase):
    """يثبّت السلوك الحالي الموثّق في RULE_HELP حتى لا يتغيّر بلا قصد (السلوك نفسه ينتظر اعتماداً رسمياً)."""

    def setUp(self):
        self.make_world()
        rules.approve(actor=self.root_user, rule=draft(self, self.annual, RuleKey.ANNUAL_ENTITLEMENT, "12"))
        self.profile = LeaveProfile.objects.get(user=self.alice)

    def started(self, day):
        self.profile.service_start = day
        self.profile.save()

    def test_full_year_needs_no_prorate_rule(self):
        self.started(D(2031, 1, 1))
        self.assertEqual(balance.entitlement(self.alice, self.annual, 2031)[0], 12)

    def test_mid_year_without_prorate_rule_is_refused(self):
        self.started(D(2031, 7, 1))
        with self.assertRaises(ValidationError):
            balance.entitlement(self.alice, self.annual, 2031)

    def test_prorate_zero_means_full_and_non_zero_means_by_days(self):
        self.started(D(2031, 7, 1))
        rule = rules.approve(actor=self.root_user, rule=draft(self, self.annual, RuleKey.PRORATE_FIRST_YEAR, "0"))
        self.assertEqual(balance.entitlement(self.alice, self.annual, 2031)[0], 12)
        rules.retire(actor=self.root_user, rule=rule, reason="اختبار")
        LeaveRule.objects.filter(pk=rule.pk).update(effective_to=D(1999, 12, 31), effective_from=D(1999, 1, 1))
        rules.approve(actor=self.root_user, rule=draft(self, self.annual, RuleKey.PRORATE_FIRST_YEAR, "1"))
        self.assertEqual(balance.entitlement(self.alice, self.annual, 2031)[0], Decimal("6.05"))  # 12 × 184 ÷ 365

    def test_min_service_counts_calendar_months_to_december_ignoring_the_day(self):
        rules.approve(actor=self.root_user, rule=draft(self, self.annual, RuleKey.PRORATE_FIRST_YEAR, "0"))
        rules.approve(actor=self.root_user, rule=draft(self, self.annual, RuleKey.MIN_SERVICE_MONTHS, "11"))
        self.started(D(2031, 1, 31))
        self.assertEqual(balance.entitlement(self.alice, self.annual, 2031)[0], 12)  # 12 − 1 = 11 شهراً
        self.started(D(2031, 2, 1))
        with self.assertRaises(ValidationError):
            balance.entitlement(self.alice, self.annual, 2031)


class TypePermissionTests(World, TestCase):
    def setUp(self):
        self.make_world()
        self.client = APIClient()
        self.grant(self.bob, self.role("rules-only", [codes.APPROVE_RULES]), "GLOBAL")
        self.grant(self.head, self.role("types-only", [codes.MANAGE_TYPES]), "GLOBAL")

    def call(self, user, method, path, data=None):
        self.client.force_authenticate(user)
        return getattr(self.client, method)(f"/api/leaves/{path}", data or {}, format="json")

    def test_rule_roles_read_types_but_cannot_change_them(self):
        self.assertEqual(self.call(self.bob, "get", "types/").status_code, 200)
        self.assertEqual(self.call(self.bob, "post", "types/", {"code": "x", "name_ar": "x"}).status_code, 403)
        self.assertEqual(self.call(self.bob, "patch", f"types/{self.sick.pk}/", {"name_ar": "y"}).status_code, 403)
        self.assertEqual(self.call(self.bob, "get", "rules/").status_code, 200)

    def test_type_manager_changes_types_but_cannot_approve_rules(self):
        self.assertEqual(self.call(self.head, "patch", f"types/{self.annual.pk}/", {"description": "وصف"}).status_code, 200)
        rule = draft(self, self.sick, RuleKey.MAX_PER_REQUEST, "2")
        self.assertEqual(self.call(self.head, "post", f"rules/{rule.pk}/approve/").status_code, 403)

    def test_nobody_else_reads_types(self):
        self.assertEqual(self.call(self.alice, "get", "types/").status_code, 403)


class PrivacyTests(World, TestCase):
    def setUp(self):
        self.make_world()
        self.client = APIClient()
        with self.captureOnCommitCallbacks(execute=True):
            self.row, _ = self.submit(kind=self.sick, reason="تشخيص", files=[pdf()])

    def get(self, user, path):
        self.client.force_authenticate(user)
        return self.client.get(f"/api/leaves/{path}")

    def test_requester_decision_notification_names_their_own_type(self):
        with self.captureOnCommitCallbacks(execute=True):
            take_action(task=self.task(self.row), action=A.APPROVE, actor=self.head)
        note = Notification.objects.get(title__startswith="طلب الإجازة:")
        self.assertIn("sick", note.body)
        self.assertTrue(note.deliveries.filter(recipient=self.alice).exists())

class WorkflowEdgeTests(World, TestCase):
    def setUp(self):
        self.make_world()
        balance.set_opening(actor=self.root_user, user=self.alice, balance_type=self.annual, year=self.workday().year,
                            amount=Decimal(5), reference="O")

    def test_admin_cancel_releases_the_reservation(self):
        row, instance = self.submit()
        cancel_instance(instance=instance, actor=self.root_user, reason="إلغاء إداري")
        row.refresh_from_db()
        self.assertEqual(row.status, "WITHDRAWN")
        self.assertEqual(balance.summary(self.alice, self.annual, row.start_date.year)["reserved"], 0)

    def test_unrouted_request_is_rolled_back_with_a_reason(self):
        from apps.organisation.models import PositionAssignment

        PositionAssignment.objects.all().delete()
        with self.assertRaises(ValidationError) as caught:
            self.submit()
        self.assertIn("شاغر", str(caught.exception))
        self.assertFalse(LeaveRequest.objects.exists())
        self.assertFalse(LedgerEntry.objects.filter(kind="RESERVE").exists())

    def test_preview_computes_without_saving(self):
        client = APIClient()
        client.force_authenticate(self.alice)
        day = self.workday()
        data = client.get("/api/leaves/preview/", {"leave_type": self.annual.pk, "start_date": day, "end_date": day + T(days=1)}).json()
        self.assertTrue(data["ok"])
        self.assertEqual(Decimal(data["amount"]), 2)
        self.assertFalse(LeaveRequest.objects.exists())
        client.force_authenticate(self.bob)
        self.assertFalse(client.get("/api/leaves/preview/", {"leave_type": self.annual.pk, "start_date": day}).json()["ok"])


class ConcurrencyTests(World, TransactionTestCase):
    """طلبان متزامنان فعلاً (خيطان، اتصالان بقاعدة الاختبار) للموظف نفسه بفترة متداخلة لنوع لا يخصم: ينجح واحد فقط."""

    serialized_rollback = True

    def setUp(self):
        self.make_world()

    def race(self, attempt):
        results, barrier = [], threading.Barrier(2)

        def run():
            try:
                barrier.wait(timeout=10)
                attempt()
                results.append("ok")
            except ValidationError:
                results.append("refused")
            except Exception as error:  # noqa: BLE001
                results.append(repr(error))
            finally:
                connection.close()

        threads = [threading.Thread(target=run) for _ in range(2)]
        for thread in threads:
            thread.start()
        for thread in threads:
            thread.join(timeout=60)
        return sorted(results)

    def test_overlap_is_not_bypassed_by_simultaneous_submissions(self):
        day = self.workday()
        self.assertEqual(self.race(lambda: self.submit(kind=self.sick, start=day)), ["ok", "refused"])
        self.assertEqual(LeaveRequest.objects.count(), 1)

    def test_yearly_limit_is_not_bypassed(self):
        rules.approve(actor=self.root_user, rule=draft(self, self.sick, RuleKey.MAX_PER_YEAR, "1"))
        first, second = self.workday(), self.workday(40)
        if first.year != second.year:
            self.skipTest("الطلبان في سنتين")
        starts = iter([first, second])
        lock = threading.Lock()

        def attempt():
            with lock:
                day = next(starts)
            self.submit(kind=self.sick, start=day)

        self.assertEqual(self.race(attempt), ["ok", "refused"])
        self.assertEqual(LeaveRequest.objects.count(), 1)
