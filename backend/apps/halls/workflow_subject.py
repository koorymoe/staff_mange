"""طلب حجز القاعة موضوعاً في محرك سير العمل: من يوافق وبأي ترتيب يحدده المسار الذي يرسمه مدير النظام."""

from django.utils.translation import gettext_lazy as _

from apps.workflow.subjects import ONE_ACTIVE_RUN, Subject, register_subject


class HallBookingSubject(Subject):
    def describe(self, row):
        # يراه معالج المعاملة: القاعة والموعد والغرض.
        return {
            "title": f"{row.hall.name_ar}: {row.date} {row.start_time:%H:%M}–{row.end_time:%H:%M}",
            "hall": row.hall.name_ar, "date": str(row.date), "start_time": f"{row.start_time:%H:%M}",
            "end_time": f"{row.end_time:%H:%M}", "repeat_until": str(row.repeat_until) if row.repeat_weekly else None,
            "purpose": row.purpose, "requester": row.requester.name, "organisation_unit": row.organisation_unit_id,
            "hall_booking": row.pk,
        }

    def on_finished(self, run, actor):
        from .services import apply_outcome

        apply_outcome(run, actor)


HALL_BOOKING = HallBookingSubject(
    key="halls.hallbooking", label=_("Hall booking"), model="halls.HallBooking",
    owner_profile_field="requester", unit_field="organisation_unit", live_field="is_active",
    position_field="hall__manager_position",
    duplicate_policy=ONE_ACTIVE_RUN, separate_requester=True, notifies_finish=True,
    describe_related=("hall", "requester__user"),
)


def register():
    register_subject(HALL_BOOKING)
