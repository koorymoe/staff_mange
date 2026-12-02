# Organisation App
# تطبيق Organisation

## 1. Purpose
## 1. الوظيفة

Builds and manages the organisation's administrative structure —
data-driven, with no hard-coded administrative names (College, University,
Dean, Department, Division, ...) anywhere in the code. Six models:
`Organisation`, `OrganisationStructureVersion`, `OrganisationUnitType`,
`OrganisationUnit`, `Position`, `PositionAssignment`.

يبني ويدير الهيكل الإداري للمؤسسة — Data-Driven بالكامل، بلا أي اسم إداري
ثابت (كلية، جامعة، عميد، قسم، شعبة...) في الكود. ستة نماذج:
`Organisation`، `OrganisationStructureVersion`، `OrganisationUnitType`،
`OrganisationUnit`، `Position`، `PositionAssignment`.

---

## 2. Hierarchy: Adjacency List
## 2. التسلسل الهرمي: Adjacency List

`OrganisationUnit.parent` is a self-referential FK. `parent=None` means
Root — there is no `is_root` field and no stored `level`; both are derived
from the `parent` chain. Every unit belongs to exactly one
`OrganisationStructureVersion`, and a unit's `parent` must belong to that
same version — a unit is never re-parented across versions.

`OrganisationUnit.parent` هو FK ذاتي. `parent=None` تعني Root — لا يوجد
حقل `is_root` ولا `level` مخزَّن؛ كلاهما يُشتق من سلسلة `parent`. كل وحدة
تنتمي لنسخة `OrganisationStructureVersion` واحدة، و`parent` الوحدة يجب أن
ينتمي لنفس النسخة — لا تُنقل وحدة أبدًا بين نسخ مختلفة.

Self-parenting and cycles of any depth are rejected in `OrganisationUnit.clean()`.
A DB-level partial unique constraint (`unique_root_per_structure_version`)
guarantees at most one root per structure version, even for writes that
bypass `clean()` entirely. Self-parenting specifically *also* has a real
`CheckConstraint` (`organisation_unit_parent_not_self`) — cheap to enforce
at the database level since it only ever compares a row to itself, unlike
cycle-detection or the same-structure-version rule, which need to read
*other* rows and so stay Python-only (see §7 below for why those don't get
an equivalent DB constraint).

منع أن تكون الوحدة أبًا لنفسها، ومنع أي دورة مهما كان عمقها، يتمّان في
`OrganisationUnit.clean()`. قيد DB جزئي (`unique_root_per_structure_version`)
يضمن جذرًا واحدًا كحد أقصى لكل نسخة، حتى للعمليات التي تتجاوز `clean()` تمامًا.
منع self-parent تحديدًا له *أيضًا* قيد DB حقيقي (`CheckConstraint`
باسم `organisation_unit_parent_not_self`) — رخيص الفرض على مستوى DB لأنه
يقارن الصف بنفسه فقط، بخلاف منع الدورات أو قاعدة "نفس structure_version"
اللتين تحتاجان قراءة صفوف *أخرى* فتبقيان Python فقط (راجع §7 أدناه لسبب
عدم وجود قيد DB مكافئ لهما).

### Versions, predecessors and the root
### النسخ والسلف والجذر

A unit keeps the structure version it was created in: `OrganisationUnit.clean()`
rejects any change of `structure_version` (Admin also shows it read-only on an
existing unit). The archived-version check reads the version the unit is
*stored* in as well as the one it would get, so a unit can never be lifted out
of an archived version. `predecessor` must be a unit of an *older* structure
version of the *same* organisation — older meaning an earlier
`effective_from`, the versions' own chronology (the model orders by it, and
activating a version closes the previous one at the new one's
`effective_from`). The rule also holds when a date moves later:
`OrganisationStructureVersion.clean()` refuses a new `effective_from` that
would put any unit's predecessor in a version dated on or after that unit's
own — whether the unit is in this version or this version holds the
predecessor. Both the version's Admin form and
`activate_structure_version(effective_from=...)` go through it (activation
rolls back whole). The organisation itself is not a unit: a unit reaches it
through `structure_version.organisation`, and each version's single root unit
(`parent=None`) stands for the institution at the top of that version's tree.

الوحدة تبقى في نسخة الهيكل التي أُنشئت فيها: `OrganisationUnit.clean()` يرفض
أي تغيير لـ`structure_version` (والإدارة تعرضه للقراءة فقط لوحدة موجودة).
فحص النسخة المؤرشفة يقرأ النسخة *المحفوظة* للوحدة والنسخة التي ستنتقل إليها،
فلا يمكن إخراج وحدة من نسخة مؤرشفة. `predecessor` يجب أن يكون وحدة من نسخة
*أقدم* للمؤسسة *نفسها* — والأقدم هنا تعني `effective_from` أبكر، وهو
التسلسل الزمني للنسخ (ترتيب الموديل، وتفعيل نسخة يغلق السابقة عند
`effective_from` الجديدة). وتبقى القاعدة صحيحة حين يتغيّر تاريخ لاحقًا:
`OrganisationStructureVersion.clean()` يرفض `effective_from` جديدًا يجعل سلف
أي وحدة في نسخة تاريخها مساوٍ لتاريخ نسخة الوحدة أو بعده — سواء كانت الوحدة
في هذه النسخة أو كانت هذه النسخة تحوي السلف. استمارة النسخة في الإدارة و
`activate_structure_version(effective_from=...)` كلتاهما تمرّان به (ويُلغى
التفعيل كاملًا عند الرفض). المؤسسة نفسها ليست وحدة: الوحدة تصل إليها عبر
`structure_version.organisation`، والجذر الوحيد لكل نسخة (`parent=None`)
يمثّل المؤسسة في أعلى شجرة تلك النسخة.

### Seeing the tree in Admin
### عرض الشجرة في الإدارة

Nothing about the tree is stored: `ancestors()`, `path()` and `path_label()`
on `OrganisationUnit` and `Position` derive it from `parent` (a cycle in rows
written past `clean()` ends the walk and is shown with a leading "…"). The
unit list shows the organisation, version, parent, number of children and the
full path; a unit's page shows its path and children as links; the structure
version's page shows all its units as a tree, with a "+" link to add a unit
under any of them. Units that cannot be reached from the root (a cycle or a
parent outside the version, only possible in rows written past `clean()`) are
listed apart under a warning that the data needs review — shown, never
repaired; the "add the root unit" link appears only for a version with no
units at all. The parent is picked from a list labelled with each unit's
version and path, limited to units the model would accept (same version, not
the unit or anything below it, nothing under an inactive unit). Paths on list
pages come from one map of the listed rows and their ancestors, not a query
per row.

لا شيء من الشجرة مخزَّن: `ancestors()` و`path()` و`path_label()` في
`OrganisationUnit` و`Position` تشتقها من `parent` (ودورة في صفوف كُتبت
متجاوزةً `clean()` تُنهي المسار وتظهر بـ"…" في بدايته). قائمة الوحدات تعرض
المؤسسة والنسخة والأب وعدد الأبناء والمسار الكامل؛ صفحة الوحدة تعرض مسارها
وأبناءها كروابط؛ صفحة نسخة الهيكل تعرض كل وحداتها كشجرة مع رابط "+" لإضافة
وحدة تحت أيٍّ منها. الوحدات التي لا يمكن الوصول إليها من الجذر (دورة، أو أب
خارج النسخة — لا يحدث إلا في صفوف كُتبت متجاوزةً `clean()`) تُعرض في قائمة
منفصلة تحت تنبيه بأن البيانات تحتاج مراجعة — تُعرض ولا تُصلَح تلقائيًا؛ ورابط
"إضافة الجذر" يظهر فقط لنسخة بلا وحدات أصلًا. الأب يُختار من قائمة تحمل نسخة كل وحدة ومسارها، محصورة
في الوحدات التي يقبلها الموديل. المسارات في القوائم تأتي من خريطة واحدة
للصفوف المعروضة وأسلافها، لا من استعلام لكل صف.

### Parent/ancestor `is_active`
### is_active الأب/الأسلاف

An *active* unit can never be newly placed (created, re-parented, or re-activated) under
an *inactive* one — checked against the whole ancestor chain, not just the
immediate parent, in `OrganisationUnit.clean()`. This is deliberately
**not** retroactive: deactivating a unit never auto-cascades to its
existing children (no silent bulk write, no un-audited side effect on rows
nobody touched) — it only stops *new* inconsistent placements/assignments
going forward. A child unit that already existed when its parent was
deactivated keeps its own `is_active` value until someone explicitly
changes it — see `PositionAssignment.clean()` for the equivalent rule on
assignments.

وحدة *نشطة* لا يمكن أبدًا وضعها حديثًا (إنشاء، أو نقل، أو إعادة تفعيل) تحت وحدة *معطَّلة* —
يُفحص هذا عبر كامل سلسلة الأسلاف، لا الأب المباشر فقط، في
`OrganisationUnit.clean()`. هذا **ليس** رجعيًا عمدًا: تعطيل وحدة لا يُسقط
تلقائيًا على أبنائها الموجودين (لا كتابة جماعية صامتة، ولا أثر جانبي غير
مُدقَّق على صفوف لم يلمسها أحد) — فقط يمنع وضعًا/تكليفًا جديدًا غير متسق من
الآن فصاعدًا. الوحدة الابنة الموجودة أصلًا وقت تعطيل أبيها تبقي `is_active`
الخاصة بها كما هي حتى يُغيّرها أحد صراحة — راجع `PositionAssignment.clean()`
للقاعدة المكافئة على التكليفات.

---

## 3. Versioning / Archiving
## 3. النسخ والأرشفة

Restructuring never edits or moves an existing `OrganisationStructureVersion`'s
units. It creates a new version and new units under it, then calls
`services.activate_structure_version()`, which archives the previously
active version (`is_active=False`, `effective_to` set) and activates the
new one — atomically, so exactly one version per `Organisation` is ever
active (enforced by a DB constraint, not just application logic).

إعادة الهيكلة لا تُعدّل أو تنقل أبدًا وحدات `OrganisationStructureVersion`
موجودة. بل تُنشئ نسخة جديدة ووحداتها، ثم تستدعي
`services.activate_structure_version()`، التي تؤرشف النسخة الفعّالة سابقًا
(`is_active=False`، وضبط `effective_to`) وتُفعّل الجديدة — بشكل ذرّي، بحيث
تبقى نسخة واحدة فقط فعّالة لكل `Organisation` (مفروض بقيد DB، وليس منطق
التطبيق فقط).

`OrganisationUnit.predecessor` is an optional cross-version link to the
unit a given unit evolved from in an older version — for historical
tracing only, never part of the parent/children hierarchy itself.

`OrganisationUnit.predecessor` رابط اختياري عابر للنسخ إلى الوحدة التي
تطوّرت منها وحدة معيّنة في نسخة أقدم — للتتبع التاريخي فقط، وليس جزءًا من
تسلسل parent/children نفسه.

### Archived versions are immutable
### النسخ المؤرشفة غير قابلة للتعديل

A version becomes permanently frozen once it has actually been archived —
i.e. once `effective_to` is set. `OrganisationStructureVersion.clean()`
rejects *any* further edit to such a row (including flipping `is_active`
back to `True`), and `OrganisationUnit.clean()` rejects any
create/edit/move/deactivate of a unit whose `structure_version.effective_to`
is set. The one write this deliberately does **not** block is the archiving
transition itself, performed by `services.activate_structure_version()` —
it's told apart from "editing an already-archived row" by comparing against
the row's *currently persisted* `effective_to` (still `None` at that
moment), not the in-memory value being written. A brand-new,
not-yet-activated draft version (`is_active=False`, `effective_to=None`)
stays freely editable — it isn't "archived" yet.

النسخة تتجمّد نهائيًا بمجرد أن تُؤرشف فعليًا — أي بمجرد ضبط `effective_to`.
`OrganisationStructureVersion.clean()` يرفض *أي* تعديل إضافي على هذا الصف
(بما فيه إعادة `is_active` إلى `True`)، و`OrganisationUnit.clean()` يرفض
أي إنشاء/تعديل/نقل/تعطيل لوحدة تابعة لنسخة `effective_to` الخاصة بها
مضبوط. الكتابة الوحيدة التي لا تُمنع عمدًا هي عملية الأرشفة نفسها، المنفَّذة
عبر `services.activate_structure_version()` — يُميَّز هذا عن "تعديل صف
مؤرشف أصلًا" بمقارنة القيمة *المخزَّنة حاليًا* لـ`effective_to` (لا تزال
`None` في تلك اللحظة)، لا القيمة التي في طريقها للكتابة. نسخة مسودة جديدة
لم تُفعَّل بعد (`is_active=False`، `effective_to=None`) تبقى قابلة للتعديل
بحرية — فهي ليست "مؤرشفة" بعد.

---

## 4. Position vs. PositionAssignment
## 4. Position مقابل PositionAssignment

`Position` is a reusable, general role definition (Dean, Head of
Department, ...) — independent of any unit or person.
`Position.is_leadership` marks roles that represent "responsible for this
unit", used to derive "who is my manager" from the unit hierarchy without
a separate, duplicative `reports_to` relation.

`Position` تعريف عام قابل لإعادة الاستخدام لمنصب (عميد، رئيس قسم...) —
مستقل عن أي وحدة أو شخص. `Position.is_leadership` يُعلّم المناصب التي
تمثّل "المسؤول عن هذه الوحدة"، وتُستخدم لاشتقاق "من هو مسؤولي" من تسلسل
الوحدات دون علاقة `reports_to` منفصلة ومكرِّرة.

`PositionAssignment` is the one join point: a `profile.Profile` holds a
`Position` within an `OrganisationUnit`, for a period
(`start_date`/`end_date`). This is also what "administrative Location"
means in this project — it *is* `organisation_unit`; there is no separate
Location model.

`PositionAssignment` هو نقطة الربط الوحيدة: `profile.Profile` يشغل
`Position` ضمن `OrganisationUnit`، خلال فترة (`start_date`/`end_date`).
هذا أيضًا ما يعنيه "الموقع الإداري" في هذا المشروع — هو نفسه
`organisation_unit`؛ لا يوجد Model منفصل باسم Location.

### The reporting tree (`Position.parent`)
### شجرة التسلسل الإداري (`Position.parent`)

`Position.parent` is who a position reports to — a tree of its own,
independent of `OrganisationUnit.parent`, so a department head in the
department's unit may report to the dean in the college's unit. Its rules, in
`Position.clean()`: no self-parent and no cycles; an active position is never
newly placed, moved or re-activated under an inactive one (not retroactive,
as for units); and every position in one reporting line that sits in a unit
belongs to the same structure version. A position without a unit has no
version of its own, so that check passes through it to the nearest placed
positions above and below — an unplaced position can never join two versions.
A new unit is always created active (Admin's add form has no active box);
activating and deactivating stay separate, audited operations.

`Position.parent` هو من يتبع له المنصب إداريًا — شجرة مستقلة عن
`OrganisationUnit.parent`، فرئيس القسم في وحدة القسم قد يتبع للعميد في وحدة
الكلية. قواعدها في `Position.clean()`: لا أب لنفسه ولا دورات؛ المنصب النشط لا
يوضع أو يُنقل أو يُعاد تفعيله تحت منصب معطَّل (غير رجعي، كالوحدات)؛ وكل
المناصب ذات الوحدة في خط إداري واحد تنتمي لنسخة الهيكل نفسها. المنصب بلا وحدة
لا نسخة له، فيعبره الفحص إلى أقرب منصبين ذوي وحدة فوقه وتحته — فلا يمكن لمنصب
بلا وحدة أن يربط نسختين.

### REGULAR vs. ACTING

A REGULAR assignment is never edited or ended to reflect a temporary
absence. A separate ACTING assignment is created instead, and coexists
with the REGULAR one for its duration — `PositionAssignment.objects.current_holder()`
prefers an active ACTING assignment over an active REGULAR one. DB
constraints allow at most one active REGULAR *and* one active ACTING per
(`position`, `organisation_unit`) pair, but never two of the same type.

تكليف REGULAR لا يُعدَّل ولا يُنهى أبدًا لتمثيل غياب مؤقت. بل يُنشأ تكليف
ACTING منفصل، يتعايش مع REGULAR طوال مدته — `PositionAssignment.objects.current_holder()`
يُفضّل ACTING النشط على REGULAR النشط. قيود DB تسمح بحد أقصى REGULAR نشط
*و* ACTING نشط واحد لكل زوج (`position`, `organisation_unit`)، لكن ليس
اثنين من نفس النوع أبدًا.

`current_holder(position, organisation_unit, as_of=None)` is date-aware,
not just `is_active`-aware: it only ever returns an assignment whose own
`start_date`/`end_date` actually cover `as_of` (defaults to today). There is
no scheduler in this project to flip `is_active` to `False` the moment an
ACTING assignment's `end_date` passes, so relying on `is_active` alone
would keep showing an expired ACTING assignment as "current" — this method
computes the right answer from the dates themselves every call instead,
and the moment an ACTING period ends, `current_holder()` naturally falls
back to the REGULAR holder with no code change needed.

`current_holder(position, organisation_unit, as_of=None)` يعتمد على
التاريخ وليس فقط `is_active`: لا يُرجِع إلا تكليفًا يغطي فعليًا
`start_date`/`end_date` الخاصان به التاريخ `as_of` (اليوم افتراضيًا). لا
يوجد Scheduler في المشروع يُحوّل `is_active` إلى `False` تلقائيًا لحظة
انتهاء `end_date` تكليف ACTING، فالاعتماد على `is_active` وحده كان سيُبقي
عرض تكليف ACTING منتهٍ كـ"حالي" — هذه الدالة تحسب الإجابة الصحيحة من
التواريخ نفسها في كل استدعاء بدلًا من ذلك، وبمجرد انتهاء فترة ACTING تعود
`current_holder()` تلقائيًا لصاحب REGULAR بلا أي تغيير في الكود.

A person can hold multiple concurrent assignments (different position/unit
pairs). What's blocked is an overlapping assignment for the *exact same*
(profile, position, organisation_unit) triple — checked in
`PositionAssignment.clean()`, and additionally serialized against races by
locking existing rows for that triple in `services.assign_position()`.

يمكن للشخص أن يحمل عدة تكليفات متزامنة (أزواج position/unit مختلفة). الممنوع
هو تكليف متداخل لنفس ثلاثية (profile, position, organisation_unit) بالضبط —
يُفحص في `PositionAssignment.clean()`، ويُحصَّن إضافيًا من التعارض عبر قفل
الصفوف الموجودة لنفس الثلاثية في `services.assign_position()`.

---

## 5. No hard delete
## 5. لا حذف فعلي

Every structural FK (`structure_version`, `parent`, `unit_type`,
`predecessor`, `profile`, `organisation_unit`, `position`) uses
`on_delete=PROTECT` — Django itself refuses to delete a row that historical
records still point to. Lifecycle state is `is_active` (a fast, queryable
flag) plus `effective_from`/`effective_to` on
`OrganisationStructureVersion` and `start_date`/`end_date` on
`PositionAssignment` (the authoritative timeline) — never row deletion.
`SoftDeleteModel` from `core.db.base` is deliberately not used here.

كل FK بنيوي (`structure_version`، `parent`، `unit_type`، `predecessor`،
`profile`، `organisation_unit`، `position`) يستخدم `on_delete=PROTECT` —
Django نفسه يرفض حذف صف ما زالت سجلات تاريخية تشير إليه. حالة دورة الحياة
هي `is_active` (علم سريع قابل للاستعلام) بالإضافة إلى
`effective_from`/`effective_to` على `OrganisationStructureVersion` و
`start_date`/`end_date` على `PositionAssignment` (الخط الزمني الموثوق) —
وليس حذف الصف أبدًا. `SoftDeleteModel` من `core.db.base` غير مستخدَم هنا
عمدًا.

**`PositionAssignment` specifically has no PROTECT to lean on** — nothing
else in the schema has an FK pointing *at* it, so `PROTECT` (which only
ever protects a row that some *other* row references) could never have
defended it. Instead, `PositionAssignment.delete()` and
`PositionAssignmentQuerySet.delete()` are both overridden to raise
`PositionAssignmentDeletionNotAllowed` unconditionally — mirroring
`apps.accounts.models.user.UserDeletionNotAllowed` exactly — and Django
Admin's delete button, "Delete selected" action, and `delete_model()`/
`delete_queryset()` are all disabled on `PositionAssignmentAdmin`. Ending an
assignment is always `services.end_assignment()` (sets `end_date` +
`is_active=False` on the same row), never a deletion.

**`PositionAssignment` تحديدًا لا يوجد PROTECT يحميها** — لا شيء آخر في
الـschema له FK يشير *إليها*، فـ`PROTECT` (الذي يحمي فقط صفًا تشير إليه
صفوف *أخرى*) ما كان ليحميها أبدًا. بدلًا من ذلك، كل من
`PositionAssignment.delete()` و`PositionAssignmentQuerySet.delete()` مُعاد
تعريفهما لرفع `PositionAssignmentDeletionNotAllowed` دون شرط — مطابقًا
تمامًا لـ`apps.accounts.models.user.UserDeletionNotAllowed` — وزر الحذف في
Django Admin، وإجراء "Delete selected"، و`delete_model()`/
`delete_queryset()` كلها معطَّلة في `PositionAssignmentAdmin`. إنهاء تكليف
هو دائمًا `services.end_assignment()` (يضبط `end_date` + `is_active=False`
على نفس الصف)، وليس حذفًا أبدًا.

### Units and positions: superuser-only, audited deletion
### الوحدات والمناصب: حذف للمستخدم الخارق فقط، مع تدقيق

Deactivating stays the normal way to retire a unit or a position. Hard
deletion exists only for an active superuser, through
`services.delete_unit()` / `services.delete_position()` (Admin's delete page
calls them; the bulk "Delete selected" action is removed so each deletion is
checked on its own). They refuse anything in an archived structure version,
write an `AuditLog` `DELETE` event first (it keeps the row's id and a snapshot
in `changes`), and turn `PROTECT` — children, positions, successor units,
positions reporting to it — into a validation error that rolls the event back
with it. If that refusal comes after Admin's confirmation page (the row
changed in between), the whole deletion transaction — Admin's `LogEntry`
included — rolls back and the record's page shows the reason as an error
message.

التعطيل يبقى الطريقة الطبيعية لإنهاء وحدة أو منصب. الحذف الفعلي متاح فقط
للمستخدم الخارق النشط عبر `services.delete_unit()` / `services.delete_position()`
(صفحة الحذف في الإدارة تستدعيهما، وإجراء "Delete selected" الجماعي محذوف كي
يُفحص كل حذف وحده). ترفضان أي شيء في نسخة مؤرشفة، وتكتبان حدث `DELETE` في
`AuditLog` أولًا (يحفظ معرّف الصف ولقطة في `changes`)، وتحوّلان `PROTECT` —
الأبناء والمناصب والوحدات اللاحقة والمناصب التابعة — إلى خطأ تحقق يُلغي الحدث
معه. وإن جاء الرفض بعد صفحة التأكيد في الإدارة (تغيّر الصف بينهما)، تُلغى معاملة
الحذف كلها — ومعها `LogEntry` الخاص بالإدارة — وتعرض صفحة السجل السبب كرسالة خطأ.

---

## 6. Services layer
## 6. طبقة Services

`apps/organisation/services.py` is the only path for sensitive mutations
(`create_unit`, `update_unit`, `move_unit`, `deactivate_unit`,
`assign_position`, `update_assignment`, `end_assignment`,
`activate_structure_version`). Each wraps validation + save in
`transaction.atomic()`, takes `select_for_update()` locks on the rows a
concurrent edit could race against, and calls the existing
`apps.audit.services.record_event()` — no new audit system is introduced.
`apps/organisation/admin.py` routes every sensitive save through these same
functions (via `ModelAdmin.save_model()`), so a direct Admin edit can't
bypass the business rules or skip the audit trail.

`apps/organisation/services.py` هو المسار الوحيد للتعديلات الحساسة
(`create_unit`، `update_unit`، `move_unit`، `deactivate_unit`،
`assign_position`، `update_assignment`، `end_assignment`،
`activate_structure_version`). كل دالة تُغلّف التحقق + الحفظ داخل
`transaction.atomic()`، وتأخذ أقفال `select_for_update()` على الصفوف التي قد
يتنافس عليها تعديل متزامن، وتستدعي `apps.audit.services.record_event()`
الموجودة فعلًا — بلا نظام تدقيق جديد. `apps/organisation/admin.py` يمرّر كل
حفظ حساس عبر نفس هذه الدوال (عبر `ModelAdmin.save_model()`)، بحيث لا يمكن
لتعديل مباشر من Admin تجاوز قواعد العمل أو تخطّي سجل التدقيق.

### Concurrent tree changes: tree locks
### التغييرات المتزامنة على الشجرة: أقفال الشجرة

Row locks alone cannot keep a tree acyclic: two moves can lock disjoint rows
(P with its new parent T, S with its new parent Q) and still close a cycle
together, each validated before the other committed. So every write that
validates a tree takes that tree's transaction-scoped advisory lock first —
`services.lock_tree()`, `pg_advisory_xact_lock(20306, 1)` for positions and
`(20306, 2)` for units (fixed constants, never Python's `hash()`):
`save_position()` (which `create_position()` / `update_position()` wrap and
`PositionAdmin` saves through — one save, one audit event), `create_unit()`,
`move_unit()` and `update_unit()`. Their Admin forms (`TreeLockedModelForm`) take the same lock
at the start of `full_clean()`, before the parent field is even loaded; Admin
runs a POST in one transaction, so the lock is held until the save commits and
a concurrent request validates against it afterwards — a form error, not a
server error.

- **Lock order:** the tree lock first, then any row lock — never a tree lock
  after a row lock, or two requests can deadlock.
- **Isolation:** READ COMMITTED (Django's and PostgreSQL's default here). Only
  then does each statement after the lock see what the previous holder
  committed; under REPEATABLE READ or SERIALIZABLE the transaction keeps a
  snapshot from before the lock. `lock_tree()` refuses to run under any other
  level, and outside `transaction.atomic()` (where the lock would be released
  at once).
- **`update_unit()`:** meant for a unit's own fields, but it saves whatever
  the caller set — a re-activation or even a parent change is validated
  against the tree too, so it takes the unit tree lock and re-reads the parent
  under it. Moving a unit still belongs to `move_unit()` (Admin moves through
  it); `update_unit()` does not refuse a parent change.
- **Not covered:** writes that skip the services (§7) take no lock; nor do
  `deactivate_unit()`, `activate_structure_version()` and the deletions, which
  cannot close a cycle.

أقفال الصفوف وحدها لا تحمي الشجرة من الدوائر: نقلان متزامنان قد يقفلان صفوفًا
منفصلة ثم يُغلقان دائرة معًا، كلٌّ منهما تحقّق قبل أن يحفظ الآخر. لذلك كل كتابة
تتحقق من شجرة تأخذ أولًا القفل الاستشاري الخاص بتلك الشجرة طوال المعاملة —
`services.lock_tree()`، أي `pg_advisory_xact_lock(20306, 1)` للمناصب و`(20306, 2)`
للوحدات (ثوابت، لا `hash()`): في `save_position()` (التي تغلّفها
`create_position()` / `update_position()` ويحفظ عبرها `PositionAdmin` — حفظ واحد
وحدث تدقيق واحد)، و`create_unit()` و`move_unit()` و`update_unit()`. واستمارات الإدارة
(`TreeLockedModelForm`) تأخذ القفل نفسه في بداية `full_clean()` قبل تحميل حقل
الأب؛ والإدارة تنفّذ POST في معاملة واحدة، فيبقى القفل حتى الحفظ، ويتحقق الطلب
المتزامن بعده — فيحصل على خطأ في الاستمارة لا خطأ خادم.

- **ترتيب الأقفال:** قفل الشجرة أولًا ثم أي قفل صف — لا قفل شجرة بعد قفل صف أبدًا.
- **مستوى العزل:** READ COMMITTED فقط؛ تحت REPEATABLE READ أو SERIALIZABLE تبقى
  المعاملة على لقطة من قبل القفل. و`lock_tree()` ترفض العمل تحت غيره وخارج
  `transaction.atomic()`.
- **`update_unit()`:** مخصّصة لحقول الوحدة نفسها، لكنها تحفظ كل ما عيّنه المستدعي —
  فإعادة التفعيل وحتى تغيير الأب يُتحقق منهما مقابل الشجرة، لذلك تأخذ قفل شجرة الوحدات
  وتعيد قراءة الأب تحته. نقل الوحدة يبقى عبر `move_unit()` (والإدارة تنقل عبرها)؛
  و`update_unit()` لا ترفض تغيير الأب.
- **خارج الحماية:** الكتابات التي تتجاوز الخدمات (§7) لا تأخذ القفل؛ وكذلك
  `deactivate_unit()` و`activate_structure_version()` والحذف، ولا يمكنها إغلاق دائرة.

---

## 7. `QuerySet.update()` / `bulk_create()` / `bulk_update()` / raw SQL — never for these
## 7. `QuerySet.update()` / `bulk_create()` / `bulk_update()` / SQL خام — ممنوعة هنا دائمًا

**Be honest about the limit: `Model.clean()` protects nothing by itself.**
Django only calls `clean()` when something explicitly calls `full_clean()` —
every function in `services.py` does, and so does Django Admin's
`ModelForm` (automatically, during `form.is_valid()`). `QuerySet.update()`,
`bulk_create()`, `bulk_update()`, and raw SQL **do not**, and never will —
this is standard Django behavior, not a bug to fix here. Concretely, this
means the following fields must only ever be written via
`apps/organisation/services.py` (or an explicit `full_clean()` immediately
before `save()`) — **never** via `.update()`/bulk/raw SQL:

- `OrganisationUnit.parent`, `.structure_version`, `.predecessor`, `.is_active`
- `OrganisationStructureVersion.is_active`, `.effective_to`, `.effective_from`
- `PositionAssignment.is_active`, `.end_date`, `.start_date`, `.assignment_type`

Some of these rules also happen to have a real database constraint as a
second, independent line of defense (self-parenting on `OrganisationUnit`;
root-uniqueness; REGULAR/ACTING uniqueness; `end_date >= start_date`) — those
stay safe even through a raw bypass. The rest (cycle-detection at any depth,
"parent must share this unit's structure_version", archived-version
immutability, ancestor-`is_active`, `is_active`/`end_date` consistency) are
**not** database-enforced: they require reading *other* rows (a parent's
own ancestors, a version's persisted state), which a simple Postgres
`CHECK`/`UNIQUE` constraint cannot express. Closing that gap for real would
need a `CONSTRAINT TRIGGER` with recursive SQL — deliberately not added in
this pass: real added complexity (non-declarative SQL living outside
Django's migrations-as-Python model, its own rollback path, a second place
these same rules would need to be kept in sync) for a bypass that only
matters if something *other than this app's own sanctioned code path* is
writing to these tables — which is a discipline/access-control question,
not something the schema can fully substitute for. If a genuine, concrete
need for that appears later, evaluate it then, scoped to the specific rule
that needs it.

**كن صريحًا حول الحد: `Model.clean()` لا يحمي شيئًا بمفرده.** Django
يستدعي `clean()` فقط عندما يستدعي شيء ما `full_clean()` صراحة — كل دالة في
`services.py` تفعل ذلك، وكذلك `ModelForm` الخاص بـDjango Admin (تلقائيًا،
أثناء `form.is_valid()`). أما `QuerySet.update()`، و`bulk_create()`،
و`bulk_update()`، والـSQL الخام **فلا** تفعل ذلك أبدًا — هذا سلوك Django
القياسي، وليس خللًا نُصلحه هنا. بشكل ملموس، هذا يعني أن الحقول التالية يجب
ألا تُكتب إلا عبر `apps/organisation/services.py` (أو `full_clean()` صريحة
مباشرة قبل `save()`) — **ممنوع** عبر `.update()`/bulk/SQL خام:

- `OrganisationUnit.parent`، `.structure_version`، `.predecessor`، `.is_active`
- `OrganisationStructureVersion.is_active`، `.effective_to`، `.effective_from`
- `PositionAssignment.is_active`، `.end_date`، `.start_date`، `.assignment_type`

بعض هذه القواعد لها أيضًا قيد DB حقيقي كخط دفاع ثانٍ مستقل (منع self-parent
على `OrganisationUnit`؛ فرادة الجذر؛ فرادة REGULAR/ACTING؛
`end_date >= start_date`) — تلك تبقى آمنة حتى عبر تجاوز خام. البقية (منع
الدورات بأي عمق، "الأب يجب أن يشارك نفس structure_version الوحدة"، حماية
النسخة المؤرشفة، is_active عبر الأسلاف، اتساق is_active/end_date) **غير**
مفروضة على مستوى DB: تحتاج قراءة صفوف *أخرى* (أسلاف الأب نفسه، الحالة
المخزَّنة لنسخة) وهو ما لا يستطيع قيد Postgres `CHECK`/`UNIQUE` بسيط
التعبير عنه. سد هذه الفجوة فعليًا يحتاج `CONSTRAINT TRIGGER` بـSQL
تكراري — لم يُضَف عمدًا في هذه المرحلة: تعقيد حقيقي مُضاف (SQL غير تصريحي
يعيش خارج نموذج Django للـmigrations-as-Python، ومسار Rollback خاص به،
ومكان ثانٍ يجب إبقاء نفس هذه القواعد متزامنة معه) مقابل تجاوز لا يهم إلا
لو كان شيء *غير المسار المعتمد لهذا التطبيق نفسه* يكتب في هذه الجداول —
وهذا سؤال انضباط/تحكم بالوصول، وليس شيئًا يمكن للـschema أن يعوّضه بالكامل.
إن ظهرت حاجة فعلية وملموسة لاحقًا، تُقيَّم حينها، بحدود القاعدة المحددة
التي تحتاجها فقط.

---

## 8. Position assignments
## 8. التكليفات الوظيفية

`PositionAssignment`: a person (`accounts.Profile`) holds a position at a **seat** — the position in a unit — for an
inclusive period (an empty end is open-ended); a person may hold any number at once. The seat's unit is the position's
own unit, or the unit given for a general position with none. Ending sets the end date and keeps the row; cancelling
(`is_active=False`, with a reason) is for one recorded in error. All writes go through `assign_position()`,
`update_assignment()`, `end_assignment()` and `cancel_assignment()`, under the lock order unit tree → acting account →
position row → seat rows; until the authorization engine exists they are an active superuser's (or a `SystemActor`'s),
and nobody manages their own assignment. No assignment is written in an archived structure version.

- **Single-holder seat** (`Position.allows_multiple_holders=False`, the default): REGULAR periods never overlap, nor
  ACTING ones; while an ACTING assignment is in period it suspends only the REGULAR holder of **that seat**
  (`effective_assignments()`), never their other seats or direct roles.
- **Multi-holder seat**: any number of REGULAR holders, no ACTING. Switching a position between the two is refused
  while its current or future assignments would break the new rule, and realigns them (`save_position()`).
- **Database vs services**: the database refuses an end before a start, ACTING on a multi-holder seat, a cancellation
  without its time, and two *open-ended* overlapping rows of one person, or of one type on a single-holder seat. Bounded
  overlaps need other rows and are the services', decided under the position's row lock.

`PositionAssignment`: الشخص يشغل منصبًا في **مقعد** (المنصب في وحدة) لفترة شاملة لتاريخَي البداية والنهاية، وله
أكثر من تكليف في الوقت نفسه. الإنهاء يحدد تاريخ النهاية ويبقي السجل، والإلغاء لتكليف سُجّل خطأً. الكتابة كلها عبر
الخدمات وبترتيب الأقفال أعلاه، ومقصورة حاليًا على مدير نظام فعّال أو عملية نظام، ولا يدير أحد تكليفه هو. في المقعد
أحادي الشاغل لا تتداخل فترات REGULAR ولا ACTING، والتكليف ACTING يعلّق تكليف REGULAR لذلك المقعد فقط؛ وفي المقعد
متعدد الشاغلين لا يوجد ACTING. قاعدة البيانات تمنع ما تستطيع رؤيته (الفترات المفتوحة المتداخلة وغيرها)، والتداخل
بين فترات محددة تقرره الخدمات تحت قفل صف المنصب.
