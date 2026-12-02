from collections import defaultdict

from django import forms
from django.contrib import admin, messages
from django.contrib.admin.options import csrf_protect_m
from django.core.exceptions import PermissionDenied, ValidationError
from django.db.models import Case, Count, IntegerField, When
from django.http import HttpResponseRedirect
from django.urls import reverse
from django.utils.html import format_html, format_html_join
from django.utils.translation import get_language
from django.utils.translation import gettext_lazy as _

from core.admin_mixins import ServiceErrorsAdminMixin

from . import services
from .models import (
    Organisation,
    OrganisationStructureVersion,
    OrganisationUnit,
    OrganisationUnitType,
    Position,
    PositionAssignment,
    PositionKind,
)
from .models.unit import ancestor_chain, path_label


def _actor(request):
    return request.user if request.user.is_authenticated else None


# Tree display — everything below is derived from the existing `parent` FKs; nothing is stored.


def _separator():
    return " ← " if get_language() == "ar" else " → "


def _change_url(obj):
    return reverse(f"admin:organisation_{obj._meta.model_name}_change", args=[obj.pk])


def _with_ancestors(model, nodes):
    """id -> row for `nodes` and all their ancestors, one query per tree level rather than one per row."""
    by_id = {node.pk: node for node in nodes}
    missing = {node.parent_id for node in nodes if node.parent_id is not None} - by_id.keys()
    while missing:
        found = list(model.objects.filter(pk__in=missing))
        by_id.update((node.pk, node) for node in found)
        missing = {node.parent_id for node in found if node.parent_id is not None} - by_id.keys()
    return by_id


def _descendant_ids(node_id, nodes):
    children = defaultdict(list)
    for node in nodes:
        children[node.parent_id].append(node.pk)
    found, frontier = set(), [node_id]
    while frontier:
        frontier = [child for parent in frontier for child in children[parent] if child not in found]
        found.update(frontier)
    return found


def _in_inactive_chain(node, nodes_by_id):
    return any(not item.is_active for item in [*ancestor_chain(node, nodes_by_id)[0], node])


def _path_links(node, nodes_by_id=None):
    """The path from the root as links to each record's change page."""
    ancestors, cut_short = ancestor_chain(node, nodes_by_id)
    links = format_html_join(_separator(), '<a href="{}">{}</a>', ((_change_url(n), n.name) for n in [*ancestors, node]))
    return format_html("…{}{}", _separator(), links) if cut_short else links


def _links(nodes):
    if not nodes:
        return "—"
    return format_html_join(" · ", '<a href="{}">{}</a>', ((_change_url(n), n.name) for n in nodes))


def _tree(nodes, *, describe, current=None):
    """Nested list of `nodes` (one tree, or every tree of a version), children under their parent, each a link."""
    children = defaultdict(list)
    ids = {node.pk for node in nodes}
    for node in nodes:
        children[node.parent_id if node.parent_id in ids else None].append(node)

    def branch(parent_id, seen):
        items = []
        for node in sorted(children[parent_id], key=lambda n: (n.name or "").lower()):
            if node.pk in seen:  # a cycle in rows written past clean(): stop rather than loop
                continue
            label = format_html('<a href="{}">{}</a>{}', _change_url(node), node.name, describe(node))
            if current is not None and node.pk == current.pk:
                label = format_html("<strong>{}</strong>", label)
            items.append(format_html("<li>{}{}</li>", label, branch(node.pk, seen | {node.pk})))
        if not items:
            return ""
        return format_html(
            '<ul style="list-style: disc; margin: 4px 0; padding-inline-start: 1.4em">{}</ul>',
            format_html_join("", "{}", ((item,) for item in items)),
        )

    return branch(None, frozenset()) or "—"


def _reachable_from_roots(nodes):
    """The nodes that hang, directly or not, from a root (parent=None), in their original order."""
    children = defaultdict(list)
    for node in nodes:
        children[node.parent_id].append(node)
    reached, frontier = set(), [node for node in nodes if node.parent_id is None]
    while frontier:
        reached.update(node.pk for node in frontier)
        frontier = [child for node in frontier for child in children[node.pk] if child.pk not in reached]
    return [node for node in nodes if node.pk in reached]


def _set_choices(field, model, labels):
    """A plain select, ordered and labelled by `labels` (id -> text) — the label carries what the bare name does not."""
    ordered = sorted(labels, key=lambda pk: labels[pk].lower())
    if ordered:
        order = Case(*(When(pk=pk, then=index) for index, pk in enumerate(ordered)), output_field=IntegerField())
        field.queryset = model.objects.filter(pk__in=ordered).order_by(order)
    else:
        field.queryset = model.objects.none()
    field.label_from_instance = lambda obj: labels.get(obj.pk, str(obj))


def _unit_label(unit, units_by_id):
    # The unit's path comes first, so a narrow select still shows which unit it is; the version follows only to tell
    # same-named units of different versions apart
    label = f"{path_label(unit, units_by_id)} ({unit.structure_version.name})"
    return label if unit.is_active else f"{label} ({_('inactive')})"


def _delete_only_by_superuser(request, allowed):
    user = request.user
    return allowed and user.is_active and user.is_superuser


class RefusedDeletionMessageMixin:
    """Django runs a confirmed deletion (POST) in one transaction: log_deletions(), then delete_model(). When the
    service refuses after the confirmation page's own checks passed — the row changed in between — its
    ValidationError leaves that transaction, so the LogEntry and the DELETE audit event roll back with it; it is caught
    only out here, and shown as an error on the record's page instead of a server error."""

    def delete_view(self, request, object_id, extra_context=None):
        try:
            return super().delete_view(request, object_id, extra_context)
        except ValidationError as error:
            self.message_user(request, " ".join(error.messages), messages.ERROR)
            opts = self.model._meta
            return HttpResponseRedirect(reverse(f"admin:{opts.app_label}_{opts.model_name}_change", args=[object_id]))


class RootUnitFilter(admin.SimpleListFilter):
    title = _("level")
    parameter_name = "root"

    def lookups(self, request, model_admin):
        return (("yes", _("Root units")), ("no", _("Units with a parent")))

    def queryset(self, request, queryset):
        if self.value() == "yes":
            return queryset.filter(parent__isnull=True)
        if self.value() == "no":
            return queryset.filter(parent__isnull=False)
        return queryset


@admin.register(Organisation)
class OrganisationAdmin(admin.ModelAdmin):
    """No business rules of its own — routing save_model() through services only adds the audit trail. TabbedTranslationAdmin shows name_en/name_ar as tabs instead of all three name fields at once (which risks one language silently clobbering the other on save)."""

    list_display = ("name_en", "name_ar", "code", "is_active")
    list_filter = ("is_active",)
    search_fields = ("name_en", "name_ar", "code")

    def save_model(self, request, obj, form, change):
        is_create = not change
        super().save_model(request, obj, form, change)
        services.record_lookup_save(
            instance=obj, is_create=is_create, actor=_actor(request), request=request
        )


class OrganisationStructureVersionAdminForm(forms.ModelForm):
    """is_active/effective_to are never form fields: archiving happens only as a side effect of activating a replacement version via services.activate_structure_version(), which the `activate` box triggers. As a model field, is_active would also fail the form's own one-active-version check before the service could archive the current version."""

    activate = forms.BooleanField(
        label=_("Activate this version"),
        required=False,
        help_text=_("The organisation's current active version is archived automatically."),
    )

    class Meta:
        model = OrganisationStructureVersion
        exclude = ("is_active", "effective_to")


@admin.register(OrganisationStructureVersion)
class OrganisationStructureVersionAdmin(admin.ModelAdmin):
    """Activating a version is a sensitive cross-row operation (archives whatever was previously active) — always routed through services.activate_structure_version() so archival and audit happen atomically; editing an already-archived version is separately rejected by OrganisationStructureVersion.clean()."""

    form = OrganisationStructureVersionAdminForm
    list_display = ("organisation", "name_en", "effective_from", "effective_to", "is_active")
    list_filter = ("is_active", "organisation")
    search_fields = ("name_en", "name_ar")
    readonly_fields = ("is_active", "effective_to")

    @staticmethod
    def _can_activate(obj):
        # A new version or a draft; an active or archived one is never activated again
        return obj is None or (not obj.is_active and obj.effective_to is None)

    def get_form(self, request, obj=None, **kwargs):
        form = super().get_form(request, obj, **kwargs)
        # Offered to an active superuser only; the service decides again, on the account as it is when it saves
        if not self._can_activate(obj) or not _active_superuser(request.user):
            form.base_fields.pop("activate", None)
        return form

    def get_readonly_fields(self, request, obj=None):
        fields = super().get_readonly_fields(request, obj)
        # An existing version stays with its organisation (the model and the service refuse it too)
        return (*fields, "organisation", "units_tree") if obj is not None else fields

    @csrf_protect_m
    def changeform_view(self, request, object_id=None, form_url="", extra_context=None):
        """Django's own, with one difference for a submitted form: its transaction is the services' deciding block,
        so a refused activation is recorded after the form's work (the version's own save included) has rolled back.
        Only this page is affected."""
        if request.method in ("GET", "HEAD", "OPTIONS", "TRACE"):
            return self._changeform_view(request, object_id, form_url, extra_context)
        with services.deciding_block(_actor(request), request):
            return self._changeform_view(request, object_id, form_url, extra_context)

    @admin.display(description=_("Units of this version"))
    def units_tree(self, obj):
        """Every unit of this version as a tree: the root, each unit's children under it, with links. While the
        version is not archived, each unit offers a link to add a unit under it."""
        units = list(obj.units.select_related("unit_type"))
        add_url = reverse("admin:organisation_organisationunit_add")
        is_open = obj.effective_to is None

        def describe(unit):
            parts = [format_html(' <span style="opacity: .7">({})</span>', unit.unit_type)]
            if not unit.is_active:
                parts.append(format_html(" — {}", _("inactive")))
            if is_open:
                parts.append(format_html(
                    ' <a href="{}?structure_version={}&amp;parent={}" title="{}">+</a>',
                    add_url, obj.pk, unit.pk, _("Add a unit under this one"),
                ))
            return format_html_join("", "{}", ((part,) for part in parts))

        if not units:
            if not is_open:
                return "—"
            return format_html('<p><a href="{}?structure_version={}">{}</a></p>', add_url, obj.pk, _("Add the root unit"))
        reachable = _reachable_from_roots(units)
        tree = _tree(reachable, describe=describe) if reachable else ""
        reachable_ids = {unit.pk for unit in reachable}
        stranded = [unit for unit in units if unit.pk not in reachable_ids]
        units_by_id = {unit.pk: unit for unit in units}
        if not stranded:
            return tree
        # Rows written past clean() (a cycle, or a parent outside this version) can leave units with no path to the
        # root: listed apart and flagged, never repaired or hidden
        warning = format_html(
            '<p style="color: var(--error-fg, #ba2121); font-weight: 600">{}</p>',
            _("These units cannot be reached from the root of this version — the data needs review:"),
        )
        stranded_list = format_html(
            '<ul style="list-style: disc; margin: 4px 0; padding-inline-start: 1.4em">{}</ul>',
            format_html_join("", "<li>{}</li>", ((_path_links(unit, units_by_id),) for unit in stranded)),
        )
        return format_html("{}{}{}", tree, warning, stranded_list)

    def save_model(self, request, obj, form, change):
        # The form's edits are saved first (as a draft, validated and audited), then activation archives the current
        # version and activates this one from the stored row — in the same transaction: a refused activation keeps
        # neither
        actor = _actor(request)
        version = services.save_structure_version(version=obj, actor=actor, request=request)
        obj.pk, obj._state.adding = version.pk, False
        if form.cleaned_data.get("activate"):
            services.activate_structure_version(version=obj, actor=_actor(request), request=request)


@admin.register(OrganisationUnitType)
class OrganisationUnitTypeAdmin(admin.ModelAdmin):
    """Same reasoning as OrganisationAdmin — audit trail via services.record_lookup_save(), plus name_en/name_ar as tabs."""

    list_display = ("name_en", "name_ar", "code", "is_active")
    list_filter = ("is_active",)
    search_fields = ("name_en", "name_ar", "code")

    def save_model(self, request, obj, form, change):
        is_create = not change
        super().save_model(request, obj, form, change)
        services.record_lookup_save(
            instance=obj, is_create=is_create, actor=_actor(request), request=request
        )


class TreeLockedModelForm(forms.ModelForm):
    """Takes the tree's lock (services.lock_tree()) before the submitted form is validated at all — before its fields
    are cleaned, since cleaning the parent field loads the parent row whose own parent the cycle check then follows.
    Admin runs a POST in one transaction (form validation, save_model(), the log entry), so the lock is held until
    that commits: a concurrent request waits here and then validates against what the first one saved, getting a form
    error rather than a server error."""

    tree = None  # services.POSITION_TREE or services.UNIT_TREE

    def full_clean(self):
        if self.is_bound:
            services.lock_tree(self.tree)
        super().full_clean()


class OrganisationUnitAdminForm(TreeLockedModelForm):
    tree = services.UNIT_TREE

    class Meta:
        model = OrganisationUnit
        fields = "__all__"


class PositionAdminForm(TreeLockedModelForm):
    tree = services.POSITION_TREE

    class Meta:
        model = Position
        fields = "__all__"


@admin.register(OrganisationUnit)
class OrganisationUnitAdmin(RefusedDeletionMessageMixin, admin.ModelAdmin):
    """Creating, moving (parent change), deactivating and deleting a unit are routed through apps.organisation.services
    so validation/audit happen the same way a future API would call them, instead of relying on a bare save().

    The tree is shown, never stored: each row's path from the root, its children, and (on the structure version's
    page) the whole tree. The parent is picked from a list labelled with each unit's version and path, limited to the
    units it may legally be placed under."""

    form = OrganisationUnitAdminForm
    list_display = (
        "name_ar", "name_en", "code", "organisation_display", "structure_version", "parent",
        "children_count", "path_display", "unit_type", "is_active",
    )
    list_filter = ("structure_version__organisation", "structure_version", RootUnitFilter, "unit_type", "is_active")
    list_select_related = ("structure_version__organisation", "parent", "unit_type")
    search_fields = ("name_en", "name_ar", "code")

    _display_fields = ("organisation_display", "path_links", "children_links")

    def get_queryset(self, request):
        return super().get_queryset(request).annotate(children_count=Count("children"))

    def get_changelist_instance(self, request):
        # Every path on the page comes from one map of the listed units and their ancestors
        changelist = super().get_changelist_instance(request)
        units = list(changelist.result_list)
        units_by_id = _with_ancestors(OrganisationUnit, units)
        for unit in units:
            unit.units_by_id = units_by_id
        return changelist

    def get_fields(self, request, obj=None):
        fields = [field for field in super().get_fields(request, obj) if field not in self._display_fields]
        if obj is None:
            # A new unit is always active; activating and deactivating are separate, audited operations
            return [field for field in fields if field != "is_active"]
        return ["organisation_display", "path_links", *fields, "children_links"]

    def get_readonly_fields(self, request, obj=None):
        if obj is None:
            return ()
        # A unit stays in the version it was created in (OrganisationUnit.clean() enforces it too)
        return ("structure_version", *self._display_fields)

    def get_form(self, request, obj=None, **kwargs):
        form = super().get_form(request, obj, **kwargs)
        if "parent" in form.base_fields:
            self._limit_parent(form.base_fields["parent"], request, obj)
        if "predecessor" in form.base_fields:
            self._limit_predecessor(form.base_fields["predecessor"], request, obj)
        return form

    @staticmethod
    def _requested_version(request):
        value = request.GET.get("structure_version", "")
        return int(value) if value.isdigit() else None

    def _limit_parent(self, field, request, unit):
        """Only units the model would accept: the same structure version (a not-archived one for a new unit), never
        the unit itself or anything below it, and — for an active unit — nothing under an inactive unit, except the
        parent it already has."""
        if unit is not None:
            versions = [unit.structure_version_id]
        else:
            open_versions = OrganisationStructureVersion.objects.filter(effective_to__isnull=True)
            requested = self._requested_version(request)
            if requested is not None:
                open_versions = open_versions.filter(pk=requested)
            versions = list(open_versions.values_list("pk", flat=True))
        units = list(
            OrganisationUnit.objects.filter(structure_version_id__in=versions)
            .select_related("structure_version__organisation")
        )
        units_by_id = {item.pk: item for item in units}
        excluded = {unit.pk, *_descendant_ids(unit.pk, units)} if unit is not None else set()
        needs_active_chain = unit is None or unit.is_active
        current_parent = unit.parent_id if unit is not None else None
        labels = {
            item.pk: _unit_label(item, units_by_id)
            for item in units
            if item.pk not in excluded
            and (not needs_active_chain or item.pk == current_parent or not _in_inactive_chain(item, units_by_id))
        }
        _set_choices(field, OrganisationUnit, labels)

    def _limit_predecessor(self, field, request, unit):
        """Units of older versions of the same organisation (OrganisationUnit.clean() decides); for a new unit whose
        version is not known yet, every unit, labelled with its organisation and version."""
        version = unit.structure_version if unit is not None else None
        requested = self._requested_version(request) if unit is None else None
        if requested is not None:
            version = OrganisationStructureVersion.objects.filter(pk=requested).first()
        candidates = OrganisationUnit.objects.select_related("structure_version__organisation")
        if version is not None:
            candidates = candidates.filter(
                structure_version__organisation_id=version.organisation_id,
                structure_version__effective_from__lt=version.effective_from,
            )
        units = list(candidates)
        if unit is not None and unit.predecessor_id is not None and unit.predecessor_id not in {u.pk for u in units}:
            units.append(unit.predecessor)
        units_by_id = _with_ancestors(OrganisationUnit, units)
        _set_choices(field, OrganisationUnit, {item.pk: _unit_label(item, units_by_id) for item in units})

    @admin.display(description=_("Organisation"), ordering="structure_version__organisation__name_en")
    def organisation_display(self, obj):
        # A unit belongs to an organisation only through its structure version
        return obj.structure_version.organisation

    @admin.display(description=_("Children"), ordering="children_count")
    def children_count(self, obj):
        return obj.children_count

    @admin.display(description=_("Path"))
    def path_display(self, obj):
        return obj.path_label(getattr(obj, "units_by_id", None))

    @admin.display(description=_("Organisational path"))
    def path_links(self, obj):
        return _path_links(obj)

    @admin.display(description=_("Units under this one"))
    def children_links(self, obj):
        return _links(sorted(obj.children.all(), key=lambda unit: unit.name.lower()))

    def save_model(self, request, obj, form, change):
        actor = _actor(request)
        if not change:
            unit = services.create_unit(
                structure_version=obj.structure_version,
                unit_type=obj.unit_type,
                name_en=obj.name_en,
                name_ar=obj.name_ar,
                code=obj.code,
                parent=obj.parent,
                predecessor=obj.predecessor,
                actor=actor,
                request=request,
            )
            # The form's object stands for the saved row from here on (log entry, redirect, related saves)
            obj.pk, obj._state.adding = unit.pk, False
            return
        # move_unit()/deactivate_unit() save and return a fresh copy of the row, so the form's other edits are
        # kept aside and re-applied to it rather than lost
        deactivating = "is_active" in form.changed_data and not obj.is_active
        edits = {
            field: getattr(obj, field)
            for field in form.changed_data
            if field != "parent" and not (field == "is_active" and deactivating)
        }
        if "parent" in form.changed_data:
            obj = services.move_unit(unit=obj, new_parent=obj.parent, actor=actor, request=request)
        for field, value in edits.items():
            setattr(obj, field, value)
        if deactivating:
            if edits:
                obj = services.update_unit(unit=obj, actor=actor, request=request)
            services.deactivate_unit(unit=obj, actor=actor, request=request)
            return
        # A move alone is already saved and audited by move_unit(); update_unit() only for the other edits
        if edits or "parent" not in form.changed_data:
            services.update_unit(unit=obj, actor=actor, request=request)

    # Deletion: an active superuser only, never inside an archived structure version, always audited
    # (services.delete_unit()). One unit at a time — the bulk action is removed so each deletion is checked on its own.

    def get_actions(self, request):
        actions = super().get_actions(request)
        actions.pop("delete_selected", None)
        return actions

    def has_delete_permission(self, request, obj=None):
        allowed = super().has_delete_permission(request, obj)
        if obj is not None:
            allowed = allowed and not OrganisationStructureVersion.objects.filter(
                pk=obj.structure_version_id, effective_to__isnull=False
            ).exists()
        return _delete_only_by_superuser(request, allowed)

    def delete_model(self, request, obj):
        services.delete_unit(unit=obj, actor=_actor(request), request=request)

    def delete_queryset(self, request, queryset):
        for unit in queryset:
            services.delete_unit(unit=unit, actor=_actor(request), request=request)


@admin.register(PositionKind)
class PositionKindAdmin(admin.ModelAdmin):
    """Same reasoning as OrganisationUnitTypeAdmin — audit trail via services.record_lookup_save(), plus name_en/name_ar as tabs."""

    list_display = ("name_en", "name_ar", "code", "is_leadership", "is_active")
    list_filter = ("is_leadership", "is_active")
    search_fields = ("name_en", "name_ar", "code")

    def save_model(self, request, obj, form, change):
        is_create = not change
        super().save_model(request, obj, form, change)
        services.record_lookup_save(
            instance=obj, is_create=is_create, actor=_actor(request), request=request
        )


@admin.register(Position)
class PositionAdmin(ServiceErrorsAdminMixin, RefusedDeletionMessageMixin, admin.ModelAdmin):
    """Saved through services.save_position() (one validated save, one audit event). Position.clean()'s tree/unit
    invariants run in the ModelForm's own full_clean() first — under the position tree lock (TreeLockedModelForm) —
    and again in the service.

    Two separate trees are shown and never mixed: the reporting chain (Position.parent — who reports to whom, possibly
    across units) and the unit's place in the organisational structure (OrganisationUnit.parent)."""

    form = PositionAdminForm
    list_display = (
        "name_ar", "name_en", "code", "kind", "unit_path", "parent", "children_count", "path_display",
        "authority_rank", "is_leadership", "is_active",
    )
    list_filter = (
        "is_active", "is_leadership", "kind", "unit__structure_version__organisation", "unit__structure_version",
    )
    list_select_related = ("kind", "unit__structure_version", "parent")
    search_fields = ("name_en", "name_ar", "code")
    autocomplete_fields = ("kind",)

    _display_fields = ("path_links", "unit_path_links", "children_links", "reporting_tree")

    def get_queryset(self, request):
        return super().get_queryset(request).annotate(children_count=Count("children"))

    def get_changelist_instance(self, request):
        # Reporting chains and unit paths each come from one map, built level by level, not per row
        changelist = super().get_changelist_instance(request)
        positions = list(changelist.result_list)
        positions_by_id = _with_ancestors(Position, positions)
        units_by_id = _with_ancestors(OrganisationUnit, [p.unit for p in positions if p.unit_id is not None])
        for position in positions:
            position.positions_by_id, position.units_by_id = positions_by_id, units_by_id
        return changelist

    def get_fields(self, request, obj=None):
        fields = [field for field in super().get_fields(request, obj) if field not in self._display_fields]
        if obj is None:
            return fields
        return ["path_links", "unit_path_links", *fields, "children_links", "reporting_tree"]

    def get_readonly_fields(self, request, obj=None):
        return self._display_fields if obj is not None else ()

    def get_form(self, request, obj=None, **kwargs):
        form = super().get_form(request, obj, **kwargs)
        positions = list(Position.objects.select_related("unit"))
        positions_by_id = {position.pk: position for position in positions}
        units_by_id = _with_ancestors(OrganisationUnit, [p.unit for p in positions if p.unit_id is not None])
        if "parent" in form.base_fields:
            self._limit_parent(form.base_fields["parent"], obj, positions, positions_by_id, units_by_id)
        if "unit" in form.base_fields:
            self._limit_unit(form.base_fields["unit"], obj)
        return form

    @staticmethod
    def _position_label(position, units_by_id):
        where = path_label(position.unit, units_by_id) if position.unit_id is not None else _("no unit")
        label = f"{position.name} ({position.code}) — {where}"
        return label if position.is_active else f"{label} ({_('inactive')})"

    @staticmethod
    def _version_of_chain(position, positions_by_id):
        """Structure version of `position` or, when it has no unit, of the nearest position above it that has one."""
        for item in [position, *reversed(ancestor_chain(position, positions_by_id)[0])]:
            if item.unit_id is not None:
                return item.unit.structure_version_id
        return None

    def _limit_parent(self, field, position, positions, positions_by_id, units_by_id):
        """Only positions the model would accept: never this position or anything reporting to it, nothing under an
        inactive position for an active one (except the parent it already has), and nothing whose reporting line sits
        in another structure version than this position's (its unit's, or that of the positions below it)."""
        excluded, current_parent, target_versions = set(), None, set()
        if position is not None:
            excluded = {position.pk, *_descendant_ids(position.pk, positions)}
            current_parent = position.parent_id
            if position.unit_id is not None:
                target_versions = {position.unit.structure_version_id}
            else:
                target_versions = {
                    item.unit.structure_version_id for item in positions if item.pk in excluded and item.unit_id is not None
                }
        needs_active_chain = position is None or position.is_active
        labels = {}
        for item in positions:
            if item.pk in excluded:
                continue
            if needs_active_chain and item.pk != current_parent and _in_inactive_chain(item, positions_by_id):
                continue
            version = self._version_of_chain(item, positions_by_id)
            if len(target_versions) == 1 and version is not None and version not in target_versions:
                continue
            labels[item.pk] = self._position_label(item, units_by_id)
        if current_parent is not None and current_parent not in labels and current_parent in positions_by_id:
            labels[current_parent] = self._position_label(positions_by_id[current_parent], units_by_id)
        _set_choices(field, Position, labels)

    @staticmethod
    def _limit_unit(field, position):
        """Units of versions that are not archived (an active position cannot sit in an archived one), each labelled
        with its version and path; a position's current unit is always kept."""
        units = list(
            OrganisationUnit.objects.filter(structure_version__effective_to__isnull=True)
            .select_related("structure_version__organisation")
        )
        if position is not None and position.unit_id is not None and position.unit_id not in {u.pk for u in units}:
            units.append(position.unit)
        units_by_id = _with_ancestors(OrganisationUnit, units)
        _set_choices(field, OrganisationUnit, {unit.pk: _unit_label(unit, units_by_id) for unit in units})

    @admin.display(description=_("Unit"), ordering="unit__name_en")
    def unit_path(self, obj):
        if obj.unit_id is None:
            return "—"
        return path_label(obj.unit, getattr(obj, "units_by_id", None))

    @admin.display(description=_("Positions reporting to it"), ordering="children_count")
    def children_count(self, obj):
        return obj.children_count

    @admin.display(description=_("Reporting chain"))
    def path_display(self, obj):
        return obj.path_label(getattr(obj, "positions_by_id", None))

    @admin.display(description=_("Reporting chain"))
    def path_links(self, obj):
        return _path_links(obj)

    @admin.display(description=_("Unit and its organisational path"))
    def unit_path_links(self, obj):
        return _path_links(obj.unit) if obj.unit_id is not None else "—"

    @admin.display(description=_("Positions reporting to this one"))
    def children_links(self, obj):
        return _links(sorted(obj.children.all(), key=lambda position: position.name.lower()))

    @admin.display(description=_("Reporting tree"))
    def reporting_tree(self, obj):
        """The whole reporting tree this position belongs to, from its top position down, this one in bold."""
        top = obj.path()[0]
        nodes, frontier, seen = [top], [top.pk], {top.pk}
        while frontier:
            level = [p for p in Position.objects.filter(parent_id__in=frontier).select_related("unit") if p.pk not in seen]
            seen.update(p.pk for p in level)
            nodes.extend(level)
            frontier = [p.pk for p in level]
        units_by_id = _with_ancestors(OrganisationUnit, [p.unit for p in nodes if p.unit_id is not None])

        def describe(position):
            where = path_label(position.unit, units_by_id) if position.unit_id is not None else _("no unit")
            text = f" ({where})" if position.is_active else f" ({where}) — {_('inactive')}"
            return format_html('<span style="opacity: .7">{}</span>', text)

        reachable = _reachable_from_roots(nodes)
        tree = _tree(reachable, describe=describe, current=obj) if reachable else ""
        reachable_ids = {position.pk for position in reachable}
        stranded = [position for position in nodes if position.pk not in reachable_ids]
        if not stranded:
            return tree
        # A cycle written past clean() leaves no top position to hang these from — the cycle itself and anything
        # reporting into it: listed apart and flagged, never repaired or hidden
        positions_by_id = {position.pk: position for position in nodes}
        warning = format_html(
            '<p style="color: var(--error-fg, #ba2121); font-weight: 600">{}</p>',
            _("These positions cannot be reached from a top position — the reporting data needs review:"),
        )
        items = (
            format_html("<strong>{}</strong>", _path_links(position, positions_by_id)) if position.pk == obj.pk
            else _path_links(position, positions_by_id)
            for position in stranded
        )
        stranded_list = format_html(
            '<ul style="list-style: disc; margin: 4px 0; padding-inline-start: 1.4em">{}</ul>',
            format_html_join("", "<li>{}</li>", ((item,) for item in items)),
        )
        return format_html("{}{}{}", tree, warning, stranded_list)

    def save_model(self, request, obj, form, change):
        # The form's own instance is saved, so its pk and every other field stay as the form left them
        # save_position() also decides a unit or holders-policy change against the position's assignments
        self.call_service(services.save_position, position=obj, actor=_actor(request), request=request)

    # Deletion: same policy as units — an active superuser only, never in an archived structure version, audited
    # (services.delete_position()), one at a time.

    def get_actions(self, request):
        actions = super().get_actions(request)
        actions.pop("delete_selected", None)
        return actions

    def has_delete_permission(self, request, obj=None):
        allowed = super().has_delete_permission(request, obj)
        if obj is not None and obj.unit_id is not None:
            allowed = allowed and not OrganisationStructureVersion.objects.filter(
                units__pk=obj.unit_id, effective_to__isnull=False
            ).exists()
        return _delete_only_by_superuser(request, allowed)

    def delete_model(self, request, obj):
        services.delete_position(position=obj, actor=_actor(request), request=request)

    def delete_queryset(self, request, queryset):
        for position in queryset:
            services.delete_position(position=position, actor=_actor(request), request=request)


class PositionAssignmentAdminForm(forms.ModelForm):
    cancel = forms.BooleanField(required=False, label=_("Cancel this assignment (recorded in error)"))
    reason = forms.CharField(required=False, widget=forms.Textarea(attrs={"rows": 2}), label=_("Cancellation reason"))

    class Meta:
        model = PositionAssignment
        fields = ("profile", "position", "organisation_unit", "assignment_type", "start_date", "end_date")

    def __init__(self, *args, **kwargs):
        super().__init__(*args, **kwargs)
        if "organisation_unit" in self.fields:
            # A position placed in a unit fills it in; a general position needs it
            self.fields["organisation_unit"].required = False

    def clean(self):
        cleaned_data = super().clean()
        if self.instance.pk is None:
            position = cleaned_data.get("position")
            if position is not None:
                if position.unit_id is not None and not cleaned_data.get("organisation_unit"):
                    cleaned_data["organisation_unit"] = position.unit
                # Before the model's own constraints are checked in _post_clean()
                self.instance.single_holder = not position.allows_multiple_holders
        if cleaned_data.get("cancel") and not (cleaned_data.get("reason") or "").strip():
            self.add_error("reason", _("A cancellation needs its reason."))
        return cleaned_data

    def _post_clean(self):
        super()._post_clean()
        # Overlaps read other rows: reported here, and decided again by the service under its locks
        if not self.errors and not self.cleaned_data.get("cancel") and self.instance.position_id:
            try:
                services.check_assignment_conflicts(self.instance)
            except ValidationError as error:
                self.add_error(None, error)


@admin.register(PositionAssignment)
class PositionAssignmentAdmin(ServiceErrorsAdminMixin, admin.ModelAdmin):
    """Every write goes through the services — assign_position(), update_assignment(), end_assignment(),
    cancel_assignment() — with their locks, rules and audit rows; until the authorization engine exists they are an
    active superuser's. Never deleted: an assignment is ended, or cancelled with its reason, and kept."""

    form = PositionAssignmentAdminForm
    list_display = ("profile", "position", "organisation_unit", "assignment_type", "start_date", "end_date", "is_active")
    list_filter = ("assignment_type", "is_active", "organisation_unit__structure_version")
    list_select_related = ("profile__user", "position", "organisation_unit")
    search_fields = (
        "profile__user__username", "profile__display_name", "position__code", "position__name_en", "position__name_ar",
    )
    autocomplete_fields = ("profile", "position", "organisation_unit")
    actions = ["end_today"]

    _FIXED = ("profile", "position", "organisation_unit", "assignment_type")
    _RECORD = ("is_active", "single_holder", "cancelled_at", "cancellation_reason", "created_at", "updated_at")

    def get_fields(self, request, obj=None):
        if obj is None:
            return [*self._FIXED, "start_date", "end_date"]
        if not obj.is_active:
            return [*self._FIXED, "start_date", "end_date", *self._RECORD]
        return [*self._FIXED, "start_date", "end_date", "cancel", "reason", *self._RECORD]

    def get_readonly_fields(self, request, obj=None):
        if obj is None:
            return ()
        fixed = (*self._FIXED, *self._RECORD)
        return fixed if obj.is_active else (*fixed, "start_date", "end_date")

    def has_add_permission(self, request):
        return _active_superuser(request.user)

    def has_change_permission(self, request, obj=None):
        return _active_superuser(request.user)

    def has_delete_permission(self, request, obj=None):
        return False

    def get_actions(self, request):
        actions = super().get_actions(request)
        actions.pop("delete_selected", None)
        return actions

    def save_model(self, request, obj, form, change):
        actor = _actor(request)
        if not change:
            created = self.call_service(
                services.assign_position, actor=actor, profile=obj.profile, position=obj.position,
                organisation_unit=obj.organisation_unit, assignment_type=obj.assignment_type,
                start_date=obj.start_date, end_date=obj.end_date, request=request,
            )
            # The form's object stands for the saved row from here on (log entry, redirect)
            obj.pk, obj._state.adding = created.pk, False
            return
        if form.cleaned_data.get("cancel"):
            self.call_service(
                services.cancel_assignment, actor=actor, assignment=obj, reason=form.cleaned_data["reason"], request=request
            )
            return
        dates = {name: getattr(obj, name) for name in ("start_date", "end_date") if name in form.changed_data}
        if dates:
            self.call_service(services.update_assignment, actor=actor, assignment=obj, request=request, **dates)

    @admin.action(description=_("End the selected assignments today"), permissions=["change"])
    def end_today(self, request, queryset):
        # One assignment at a time through the service; a refusal is reported and leaves the others' result intact
        ended = 0
        for assignment in queryset:
            try:
                services.end_assignment(actor=_actor(request), assignment=assignment, request=request)
            except ValidationError as error:
                self.message_user(request, f"{assignment}: {' '.join(error.messages)}", messages.ERROR)
            except PermissionDenied as error:
                self.message_user(request, f"{assignment}: {error}", messages.ERROR)
            else:
                ended += 1
        if ended:
            self.message_user(request, _("%(count)d assignment(s) ended.") % {"count": ended}, messages.SUCCESS)


def _active_superuser(user):
    return user.is_active and user.is_superuser
