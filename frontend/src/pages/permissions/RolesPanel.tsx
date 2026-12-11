import { useEffect, useState } from "react";
import {
  accessApi,
  type AccessGroup,
  type AuthzRole,
  type OrgOption,
  type RolePositionLink,
} from "../../permissionAccess";
import { num } from "../../utils/format";
import { matches } from "../../utils/search";
import { message } from "./shared";
import { Dialog } from "./ui";

// (المرحلة ١ج — 12-10) الأدوار وأدوار المناصب على بناء v2: الدور مجموعة صلاحيات باسم،
// يُربط بمنصب فتنتقل صلاحياته إلى كل من يشغل ذلك المنصب، وتزول عنه حين يتركه.
// لا شيء يُحذف: الدور يُوقف، والربط يُفكّ بسبب. النصوص بالعربية الفصحى.

const positionTypes = [
  { value: "", label: "كل المناصب" },
  { value: "DIRECTOR", label: "المدير (الرئيس)" },
  { value: "DEPUTY", label: "النائب" },
  { value: "MEMBER", label: "الأعضاء" },
];

type Editing = {
  id: string;
  name: string;
  description: string;
  perms: Set<string>;
};

export function RolesPanel({
  groups,
  onWorking,
}: {
  groups: AccessGroup[];
  onWorking: (value: boolean) => void;
}) {
  const [roles, setRoles] = useState<AuthzRole[] | null>(null);
  const [org, setOrg] = useState<OrgOption[]>([]);
  const [reload, setReload] = useState(0);
  const [error, setError] = useState("");
  const [success, setSuccess] = useState("");
  const [busy, setBusy] = useState(false);
  const [editing, setEditing] = useState<Editing | null>(null);
  const [permSearch, setPermSearch] = useState("");
  const [attachFor, setAttachFor] = useState<AuthzRole | null>(null);
  const [place, setPlace] = useState("");
  const [position, setPosition] = useState("");
  const [includeUnits, setIncludeUnits] = useState(false);
  const [detach, setDetach] = useState<RolePositionLink | null>(null);
  const [retire, setRetire] = useState<AuthzRole | null>(null);
  const [reason, setReason] = useState("");
  const [dialogError, setDialogError] = useState("");
  useEffect(() => {
    let alive = true;
    accessApi
      .roles()
      .then((value) => {
        if (alive) {
          setRoles(value.roles);
          setOrg(value.org);
          setError("");
        }
      })
      .catch((e) => {
        if (alive) setError(message(e));
      });
    return () => {
      alive = false;
    };
  }, [reload]);
  useEffect(() => {
    onWorking(busy);
    return () => onWorking(false);
  }, [busy, onWorking]);
  const run = async (action: () => Promise<unknown>, done: string) => {
    if (busy) return;
    setBusy(true);
    setDialogError("");
    try {
      await action();
      setSuccess(done);
      setEditing(null);
      setAttachFor(null);
      setDetach(null);
      setRetire(null);
      setReload((n) => n + 1);
    } catch (e) {
      setDialogError(message(e));
    } finally {
      setBusy(false);
    }
  };
  const openEditor = (role?: AuthzRole) => {
    setDialogError("");
    setPermSearch("");
    setEditing({
      id: role?.id ?? "",
      name: role?.name ?? "",
      description: role?.description ?? "",
      perms: new Set(role?.permissions.map((p) => p.name) ?? []),
    });
  };
  const toggle = (name: string) => {
    if (!editing) return;
    const next = new Set(editing.perms);
    if (next.has(name)) next.delete(name);
    else next.add(name);
    setEditing({ ...editing, perms: next });
  };
  const selected = org.find((o) => (o.unitId ?? o.divisionId) === place);
  return (
    <section>
      <div className="access-card">
        <span className="access-eyebrow">المرحلة الأولى: الصلاحيات</span>
        <h3>الأدوار وأدوار المناصب</h3>
        <p>
          الدور مجموعة صلاحيات باسم واضح، مثل «المحاسب» أو «المنسّق». اربطه
          بمنصب في الهيكل، فيحصل عليه كل من يشغل المنصب، ويفقده حين يتركه. تُضاف
          هذه الصلاحيات إلى حزم الوحدات الحالية ولا تحذف منها شيئاً.
        </p>
        <div className="access-actions">
          <button
            className="access-primary"
            disabled={busy}
            onClick={() => openEditor()}
          >
            دور جديد
          </button>
          <button
            disabled={busy}
            onClick={() => {
              setRoles(null);
              setSuccess("");
              setReload((n) => n + 1);
            }}
          >
            تحديث
          </button>
        </div>
      </div>
      {error && (
        <div className="access-error" role="alert">
          {error}{" "}
          <button onClick={() => setReload((n) => n + 1)}>أعد المحاولة</button>
        </div>
      )}
      {success && (
        <p className="access-success" role="status">
          {success}
        </p>
      )}
      {!roles && !error && <p role="status">جارٍ تحميل الأدوار…</p>}
      {roles?.length === 0 && (
        <div className="access-card access-empty">
          لا توجد أدوار بعد. أنشئ أول دور ثم اربطه بمنصب.
        </div>
      )}
      {roles?.map((role) => (
        <article className="access-card" key={role.id}>
          <div className="access-drift-row">
            <div>
              <h3>{role.name}</h3>
              {role.description && <p>{role.description}</p>}
              <span className="access-badge">
                الصلاحيات: {num(role.permissions.length)}
              </span>{" "}
              <span className="access-badge">
                المناصب: {num(role.positions.length)}
              </span>
            </div>
            <div className="access-actions">
              <button disabled={busy} onClick={() => openEditor(role)}>
                تعديل
              </button>
              <button
                disabled={busy}
                onClick={() => {
                  setDialogError("");
                  setPlace("");
                  setPosition("");
                  setIncludeUnits(false);
                  setAttachFor(role);
                }}
              >
                ربط بمنصب
              </button>
              <button
                disabled={busy}
                onClick={() => {
                  setDialogError("");
                  setRetire(role);
                }}
              >
                إيقاف الدور
              </button>
            </div>
          </div>
          <div className="access-notice">
            <strong>صلاحيات الدور</strong>
            <ul>
              {role.permissions.map((p) => (
                <li key={p.name}>{p.label}</li>
              ))}
            </ul>
          </div>
          {role.positions.length === 0 ? (
            <p className="access-muted">
              غير مربوط بأي منصب، فلا يحصل عليه أحد بعد.
            </p>
          ) : (
            role.positions.map((link) => (
              <div className="access-permission" key={link.id}>
                <div>
                  <strong>{link.label}</strong>
                  <small>
                    {link.holders.length > 0
                      ? `يشغله الآن: ${link.holders.join("، ")}`
                      : "لا يشغله أحد الآن"}
                  </small>
                </div>
                <button
                  disabled={busy}
                  onClick={() => {
                    setDialogError("");
                    setReason("");
                    setDetach(link);
                  }}
                >
                  فكّ الربط
                </button>
              </div>
            ))
          )}
        </article>
      ))}
      {editing && (
        <Dialog
          title={editing.id ? `تعديل الدور: ${editing.name}` : "دور جديد"}
          busy={busy}
          cancel={() => setEditing(null)}
        >
          <form
            onSubmit={(e) => {
              e.preventDefault();
              void run(
                () =>
                  accessApi.saveRole(editing.id, {
                    name: editing.name,
                    description: editing.description,
                    permissions: [...editing.perms],
                  }),
                editing.id ? "حُفظ الدور." : "أُنشئ الدور. اربطه الآن بمنصب.",
              );
            }}
          >
            <label>
              اسم الدور
              <input
                autoFocus
                required
                minLength={2}
                maxLength={60}
                value={editing.name}
                onChange={(e) =>
                  setEditing({ ...editing, name: e.target.value })
                }
              />
            </label>
            <label>
              الوصف (اختياري)
              <textarea
                maxLength={300}
                value={editing.description}
                onChange={(e) =>
                  setEditing({ ...editing, description: e.target.value })
                }
              />
            </label>
            <label className="access-search">
              البحث في الصلاحيات
              <input
                value={permSearch}
                onChange={(e) => setPermSearch(e.target.value)}
                placeholder="اسم الصلاحية…"
              />
            </label>
            <p className="access-muted">
              المختار: {num(editing.perms.size)}. صلاحيات المالك لا توضع في دور،
              وتُمنح للشخص مباشرة.
            </p>
            {groups.map((g) => {
              const perms = g.perms.filter(
                (p) =>
                  editing.perms.has(p.name) ||
                  matches([p.label, p.name], permSearch),
              );
              if (perms.length === 0) return null;
              return (
                <details
                  className="access-group"
                  key={g.key}
                  open={permSearch !== ""}
                >
                  <summary>
                    <strong>{g.title}</strong>
                    <span>
                      {num(
                        perms.filter((p) => editing.perms.has(p.name)).length,
                      )}{" "}
                      / {num(perms.length)}
                    </span>
                  </summary>
                  {perms.map((p) => (
                    <label className="access-permission" key={p.name}>
                      <span>{p.label}</span>
                      <input
                        type="checkbox"
                        checked={editing.perms.has(p.name)}
                        onChange={() => toggle(p.name)}
                      />
                    </label>
                  ))}
                </details>
              );
            })}
            {dialogError && (
              <p role="alert" className="access-error">
                {dialogError}
              </p>
            )}
            <div className="access-actions">
              <button
                className="access-primary"
                disabled={busy || editing.perms.size === 0}
              >
                حفظ الدور
              </button>
              <button
                type="button"
                disabled={busy}
                onClick={() => setEditing(null)}
              >
                إلغاء
              </button>
            </div>
          </form>
        </Dialog>
      )}
      {attachFor && (
        <Dialog
          title={`ربط «${attachFor.name}» بمنصب`}
          busy={busy}
          cancel={() => setAttachFor(null)}
        >
          <form
            onSubmit={(e) => {
              e.preventDefault();
              void run(
                () =>
                  accessApi.attachRole(attachFor.id, {
                    divisionId: selected ? selected.divisionId : "",
                    unitId: selected?.unitId ?? "",
                    position,
                    includeUnits:
                      !!selected && !selected.unitId && includeUnits,
                  }),
                "رُبط الدور بالمنصب، وانتقلت صلاحياته إلى من يشغله.",
              );
            }}
          >
            <label>
              المكان
              <select value={place} onChange={(e) => setPlace(e.target.value)}>
                <option value="">الشركة كلها (حسب نوع المنصب)</option>
                {org.map((o) => (
                  <option
                    key={o.unitId ?? o.divisionId}
                    value={o.unitId ?? o.divisionId}
                  >
                    {o.unitId ? `   وحدة ${o.unit}` : `إدارة ${o.division}`}
                  </option>
                ))}
              </select>
            </label>
            <label>
              نوع المنصب
              <select
                value={position}
                onChange={(e) => setPosition(e.target.value)}
              >
                {positionTypes.map((p) => (
                  <option key={p.value} value={p.value}>
                    {p.label}
                  </option>
                ))}
              </select>
            </label>
            {selected && !selected.unitId && (
              <label className="access-permission">
                <span>يشمل مناصب وحدات هذه الإدارة أيضاً</span>
                <input
                  type="checkbox"
                  checked={includeUnits}
                  onChange={(e) => setIncludeUnits(e.target.checked)}
                />
              </label>
            )}
            {!place && !position && (
              <p className="access-muted">
                لربط الدور بالشركة كلها اختر نوع المنصب، مثل «المدير».
              </p>
            )}
            {dialogError && (
              <p role="alert" className="access-error">
                {dialogError}
              </p>
            )}
            <div className="access-actions">
              <button
                className="access-primary"
                disabled={busy || (!place && !position)}
              >
                ربط
              </button>
              <button
                type="button"
                disabled={busy}
                onClick={() => setAttachFor(null)}
              >
                إلغاء
              </button>
            </div>
          </form>
        </Dialog>
      )}
      {detach && (
        <Dialog
          title={`فكّ الربط: ${detach.label}`}
          busy={busy}
          cancel={() => setDetach(null)}
        >
          <p>
            سيفقد من يشغل هذا المنصب صلاحيات الدور، ما لم تصله من مصدر آخر.
            {detach.holders.length > 0 &&
              ` المتأثرون: ${detach.holders.join("، ")}.`}
          </p>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              void run(
                () => accessApi.detachRole(detach.id, reason),
                "فُكّ الربط، وبقي محفوظاً في السجل.",
              );
            }}
          >
            <label>
              السبب
              <textarea
                autoFocus
                required
                minLength={3}
                value={reason}
                onChange={(e) => setReason(e.target.value)}
              />
            </label>
            {dialogError && (
              <p role="alert" className="access-error">
                {dialogError}
              </p>
            )}
            <div className="access-actions">
              <button
                className="access-primary"
                disabled={busy || reason.trim().length < 3}
              >
                تأكيد فكّ الربط
              </button>
              <button
                type="button"
                disabled={busy}
                onClick={() => setDetach(null)}
              >
                إلغاء
              </button>
            </div>
          </form>
        </Dialog>
      )}
      {retire && (
        <Dialog
          title={`إيقاف الدور: ${retire.name}`}
          busy={busy}
          cancel={() => setRetire(null)}
        >
          <p>
            يتوقف الدور ويبقى في السجل. يفقد من يشغل مناصبه صلاحياته، ما لم تصله
            من مصدر آخر.
          </p>
          {dialogError && (
            <p role="alert" className="access-error">
              {dialogError}
            </p>
          )}
          <div className="access-actions">
            <button
              className="access-primary"
              disabled={busy}
              onClick={() =>
                void run(() => accessApi.retireRole(retire.id), "أُوقف الدور.")
              }
            >
              تأكيد الإيقاف
            </button>
            <button disabled={busy} onClick={() => setRetire(null)}>
              إلغاء
            </button>
          </div>
        </Dialog>
      )}
    </section>
  );
}
