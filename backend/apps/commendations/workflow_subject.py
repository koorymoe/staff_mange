from django.utils.translation import gettext_lazy as _

from apps.workflow.subjects import ONE_ACTIVE_RUN, Subject, register_subject


class CommendationSubject(Subject):
    def describe(self, commendation):
        kind = commendation.kind
        return {
            "title": commendation.title,
            "kind": {"code": kind.code, "name_en": kind.name_en, "name_ar": kind.name_ar},
            "reference_number": commendation.reference_number,
            "letter_date": str(commendation.letter_date),
        }

    def excluded_profile_ids(self, commendation):
        # المستفيد لا يعتمد كتاباً هو فيه، ولو كان شاغل مقعد الاعتماد.
        from apps.profile.models import Profile

        return Profile.objects.filter(user__commendations__commendation=commendation).values_list("pk", flat=True)

    def excluded_subject_ids(self, profile_id):
        from .models import Commendation

        return Commendation.objects.filter(recipients__user__profile__pk=profile_id).values("pk")

    def on_finished(self, run, actor):
        from .services import apply_outcome

        apply_outcome(run, actor)


COMMENDATION = CommendationSubject(
    key="commendations.commendation", label=_("Commendation letter"), model="commendations.Commendation",
    owner_profile_field="registrar", unit_field="registering_unit", duplicate_policy=ONE_ACTIVE_RUN,
    separate_requester=True, has_exclusions=True, notifies_finish=True, describe_related=("kind",),
)


def register():
    register_subject(COMMENDATION)
