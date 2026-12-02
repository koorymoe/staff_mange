from django.utils import timezone

from apps.organisation import services as organisation_services
from apps.organisation.tests import make_organisation, make_structure_version, make_unit_type, unit

from ..models import DefinitionStatus, StepType, WorkflowDefinition, WorkflowStep, WorkflowTransition

DOCUMENT = "document.document"


def definition(code="document-verification", version=1, subject_type=DOCUMENT, **extra):
    return WorkflowDefinition.objects.create(
        code=code, subject_type=subject_type, version=version, name_en=code.replace("-", " ").title(), **extra
    )


def step(definition, code, step_type=StepType.NORMAL, **extra):
    return WorkflowStep.objects.create(definition=definition, code=code, name_en=code.title(), step_type=step_type, **extra)


def transition(from_step, to_step, action, **extra):
    return WorkflowTransition.objects.create(
        definition_id=from_step.definition_id, from_step=from_step, to_step=to_step, action=action, **extra
    )


def set_status(definition, status):
    changes = {"status": status}
    if status == DefinitionStatus.ACTIVE:
        changes["activated_at"] = timezone.now()
    WorkflowDefinition.objects.filter(pk=definition.pk).update(**changes)
    definition.refresh_from_db()
    return definition


def publish(definition):
    return set_status(definition, DefinitionStatus.ACTIVE)


class WorkflowFixture:
    def make_world(self):
        self.org = make_organisation()
        self.version = make_structure_version(self.org)
        unit_type = make_unit_type()
        self.root = unit(self.version, unit_type, "root", "Root", "الجذر")
        self.college = unit(self.version, unit_type, "college", "College", "الكلية", self.root)
        self.dean = organisation_services.create_position(code="dean", name_en="Dean", unit=self.college)
        self.draft = definition()
        self.start = step(self.draft, "submitted", StepType.START)
        self.review = step(self.draft, "review", StepType.REVIEW)
        self.end = step(self.draft, "done", StepType.END)
