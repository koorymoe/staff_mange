import datetime
from unittest import mock

from django.contrib.auth.models import Permission
from django.core.exceptions import ImproperlyConfigured, PermissionDenied, ValidationError
from django.db import IntegrityError, connection, transaction
from django.test import TestCase, TransactionTestCase
from django.urls import reverse
from django.utils import timezone

from apps.accounts.services.account import create_account
from apps.accounts.services.privileges import set_account_flags
from apps.audit.models import SYSTEM_KEY, AuditLog
from core.system_actor import system_actor

from . import services
from .models import Position, PositionAssignment
from .tests import RACE_TIMEOUT, RaceWorker, held_at_save, make_organisation, make_structure_version, make_unit_type, unit, wait_until

SETUP = system_actor("test setup")
REGULAR, ACTING = PositionAssignment.Type.REGULAR, PositionAssignment.Type.ACTING
D = datetime.date


def make_assign_position_code():
    from apps.authorization import services as authorization_services

    return authorization_services.create_permission(actor=SETUP, code="organisation.assign_position", name_en="Assign a position")


def administrator(username):
    return create_account(username=username, is_staff=True, is_superuser=True, actor=SETUP)


class AssignmentFixture:
    def make_structure(self, members=True):
        self.org = make_organisation()
        self.version = make_structure_version(self.org)
        self.unit_type = make_unit_type()
        self.root = unit(self.version, self.unit_type, "root", "Root", "الجذر")
        self.college = unit(self.version, self.unit_type, "college", "College", "الكلية", self.root)
        self.dean = services.create_position(code="dean", name_en="Dean", unit=self.college)
        self.secretary = services.create_position(code="secretary", name_en="Secretary")
        self.lecturer = services.create_position(code="lecturer", name_en="Lecturer", unit=self.college)
        self.lecturer.allows_multiple_holders = True
        services.save_position(position=self.lecturer)
        self.root_user = administrator("root")
        self.ali, self.sara, self.omar = (create_account(username=name).profile for name in ("ali", "sara", "omar"))
        self.assign_code = make_assign_position_code()
        if members:
            self.seat_members(self.ali, self.sara, self.omar, self.root_user.profile)

    def seat_members(self, *profiles, units=None, since=None, until=None):
        """بيانات تجهيز فقط: انتماء مفتوح (نوع غير أساسي) لكل شخص في وحدات التكليف، لأن التكليف بالأصالة يتطلب انتماءً
        إلى وحدة المنصب يغطي فترته. يبدأ مع نسخة الهيكل فيغطي تواريخ الاختبارات."""
        from . import memberships
        from .models import MembershipType

        kind = MembershipType.objects.get_or_create(code="seat", defaults={"name_en": "Seat", "is_primary": False,
                                                                           "allows_multiple": True})[0]
        for profile in profiles:
            for place in units or (self.root, self.college):
                memberships.add_membership(actor=SETUP, profile=profile, organisation_unit=place, membership_type=kind,
                                           start_date=since or self.version.effective_from, end_date=until)

    def assign(self, profile, position, start, end=None, assignment_type=REGULAR, unit_=None, actor=None):
        return services.assign_position(
            actor=actor or self.root_user, profile=profile, position=position, start_date=start, end_date=end,
            assignment_type=assignment_type, organisation_unit=unit_,
        )


class AssignmentDatabaseConstraintTests(AssignmentFixture, TestCase):

    def setUp(self):
        self.make_structure()

    def row(self, **fields):
        values = {"profile": self.ali, "position": self.dean, "organisation_unit": self.college, "start_date": D(2026, 1, 1)}
        return PositionAssignment(**{**values, **fields})

    def refused(self, **fields):
        with self.assertRaises(IntegrityError), transaction.atomic():
            self.row(**fields).save()

    def test_an_end_before_the_start(self):
        self.refused(end_date=D(2025, 12, 31))

    def test_acting_on_a_multi_holder_seat(self):
        self.refused(assignment_type=ACTING, single_holder=False)

    def test_a_cancellation_without_its_time_and_an_active_row_with_one(self):
        self.refused(is_active=False)
        self.refused(cancelled_at=timezone.now())

    def test_two_open_ended_assignments_of_one_person_on_one_seat(self):
        self.row().save()
        self.refused(assignment_type=ACTING)

    def test_two_open_ended_holders_of_one_type_on_a_single_holder_seat_but_not_a_multi_holder_one(self):
        self.row().save()
        self.refused(profile=self.sara)
        self.row(position=self.lecturer, single_holder=False).save()
        self.row(position=self.lecturer, single_holder=False, profile=self.sara).save()

    def test_bounded_overlaps_are_beyond_the_database(self):
        self.row(end_date=D(2026, 6, 30)).save()
        self.row(profile=self.sara, start_date=D(2026, 3, 1), end_date=D(2026, 9, 30)).save()


class AssignServiceTests(AssignmentFixture, TestCase):
    def setUp(self):
        self.make_structure()

    def test_an_assignment_is_given_with_its_unit_and_audited(self):
        assignment = self.assign(self.ali, self.dean, D(2026, 1, 1))
        self.assertEqual((assignment.organisation_unit, assignment.single_holder, assignment.is_active), (self.college, True, True))
        log = AuditLog.objects.get(action=AuditLog.Action.CREATE, target_content_type__model="positionassignment")
        self.assertEqual(log.actor, self.root_user)
        self.assertEqual(log.changes, {
            "profile": self.ali.pk, "position": self.dean.pk, "organisation_unit": self.college.pk,
            "assignment_type": "REGULAR", "start_date": "2026-01-01", "end_date": None,
        })

    def test_a_general_position_needs_the_unit_and_a_placed_one_only_its_own(self):
        with self.assertRaises(ValidationError):
            self.assign(self.ali, self.secretary, D(2026, 1, 1))
        self.assertEqual(self.assign(self.ali, self.secretary, D(2026, 1, 1), unit_=self.root).organisation_unit, self.root)
        with self.assertRaises(ValidationError):
            self.assign(self.sara, self.dean, D(2026, 1, 1), unit_=self.root)

    def test_an_inactive_position_an_inactive_unit_and_an_archived_version_are_refused(self):
        self.dean.is_active = False
        services.save_position(position=self.dean)
        with self.assertRaises(ValidationError):
            self.assign(self.ali, self.dean, D(2026, 1, 1))
        services.deactivate_unit(unit=self.college)
        with self.assertRaises(ValidationError):
            self.assign(self.ali, self.lecturer, D(2026, 1, 1))
        services.activate_structure_version(actor=system_actor("test setup"), version=make_structure_version(self.org, is_active=False, code_suffix="v2"))
        with self.assertRaises(ValidationError):
            self.assign(self.ali, self.secretary, D(2026, 1, 1), unit_=self.root)
        self.assertFalse(PositionAssignment.objects.exists())

    def test_the_actor_is_an_active_superuser_or_a_system_actor(self):
        with self.assertRaises(ImproperlyConfigured):
            services.assign_position(actor=None, profile=self.ali, position=self.dean, start_date=D(2026, 1, 1))
        staff = create_account(username="clerk", is_staff=True, actor=SETUP)
        former = administrator("former")
        set_account_flags(actor=self.root_user, user=former, is_active=False)
        for actor in (staff, former):
            with self.subTest(actor=actor.username), self.assertRaises(PermissionDenied):
                self.assign(self.ali, self.dean, D(2026, 1, 1), actor=actor)
        assignment = self.assign(self.ali, self.dean, D(2026, 1, 1), actor=system_actor("import"))
        log = AuditLog.objects.get(target_object_id=assignment.pk, target_content_type__model="positionassignment")
        self.assertEqual((log.actor, log.changes[SYSTEM_KEY]), (None, {"operation": "import"}))

    def test_nobody_assigns_themselves_a_superuser_included(self):
        with self.assertRaises(PermissionDenied):
            self.assign(self.root_user.profile, self.dean, D(2026, 1, 1))
        self.assertFalse(PositionAssignment.objects.exists())

    def test_one_person_never_holds_one_seat_twice_at_once(self):
        self.assign(self.ali, self.dean, D(2026, 1, 1), D(2026, 6, 30))
        with self.assertRaises(ValidationError):
            self.assign(self.ali, self.dean, D(2026, 6, 1), D(2026, 7, 31), assignment_type=ACTING)

    def test_a_single_holder_seats_regular_periods_do_not_overlap_but_may_follow_each_other(self):
        self.assign(self.ali, self.dean, D(2026, 1, 1), D(2026, 6, 30))
        with self.assertRaises(ValidationError):
            self.assign(self.sara, self.dean, D(2026, 6, 30))
        self.assign(self.sara, self.dean, D(2026, 7, 1))
        with self.assertRaises(ValidationError):
            self.assign(self.omar, self.dean, D(2027, 1, 1))

    def test_acting_beside_regular_and_never_two_acting_at_once(self):
        self.assign(self.ali, self.dean, D(2026, 1, 1))
        self.assign(self.sara, self.dean, D(2026, 3, 1), D(2026, 3, 31), assignment_type=ACTING)
        with self.assertRaises(ValidationError):
            self.assign(self.omar, self.dean, D(2026, 3, 15), D(2026, 4, 15), assignment_type=ACTING)

    def test_a_multi_holder_seat_takes_several_regular_holders_and_no_acting(self):
        self.assign(self.ali, self.lecturer, D(2026, 1, 1))
        self.assign(self.sara, self.lecturer, D(2026, 1, 1))
        with self.assertRaises(ValidationError):
            self.assign(self.omar, self.lecturer, D(2026, 1, 1), D(2026, 2, 1), assignment_type=ACTING)

    def test_a_person_holds_several_seats_and_a_future_assignment(self):
        self.assign(self.ali, self.dean, D(2026, 1, 1))
        self.assign(self.ali, self.lecturer, D(2026, 1, 1))
        self.assign(self.ali, self.secretary, D(2030, 1, 1), unit_=self.root)
        self.assertEqual(PositionAssignment.objects.filter(profile=self.ali).count(), 3)


class EffectiveAssignmentTests(AssignmentFixture, TestCase):
    def setUp(self):
        self.make_structure()
        self.ali_dean = self.assign(self.ali, self.dean, D(2026, 1, 1))
        self.ali_lecturer = self.assign(self.ali, self.lecturer, D(2026, 1, 1))
        self.sara_acting = self.assign(self.sara, self.dean, D(2026, 3, 1), D(2026, 3, 31), assignment_type=ACTING)

    def held(self, profile, day):
        return set(services.effective_assignments(profile, day))

    def test_acting_suspends_the_regular_holder_of_that_seat_only_and_only_in_its_period(self):
        self.assertEqual(self.held(self.ali, D(2026, 2, 28)), {self.ali_dean, self.ali_lecturer})
        self.assertEqual(self.held(self.ali, D(2026, 3, 1)), {self.ali_lecturer})
        self.assertEqual(self.held(self.ali, D(2026, 3, 31)), {self.ali_lecturer})
        self.assertEqual(self.held(self.ali, D(2026, 4, 1)), {self.ali_dean, self.ali_lecturer})
        self.assertEqual(self.held(self.sara, D(2026, 3, 15)), {self.sara_acting})
        self.assertEqual(services.seat_holders(self.dean, self.college, D(2026, 3, 15)), [self.sara_acting])
        self.assertEqual(services.seat_holders(self.dean, self.college, D(2026, 4, 1)), [self.ali_dean])

    def test_an_acting_holder_of_a_vacant_seat_counts(self):
        acting = self.assign(self.omar, self.secretary, D(2026, 1, 1), D(2026, 12, 31), assignment_type=ACTING, unit_=self.root)
        self.assertEqual(self.held(self.omar, D(2026, 6, 1)), {acting})

    def test_future_ended_and_cancelled_assignments_do_not_count(self):
        future = self.assign(self.omar, self.lecturer, D(2027, 1, 1), D(2027, 12, 31))
        self.assertEqual(self.held(self.omar, D(2026, 6, 1)), set())
        self.assertEqual(self.held(self.omar, D(2027, 1, 1)), {future})
        self.assertEqual(self.held(self.omar, D(2028, 1, 1)), set())
        services.cancel_assignment(actor=self.root_user, assignment=future, reason="recorded by mistake")
        self.assertEqual(self.held(self.omar, D(2027, 6, 1)), set())


class ChangeEndCancelTests(AssignmentFixture, TestCase):
    def setUp(self):
        self.make_structure()
        self.assignment = self.assign(self.ali, self.dean, D(2026, 1, 1))

    def events(self, action):
        return list(AuditLog.objects.filter(action=action, target_object_id=self.assignment.pk,
                                            target_content_type__model="positionassignment").values_list("changes", flat=True))

    def test_dates_change_with_the_same_rules_and_are_audited(self):
        services.update_assignment(actor=self.root_user, assignment=self.assignment, end_date=D(2026, 6, 30))
        self.assign(self.sara, self.dean, D(2026, 7, 1))
        with self.assertRaises(ValidationError):
            services.update_assignment(actor=self.root_user, assignment=self.assignment, end_date=None)
        self.assertEqual(self.events(AuditLog.Action.UPDATE), [{"end_date": {"old": None, "new": "2026-06-30"}}])

    def test_ending_brings_the_end_forward_only(self):
        today = timezone.localdate()
        services.end_assignment(actor=self.root_user, assignment=self.assignment, end_date=today + datetime.timedelta(days=30))
        with self.assertRaises(ValidationError):
            services.end_assignment(actor=self.root_user, assignment=self.assignment, end_date=today + datetime.timedelta(days=60))
        with self.assertRaises(ValidationError):
            services.end_assignment(actor=self.root_user, assignment=self.assignment, end_date=D(2025, 12, 31))
        ended = services.end_assignment(actor=self.root_user, assignment=self.assignment)
        self.assertEqual(ended.end_date, today)

    def test_a_cancellation_needs_a_reason_is_final_and_audited(self):
        with self.assertRaises(ValidationError):
            services.cancel_assignment(actor=self.root_user, assignment=self.assignment, reason="  ")
        services.cancel_assignment(actor=self.root_user, assignment=self.assignment, reason="wrong person")
        self.assignment.refresh_from_db()
        self.assertEqual((self.assignment.is_active, self.assignment.cancellation_reason), (False, "wrong person"))
        self.assertIsNotNone(self.assignment.cancelled_at)
        self.assertEqual(self.events(AuditLog.Action.SOFT_DELETE),
                         [{"is_active": {"old": True, "new": False}, "cancellation_reason": "wrong person"}])
        for change in (lambda: services.end_assignment(actor=self.root_user, assignment=self.assignment),
                       lambda: services.cancel_assignment(actor=self.root_user, assignment=self.assignment, reason="again")):
            with self.assertRaises(ValidationError):
                change()

    def test_ones_own_assignment_and_an_archived_versions_are_refused(self):
        own = services.assign_position(actor=SETUP, profile=self.root_user.profile, position=self.lecturer, start_date=D(2026, 1, 1))
        with self.assertRaises(PermissionDenied):
            services.end_assignment(actor=self.root_user, assignment=own)
        services.activate_structure_version(actor=system_actor("test setup"), version=make_structure_version(self.org, is_active=False, code_suffix="v2"))
        with self.assertRaises(ValidationError):
            services.end_assignment(actor=self.root_user, assignment=self.assignment)


class PositionHoldersPolicyTests(AssignmentFixture, TestCase):
    def setUp(self):
        self.make_structure()

    def switch(self, position, multiple):
        position = Position.objects.get(pk=position.pk)
        position.allows_multiple_holders = multiple
        return services.save_position(position=position, actor=self.root_user)

    def test_to_multiple_holders_is_refused_with_a_current_or_future_acting_holder(self):
        self.assign(self.ali, self.dean, D(2026, 1, 1))
        acting = self.assign(self.sara, self.dean, D(2030, 1, 1), D(2030, 1, 31), assignment_type=ACTING)
        with self.assertRaises(ValidationError):
            self.switch(self.dean, True)
        services.cancel_assignment(actor=self.root_user, assignment=acting, reason="not needed")
        self.switch(self.dean, True)
        self.assertEqual(list(PositionAssignment.objects.filter(position=self.dean, is_active=True).values_list("single_holder", flat=True)), [False])

    def test_to_a_single_holder_is_refused_while_regular_holders_overlap(self):
        first = self.assign(self.ali, self.lecturer, D(2030, 1, 1))
        self.assign(self.sara, self.lecturer, D(2030, 1, 1), D(2030, 6, 30))
        with self.assertRaises(ValidationError):
            self.switch(self.lecturer, False)
        services.update_assignment(actor=self.root_user, assignment=first, start_date=D(2030, 7, 1))
        self.switch(self.lecturer, False)
        log = AuditLog.objects.filter(target_object_id=self.lecturer.pk, target_content_type__model="position").latest("id")
        self.assertEqual(log.changes, {"allows_multiple_holders": {"old": True, "new": False}})

    def test_ended_assignments_keep_the_rule_they_were_made_under(self):
        self.seat_members(self.ali, units=(self.college,), since=D(2020, 1, 1), until=D(2020, 12, 31))  # انتماء يغطي الوكالة القديمة
        past = self.assign(self.ali, self.dean, D(2020, 1, 1), D(2020, 12, 31), assignment_type=ACTING)
        self.switch(self.dean, True)
        past.refresh_from_db()
        self.assertTrue(past.single_holder)

    def test_moving_a_position_with_current_assignments_elsewhere_is_refused(self):
        assignment = self.assign(self.ali, self.dean, D(2026, 1, 1))
        dean = Position.objects.get(pk=self.dean.pk)
        dean.unit = self.root
        with self.assertRaises(ValidationError):
            services.save_position(position=dean)
        services.cancel_assignment(actor=self.root_user, assignment=assignment, reason="moved")
        services.save_position(position=dean)


class AssignmentAdminTests(AssignmentFixture, TestCase):
    def setUp(self):
        self.make_structure()
        self.client.force_login(self.root_user)

    def add(self, **data):
        payload = {"profile": self.ali.pk, "position": self.dean.pk, "organisation_unit": "", "assignment_type": "REGULAR",
                   "start_date": "2026-01-01", "end_date": "", **data}
        return self.client.post(reverse("admin:organisation_positionassignment_add"), payload)

    def test_adding_goes_through_the_service(self):
        self.assertEqual(self.add().status_code, 302)
        assignment = PositionAssignment.objects.get()
        self.assertEqual(assignment.organisation_unit, self.college)
        self.assertTrue(AuditLog.objects.filter(action=AuditLog.Action.CREATE, actor=self.root_user, target_object_id=assignment.pk).exists())

    def test_the_form_reports_an_overlap_and_saves_nothing(self):
        self.add()
        response = self.add(profile=self.sara.pk)
        self.assertEqual(response.status_code, 200)
        self.assertTrue(response.context["adminform"].form.non_field_errors())
        self.assertEqual(PositionAssignment.objects.count(), 1)

    def test_a_refusal_decided_by_the_service_alone_is_reported_not_a_server_error(self):
        self.add()
        with mock.patch.object(services, "check_assignment_conflicts", side_effect=[None, ValidationError("seat taken")]):
            response = self.add(profile=self.sara.pk, end_date="2026-12-31")
        self.assertEqual(response.status_code, 302)
        self.assertEqual(PositionAssignment.objects.count(), 1)

    def test_only_an_active_superuser_writes_here(self):
        clerk = create_account(username="clerk", is_staff=True, actor=SETUP)
        clerk.user_permissions.add(*Permission.objects.filter(
            codename__in=["add_positionassignment", "change_positionassignment", "view_positionassignment"]))
        self.client.force_login(clerk)
        self.assertEqual(self.add().status_code, 403)
        self.assertFalse(PositionAssignment.objects.exists())

    def test_fixed_fields_cannot_be_changed_and_dates_change_through_the_service(self):
        self.add()
        assignment = PositionAssignment.objects.get()
        url = reverse("admin:organisation_positionassignment_change", args=[assignment.pk])
        response = self.client.post(url, {"profile": self.sara.pk, "position": self.lecturer.pk, "assignment_type": "ACTING",
                                          "start_date": "2026-01-01", "end_date": "2026-06-30"})
        self.assertEqual(response.status_code, 302)
        assignment.refresh_from_db()
        self.assertEqual((assignment.profile, assignment.position, assignment.assignment_type, assignment.end_date),
                         (self.ali, self.dean, "REGULAR", D(2026, 6, 30)))
        self.assertTrue(AuditLog.objects.filter(action=AuditLog.Action.UPDATE, target_object_id=assignment.pk,
                                                target_content_type__model="positionassignment").exists())

    def test_cancelling_from_the_form_needs_a_reason(self):
        self.add()
        assignment = PositionAssignment.objects.get()
        url = reverse("admin:organisation_positionassignment_change", args=[assignment.pk])
        data = {"start_date": "2026-01-01", "end_date": "", "cancel": "on"}
        self.assertEqual(self.client.post(url, data).status_code, 200)
        self.assertEqual(self.client.post(url, {**data, "reason": "duplicate entry"}).status_code, 302)
        assignment.refresh_from_db()
        self.assertFalse(assignment.is_active)

    def test_no_deletion_and_the_end_today_action(self):
        self.add()
        assignment = PositionAssignment.objects.get()
        self.assertEqual(self.client.post(reverse("admin:organisation_positionassignment_delete", args=[assignment.pk]), {"post": "yes"}).status_code, 403)
        changelist = reverse("admin:organisation_positionassignment_changelist")
        self.assertNotIn("delete_selected", self.client.get(changelist).context["action_form"].fields["action"].choices.__str__())
        self.client.post(changelist, {"action": "end_today", "_selected_action": [assignment.pk]})
        assignment.refresh_from_db()
        self.assertEqual(assignment.end_date, timezone.localdate())
        response = self.client.post(changelist, {"action": "end_today", "_selected_action": [assignment.pk]}, follow=True)
        self.assertTrue(any("already ends" in str(message) for message in response.context["messages"]))

    def test_a_refused_position_change_is_reported_not_a_server_error(self):
        self.assign(self.ali, self.dean, D(2026, 1, 1))
        self.assign(self.sara, self.dean, D(2030, 1, 1), D(2030, 1, 31), assignment_type=ACTING)
        url = reverse("admin:organisation_position_change", args=[self.dean.pk])
        form = self.client.get(url).context["adminform"].form
        data = {name: value for name, value in form.initial.items() if value is not None}
        data["allows_multiple_holders"] = "on"
        response = self.client.post(url, data, follow=True)
        self.assertEqual(response.status_code, 200)
        self.assertFalse(Position.objects.get(pk=self.dean.pk).allows_multiple_holders)
        self.assertTrue(any("acting" in str(message) for message in response.context["messages"]))


def lock_waiters():
    with connection.cursor() as cursor:
        cursor.execute(
            "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() "
            "AND wait_event_type = 'Lock' AND pid <> pg_backend_pid()"
        )
        return cursor.fetchone()[0]


class AssignmentRaceTests(AssignmentFixture, TransactionTestCase):

    serialized_rollback = True

    def setUp(self):
        self.make_structure()

    def race(self, model, first, second):
        with held_at_save(model, "first") as (holding, release):
            one = RaceWorker("first", first)
            one.start()
            self.assertTrue(holding.wait(RACE_TIMEOUT), f"the first request never reached its save: {one.error!r}")
            two = RaceWorker("second", second)
            two.start()
            waited = wait_until(lambda: lock_waiters() > 0)
            release.set()
            one.join(RACE_TIMEOUT)
            two.join(RACE_TIMEOUT)
        self.assertFalse(one.is_alive() or two.is_alive(), "a request did not finish")
        self.assertTrue(waited, "the second request did not wait for the first one's locks")
        return one, two

    def test_two_requests_cannot_both_take_a_single_holder_seat(self):
        one, two = self.race(
            PositionAssignment,
            lambda: self.assign(self.ali, self.dean, D(2026, 1, 1), D(2026, 12, 31), actor=system_actor("race")),
            lambda: self.assign(self.sara, self.dean, D(2026, 6, 1), D(2027, 6, 30), actor=system_actor("race")),
        )
        self.assertIsNone(one.error)
        self.assertIsInstance(two.error, ValidationError)
        self.assertEqual(list(PositionAssignment.objects.values_list("profile", flat=True)), [self.ali.pk])

    def test_an_acting_assignment_racing_a_switch_to_multiple_holders_is_refused(self):
        def switch():
            dean = Position.objects.get(pk=self.dean.pk)
            dean.allows_multiple_holders = True
            return services.save_position(position=dean)

        one, two = self.race(
            Position, switch,
            lambda: self.assign(self.sara, self.dean, D(2026, 1, 1), D(2026, 1, 31), assignment_type=ACTING, actor=system_actor("race")),
        )
        self.assertIsNone(one.error)
        self.assertIsInstance(two.error, ValidationError)
        self.assertFalse(PositionAssignment.objects.exists())
