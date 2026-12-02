from dataclasses import dataclass

from django.db.models import Q

from django.contrib.auth import get_user_model

from apps.profile.models import Profile
from apps.organisation.models import (
    Organisation,
    OrganisationStructureVersion,
    OrganisationUnit,
    Position,
    PositionAssignment,
    UnitMembership,
)


ACTIVE, DRAFT, ARCHIVED = "ACTIVE", "DRAFT", "ARCHIVED"
SELF = "self"


class UnsupportedResource(Exception):
    pass


class UnresolvableResource(Exception):
    pass


@dataclass(frozen=True)
class ResourceSpec:
    unit: str | None = None
    version: str | None = None
    organisation: str | None = None
    owner_profile: str | None = None
    owner_user: str | None = None


_REGISTRY = {}


def register_resource(model, **spec):
    spec = ResourceSpec(**spec)
    current = _REGISTRY.setdefault(model._meta.label_lower, spec)
    if current != spec:
        raise ValueError(f"{model._meta.label} is already registered differently.")


def spec_for(model):
    spec = _REGISTRY.get(model._meta.label_lower)
    if spec is None:
        raise UnsupportedResource(model._meta.label)
    return spec


def version_state(version):
    if version.is_active:
        return ACTIVE
    return ARCHIVED if version.effective_to is not None else DRAFT


@dataclass(frozen=True)
class Location:
    organisation_id: int | None
    version_id: int | None = None
    version_state: str | None = None
    unit_id: int | None = None
    chain: tuple = ()


@dataclass(frozen=True)
class Target:
    resource: object
    location: Location | None
    owner_profile_id: int | None


NO_TARGET = Target(resource=None, location=None, owner_profile_id=None)


class UnitTree:

    def __init__(self):
        self._versions = {}
        self._nodes = {}

    def _load(self, version_id):
        if version_id not in self._versions:
            rows = list(OrganisationUnit.objects.filter(structure_version_id=version_id).values_list("pk", "parent_id", "is_active"))
            self._versions[version_id] = {pk for pk, _parent, _active in rows}
            for pk, parent_id, is_active in rows:
                self._nodes[pk] = (version_id, parent_id, is_active)

    def node(self, unit_id):
        if unit_id not in self._nodes:
            version_id = OrganisationUnit.objects.filter(pk=unit_id).values_list("structure_version_id", flat=True).first()
            if version_id is None:
                raise UnresolvableResource("missing unit")
            self._load(version_id)
        return self._nodes[unit_id]

    def chain(self, unit_id):
        version_id = self.node(unit_id)[0]
        chain, current = [], unit_id
        while current is not None:
            if current in chain:
                raise UnresolvableResource("a cycle in the unit tree")
            node = self._nodes.get(current)
            if node is None or node[0] != version_id:
                raise UnresolvableResource("a unit outside its version")
            chain.append(current)
            current = node[1]
        return tuple(reversed(chain))

    def chain_is_active(self, unit_id):
        return all(self._nodes[pk][2] for pk in self.chain(unit_id))

    def descendants(self, unit_id):
        version_id = self.node(unit_id)[0]
        children = {}
        for pk in self._versions[version_id]:
            children.setdefault(self._nodes[pk][1], []).append(pk)
        found, pending = [], [unit_id]
        while pending:
            current = pending.pop()
            if current in found:
                continue
            found.append(current)
            pending.extend(children.get(current, ()))
        return found


def _value(instance, field):
    if field == SELF:
        return instance.pk
    return getattr(instance, instance._meta.get_field(field).attname)


def _version(version_id):
    version = OrganisationStructureVersion.objects.filter(pk=version_id).first()
    if version is None:
        raise UnresolvableResource("missing structure version")
    return version


def _location_of_unit(tree, unit_id):
    if unit_id is None:
        return None
    version = _version(tree.node(unit_id)[0])
    return Location(version.organisation_id, version.pk, version_state(version), unit_id, tree.chain(unit_id))


def resolve(resource, tree):
    if resource is None:
        return NO_TARGET
    if isinstance(resource, Target):
        return resource
    spec = spec_for(type(resource))
    location = None
    if spec.unit == SELF:
        if resource.structure_version_id is None:
            raise UnresolvableResource("a unit with no version")
        version = _version(resource.structure_version_id)
        chain = ()
        if resource.parent_id is not None:
            if tree.node(resource.parent_id)[0] != version.pk:
                raise UnresolvableResource("a parent in another version")
            chain = tree.chain(resource.parent_id)
            if resource.pk is not None and resource.pk in chain:
                raise UnresolvableResource("a cycle in the unit tree")
        if resource.pk is not None:
            chain = (*chain, resource.pk)
        location = Location(version.organisation_id, version.pk, version_state(version), resource.pk, chain)
    elif spec.unit is not None:
        location = _location_of_unit(tree, _value(resource, spec.unit))
    elif spec.version == SELF:
        if resource.organisation_id is None:
            raise UnresolvableResource("a version with no organisation")
        location = Location(resource.organisation_id, resource.pk, version_state(resource))
    elif spec.version is not None:
        version_id = _value(resource, spec.version)
        if version_id is not None:
            version = _version(version_id)
            location = Location(version.organisation_id, version.pk, version_state(version))
    elif spec.organisation is not None:
        organisation_id = _value(resource, spec.organisation)
        if organisation_id is not None:
            location = Location(organisation_id)

    owner = None
    if spec.owner_profile is not None:
        owner = _value(resource, spec.owner_profile)
    elif spec.owner_user is not None:
        user_id = _value(resource, spec.owner_user)
        if user_id is not None:
            owner = Profile.objects.filter(user_id=user_id).values_list("pk", flat=True).first()
    return Target(resource=resource, location=location, owner_profile_id=owner)


def _join(prefix, name):
    return f"{prefix}__{name}" if prefix else name


class Paths:

    def __init__(self, model):
        self.model = model
        self.spec = spec_for(model)
        spec = self.spec
        self.unit = None if spec.unit is None else ("" if spec.unit == SELF else spec.unit)
        if self.unit is not None:
            self.version = _join(self.unit, "structure_version")
        elif spec.version is not None:
            self.version = "" if spec.version == SELF else spec.version
        else:
            self.version = None
        if self.version is not None:
            self.organisation = _join(self.version, "organisation_id") if self.version else "organisation_id"
        elif spec.organisation is not None:
            self.organisation = "pk" if spec.organisation == SELF else f"{spec.organisation}_id"
        else:
            self.organisation = None
        if spec.owner_profile is not None:
            self.owner = "pk" if spec.owner_profile == SELF else f"{spec.owner_profile}_id"
        elif spec.owner_user is not None:
            self.owner = "profile__pk" if spec.owner_user == SELF else f"{spec.owner_user}__profile__pk"
        else:
            self.owner = None

    def unit_in(self, unit_ids):
        if self.unit is None:
            return None
        return Q(**{"pk__in" if self.unit == "" else f"{self.unit}_id__in": list(unit_ids)})

    def version_field(self, name):
        return _join(self.version, name)

    def has_no_place(self):
        if self.unit:
            return Q(**{f"{self.unit}__isnull": True})
        if self.unit is None and self.version:
            return Q(**{f"{self.version}__isnull": True})
        return None


register_resource(Organisation, organisation=SELF)
register_resource(OrganisationStructureVersion, version=SELF)
register_resource(OrganisationUnit, unit=SELF)
register_resource(Position, unit="unit")
register_resource(PositionAssignment, unit="organisation_unit", owner_profile="profile")
register_resource(UnitMembership, unit="organisation_unit", owner_profile="profile")
register_resource(Profile, owner_profile=SELF)
register_resource(get_user_model(), owner_user=SELF)
