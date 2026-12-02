# workflow

A general workflow engine: any app's records go through workflows by registering a subject adapter from that app —
the engine itself knows no subject type. Built: definitions, validation and publishing, the runtime, the subject
contract and the operating API (`/api/workflow/`). Not built: a frontend, SYSTEM steps, parallel branches (fork/join).
The first registered subject is the document (`apps.document.workflow_subject`). To add a service, see
**Adding a service** below.

## Layout

| Path | What |
|---|---|
| `models/definition.py`, `step.py`, `transition.py`, `transition_condition.py` | The definition: a versioned graph (`DRAFT` → `ACTIVE` → `ARCHIVED`) and its transitions' conditions |
| `models/instance.py`, `task.py`, `event.py` | The runtime: a run, its tasks, its history |
| `subjects.py` | The subject contract (`Subject`) and its registry (`register_subject()`), filled by the apps that own the subjects |
| `seats.py` | A step's seat (unit, position, person) read from `apps.organisation` |
| `validation/` | What a definition must be to be published (`graph.py`: the graph; `__init__`: the seats) |
| `services/definitions.py` | Editing a draft (the Admin writes through it): engine-decided, audited |
| `services/publishing.py` | Publishing a draft |
| `services/_refusal.py` | Keeps a refusal's record (`AUTHZ_DECISION`) past the service's rolled-back transaction |
| `services/runtime.py` | Starting a run, taking an action, retrying a blocked task on its own seat, reassigning a task, cancelling a run |
| `services/queries.py` | Reads, narrowed on the server (tasks one may act on, runs one may read, the actions offered — for display) |
| `serializers.py`, `views.py`, `urls.py` | The operating API, over the services only: shapes, lookups (404 for what may not be read) and errors |
| `resources.py` | How the authorization engine places these models (`register_resource`) |
| `codes.py` | The seven permission codes — their catalogue entries are in `apps.authorization.codes.BUSINESS_CODES` |

## Decisions

- **Sequential only (decided for this release).** A transition has exactly one target step (`to_step`, one foreign
  key) and a step has at most one transition per action (a unique constraint, and `DUPLICATE_ACTION` at publication):
  there is no way to express "approve leads to two steps at once" or "wait for several approvals", and nothing that
  looks like it is accepted. Each action closes one task and opens at most one. **Fork/join is not supported.** That
  the runtime stores a run's position as a set of tasks (no "current step" field) is a storage choice that would not
  need rebuilding later; it does not mean parallel definitions exist. Supporting them needs its own decision and
  design (definitions, join rules, rejection and cancellation in a branch, concurrency, history).
- **Subjects** are a code registry (`subjects.py`): a key, a model, and the model's own fields for its owner, its unit
  and its live flag. A run stores the key and the id — no foreign key to the subject's table — so any subject type
  is served by the same runtime. The same workflow runs once at a time on a subject (a unique index, and an advisory
  lock so two simultaneous starts answer cleanly).
- **Seats.** A task's seat is fixed when it opens, with its names then. Who may act is read at the time of acting:
  `seat_holders()` (the ACTING holder first) for a position, the engine for a unit. A seat no longer usable is never
  replaced by another unit, position, parent or ancestor: the action is refused, or a task opening on it is `BLOCKED`
  with its reason. A START step naming nobody is the initiator's. Seats read from the subject when the task opens:
  the head of its unit (`SUBJECT_HEAD`), the one active position of a given kind in its unit (`SUBJECT_KIND`, e.g.
  a department rapporteur), or the position the subject itself names (`SUBJECT_SEAT`, e.g. a hall's manager). None,
  or more than one, ⇒ `BLOCKED` with its reason.
- **Authorization** is the existing engine, through its own extension point. Editing a draft:
  `workflow.manage_definition`. Publishing: `workflow.publish_definition`
  (a definition has no place: GLOBAL or an active superuser). Starting: `workflow.start` on the run (SELF = the
  subject's owner). Acting: `workflow.act` on the task (at its seat's unit; SELF = the person it was opened to), and
  then the seat itself. Reading: `workflow.view` (SELF = the owner) or holding one of the run's open tasks. Every code
  must exist and be active in the catalogue: until it is, everyone — a superuser included — is refused.
- **Conditions — two kinds, both the engine's.** The `workflow.act` grant's conditions (a role's permission) decide
  whether a person may act on a task. A transition's own conditions (`WorkflowTransitionCondition`, linking
  `authorization.Condition` rows) decide whether *this* action (`APPROVE`, `REJECT`, …) may be taken, for whoever takes
  it: all must hold, read on the task for the actor, through `engine.evaluate_conditions()` — the same evaluator and
  context as a grant's, with no grant behind it and no bypass (a superuser included). A missing, inactive, unreadable
  or failing condition refuses, and the refusal is recorded. Their rows are locked `FOR SHARE` while deciding.
  `ORG_RELATION` reads a grant's position, so it cannot be a transition's condition (refused at publication).
- **How a run ends** follows the action that reaches an END step: `REJECT` → `REJECTED`, `CANCEL` → `CANCELLED`, any
  other → `COMPLETED` (with its `final_step`). Or it is cancelled administratively (`cancel_instance`,
  `workflow.cancel_instance`, a reason required): `CANCELLED` with `cancelled_by` and `cancel_reason` and no final step —
  no END step is invented; the database holds the two kinds of end apart (a CHECK). A finished run leaves no live
  task. `RETURN` never leads to an END (refused at publication).
- **Live tasks that cannot go on.** Retry on the same seat (`retry_task`, decided like an action). Or an explicit move to
  another seat (`reassign_task`, `workflow.reassign_task`, a reason required): one grant must cover the task where it is
  and where it goes (`authorize_transition`); the new seat must be usable now; the old task closes `CANCELLED` (kept as
  it was), a new one opens on the same step keeping the due date, and one `TASK_REASSIGNED` event names both tasks and
  the reason (the audit names both seats). No reassignment is ever automatic.
- **History and audit.** `WorkflowEvent` is the run's business history (with comments), append-only; `apps.audit` is
  the security record of the same operations. Both are rows written in the operation's own transaction: both or
  neither. Publishing records an `UPDATE` per status change; a start a `CREATE`; an action an `UPDATE` on the run.

## What the database holds to

Phase 1: see migrations 0001–0002 (versions, one ACTIVE, frozen published versions, transitions within a definition).
Phase 3 (0003–0004):

| Rule | How |
|---|---|
| A run carries its definition's own code and subject type; its final step is one of its steps | composite foreign keys |
| A run starts only on an ACTIVE definition, as ACTIVE; never changes once finished; keeps its identity | trigger |
| One ACTIVE run of a workflow per subject | partial unique index |
| A task is a step of its own run's version | composite foreign keys |
| A task opens only on an active run; never changes once closed; keeps its step and seat | trigger |
| One live task per step per run | partial unique index |
| Status, closing, blocked reason, seat and strategy agree | CHECK |
| Events: never changed or deleted; runs and tasks: never deleted | trigger (and model/queryset guards) |
| Nothing in use deleted | `PROTECT` everywhere |
| A subject type is a well-formed key (`app_label.model_name`) | CHECK on the definition (0007); a run's is its definition's (the composite foreign key) |

**What the database does not hold to (since 0007): that a type is registered.** The registry is application state,
checked on every write the application makes — `WorkflowDefinition.save()` (new, or a draft's type changed),
`WorkflowInstance.save()` (a new run), `runtime.start_workflow()` — and so by every form, service and API. A raw
`QuerySet.update()` or SQL written past the application can store a well-formed key no app registered; such a row
starts nothing (a start refuses an unregistered type) and a published definition's type is frozen by the trigger of
0002. The alternative weighed: a table of registered types with a foreign key from definitions — rejected, as it puts
the list back in the database (one data step per new service, out of step with the code that registers it).

## The operating API (`/api/workflow/`)

| Endpoint | Service |
|---|---|
| `GET tasks/` | `queries.actionable_tasks` — the tasks one may act on now |
| `GET tasks/{id}/` | `queries.visible_tasks`, with `queries.available_actions` (display only) |
| `POST tasks/{id}/act/` · `retry/` · `reassign/` | `runtime.take_action` · `retry_task` · `reassign_task` |
| `GET runs/` · `runs/{id}/` · `runs/{id}/history/` | `queries.visible_instances` · `instance_state` (+ the subject's `describe()`) · `instance_history` |
| `POST runs/` · `runs/{id}/cancel/` | `runtime.start_workflow` · `cancel_instance` |
| `GET definitions/startable/` | `queries.startable_definitions` |

A task or run one may not read is 404 (its existence is not told); an operation refused on one one may read is 403 and
recorded (`AUTHZ_DECISION`); a runtime rule is 400 with its `code` (`no_transition`, `comment_required`, `closed`,
`finished`, `already_running`, …). An action offered on a page promises nothing: it is decided again when taken.

## Adding a service

A service — leave requests, transcripts, anything with records — gets workflows without changing this app and
without a workflow migration:

1. **Its model** (in its own app) has, as it needs: a `ForeignKey` to `profile.Profile` (the record's owner: the
   engine's SELF for `workflow.start` and `workflow.view`), a `ForeignKey` to `organisation.OrganisationUnit` (only if
   steps should open at the record's own unit: `SUBJECT_UNIT`), a `BooleanField` saying it is still live.
2. **Its adapter**, in its own app (e.g. `apps/leave/workflow_subject.py`):

   ```python
   from apps.workflow.subjects import Subject, register_subject

   class LeaveSubject(Subject):            # a subclass only where the fields are not enough
       def describe(self, request):         # what every reader of a run may see — nothing private
           return {"kind": request.kind, "days": request.days}

   LEAVE = LeaveSubject(key="leave.request", label=_("Leave request"), model="leave.Request",
                        owner_profile_field="profile", unit_field="unit", live_field="is_active")
   ```

   The key is the model's own label. `duplicate_policy` is `PER_WORKFLOW` (one run of each workflow on a record, the
   default) or `ONE_ACTIVE_RUN` (one run of any workflow at a time). Override `owner_profile_id()`, `unit_id()`,
   `start_problem()` (why it may not start now) or `describe()` where the fields do not say it. `position_field`
   (a path of foreign keys ending at `organisation.Position`, e.g. `"hall__manager_position"`) lets its workflows use
   `SUBJECT_SEAT` steps; without it, such a step does not publish.
3. **Register it** from the app's `AppConfig.ready()`: `register_subject(LEAVE)`. A malformed adapter (a key that is
   not the model's label, a field of the wrong kind) refuses at start-up.
4. **Its authorization placement**, if the app's own models are placed for the engine (`register_resource`) — the
   run itself is already: a run belongs to its subject's owner, a task sits at its seat's unit.
5. **Operational setup, through the approved mechanisms — never code:** the workflow codes' Permission rows
   (`sync_catalog`, approved separately), a definition drafted and published (Admin), roles granting `workflow.start`,
   `workflow.act`, `workflow.view` at the right scopes, and the people holding the seats.
6. **Tests** in the app: start, act, finish through the API; a refusal; its `describe()` showing nothing private
   (`apps/workflow/tests/test_subjects.py` is the model).

**Never** add a subject type, a type-specific branch or an approval rule to this app (`runtime.py`, `seats.py`,
`subjects.py`'s registry, the models or a migration); never read a subject's private fields in the workflow; never
change a subject's own status from a workflow — a service reacts to a run's outcome through its own services and codes.

## Open points

- SYSTEM steps are refused at publication until a safe mechanism to run them exists.
- No hook runs a service's code when a run finishes: a service reads the run's outcome (status, final step) and acts
  through its own services. A notification or callback mechanism is a decision of its own.
- The engine's list filter (`scope_queryset`) admits a row with no place to GLOBAL grants only, while `authorize()` lets
  SELF reach it (decision D5: no change to the engine for now). Only `WorkflowTask` is exposed to it today (`tests/test_scope_gap.py`);
  `queries.actionable_tasks` decides a person's own tasks with `authorize()` row by row — never wider than the engine.
- A refusal raised inside a Django Admin page is still lost: the Admin wraps each add, change and delete in its own
  transaction, which the refusal rolls back together with its record. Scope: the workflow's Admin write pages only
  (whose users are active superusers, refused only when a code is missing or inactive). A refusal from a service
  called anywhere else is kept (`services/_refusal.py`). Changing that is a change to how every Admin page commits.
