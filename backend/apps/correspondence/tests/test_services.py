import threading

from django.core.exceptions import PermissionDenied, ValidationError
from django.db import connection
from django.test import TransactionTestCase

from apps.accounts.models import User
from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.authorization import services as authorization_services
from apps.authorization.models import RolePermission, Scope
from apps.organisation import services as organisation_services
from apps.organisation.models import PositionAssignment

from .. import codes, services
from ..models import Correspondence, CorrespondenceType
from .base import CODES, SETUP, CorrespondenceFixture, assign_role, build_world, make_role

Status = Correspondence.Status
NO_GRANT, NOT_COVERED, NOT_HOLDER = "NO_GRANT", "NOT_COVERED", services.NOT_POSITION_HOLDER


class _ServiceAssertions:
    def give_global(self, user):
        assign_role(user, make_role(f"global-{user.username}", *CODES))
        return user

    def assert_invalid(self, code, function, *args, **kwargs):
        with self.assertRaises(ValidationError) as caught:
            function(*args, **kwargs)
        self.assertEqual(caught.exception.code, code)

    def assert_denied(self, reason, function, *args, **kwargs):
        before = AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION).count()
        with self.assertRaises(PermissionDenied):
            function(*args, **kwargs)
        denials = AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION)
        self.assertEqual(denials.count(), before + 1)
        self.assertEqual(denials.latest("pk").changes["reason"], reason)

    def withdraw(self, code):
        link = RolePermission.objects.get(role=self.correspondent, permission__code=code)
        authorization_services.withdraw_role_permission(actor=SETUP, role_permission=link)

    def end(self, position):
        assignment = PositionAssignment.objects.get(position=position, is_active=True)
        organisation_services.cancel_assignment(actor=SETUP, assignment=assignment, reason="Left the post.")


class SendTests(_ServiceAssertions, CorrespondenceFixture):
    def test_authorized_send_across_branches_goes_in_transit_to_the_branch_head(self):
        letter = self.send(self.lab_staff, self.civil_staff)
        self.assertEqual((letter.status, letter.current_recipient_position), (Status.IN_TRANSIT, self.civil_head))
        self.assertEqual((letter.structure_version, letter.created_by.username), (self.version, "lab-staff"))
        [step] = letter.route_steps.all()
        self.assertEqual((step.sequence, step.action, step.from_position, step.to_position), (1, "SEND", self.lab_staff, self.civil_head))
        self.assertEqual(step.from_assignment.profile.user.username, "lab-staff")
        self.assertEqual(step.to_assignment.profile.user.username, "civil-head")

    def test_send_straight_to_the_target(self):
        upwards = self.send(self.lab_staff, self.cs_head)
        self.assertEqual((upwards.status, upwards.current_recipient_position), (Status.DELIVERED, self.cs_head))
        self.assertEqual(self.send(self.lab_head, self.lab_staff).status, Status.DELIVERED)

    def test_sender_equal_to_target_is_refused(self):
        self.assert_invalid("same_position", self.send, self.cs_head, self.cs_head)

    def test_actor_must_hold_the_sender_position(self):
        intruder = self.user_of(self.lab_staff)
        self.assert_denied(NOT_COVERED, self.send, self.cs_head, self.lab_staff, actor=intruder)
        self.assert_denied(NOT_HOLDER, self.send, self.cs_head, self.lab_staff, actor=self.give_global(intruder))
        self.assertFalse(Correspondence.objects.exists())

    def test_a_superuser_still_has_to_hold_the_position(self):
        superuser = create_account(username="root", is_staff=True, is_superuser=True, actor=SETUP)
        self.assert_denied(NOT_HOLDER, self.send, self.cs_head, self.lab_staff, actor=superuser)

    def test_a_holder_without_the_permission_is_denied(self):
        guest = self.new_user("guest")
        guest_position = self.new_position("guest", self.cs, self.cs_head, kind=None, holder=guest)
        self.assert_denied(NO_GRANT, self.send, guest_position, self.cs_head, actor=guest)

    def test_vacant_target_is_refused(self):
        vacant = self.new_position("vacant", self.civil, self.civil_head)
        self.assert_invalid("vacant_position", self.send, self.cs_staff, vacant)

    def test_vacant_first_stop_is_refused_without_escalation(self):
        self.end(self.civil_head)
        self.assert_invalid("vacant_position", self.send, self.cs_staff, self.civil_staff)
        self.assertFalse(Correspondence.objects.exists())

    def test_inactive_type_is_refused_and_an_active_one_kept(self):
        memo = CorrespondenceType.objects.create(code="memo", name_en="Memo", name_ar="مذكرة")
        letter = self.send(self.lab_staff, self.cs_head, correspondence_type=memo)
        self.assertEqual(letter.correspondence_type, memo)
        memo.is_active = False
        memo.save()
        self.assert_invalid("inactive_type", self.send, self.lab_staff, self.cs_head, correspondence_type=memo)
        letter.refresh_from_db()
        self.assertEqual(letter.correspondence_type, memo)

    def test_a_validation_error_writes_nothing_and_is_not_an_authorization_audit(self):
        self.assert_invalid("same_position", self.send, self.cs_head, self.cs_head)
        self.assertFalse(AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION).exists())


class ForwardTests(_ServiceAssertions, CorrespondenceFixture):
    def test_each_hop_is_computed_until_delivery(self):
        letter = self.send(self.dean, self.lab_staff)
        self.assertEqual(letter.current_recipient_position, self.cs_head)
        letter = self.act("forward", letter)
        self.assertEqual((letter.status, letter.current_recipient_position), (Status.IN_TRANSIT, self.lab_head))
        letter = self.act("forward", letter, note="for action")
        self.assertEqual((letter.status, letter.current_recipient_position), (Status.DELIVERED, self.lab_staff))
        self.assertEqual(self.steps(letter), [("SEND", "dean", "cs-head"), ("FORWARD", "cs-head", "lab-head"), ("FORWARD", "lab-head", "lab-staff")])
        self.assertEqual(letter.route_steps.get(sequence=3).note, "for action")

    def test_only_in_transit_can_be_forwarded(self):
        self.assert_invalid("invalid_state", self.act, "forward", self.send(self.lab_staff, self.cs_head))

    def test_only_the_current_holder_forwards(self):
        letter = self.send(self.dean, self.lab_staff)
        dean = self.user_of(self.dean)
        self.assert_denied(NOT_COVERED, self.act, "forward", letter, dean)
        self.assert_denied(NOT_HOLDER, self.act, "forward", letter, self.give_global(dean))

    def test_a_holder_without_the_forward_permission_is_denied(self):
        letter = self.send(self.dean, self.lab_staff)
        self.withdraw(codes.FORWARD)
        self.assert_denied(NO_GRANT, self.act, "forward", letter)

    def test_a_vacated_next_stop_blocks_the_forward(self):
        letter = self.send(self.dean, self.lab_staff)
        self.end(self.lab_head)
        self.assert_invalid("vacant_position", self.act, "forward", letter)
        letter.refresh_from_db()
        self.assertEqual((letter.current_recipient_position, letter.route_steps.count()), (self.cs_head, 1))


class ReturnTests(_ServiceAssertions, CorrespondenceFixture):
    def test_a_reason_is_required(self):
        self.assert_invalid("reason_required", self.act, "return", self.send(self.lab_staff, self.cs_head), None, "   ")

    def test_delivered_letter_returns_to_the_sender(self):
        letter = self.act("return", self.send(self.lab_staff, self.cs_head), note="incomplete")
        self.assertEqual((letter.status, letter.current_recipient_position), (Status.RETURNED, self.lab_staff))
        last = letter.route_steps.latest("sequence")
        self.assertEqual((last.action, last.note, last.to_assignment.profile.user.username), ("RETURN", "incomplete", "lab-staff"))

    def test_in_transit_returns_one_step_back_along_the_path_travelled(self):
        letter = self.act("forward", self.send(self.dean, self.lab_staff))
        letter = self.act("return", letter, note="wrong branch")
        self.assertEqual((letter.status, letter.current_recipient_position), (Status.IN_TRANSIT, self.cs_head))
        letter = self.act("return", letter, note="back to you")
        self.assertEqual((letter.status, letter.current_recipient_position), (Status.RETURNED, self.dean))

    def test_forward_after_a_return_recomputes_the_route(self):
        letter = self.act("forward", self.send(self.dean, self.lab_staff))
        letter = self.act("return", letter, note="check")
        self.assertEqual(self.act("forward", letter).current_recipient_position, self.lab_head)

    def test_only_the_current_holder_returns(self):
        letter = self.send(self.lab_staff, self.cs_head)
        sender = self.user_of(self.lab_staff)
        self.assert_denied(NOT_COVERED, self.act, "return", letter, sender, "x")
        self.assert_denied(NOT_HOLDER, self.act, "return", letter, self.give_global(sender), "x")

    def test_a_returned_or_closed_letter_cannot_be_returned(self):
        letter = self.act("return", self.send(self.lab_staff, self.cs_head), note="no")
        self.assert_invalid("invalid_state", self.act, "return", letter, None, "again")
        letter = self.act("close", letter)
        self.assert_invalid("invalid_state", self.act, "return", letter, None, "again")


class CloseTests(_ServiceAssertions, CorrespondenceFixture):
    def test_the_target_holder_closes_a_delivered_letter(self):
        letter = self.act("close", self.send(self.lab_staff, self.cs_head), note="done")
        self.assertEqual(letter.status, Status.CLOSED)
        self.assertIsNotNone(letter.closed_at)
        last = letter.route_steps.latest("sequence")
        self.assertEqual((last.action, last.from_position, last.to_position, last.to_assignment), ("CLOSE", self.cs_head, None, None))

    def test_the_sender_holder_closes_a_returned_letter(self):
        letter = self.act("return", self.send(self.lab_staff, self.cs_head), note="no")
        self.assertEqual(self.act("close", letter).status, Status.CLOSED)

    def test_in_transit_cannot_be_closed(self):
        self.assert_invalid("invalid_state", self.act, "close", self.send(self.dean, self.lab_staff))

    def test_a_holder_without_the_close_permission_is_denied(self):
        letter = self.send(self.lab_staff, self.cs_head)
        self.withdraw(codes.CLOSE)
        self.assert_denied(NO_GRANT, self.act, "close", letter)

    def test_nothing_happens_to_a_closed_letter(self):
        letter = self.act("close", self.send(self.lab_staff, self.cs_head))
        for operation in ("forward", "close"):
            with self.subTest(operation=operation):
                self.assert_invalid("invalid_state", self.act, operation, letter)
        self.assert_invalid("invalid_state", self.act, "return", letter, None, "x")
        self.assertEqual(letter.route_steps.count(), 2)


class ActingTests(_ServiceAssertions, CorrespondenceFixture):
    def setUp(self):
        super().setUp()
        self.stand_in = self.new_user("stand-in")
        self.acting_assignment = self.acting(self.cs_head, self.stand_in)
        self.regular = self.user_of(self.cs_head)

    def test_letters_to_the_position_reach_the_acting_holder(self):
        self.assertEqual(self.send(self.lab_staff, self.cs_head).route_steps.get().to_assignment, self.acting_assignment)

    def test_the_regular_holder_cannot_act_while_acting_is_in_force(self):
        self.assert_denied(NO_GRANT, self.send, self.cs_head, self.lab_staff, actor=self.regular)
        self.give_global(self.regular)
        self.assert_denied(NOT_HOLDER, self.send, self.cs_head, self.lab_staff, actor=self.regular)
        letter = self.send(self.dean, self.lab_staff)
        self.assert_denied(NOT_HOLDER, self.act, "forward", letter, self.regular)
        self.assert_denied(NOT_HOLDER, self.act, "return", letter, self.regular, "x")
        delivered = self.send(self.lab_staff, self.cs_head)
        self.assert_denied(NOT_HOLDER, self.act, "close", delivered, self.regular)

    def test_the_acting_holder_acts_for_the_position(self):
        forwarded = self.act("forward", self.send(self.dean, self.lab_staff), self.stand_in)
        self.assertEqual(forwarded.route_steps.latest("sequence").from_assignment, self.acting_assignment)
        self.assertEqual(self.send(self.cs_head, self.lab_staff, actor=self.stand_in).created_by, self.stand_in)


class AuthorizationSourceTests(_ServiceAssertions, CorrespondenceFixture):

    def outsider(self, kind=None):
        user = self.new_user("outsider")
        return user, self.new_position("outsider-pos", self.cs, self.cs_head, kind=kind, holder=user)

    def test_position_role_by_position(self):
        user, position = self.outsider()
        authorization_services.create_position_role(actor=SETUP, role=make_role("direct", *CODES), scope_type=Scope.Type.UNIT, position=position)
        self.assertEqual(self.send(position, self.cs_head, actor=user).status, Status.DELIVERED)

    def test_position_role_by_kind(self):
        self.assertTrue(self.send(self.cs_staff, self.cs_head).pk)

    def test_role_assignment_still_requires_holding_the_position(self):
        user, position = self.outsider()
        assign_role(user, make_role("exception", *CODES))
        self.assertTrue(self.send(position, self.cs_head, actor=user).pk)
        self.assert_denied(NOT_HOLDER, self.send, self.civil_staff, self.civil_head, actor=user)

    def test_scope_is_checked_on_the_sender_unit(self):
        user, position = self.outsider()
        assign_role(user, make_role("civil-only", *CODES), Scope.Type.UNIT, organisation_unit=self.civil)
        self.assert_denied(NOT_COVERED, self.send, position, self.cs_head, actor=user)

    def test_scope_is_checked_on_the_current_recipient_unit_for_forward(self):
        letter = self.send(self.civil_staff, self.lab_staff)
        self.assertEqual(self.act("forward", letter).current_recipient_position, self.lab_head)

    def test_conditions_apply(self):
        condition = authorization_services.create_condition(actor=SETUP, condition_type="TIME_WINDOW", params={"end_date": "2000-01-01"})
        link = RolePermission.objects.get(role=self.correspondent, permission__code=codes.ADD)
        authorization_services.attach_condition(actor=SETUP, role_permission=link, condition=condition)
        self.assert_denied(NOT_COVERED, self.send, self.cs_staff, self.cs_head)

    def test_an_inactive_held_position_cannot_act(self):
        from apps.organisation.models import Position

        Position.objects.filter(pk=self.cs_staff.pk).update(is_active=False)
        self.assert_invalid("inactive_position", self.send, self.cs_staff, self.cs_head)

    def test_a_revoked_grant_or_an_inactive_code_acts_no_more(self):
        user, position = self.outsider()
        assignment = assign_role(user, make_role("temporary", *CODES))
        self.assertTrue(self.send(position, self.cs_head, actor=user).pk)
        authorization_services.revoke_role(actor=SETUP, assignment=assignment, reason="Left.")
        self.assert_denied(NO_GRANT, self.send, position, self.cs_head, actor=user)
        from apps.authorization.models import Permission

        authorization_services.set_permission_active(actor=SETUP, permission=Permission.objects.get(code=codes.ADD), is_active=False)
        with self.assertRaises(PermissionDenied):
            self.send(self.cs_staff, self.cs_head)

    def test_an_inactive_account_acts_no_more(self):
        user = self.user_of(self.cs_staff)
        User.objects.filter(pk=user.pk).update(is_active=False)
        self.assert_denied("INACTIVE_ACCOUNT", self.send, self.cs_staff, self.cs_head, actor=User.objects.get(pk=user.pk))


class AuditTests(_ServiceAssertions, CorrespondenceFixture):
    def events(self, letter):
        return [log.changes for log in AuditLog.objects.filter(target_object_id=letter.pk, target_content_type__model="correspondence").order_by("pk")]

    def test_every_successful_action_is_audited_without_the_content(self):
        letter = self.send(self.dean, self.lab_staff)
        for operation, note in (("forward", ""), ("return", "why"), ("forward", ""), ("forward", ""), ("close", "")):
            letter = self.act(operation, letter, note=note)
        events = self.events(letter)
        self.assertEqual([e["event"] for e in events], ["sent", "forwarded", "returned", "forwarded", "forwarded", "closed"])
        self.assertEqual([e["step"] for e in events], [1, 2, 3, 4, 5, 6])
        self.assertEqual(events[0], {"event": "sent", "step": 1, "correspondence": letter.pk, "from_position": self.dean.pk, "to_position": self.cs_head.pk})
        self.assertIsNone(events[-1]["to_position"])
        for log in AuditLog.objects.filter(target_object_id=letter.pk):
            self.assertNotIn("Body text", str(log.changes))
            self.assertNotIn("Subject", str(log.changes))

    def test_a_denial_is_audited_once_and_writes_nothing(self):
        letter = self.send(self.dean, self.lab_staff)
        self.assert_denied(NOT_COVERED, self.act, "forward", letter, self.user_of(self.dean))
        log = AuditLog.objects.get(action=AuditLog.Action.AUTHZ_DECISION)
        self.assertEqual((log.actor.username, log.changes["code"], log.changes["outcome"]), ("dean", codes.FORWARD, "DENY"))
        self.assertEqual(letter.route_steps.count(), 1)


class ConcurrencyTests(_ServiceAssertions, CorrespondenceFixture):
    def test_a_stale_copy_cannot_move_the_letter_twice(self):
        letter = self.send(self.dean, self.lab_staff)
        first, second = Correspondence.objects.get(pk=letter.pk), Correspondence.objects.get(pk=letter.pk)
        actor = self.user_of(self.cs_head)
        services.forward_correspondence(actor=actor, correspondence=first)
        self.assert_invalid("invalid_state", services.forward_correspondence, actor=actor, correspondence=second)
        self.assertEqual(self.steps(letter), [("SEND", "dean", "cs-head"), ("FORWARD", "cs-head", "lab-head")])


class ConcurrentForwardTests(TransactionTestCase):

    serialized_rollback = True

    def test_only_one_of_two_concurrent_forwards_succeeds(self):
        build_world(self)
        actor = User.objects.get(username="cs-head")
        letter = services.send_correspondence(actor=User.objects.get(username="dean"), sender_position=self.dean,
                                              target_position=self.lab_staff, subject="S", body="B")
        barrier = threading.Barrier(2)
        outcomes = []

        def forward():
            try:
                seen = Correspondence.objects.get(pk=letter.pk)
                barrier.wait()
                services.forward_correspondence(actor=actor, correspondence=seen)
                outcomes.append("ok")
            except ValidationError as error:
                outcomes.append(error.code)
            except Exception as error:
                outcomes.append(repr(error))
            finally:
                connection.close()

        threads = [threading.Thread(target=forward) for _ in range(2)]
        for thread in threads:
            thread.start()
        for thread in threads:
            thread.join()
        self.assertEqual(sorted(outcomes), ["invalid_state", "ok"])
        self.assertEqual(list(letter.route_steps.order_by("sequence").values_list("sequence", flat=True)), [1, 2])
