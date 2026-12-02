from django.utils.translation import gettext_lazy as _

from apps.workflow.subjects import Subject, register_subject


class CorrespondenceSubject(Subject):
    def has_unit(self):
        return True

    def unit_id(self, letter):
        return letter.sender_position.unit_id

    def start_problem(self, letter):
        if letter.status == letter.Status.CLOSED:
            return _("This letter is closed.")
        return None

    def describe(self, letter):
        kind = letter.correspondence_type
        return {"status": letter.status, "correspondence_type": kind.code if kind is not None else None}


CORRESPONDENCE = CorrespondenceSubject(key="correspondence.correspondence", label=_("Letter"), model="correspondence.Correspondence",
                                     describe_related=("correspondence_type",))


def register():
    register_subject(CORRESPONDENCE)
