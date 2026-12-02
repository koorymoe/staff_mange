import datetime
import enum
import re

from django.core.exceptions import ValidationError
from django.utils.translation import gettext_lazy as _


FIELD_PATH = re.compile(r"^[a-z_][a-z0-9_]*(__[a-z_][a-z0-9_]*)*$")


def _field_path(params, key="field"):
    value = params.get(key)
    if not isinstance(value, str) or not FIELD_PATH.match(value):
        raise ValidationError({"params": _("'%(key)s' must name a field, e.g. 'profile' or 'document__profile'.") % {"key": key}})


def _time(value, key):
    try:
        datetime.time.fromisoformat(value)
    except (TypeError, ValueError):
        raise ValidationError({"params": _("'%(key)s' must be a time such as '08:00'.") % {"key": key}}) from None


def _date(value, key):
    try:
        return datetime.date.fromisoformat(value)
    except (TypeError, ValueError):
        raise ValidationError({"params": _("'%(key)s' must be a date such as '2026-01-31'.") % {"key": key}}) from None


def _time_window(params):
    if not params:
        raise ValidationError({"params": _("A time window needs at least one of its limits.")})
    for key in ("start_time", "end_time"):
        if key in params:
            _time(params[key], key)
    dates = {key: _date(params[key], key) for key in ("start_date", "end_date") if key in params}
    if len(dates) == 2 and dates["start_date"] > dates["end_date"]:
        raise ValidationError({"params": _("The window's start date is after its end date.")})
    if "weekdays" in params:
        days = params["weekdays"]
        if not isinstance(days, list) or not days or len(set(days)) != len(days) or not all(
            isinstance(day, int) and not isinstance(day, bool) and 0 <= day <= 6 for day in days
        ):
            raise ValidationError({"params": _("'weekdays' lists distinct days, 0 (Monday) to 6 (Sunday).")})


def _ownership(params):
    _field_path(params)
    if params.get("owner", "profile") not in ("profile", "user"):
        raise ValidationError({"params": _("'owner' is 'profile' or 'user'.")})


def _resource_state(params):
    _field_path(params)
    allowed = params.get("allowed")
    if not isinstance(allowed, list) or not allowed or not all(
        isinstance(value, (str, int, bool)) for value in allowed
    ):
        raise ValidationError({"params": _("'allowed' lists the values the field may hold.")})


def _org_relation(params):
    if params.get("relation") not in ("same_unit", "subtree"):
        raise ValidationError({"params": _("'relation' is 'same_unit' or 'subtree'.")})


SPECS = {
    "TIME_WINDOW": ({"start_time", "end_time", "weekdays", "start_date", "end_date"}, _time_window),
    "OWNERSHIP": ({"field", "owner"}, _ownership),
    "RESOURCE_STATE": ({"field", "allowed"}, _resource_state),
    "ORG_RELATION": ({"relation"}, _org_relation),
}


def validate_params(condition_type, params):
    if condition_type not in SPECS:
        raise ValidationError({"condition_type": _("Unknown condition type.")})
    if not isinstance(params, dict):
        raise ValidationError({"params": _("Parameters are an object of named values.")})
    allowed, check = SPECS[condition_type]
    unknown = set(params) - allowed
    if unknown:
        raise ValidationError({"params": _("Unknown parameters: %(keys)s.") % {"keys": ", ".join(sorted(unknown))}})
    check(params)


class Unavailable(Exception):
    pass


def _field_chain(model, path):
    fields = []
    for position, name in enumerate(path.split("__")):
        try:
            field = model._meta.get_field(name)
        except Exception:
            raise Unavailable(f"unsupported field {path!r}") from None
        if not getattr(field, "concrete", False) or field.many_to_many:
            raise Unavailable(f"unsupported field {path!r}")
        last = position == len(path.split("__")) - 1
        if not last:
            if not (field.many_to_one or field.one_to_one):
                raise Unavailable(f"unsupported field {path!r}")
            model = field.related_model
        fields.append(field)
    return fields


UNKNOWN_FIELDS = "_authorization_unknown_fields"


def read_field(instance, path):
    if instance is None:
        raise Unavailable("no resource")
    if path.split("__")[0] in getattr(instance, UNKNOWN_FIELDS, ()):
        raise Unavailable(f"{path!r} is not known yet")
    fields = _field_chain(type(instance), path)
    current = instance
    for field in fields[:-1]:
        current = getattr(current, field.name, None)
        if current is None:
            raise Unavailable(f"no value at {path!r}")
    last = fields[-1]
    return getattr(current, last.attname if last.is_relation else last.name)


def _state_kind(field):
    from django.db import models

    if isinstance(field, models.BooleanField):
        return bool
    if isinstance(field, models.IntegerField):
        return int
    if isinstance(field, (models.CharField, models.TextField)):
        return str
    raise Unavailable(f"a {type(field).__name__} is not a supported state")


def _of_kind(value, kind):
    if isinstance(value, enum.Enum):
        value = value.value
    if kind is int:
        return isinstance(value, int) and not isinstance(value, bool)
    return isinstance(value, kind)


def _plain(value):
    return value.value if isinstance(value, enum.Enum) else value


def _allowed_of_kind(params, kind):
    return [value for value in params["allowed"] if _of_kind(value, kind)]


def _state_field(model, path):
    fields = _field_chain(model, path)
    if fields[-1].is_relation:
        raise Unavailable("a state is a plain field")
    return _state_kind(fields[-1])


def _in_window(params, now):
    if "start_date" in params and now.date() < datetime.date.fromisoformat(params["start_date"]):
        return False
    if "end_date" in params and now.date() > datetime.date.fromisoformat(params["end_date"]):
        return False
    if "weekdays" in params and now.weekday() not in params["weekdays"]:
        return False
    moment = now.time()
    start = datetime.time.fromisoformat(params["start_time"]) if "start_time" in params else None
    end = datetime.time.fromisoformat(params["end_time"]) if "end_time" in params else None
    if start is not None and end is not None and start > end:
        return moment >= start or moment < end
    return (start is None or moment >= start) and (end is None or moment < end)


def evaluate(condition_type, params, context):
    validate_params(condition_type, params)
    if condition_type == "TIME_WINDOW":
        return _in_window(params, context.now)
    if condition_type == "OWNERSHIP":
        owner = context.profile_id if params.get("owner", "profile") == "profile" else context.user_id
        value = read_field(context.resource, params["field"])
        return owner is not None and value is not None and value == owner
    if condition_type == "RESOURCE_STATE":
        value = read_field(context.resource, params["field"])
        kind = _state_field(type(context.resource), params["field"])
        if value is None:
            return False
        if not _of_kind(value, kind):
            raise Unavailable("the field holds a value of another kind")
        return _plain(value) in _allowed_of_kind(params, kind)
    if condition_type == "ORG_RELATION":
        if context.source_unit_id is None:
            raise Unavailable("the grant comes from no position")
        location = context.location
        if location is None:
            raise Unavailable("the resource has no unit")
        if params["relation"] == "same_unit":
            return location.unit_id is not None and location.unit_id == context.source_unit_id
        return context.source_unit_id in location.chain
    raise Unavailable(f"unknown condition type {condition_type!r}")


def as_q(condition_type, params, context, model, unit_q):
    from django.db.models import Q

    validate_params(condition_type, params)
    if condition_type == "TIME_WINDOW":
        return Q() if _in_window(params, context.now) else None
    if condition_type == "OWNERSHIP":
        _field_chain(model, params["field"])
        owner = context.profile_id if params.get("owner", "profile") == "profile" else context.user_id
        if owner is None:
            return None
        return Q(**{params["field"]: owner})
    if condition_type == "RESOURCE_STATE":
        allowed = _allowed_of_kind(params, _state_field(model, params["field"]))
        return Q(**{f"{params['field']}__in": allowed}) if allowed else Q(pk__in=[])
    if condition_type == "ORG_RELATION":
        if context.source_unit_id is None:
            raise Unavailable("the grant comes from no position")
        if unit_q is None:
            raise Unavailable("the resource has no unit")
        if params["relation"] == "same_unit":
            return unit_q([context.source_unit_id])
        return unit_q(context.descendants(context.source_unit_id))
    raise Unavailable(f"unknown condition type {condition_type!r}")
