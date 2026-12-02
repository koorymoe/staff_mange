from django.db import models
from django.utils.translation import gettext_lazy as _


class DefinitionStatus(models.TextChoices):
    DRAFT = "DRAFT", _("Draft")
    ACTIVE = "ACTIVE", _("Active")
    ARCHIVED = "ARCHIVED", _("Archived")


class WithdrawPolicy(models.TextChoices):
    """متى يسحب صاحب المعاملة معاملته (يضبطه المدير لكل مسار)."""

    BEFORE_WORK = "BEFORE_WORK", _("Before anyone else works on it")
    UNTIL_FINISHED = "UNTIL_FINISHED", _("Until it finishes")
    NEVER = "NEVER", _("Never")


class StepType(models.TextChoices):
    START = "START", _("Start")
    NORMAL = "NORMAL", _("Normal")
    REVIEW = "REVIEW", _("Review")
    APPROVAL = "APPROVAL", _("Approval")
    SYSTEM = "SYSTEM", _("System")
    END = "END", _("End")


class AssignmentStrategy(models.TextChoices):
    NONE = "NONE", _("Nobody")
    UNIT = "UNIT", _("A unit")
    POSITION = "POSITION", _("A position")
    SUBJECT_UNIT = "SUBJECT_UNIT", _("The subject's unit")
    # القيمة المخزَّنة أقصر من الاسم: عمود المقعد 16 حرفاً، وتوسيعه يمسّ عموداً تراقبه triggers السلامة.
    SUBJECT_UNIT_HEAD = "SUBJECT_HEAD", _("The head of the subject's unit")
    # المنصب الذي تسمّيه المعاملة نفسها (مثل «مسؤول القاعة» المحفوظ في القاعة المحجوزة).
    SUBJECT_POSITION = "SUBJECT_SEAT", _("The position the subject names")
    # منصب من نوع معيّن (مثل «مقرر قسم») في وحدة صاحب المعاملة.
    SUBJECT_UNIT_KIND = "SUBJECT_KIND", _("A position of a given kind in the subject's unit")


class TransitionAction(models.TextChoices):
    SUBMIT = "SUBMIT", _("Submit")
    APPROVE = "APPROVE", _("Approve")
    REJECT = "REJECT", _("Reject")
    RETURN = "RETURN", _("Return")
    CANCEL = "CANCEL", _("Cancel")
    COMPLETE = "COMPLETE", _("Complete")


class InstanceStatus(models.TextChoices):
    ACTIVE = "ACTIVE", _("Active")
    COMPLETED = "COMPLETED", _("Completed")
    REJECTED = "REJECTED", _("Rejected")
    CANCELLED = "CANCELLED", _("Cancelled")


class TaskStatus(models.TextChoices):
    OPEN = "OPEN", _("Open")
    BLOCKED = "BLOCKED", _("Blocked")
    DONE = "DONE", _("Done")
    CANCELLED = "CANCELLED", _("Cancelled")


LIVE_TASK_STATUSES = (TaskStatus.OPEN, TaskStatus.BLOCKED)


class EventType(models.TextChoices):
    STARTED = "STARTED", _("Started")
    TASK_OPENED = "TASK_OPENED", _("Task opened")
    TASK_BLOCKED = "TASK_BLOCKED", _("Task blocked")
    ACTION_TAKEN = "ACTION_TAKEN", _("Action taken")
    TASK_CANCELLED = "TASK_CANCELLED", _("Task cancelled")
    TASK_REASSIGNED = "TASK_REASSIGNED", _("Task reassigned")
    FINISHED = "FINISHED", _("Finished")
