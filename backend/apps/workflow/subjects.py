import re
from dataclasses import dataclass

from django.apps import apps
from django.core.exceptions import FieldDoesNotExist, ImproperlyConfigured, ValidationError
from django.db import connection
from django.utils.translation import gettext_lazy as _


KEY_PATTERN = r"^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$"
PER_WORKFLOW = "PER_WORKFLOW"
ONE_ACTIVE_RUN = "ONE_ACTIVE_RUN"
DUPLICATE_POLICIES = (PER_WORKFLOW, ONE_ACTIVE_RUN)


@dataclass(frozen=True)
class Subject:
    key: str
    label: str
    model: str
    owner_profile_field: str | None = None
    unit_field: str | None = None
    live_field: str | None = None
    # مسار إلى منصب تسمّيه المعاملة، لخطوة «المنصب الذي تسمّيه المعاملة» (مثل "hall__manager_position").
    position_field: str | None = None
    duplicate_policy: str = PER_WORKFLOW
    # صاحب المعاملة (من بدأها أو مالك موضوعها) لا ينفّذ مهامها إلا ما أُسند إليه شخصياً (مهمة البداية).
    separate_requester: bool = False
    # علاقات يقرؤها describe، تُجلب معاً حين تُوصف موضوعات كثيرة (صندوق المهام) بعدد استعلامات ثابت.
    describe_related: tuple = ()
    # اختياريان (الافتراضي لا يفعل شيئاً، فلا يمسّان الموضوعات الأخرى):
    # has_exclusions: excluded_profile_ids(obj) أشخاص لا ينفّذون أي مهمة على معاملته (مثل مستفيدي كتاب الشكر).
    # notifies_finish: on_finished(instance, actor) يُستدعى حين تنتهي المعاملة، داخل معاملة القاعدة نفسها.
    has_exclusions: bool = False
    notifies_finish: bool = False

    def model_class(self):
        return apps.get_model(self.model)


    def owner_profile_id(self, instance):
        if self.owner_profile_field is None:
            return None
        return getattr(instance, instance._meta.get_field(self.owner_profile_field).attname)

    def has_unit(self):
        return self.unit_field is not None

    def unit_id(self, instance):
        if self.unit_field is None:
            return None
        return getattr(instance, instance._meta.get_field(self.unit_field).attname)

    def has_position(self):
        return self.position_field is not None

    def position_id(self, instance):
        """معرّف المنصب الذي تسمّيه المعاملة الآن، أو None إن لم تسمِّ منصباً."""
        if self.position_field is None:
            return None
        *hops, last = self.position_field.split("__")
        for hop in hops:
            instance = getattr(instance, hop)
            if instance is None:
                return None
        return getattr(instance, instance._meta.get_field(last).attname)

    def start_problem(self, instance):
        if self.live_field is not None and getattr(instance, self.live_field) is not True:
            return _("The subject is no longer active.")
        return None

    def describe(self, instance):
        return {}

    def excluded_profile_ids(self, instance):
        return ()

    def excluded_subject_ids(self, profile_id):
        """معرّفات الموضوعات التي لا ينفّذ فيها هذا الشخص (عكس excluded_profile_ids)، لتصفية الصندوق."""
        return ()

    def on_finished(self, run, actor):
        return None


    def find(self, subject_id, *, lock=False):
        check_subject_id(subject_id)
        model = self.model_class()
        if lock:
            with connection.cursor() as cursor:
                cursor.execute(f'SELECT 1 FROM "{model._meta.db_table}" WHERE "{model._meta.pk.column}" = %s FOR SHARE', [subject_id])
        instance = model.objects.filter(pk=subject_id).first()
        if instance is None:
            return None, _("The subject does not exist.")
        return instance, self.start_problem(instance)


_REGISTRY = {}


def register_subject(subject):
    if not isinstance(subject, Subject):
        raise ImproperlyConfigured("register_subject() takes a workflow Subject.")
    if not re.fullmatch(KEY_PATTERN, subject.key):
        raise ImproperlyConfigured(f"{subject.key!r} is not a subject key ('<app_label>.<model_name>').")
    try:
        model = subject.model_class()
    except (LookupError, ValueError) as error:
        raise ImproperlyConfigured(f"{subject.key}: no model {subject.model!r}.") from error
    if model._meta.label_lower != subject.key:
        raise ImproperlyConfigured(f"{subject.key}: the key must be its model's label, {model._meta.label_lower!r}.")
    for name, target in ((subject.owner_profile_field, "profile.profile"), (subject.unit_field, "organisation.organisationunit")):
        if name is None:
            continue
        try:
            field = model._meta.get_field(name)
        except FieldDoesNotExist as error:
            raise ImproperlyConfigured(f"{subject.key}: no field {name!r}.") from error
        if not field.many_to_one or field.related_model._meta.label_lower != target:
            raise ImproperlyConfigured(f"{subject.key}: {name!r} must be a ForeignKey to {target}.")
    if subject.position_field is not None:
        _check_position_path(subject, model)
    if subject.live_field is not None:
        try:
            if model._meta.get_field(subject.live_field).get_internal_type() != "BooleanField":
                raise ImproperlyConfigured(f"{subject.key}: {subject.live_field!r} must be a BooleanField.")
        except FieldDoesNotExist as error:
            raise ImproperlyConfigured(f"{subject.key}: no field {subject.live_field!r}.") from error
    if subject.duplicate_policy not in DUPLICATE_POLICIES:
        raise ImproperlyConfigured(f"{subject.key}: unknown duplicate policy {subject.duplicate_policy!r}.")
    current = _REGISTRY.setdefault(subject.key, subject)
    if current != subject:
        raise ImproperlyConfigured(f"{subject.key} is already registered differently.")
    return subject


def _check_position_path(subject, model):
    """كل خطوة في المسار ForeignKey، وآخرها إلى organisation.position."""
    *hops, last = subject.position_field.split("__")
    for name in [*hops, last]:
        try:
            field = model._meta.get_field(name)
        except FieldDoesNotExist as error:
            raise ImproperlyConfigured(f"{subject.key}: no field {name!r} on the way to the position.") from error
        if not field.many_to_one:
            raise ImproperlyConfigured(f"{subject.key}: {name!r} must be a ForeignKey.")
        model = field.related_model
    if model._meta.label_lower != "organisation.position":
        raise ImproperlyConfigured(f"{subject.key}: {subject.position_field!r} must end at organisation.Position.")


def unregister_subject(key):
    _REGISTRY.pop(key, None)


def is_registered(key):
    return isinstance(key, str) and key in _REGISTRY


def registered_subjects():
    return dict(sorted(_REGISTRY.items()))


def check_subject_id(subject_id):
    if not isinstance(subject_id, int) or isinstance(subject_id, bool) or subject_id <= 0:
        raise ValidationError(_("The subject is identified by a positive number."))


def check_registered(key):
    if not is_registered(key):
        raise ValidationError({"subject_type": _("This subject type is not registered for workflows.")}, code="unregistered_subject")


def get_subject(key):
    subject = _REGISTRY.get(key) if isinstance(key, str) else None
    if subject is None:
        raise ValidationError(_("This subject type is not registered for workflows."), code="unregistered_subject")
    return subject


def find_subject(key):
    return _REGISTRY.get(key) if isinstance(key, str) else None


def excluding_subjects():
    return [subject for subject in _REGISTRY.values() if subject.has_exclusions]


def separated_subject_keys():
    return [key for key, subject in _REGISTRY.items() if subject.separate_requester]
