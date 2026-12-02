"use client";

import { selfScopeMisses } from "@/lib/role-scope";
import Denied from "@/components/status/Denied";
import { useUrlChoice } from "@/lib/use-url-state";
import { ChevronDown, Bookmark, KeyRound, ListChecks, Search, Power, ShieldPlus, UserCheck, UserMinus } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import {
  SCOPE_TYPES,
  anchorFor,
  assignmentPayload,
  authorizationApi,
  label,
  permissionChanges,
  type Anchor,
  type Permission,
  type PermissionSection,
  type PositionRole,
  type Role,
  type RoleAssignment,
  type ScopeType,
} from "@/lib/authorization";
import { outside, searchSections, sectionState, toggleSection } from "@/lib/permission-tree";
import { userFieldErrors, userMessage, usersApi, type ManagedUser } from "@/lib/users";
import forms from "./forms.module.css";
import { kit } from "@/components/admin/Kit";
import { PageBanner } from "../profile/DocumentsHome";
import { ClipboardList as TabAssign, Layers as TabPeople, Network as TabPositions, ShieldCheck as TabConditions, UserRound as TabHolders, Users as TabRoles } from "lucide-react";
import shell from "../home.module.css";
import AppShell, { type ShellDictionary } from "../home/AppShell";
import rec from "../records.module.css";
import styles from "./assignments.module.css";
import { HoldersCenter, PeopleCenter } from "./AccessCenter";
import Conditions from "./Conditions";
import PositionRoles from "./PositionRoles";

type Content = Dictionary["roles"];
type Props = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "roles"> };
type Notice = { tone: "success" | "error"; text: string } | null;

type Data = {
  permissions: Permission[]; sections: PermissionSection[]; roles: Role[]; assignments: RoleAssignment[]; anchors: { organisations: Anchor[]; units: Anchor[] };
  positionRoles: PositionRole[];
};
type Load = { status: "loading" } | { status: "denied" } | { status: "unavailable"; message: string } | ({ status: "ready" } & Data);

export default function RolesView({ locale, dictionary }: Props) {
  const { roles: content, home } = dictionary;

  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {({ user }) => (
        <div className={shell.systemPage}>
          <nav aria-label={content.breadcrumb}>
            <ol className={shell.breadcrumb}>
              <li>
                <Link href="/">{home.nav.home}</Link>
              </li>
              <li aria-current="page">{content.title}</li>
            </ol>
          </nav>
          <PageBanner title={content.title} subtitle={content.description} icon={KeyRound} />
          <div className={kit.themed}>{user.is_superuser ? <Manager content={content} locale={locale} /> : <Denied text={content.denied} />}</div>
        </div>
      )}
    </AppShell>
  );
}


function Manager({ content, locale }: { content: Content; locale: Locale }) {
  const router = useRouter();
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [tab, setTab] = useUrlChoice("tab", ["people", "holders", "roles", "assignments", "positions", "conditions"] as const, "people");
  const [notice, setNotice] = useState<Notice>(null);

  const failed = useCallback(
    (error: ApiError) => {
      if (error.kind === "unauthenticated") {
        router.replace("/login");
        return;
      }
      setNotice({ tone: "error", text: userMessage(error, content) });
    },
    [router, content],
  );

  const reload = useCallback(async () => {
    const [permissions, sections, roles, assignments, anchors, positionRoles] = await Promise.all([
      authorizationApi.permissions(),
      authorizationApi.sections(),
      authorizationApi.roles(),
      authorizationApi.assignments(),
      authorizationApi.anchors(),
      authorizationApi.positionRoles(),
    ]);
    for (const result of [permissions, sections, roles, assignments, anchors, positionRoles]) {
      if (result.ok) continue;
      if (result.error.kind === "unauthenticated") return router.replace("/login");
      if (result.error.kind === "forbidden") return setLoad({ status: "denied" });
      return setLoad({ status: "unavailable", message: userMessage(result.error, content) });
    }
    if (permissions.ok && sections.ok && roles.ok && assignments.ok && anchors.ok && positionRoles.ok) {
      setLoad({
        status: "ready", permissions: permissions.data, sections: sections.data, roles: roles.data, assignments: assignments.data, anchors: anchors.data,
        positionRoles: positionRoles.data,
      });
    }
  }, [content, router]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void reload();
  }, [reload]);

  if (load.status === "loading") {
    return (
      <div className={`${shell.panel} ${rec.list}`} role="status" aria-label={content.loading}>
        {[0, 1, 2].map((key) => <div key={key} className={rec.skeleton} />)}
      </div>
    );
  }
  if (load.status === "denied") return <Denied text={content.denied} />;
  if (load.status === "unavailable") {
    return (
      <div className={shell.panel} role="alert">
        <p className={forms.error}>{load.message}</p>
        <button type="button" className={shell.secondaryButton} onClick={() => void reload()}>
          {content.retry}
        </button>
      </div>
    );
  }

  const done = (text: string) => {
    setNotice({ tone: "success", text });
    void reload();
  };

  const TAB_ICONS = { people: TabPeople, holders: TabHolders, roles: TabRoles, assignments: TabAssign, positions: TabPositions, conditions: TabConditions };
  return (
    <section className={shell.panel}>
      <div className={forms.tabs} role="tablist">
        {(["people", "holders", "roles", "assignments", "positions", "conditions"] as const).map((key) => (
          <button
            key={key}
            type="button"
            role="tab"
            aria-selected={tab === key}
            className={forms.tab}
            onClick={() => {
              setTab(key);
              setNotice(null);
            }}
          >
            {(() => { const Icon = TAB_ICONS[key]; return <Icon size={17} aria-hidden />; })()}
            {content.tabs[key]}
          </button>
        ))}
      </div>
      {notice ? (
        <p className={notice.tone === "success" ? forms.success : forms.error} role={notice.tone === "success" ? "status" : "alert"}>
          {notice.text}
        </p>
      ) : null}
      {load.permissions.length <= 1 ? <p className={forms.hint}>{content.fewCodes}</p> : null}
      <div key={tab} className={rec.enter}>
        {tab === "people" ? (
          <PeopleCenter content={content} locale={locale} data={load} onDone={done} onFailed={failed} />
        ) : tab === "holders" ? (
          <HoldersCenter content={content} locale={locale} data={load} onDone={done} onFailed={failed} />
        ) : tab === "roles" ? (
          <Roles content={content} locale={locale} data={load} onDone={done} onFailed={failed} />
        ) : tab === "assignments" ? (
          <Assignments content={content} locale={locale} data={load} onDone={done} onFailed={failed} />
        ) : tab === "conditions" ? (
          <Conditions locale={locale} roles={load.roles} permissions={load.permissions} onDone={done} onFailed={failed} />
        ) : (
          <PositionRoles content={content} locale={locale} roles={load.roles} links={load.positionRoles} onDone={done} onFailed={failed} />
        )}
      </div>
    </section>
  );
}

type SectionProps = { content: Content; locale: Locale; data: Data; onDone: (text: string) => void; onFailed: (error: ApiError) => void };

function Roles({ content, locale, data, onDone, onFailed }: SectionProps) {
  const [adding, setAdding] = useState(false);
  const [editing, setEditing] = useState<number | null>(null);
  const [onlyTemplates, setOnlyTemplates] = useState(false);
  const [marking, setMarking] = useState<number | null>(null);
  const [markSection, setMarkSection] = useState("");
  const sectionLabel = (code: string) => data.sections.find((section) => section.section === code)?.label ?? code;
  // النماذج مرتبة حسب قسمها حتى تظهر نماذج القسم الواحد متجاورة.
  const shown = onlyTemplates
    ? data.roles.filter((role) => role.is_template).sort((a, b) => sectionLabel(a.section).localeCompare(sectionLabel(b.section), locale))
    : data.roles;

  async function setTemplate(role: Role, isTemplate: boolean, section: string) {
    const result = await authorizationApi.setTemplate(role.id, isTemplate, section);
    setMarking(null);
    if (result.ok) onDone(isTemplate ? content.templateMarked : content.templateUnmarked);
    else onFailed(result.error);
  }

  return (
    <>
      <div className={rec.toolbar}>
        <span className={rec.count}>{shown.length}</span>
        <label className={styles.wholeSection}>
          <input type="checkbox" checked={onlyTemplates} onChange={(event) => setOnlyTemplates(event.target.checked)} />
          {content.onlyTemplates}
        </label>
        <span className={rec.spacer} />
        {!adding ? (
          <button type="button" className={forms.primaryButton} onClick={() => setAdding(true)}>
            <ShieldPlus size={17} aria-hidden />
            {content.addRole}
          </button>
        ) : null}
      </div>
      {adding ? (
        <div className={rec.formCard}>
          <h2 className={rec.formTitle}><ShieldPlus size={18} aria-hidden /> {content.addRole}</h2>
          <RoleForm content={content} onCancel={() => setAdding(false)} onCreated={(role) => (setAdding(false), onDone(content.roleCreated.replace("{code}", role.code)))} />
        </div>
      ) : null}
      {data.roles.length === 0 ? (
        <div className={rec.state}><KeyRound size={32} strokeWidth={1.4} aria-hidden /><p>{content.noRoles}</p></div>
      ) : (
        <ul className={rec.list}>
          {shown.map((role, index) => (
            <li key={role.id} className={rec.card} data-inactive={!role.is_active || undefined} style={{ "--i": index } as React.CSSProperties}>
              {editing === role.id ? (
                <div className={rec.formCard}>
                  <RolePermissions
                    content={content}
                    locale={locale}
                    role={role}
                    permissions={data.permissions}
                    sections={data.sections}
                    onCancel={() => setEditing(null)}
                    onSaved={() => (setEditing(null), onDone(content.permissionsSaved))}
                    onFailed={(error) => (setEditing(null), onFailed(error))}
                  />
                </div>
              ) : (
                <>
                  <span className={rec.avatar} aria-hidden><KeyRound size={19} strokeWidth={1.8} /></span>
                  <div className={rec.identity}>
                    <span className={rec.name}>{label(role, locale)}</span>
                    <span className={rec.handle} dir="ltr">{role.code}</span>
                    <span className={rec.chips}>
                      {role.permissions.length ? (
                        <>
                          {role.permissions.slice(0, 5).map((code) => <span key={code} className={rec.chip} data-tone="code" dir="ltr">{code}</span>)}
                          {role.permissions.length > 5 ? <span className={rec.chip} data-tone="gold">+{role.permissions.length - 5}</span> : null}
                        </>
                      ) : (
                        <span className={rec.chip}>{content.noPermissions}</span>
                      )}
                      {role.is_template ? <span className={rec.chip} data-tone="gold">{content.templateOf.replace("{section}", sectionLabel(role.section))}</span> : null}
                      <span className={rec.chip} data-tone="gold">{content.holders.replace("{count}", String(role.active_assignments))}</span>
                    </span>
                  </div>
                  <span className={rec.status} data-off={!role.is_active || undefined}>{role.is_active ? content.active : content.inactive}</span>
                  <div className={rec.actions}>
                    <button type="button" className={forms.linkButton} onClick={() => setEditing(role.id)}>
                      <ListChecks size={15} aria-hidden />
                      {content.editPermissions}
                    </button>
                    {role.is_template ? (
                      <button type="button" className={forms.linkButton} onClick={() => setTemplate(role, false, "")}>
                        <Bookmark size={15} aria-hidden />
                        {content.unmarkTemplate}
                      </button>
                    ) : marking === role.id ? (
                      <span className={styles.wholeSection}>
                        <select value={markSection} onChange={(event) => setMarkSection(event.target.value)} aria-label={content.templateSection}>
                          <option value="">{content.templateSection}</option>
                          {data.sections.map((section) => <option key={section.section} value={section.section}>{section.label}</option>)}
                        </select>
                        <button type="button" className={forms.linkButton} disabled={!markSection} onClick={() => setTemplate(role, true, markSection)}>{content.markTemplate}</button>
                        <button type="button" className={forms.linkButton} onClick={() => setMarking(null)}>{content.cancel}</button>
                      </span>
                    ) : (
                      <button type="button" className={forms.linkButton} onClick={() => (setMarking(role.id), setMarkSection(role.section))}>
                        <Bookmark size={15} aria-hidden />
                        {content.markTemplate}
                      </button>
                    )}
                    <button
                      type="button"
                      className={`${forms.linkButton} ${role.is_active ? rec.danger : ""}`}
                      onClick={async () => {
                        if (role.is_active && !window.confirm(content.confirmDeactivateRole.replace("{code}", role.code))) return;
                        const result = await authorizationApi.setRoleActive(role.id, !role.is_active);
                        if (result.ok) onDone(role.is_active ? content.roleDeactivated : content.roleActivated);
                        else onFailed(result.error);
                      }}
                    >
                      <Power size={15} aria-hidden />
                      {role.is_active ? content.deactivate : content.activate}
                    </button>
                  </div>
                </>
              )}
            </li>
          ))}
        </ul>
      )}
    </>
  );
}

function RoleForm({ content, onCancel, onCreated }: { content: Content; onCancel: () => void; onCreated: (role: Role) => void }) {
  const [input, setInput] = useState({ code: "", name_en: "", name_ar: "", description: "" });
  const [error, setError] = useState<ApiError | null>(null);
  const [saving, setSaving] = useState(false);
  const fields = error?.kind === "validation" ? error.fields : {};
  const general = error ? (error.kind === "validation" ? [...(fields.non_field_errors ?? []), ...(error.detail ? [error.detail] : [])] : [userMessage(error, content)]) : [];

  async function submit(event: FormEvent) {
    event.preventDefault();
    setSaving(true);
    setError(null);
    const result = await authorizationApi.createRole({ ...input, code: input.code.trim() });
    setSaving(false);
    if (result.ok) onCreated(result.data);
    else setError(result.error);
  }

  return (
    <form className={forms.form} onSubmit={submit} noValidate>
      {(["code", "name_en", "name_ar", "description"] as const).map((name) => (
        <label key={name} className={forms.field}>
          <span>{content.roleFields[name]}</span>
          <input
            value={input[name]}
            onChange={(event) => setInput({ ...input, [name]: event.target.value })}
            dir={name === "code" || name === "name_en" ? "ltr" : undefined}
            aria-invalid={!!fields[name] || undefined}
          />
          {name === "code" ? <small className={forms.hint}>{content.codeHint}</small> : null}
          {fields[name] ? <small className={forms.fieldError}>{fields[name].join(" ")}</small> : null}
        </label>
      ))}
      {general.length ? (
        <p className={forms.error} role="alert">
          {general.join(" ")}
        </p>
      ) : null}
      <div className={forms.formActions}>
        <button type="submit" className={forms.primaryButton} disabled={saving || !input.code.trim() || !input.name_en.trim()}>
          {saving ? content.saving : content.save}
        </button>
        <button type="button" className={shell.secondaryButton} onClick={onCancel} disabled={saving}>
          {content.cancel}
        </button>
      </div>
    </form>
  );
}

function RolePermissions({
  content,
  locale,
  role,
  permissions,
  sections,
  onCancel,
  onSaved,
  onFailed,
}: {
  content: Content;
  locale: Locale;
  role: Role;
  permissions: Permission[];
  sections: PermissionSection[];
  onCancel: () => void;
  onSaved: () => void;
  onFailed: (error: ApiError) => void;
}) {
  const [wanted, setWanted] = useState<string[]>(role.permissions);
  const [saving, setSaving] = useState(false);
  const [query, setQuery] = useState("");
  const byCode = new Map(permissions.map((permission) => [permission.code, permission]));
  const shown = searchSections(sections, query);
  const others = outside(sections, wanted).flatMap((code) => byCode.get(code) ?? []);

  async function save() {
    setSaving(true);
    const { grant, withdraw } = permissionChanges(role.permissions, wanted);
    for (const [codes, call] of [
      [grant, authorizationApi.grant],
      [withdraw, authorizationApi.withdraw],
    ] as const) {
      for (const code of codes) {
        const permission = byCode.get(code);
        if (!permission) continue;
        const result = await call(role.id, permission.id);
        if (!result.ok) {
          setSaving(false);
          onFailed(result.error);
          return;
        }
      }
    }
    setSaving(false);
    onSaved();
  }

  return (
    <div className={forms.form}>
      <h2 className={rec.formTitle}><ListChecks size={18} aria-hidden /> {content.permissionsOf.replace("{code}", role.code)}</h2>
      <label className={styles.assignSearch}>
        <Search size={15} aria-hidden />
        <input type="search" value={query} onChange={(event) => setQuery(event.target.value)} placeholder={content.searchPermissions} />
      </label>
      {shown.length === 0 ? <p className={forms.empty}>{content.noPermissionMatch}</p> : null}
      {shown.map((section) => {
        const state = sectionState(section, wanted);
        const held = section.permissions.filter((permission) => wanted.includes(permission.code)).length;
        return (
          <details key={section.section} className={styles.permSection} open={Boolean(query.trim())}>
            <summary>
              <strong>{section.label}</strong>
              <span>{held}/{section.permissions.length}</span>
            </summary>
            <label className={styles.wholeSection}>
              <input type="checkbox" checked={state === "all"}
                ref={(box) => { if (box) box.indeterminate = state === "some"; }}
                onChange={(event) => setWanted(toggleSection(wanted, section, event.target.checked))} />
              {content.wholeSection}
            </label>
            <div className={rec.checkGrid}>
              {section.permissions.map((permission) => (
                <label key={permission.id} className={rec.check}>
                  <input
                    type="checkbox"
                    disabled={!permission.is_active && !wanted.includes(permission.code)}
                    checked={wanted.includes(permission.code)}
                    onChange={(event) =>
                      setWanted(event.target.checked ? [...wanted, permission.code] : wanted.filter((code) => code !== permission.code))
                    }
                  />
                  <span className={rec.checkText}>
                    {label(permission, locale)}
                    {permission.is_active ? "" : ` (${content.inactive})`}
                    <code dir="ltr">{permission.code}</code>
                  </span>
                </label>
              ))}
            </div>
          </details>
        );
      })}
      {others.length ? (
        <details className={styles.permSection} open>
          <summary><strong>{content.otherPermissions}</strong><span>{others.length}</span></summary>
          <div className={rec.checkGrid}>
            {others.map((permission) => (
              <label key={permission.id} className={rec.check}>
                <input
                  type="checkbox"
                  disabled={!permission.is_active && !wanted.includes(permission.code)}
                  checked={wanted.includes(permission.code)}
                  onChange={(event) =>
                    setWanted(event.target.checked ? [...wanted, permission.code] : wanted.filter((code) => code !== permission.code))
                  }
                />
                <span className={rec.checkText}>
                  {label(permission, locale)}
                  {permission.is_active ? "" : ` (${content.inactive})`}
                  <code dir="ltr">{permission.code}</code>
                </span>
              </label>
            ))}
          </div>
        </details>
      ) : null}
      <div className={forms.formActions}>
        <button type="button" className={forms.primaryButton} disabled={saving} onClick={() => void save()}>
          {saving ? content.saving : content.save}
        </button>
        <button type="button" className={shell.secondaryButton} onClick={onCancel} disabled={saving}>
          {content.cancel}
        </button>
      </div>
    </div>
  );
}

function scopeText(assignment: RoleAssignment, content: Content, locale: Locale) {
  const anchor = assignment.scope.organisation ?? assignment.scope.organisation_unit;
  const type = content.scopeTypes[assignment.scope.scope_type];
  return anchor ? `${type}: ${label(anchor, locale)}` : type;
}

function Assignments({ content, locale, data, onDone, onFailed }: SectionProps) {
  const [adding, setAdding] = useState(false);
  const [opened, setOpened] = useState<number | null>(null);
  const [query, setQuery] = useState("");
  const [showEnded, setShowEnded] = useState(false);
  // تكليف واحد لكل سطر كان يكرر الاسم؛ هنا سطر لكل شخص، وأدواره تنسدل عند الضغط.
  const term = query.trim().toLowerCase();
  const groups = new Map<number, RoleAssignment[]>();
  for (const row of data.assignments) {
    if (!showEnded && !row.is_active) continue;
    const text = `${row.person.name} ${row.person.username} ${row.role.name_ar} ${row.role.name_en} ${row.role.code}`.toLowerCase();
    if (term && !text.includes(term)) continue;
    groups.set(row.person.user_id, [...(groups.get(row.person.user_id) ?? []), row]);
  }
  const people = [...groups].sort((a, b) => (a[1][0].person.name || "").localeCompare(b[1][0].person.name || ""));

  return (
    <>
      <div className={rec.toolbar}>
        <span className={rec.count}>{people.length}</span>
        <span className={rec.spacer} />
        {!adding ? (
          <button type="button" className={forms.primaryButton} onClick={() => setAdding(true)}>
            <UserCheck size={17} aria-hidden />
            {content.addAssignment}
          </button>
        ) : null}
      </div>
      {adding ? (
        <div className={rec.formCard}>
          <h2 className={rec.formTitle}><UserCheck size={18} aria-hidden /> {content.addAssignment}</h2>
          <AssignmentForm content={content} locale={locale} data={data} onCancel={() => setAdding(false)} onDone={(text) => (setAdding(false), onDone(text))} />
        </div>
      ) : null}
      {data.assignments.length === 0 ? (
        <div className={rec.state}><UserCheck size={32} strokeWidth={1.4} aria-hidden /><p>{content.noAssignments}</p></div>
      ) : (
        <>
          <label className={styles.assignSearch}>
            <Search size={15} aria-hidden />
            <input type="search" value={query} onChange={(event) => setQuery(event.target.value)}
              placeholder={locale === "ar" ? "ابحث باسم الشخص أو الدور…" : "Search a person or role…"} />
          </label>
          <label className={styles.assignToggle}>
            <input type="checkbox" checked={showEnded} onChange={(event) => setShowEnded(event.target.checked)} />
            {locale === "ar" ? "إظهار المنتهية" : "Show ended"}
          </label>
          <ul className={styles.people}>
            {people.map(([userId, rows]) => {
              const person = rows[0].person.name || rows[0].person.username;
              const open = opened === userId;
              const live = rows.filter((row) => row.is_active).length;
              return (
                <li key={userId} className={styles.personRow} data-open={open || undefined}>
                  <button type="button" className={styles.personHead} aria-expanded={open} onClick={() => setOpened(open ? null : userId)}>
                    <span className={styles.personAvatar} aria-hidden>{person.trim().slice(0, 1).toUpperCase()}</span>
                    <span className={styles.personName}>
                      <strong>{person}</strong>
                      <span>@{rows[0].person.username}</span>
                    </span>
                    <span className={styles.personCount}>
                      {live} {locale === "ar" ? "دور فعّال" : "active"}
                    </span>
                    <ChevronDown size={18} className={styles.chevron} aria-hidden />
                  </button>
                  {open ? (
                    <ul className={styles.personRoles}>
                      {rows.map((assignment) => (
                        <li key={assignment.id} data-off={!assignment.is_active || undefined}>
                          <span className={styles.roleText}>
                            <strong><KeyRound size={13} aria-hidden /> {label(assignment.role, locale)}</strong>
                            <span>
                              {scopeText(assignment, content, locale)} ·{" "}
                              {content.period.replace("{from}", assignment.valid_from).replace("{until}", assignment.valid_until ?? content.noEnd)}
                              {assignment.revoke_reason ? ` · ${content.revokedFor.replace("{reason}", assignment.revoke_reason)}` : ""}
                            </span>
                          </span>
                          <span className={rec.status} data-off={!assignment.is_active || undefined}>
                            {assignment.is_active ? content.active : content.ended}
                          </span>
                          {assignment.is_active ? (
                            <button type="button" className={`${forms.linkButton} ${rec.danger}`} onClick={async () => {
                              const reason = window.prompt(content.revokeReason)?.trim();
                              if (!reason) return;
                              const result = await authorizationApi.revoke(assignment.id, reason);
                              if (result.ok) onDone(content.revoked);
                              else onFailed(result.error);
                            }}>
                              <UserMinus size={15} aria-hidden /> {content.revoke}
                            </button>
                          ) : <span />}
                        </li>
                      ))}
                    </ul>
                  ) : null}
                </li>
              );
            })}
            {people.length === 0 ? <li className={styles.noneRow}>{locale === "ar" ? "لا نتائج" : "No matches"}</li> : null}
          </ul>
        </>
      )}
    </>
  );
}

function AssignmentForm({ content, locale, data, onCancel, onDone }: { content: Content; locale: Locale; data: Data; onCancel: () => void; onDone: (text: string) => void }) {
  const [role, setRole] = useState("");
  const chosen = data.roles.find((row) => String(row.id) === role);
  const [search, setSearch] = useState("");
  const [found, setFound] = useState<ManagedUser[]>([]);
  const [person, setPerson] = useState<ManagedUser | null>(null);
  const [scopeType, setScopeType] = useState<ScopeType>("SELF");
  const [anchor, setAnchor] = useState("");
  const [validUntil, setValidUntil] = useState("");
  const [error, setError] = useState<ApiError | null>(null);
  const [saving, setSaving] = useState(false);
  const kind = anchorFor(scopeType);
  const anchors = kind === "organisation" ? data.anchors.organisations : kind === "unit" ? data.anchors.units : [];
  const { fields, general } = userFieldErrors(error);
  const messages = error && error.kind !== "validation" ? [userMessage(error, content)] : [...general, ...Object.values(fields)];
  const missing = [!role && content.role, !person && content.person, !!kind && !anchor && (kind === "organisation" ? content.organisation : content.unit)].filter(Boolean) as string[];

  useEffect(() => {
    if (person) return;
    let current = true;
    const timer = window.setTimeout(() => {
      void usersApi.page({ search: search.trim() || undefined, is_active: true }).then((result) => {
        if (!current) return;
        if (result.ok) setFound(result.data.results);
        else setError(result.error);
      });
    }, 250);
    return () => {
      current = false;
      window.clearTimeout(timer);
    };
  }, [search, person]);

  async function submit() {
    if (!person || !role) return;
    setSaving(true);
    setError(null);
    const result = await authorizationApi.assign(
      assignmentPayload({ role: Number(role), user: person.id, scopeType, anchor: anchor ? Number(anchor) : null, validUntil }),
    );
    setSaving(false);
    if (result.ok) onDone(content.assigned.replace("{name}", person.username));
    else setError(result.error);
  }

  return (
    <div className={forms.form}>
      <label className={forms.field}>
        <span>{content.role}</span>
        <select value={role} onChange={(event) => setRole(event.target.value)}>
          <option value="">{content.chooseRole}</option>
          {/* النماذج أولاً، كل قسم في مجموعته؛ بعدها بقية الأدوار. */}
          {data.sections.map((section) => {
            const templates = data.roles.filter((row) => row.is_active && row.is_template && row.section === section.section);
            return templates.length ? (
              <optgroup key={section.section} label={content.templateOf.replace("{section}", section.label)}>
                {templates.map((row) => <option key={row.id} value={row.id}>{label(row, locale)} ({row.code})</option>)}
              </optgroup>
            ) : null;
          })}
          <optgroup label={content.otherRoles}>
            {data.roles
              .filter((row) => row.is_active && !(row.is_template && data.sections.some((section) => section.section === row.section)))
              .map((row) => <option key={row.id} value={row.id}>{label(row, locale)} ({row.code})</option>)}
          </optgroup>
        </select>
        {chosen ? <small>{content.roleGrants.replace("{count}", String(chosen.permissions.length))}</small> : null}
      </label>

      <div className={forms.field}>
        <span>{content.person}</span>
        {person ? (
          <div className={forms.row}>
            <span className={forms.rowText}>
              <span className={forms.rowValue}>{person.display_name || person.username}</span>
              <span className={forms.rowMeta} dir="ltr">{person.username}</span>
            </span>
            <button type="button" className={forms.linkButton} onClick={() => setPerson(null)}>
              {content.changePerson}
            </button>
          </div>
        ) : (
          <>
            <input type="search" value={search} onChange={(event) => setSearch(event.target.value)} placeholder={content.findPerson} aria-label={content.findPerson} />
            {found.length ? (
              <ul className={forms.list} style={{ maxHeight: 260, overflowY: "auto", marginTop: 4 }}>
                {found.map((row) => (
                  <li key={row.id}>
                    <button type="button" className={forms.row} style={{ width: "100%", cursor: "pointer", font: "inherit" }} onClick={() => setPerson(row)}>
                      <span className={forms.rowText}>
                        <span className={forms.rowValue}>{row.display_name || row.username}</span>
                        <span className={forms.rowMeta} dir="ltr">{row.username}{row.employee_number ? ` · ${row.employee_number}` : ""}</span>
                      </span>
                    </button>
                  </li>
                ))}
              </ul>
            ) : (
              <small className={forms.hint}>{content.noMatches}</small>
            )}
          </>
        )}
      </div>

      <label className={forms.field}>
        <span>{content.scope}</span>
        <select
          value={scopeType}
          onChange={(event) => {
            setScopeType(event.target.value as ScopeType);
            setAnchor("");
          }}
        >
          {SCOPE_TYPES.map((type) => (
            <option key={type} value={type}>
              {content.scopeTypes[type]} — {content.scopeHelp[type]}
            </option>
          ))}
        </select>
        {chosen && selfScopeMisses(chosen.permissions, scopeType) ? <small className={forms.error} role="alert">{content.selfScopeWarning}</small> : null}
      </label>
      {kind ? (
        <label className={forms.field}>
          <span>{kind === "organisation" ? content.organisation : content.unit}</span>
          <select value={anchor} onChange={(event) => setAnchor(event.target.value)}>
            <option value="">—</option>
            {anchors.map((row) => (
              <option key={row.id} value={row.id}>
                {label(row, locale)} ({row.code})
              </option>
            ))}
          </select>
          {anchors.length === 0 ? <small className={forms.hint}>{content.noAnchors}</small> : null}
        </label>
      ) : null}
      <label className={forms.field}>
        <span>{content.validUntil}</span>
        <input type="date" value={validUntil} onChange={(event) => setValidUntil(event.target.value)} />
      </label>

      {messages.length ? (
        <p className={forms.error} role="alert">
          {messages.join(" ")}
        </p>
      ) : null}
      {missing.length ? <small className={forms.hint}>{content.missing.replace("{fields}", missing.join("، "))}</small> : null}
      <div className={forms.formActions}>
        <button type="button" className={forms.primaryButton} disabled={saving || missing.length > 0} onClick={() => void submit()}>
          {saving ? content.saving : content.assign}
        </button>
        <button type="button" className={shell.secondaryButton} onClick={onCancel} disabled={saving}>
          {content.cancel}
        </button>
      </div>
    </div>
  );
}
