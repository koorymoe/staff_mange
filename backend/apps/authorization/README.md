# apps.authorization — الصلاحيات

Built from scratch for this project: the data and its management, and the decision engine (`engine.py`). Protecting
the other apps' services, Admin and API with the engine comes in later phases — no service calls it yet.

## Models

| Model | What it is |
| --- | --- |
| `Permission` | A capability by a stable code (`app.action`): CRUD (`organisation.change_organisationunit`) or business (`organisation.move_unit`). Not `django.contrib.auth`'s `Permission`. |
| `Role` | A named set of permissions. |
| `RolePermission` | The role grants the permission. Withdrawn by `is_active=False`, never deleted; one row per pair. |
| `Scope` | `GLOBAL`, `ORGANISATION`, `UNIT`, `SUBTREE` or `SELF`, with the anchor its type needs and no other. One row per (type, anchor), never edited. |
| `RoleAssignment` | A role given to a person (`accounts.Profile`) directly, in a **required** scope, between inclusive dates. Revoked with a reason, never deleted. |
| `PositionRole` | A role conferred on whoever holds a position — or any position of a kind — exactly one of the two; a relative scope type anchored on the holder's own unit, **never `GLOBAL`**. |
| `Condition` / `RolePermissionCondition` | ABAC rules on a role's permission: `TIME_WINDOW`, `OWNERSHIP`, `RESOURCE_STATE`, `ORG_RELATION` — data in a fixed shape per type (`conditions.py`), never an expression, never `eval`. |

`UserType` is sign-in identity only and plays no part here; Django groups and direct permissions are not a source.

## What the database guarantees, and what only the services do

The database: permission code format and uniqueness; a scope's anchor matching its type and each scope existing once
(NULL anchors counted as equal); one active assignment of a role in a scope per person; no end before a start; a
revoked row carries its time; a position role names a position or a kind, never both, never `GLOBAL`; one active
position role per (position, role) and per (kind, role); one link per (role, permission) and per (role permission,
condition).

The services (`services.py`, the only write path): who may manage (an active superuser, re-read and locked in the
transaction, or a `SystemActor`); nobody gives themselves a role or changes one they hold, a superuser included;
inactive roles, permissions and conditions are not granted; scopes anchored in an archived version or under an inactive
unit are refused; an expired assignment is closed when the role is given again; every change is audited.

## Catalogue

`codes.py` defines the business codes — definitions only. No migration seeds them and nobody holds them;
`services.sync_catalog()` writes the missing rows once the list is approved, and grants nothing. Deleting units,
positions and documents stays an active superuser's and has no code.

## Admin

Every page here is an active superuser's (whatever Django permissions an account holds); every save goes through the
services; nothing is deleted and there is no bulk delete.

## The engine (`engine.py`)

Every function fails closed: an unknown or inactive code, an account not active in the database, a resource it cannot
place, a scope that does not match, a condition it cannot read, or any error while deciding, refuses.

| Function | Answers |
| --- | --- |
| `authorize(user, code, resource=None, lock=False)` | May the user perform `code` on the resource (saved or not — the state checked)? Without a resource only a GLOBAL grant passes. |
| `authorize_transition(user, code, before, after)` | One grant must cover both states — two grants each covering one side refuse. |
| `require(...)` | `authorize` (or a transition with `after=`) that raises `PermissionDenied` and records the refusal (`AUTHZ_DECISION`). |
| `scope_queryset(user, code, queryset)` | The rows the user may `code`: the union of what each grant covers on its own. |
| `can_grant_role` / `can_grant_permission` / `can_confer_position_role` | Giving roles is an active superuser's in this version; holding the codes is not enough; never to oneself; nothing inactive, no dead scope, no GLOBAL from a position. |
| `can_assign_position(user, profile, position, unit=None)` | Never oneself; a live seat; one grant of `organisation.assign_position` covering the seat **and** every scope the position confers there; a grant held through a position needs a rank at least as high (equal allowed). |
| `held_codes(user)` | Codes with a live grant — display only. |
| `explain(user, code, resource=None, after=...)` | The decision with every grant tried and why — ids, codes, scope labels and reason codes only. For diagnostics and tests; never exposed as an endpoint. |

- **Sources.** An active superuser (re-read for each decision) is the only general bypass, and only for an existing, active
  code. Otherwise a grant: a direct `RoleAssignment` in period, or a `PositionRole` (by position or kind) through an
  assignment held now (`effective_assignments`: ACTING suspends the REGULAR holder of that seat). Groups,
  `user_permissions`, `is_staff` and `system.administration` are never a source. Each grant is evaluated alone.
- **Scopes.** GLOBAL — everything; ORGANISATION — the organisation's rows; UNIT — that unit; SUBTREE — it and everything
  under it; SELF — the person's own (`targets.py` says whose a row is). A row in a **draft** version is reached only for
  the structure-building codes (`DRAFT_CODES`); one in an **archived** version only by a GLOBAL grant, to view it. A
  scope on an inactive organisation, an inactive unit (or under one) or an archived version grants nothing; a
  position's grant also needs the position (and kind) active and its seat in the active version.
- **Conditions** (`conditions.evaluate` / `as_q`): the four types, read by fixed rules, never `eval`. Each one on a grant
  applies; an inactive one still attached, unreadable parameters, an unsupported field (reverse relations, many-to-many,
  a relation where a state is expected) or missing data refuses. `ORG_RELATION` exists only for a position's grant.
  In a transition every condition is read on both states.
- **Resources.** Only registered models are placed (`targets.register_resource`): the organisation models, `Profile` and
  `User`. Any other model is refused (a superuser excepted).
- **Locks.** `lock=True` (inside the caller's transaction) locks the account and profile rows, so a demotion or a
  revocation committing meanwhile is waited for and then seen. Position assignments are not locked by it.
- **Audit of refusals.** `require()` writes the refusal in the caller's transaction. If that transaction rolls back — as
  one ending in `PermissionDenied` usually does — the record goes with it: by design, no separate connection is used to
  keep it. Deciding writes nothing else.
