"use client";

import { hasPermission } from "@/lib/permissions";
import Denied from "@/components/status/Denied";
import { useUrlChoice } from "@/lib/use-url-state";
import OrgChart, { type ChartEdit } from "./OrgChart";
import { BriefcaseBusiness, Building2, CalendarRange, ChevronDown, Ellipsis, Move, Network, Pencil, Plus, Power, UserPlus, Workflow, Save, X } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useRef, useState, type CSSProperties, type FormEvent } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import {
  currentMembers,
  defaultVersion,
  moveTargets,
  named,
  organisationApi,
  unitTree,
  type Assignment,
  type AssignmentType,
  type Membership,
  type Organisation,
  type Position,
  type PositionKind,
  type Unit,
  type UnitType,
  type Version,
} from "@/lib/organisation";
import { userFieldErrors, userMessage, usersApi, type ManagedUser } from "@/lib/users";
import forms from "./forms.module.css";
import { kit } from "@/components/admin/Kit";
import { PageBanner } from "../profile/DocumentsHome";
import shell from "../home.module.css";
import AppShell, { type ShellDictionary } from "../home/AppShell";
import rec from "../records.module.css";
import tree from "./organisation.module.css";

type Content = Dictionary["organisation"];
type Props = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "organisation"> };
type Notice = { tone: "success" | "error"; text: string } | null;

type Lookups = { organisations: Organisation[]; versions: Version[]; unitTypes: UnitType[]; kinds: PositionKind[] };
type Load = { status: "loading" } | { status: "denied" } | { status: "unavailable"; message: string } | ({ status: "ready" } & Lookups);
type Structure = { units: Unit[]; positions: Position[]; assignments: Assignment[] } | null;

export default function OrganisationView({ locale, dictionary }: Props) {
  const { organisation: content, home } = dictionary;

  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {({ user, permissions }) => (
        <div className={shell.systemPage}>
          <nav aria-label={content.breadcrumb}>
            <ol className={shell.breadcrumb}>
              <li>
                <Link href="/">{home.nav.home}</Link>
              </li>
              <li aria-current="page">{content.title}</li>
            </ol>
          </nav>
          <PageBanner title={content.title} subtitle={content.description} icon={Network} />
          <div className={kit.themed}>
            {user.is_superuser === true || hasPermission(permissions, "organisation.view_structure")
              ? <Manager content={content} locale={locale} superuser={user.is_superuser === true} />
              : <Denied text={content.denied} />}
          </div>
        </div>
      )}
    </AppShell>
  );
}


function Manager({ content, locale, superuser }: { content: Content; locale: Locale; superuser: boolean }) {
  const router = useRouter();
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [versionId, setVersionId] = useState<number | null>(null);
  const [structure, setStructure] = useState<Structure>(null);
  const [tab, setTab] = useUrlChoice("tab", ["structure", "chart", "assignments"] as const, "structure");
  const [notice, setNotice] = useState<Notice>(null);

  const failed = useCallback(
    (error: ApiError) => {
      if (error.kind === "unauthenticated") return router.replace("/login");
      setNotice({ tone: "error", text: userMessage(error, content) });
    },
    [router, content],
  );

  const loadLookups = useCallback(async () => {
    const results = await Promise.all([
      organisationApi.organisations(),
      organisationApi.versions(),
      organisationApi.unitTypes(),
      organisationApi.positionKinds(),
    ]);
    for (const result of results) {
      if (result.ok) continue;
      if (result.error.kind === "unauthenticated") return router.replace("/login");
      if (result.error.kind === "forbidden") return setLoad({ status: "denied" });
      return setLoad({ status: "unavailable", message: userMessage(result.error, content) });
    }
    const [organisations, versions, unitTypes, kinds] = results;
    if (organisations.ok && versions.ok && unitTypes.ok && kinds.ok) {
      setLoad({ status: "ready", organisations: organisations.data, versions: versions.data, unitTypes: unitTypes.data, kinds: kinds.data });
      setVersionId((current) => current ?? defaultVersion(versions.data)?.id ?? null);
    }
  }, [content, router]);

  const loadStructure = useCallback(async () => {
    if (versionId === null) return setStructure({ units: [], positions: [], assignments: [] });
    const [units, positions, assignments] = await Promise.all([
      organisationApi.units(versionId),
      organisationApi.positions(),
      organisationApi.assignments(),
    ]);
    for (const result of [units, positions, assignments]) if (!result.ok) return failed(result.error);
    if (units.ok && positions.ok && assignments.ok) setStructure({ units: units.data, positions: positions.data, assignments: assignments.data });
  }, [versionId, failed]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void loadLookups();
  }, [loadLookups]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void loadStructure();
  }, [loadStructure]);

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
        <button type="button" className={shell.secondaryButton} onClick={() => void loadLookups()}>
          {content.retry}
        </button>
      </div>
    );
  }

  const version = load.versions.find((row) => row.id === versionId) ?? null;
  const done = (text: string) => {
    setNotice({ tone: "success", text });
    void loadLookups();
    void loadStructure();
  };
  const props = { content, locale, superuser, onDone: done, onFailed: failed };

  return (
    <section className={shell.panel}>
      <div className={tree.versionBar}>
        <span className={rec.avatar} aria-hidden><CalendarRange size={19} strokeWidth={1.8} /></span>
        <label className={forms.field}>
          <span>{content.version}</span>
          <select value={versionId ?? ""} onChange={(event) => setVersionId(event.target.value ? Number(event.target.value) : null)}>
            {load.versions.length === 0 ? <option value="">{content.noVersions}</option> : null}
            {load.versions.map((row) => (
              <option key={row.id} value={row.id}>
                {named(row, locale)} · {row.effective_from}
                {row.is_active ? ` · ${content.activeVersion}` : row.effective_to ? ` · ${content.archived}` : ` · ${content.draft}`}
              </option>
            ))}
          </select>
        </label>
        {superuser && version && !version.is_active && !version.effective_to ? (
          <button
            type="button"
            className={forms.primaryButton}
            onClick={async () => {
              if (!window.confirm(content.confirmActivate.replace("{name}", named(version, locale)))) return;
              const result = await organisationApi.activateVersion(version.id);
              if (result.ok) done(content.versionActivated);
              else failed(result.error);
            }}
          >
            {content.activateVersion}
          </button>
        ) : null}
        {version ? (
          <span className={rec.status} data-off={!version.is_active || undefined}>
            {version.is_active ? content.activeVersion : version.effective_to ? content.archived : content.draft}
          </span>
        ) : null}
        {superuser ? <NewVersion {...props} organisations={load.organisations} onCreated={(id) => (setVersionId(id), done(content.versionCreated))} /> : null}
      </div>
      {version && !version.is_active ? <p className={tree.note}>{content.inactiveVersionNote}</p> : null}

      <div className={forms.tabs} role="tablist">
        {(["structure", "chart", "assignments"] as const).map((key) => (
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
            {(() => { const Icon = key === "structure" ? Network : key === "chart" ? Workflow : BriefcaseBusiness; return <Icon size={17} aria-hidden />; })()}
            {content.tabs[key]}
          </button>
        ))}
      </div>

      {notice ? (
        <p className={notice.tone === "success" ? forms.success : forms.error} role={notice.tone === "success" ? "status" : "alert"}>
          {notice.text}
        </p>
      ) : null}

      {structure === null ? (
        <div className={rec.list} role="status" aria-label={content.loading}>
          {[0, 1, 2].map((key) => <div key={key} className={rec.skeleton} />)}
        </div>
      ) : (
        <div key={tab} className={rec.enter}>
          {tab === "structure" ? (
            <Tree {...props} version={version} lookups={load} structure={structure} />
          ) : tab === "chart" ? (
            <ChartTab {...props} version={version} lookups={load} structure={structure} />
          ) : (
            <Assignments {...props} assignments={structure.assignments} />
          )}
        </div>
      )}
    </section>
  );
}

type SectionProps = { content: Content; locale: Locale; superuser: boolean; onDone: (text: string) => void; onFailed: (error: ApiError) => void };

function NewVersion({ content, organisations, onCreated, onFailed }: SectionProps & { organisations: Organisation[]; onCreated: (id: number) => void }) {
  const [open, setOpen] = useState(false);
  const [input, setInput] = useState({ organisation: organisations[0]?.id ?? 0, name_en: "", name_ar: "", effective_from: "" });
  if (!open) {
    return (
      <button type="button" className={shell.secondaryButton} onClick={() => setOpen(true)}>
        <Plus size={18} aria-hidden />
        {content.newVersion}
      </button>
    );
  }
  async function submit(event: FormEvent) {
    event.preventDefault();
    const result = await organisationApi.createVersion(input);
    if (result.ok) {
      setOpen(false);
      onCreated(result.data.id);
    } else onFailed(result.error);
  }
  return (
    <form className={`${forms.form} ${rec.formCard}`} onSubmit={submit}>
      <Head icon={CalendarRange} title={content.newVersion} onCancel={() => setOpen(false)} label={content.cancel} />
      <label className={forms.field}>
        <span>{content.organisationLabel}</span>
        <select value={input.organisation} onChange={(event) => setInput({ ...input, organisation: Number(event.target.value) })}>
          {organisations.map((row) => (
            <option key={row.id} value={row.id}>
              {row.name_en}
            </option>
          ))}
        </select>
      </label>
      <label className={forms.field}>
        <span>{content.fields.name_en}</span>
        <input value={input.name_en} onChange={(event) => setInput({ ...input, name_en: event.target.value })} dir="ltr" />
      </label>
      <label className={forms.field}>
        <span>{content.fields.name_ar}</span>
        <input value={input.name_ar} onChange={(event) => setInput({ ...input, name_ar: event.target.value })} />
      </label>
      <label className={forms.field}>
        <span>{content.effectiveFrom}</span>
        <input type="date" value={input.effective_from} onChange={(event) => setInput({ ...input, effective_from: event.target.value })} />
      </label>
      <div className={forms.formActions}>
        <button type="submit" className={forms.primaryButton} disabled={!input.name_en || !input.effective_from || !input.organisation}>
          {content.save}
        </button>
        <button type="button" className={shell.secondaryButton} onClick={() => setOpen(false)}>
          {content.cancel}
        </button>
      </div>
    </form>
  );
}

type Form = { kind: "unit"; parent: number | null } | { kind: "rename"; unit: Unit } | { kind: "move"; unit: Unit } | { kind: "position"; unit: Unit } | { kind: "assign"; position: Position } | null;

// --- تبويب المخطط: الإضافة من البطاقات نفسها بالنماذج ذاتها المستعملة في تبويب الهيكل ---
function ChartTab({ content, locale, superuser, onDone, onFailed, version, lookups, structure }: SectionProps & { version: Version | null; lookups: Lookups; structure: NonNullable<Structure> }) {
  const [form, setForm] = useState<{ kind: "unit"; parent: Unit | null } | { kind: "position"; unit: Unit } | null>(null);
  const formRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (form) formRef.current?.scrollIntoView({ behavior: "smooth", block: "nearest" });
  }, [form]);
  if (!version) return <div className={rec.state}><Network size={32} strokeWidth={1.4} aria-hidden /><p>{content.noVersions}</p></div>;
  const close = (text: string) => {
    setForm(null);
    onDone(text);
  };
  const edit: ChartEdit | undefined = superuser && !version.effective_to ? {
    labels: { addRoot: content.addRootUnit, addChild: content.addChild, addPosition: content.addPosition },
    onReorder: async (unit, index) => {
      const result = await organisationApi.reorderUnit(unit.id, index);
      if (result.ok) onDone(content.chart.reordered);
      else onFailed(result.error);
    },
    onAddRoot: () => setForm({ kind: "unit", parent: null }),
    onAddChild: (unit) => setForm({ kind: "unit", parent: unit }),
    onAddPosition: (unit) => setForm({ kind: "position", unit }),
  } : undefined;
  const target = form ? (form.kind === "unit" ? form.parent : form.unit) : null;
  const panel = form ? (
    <div ref={formRef} className={rec.formCard}>
      {form.kind === "unit" ? (
        <UnitForm key={`u${target?.id ?? 0}`} content={content} version={version} unitTypes={lookups.unitTypes} parent={form.parent} onCancel={() => setForm(null)} onDone={close} onFailed={onFailed} />
      ) : (
        <PositionForm key={`p${form.unit.id}`} content={content} locale={locale} unit={form.unit} kinds={lookups.kinds} onCancel={() => setForm(null)} onDone={close} onFailed={onFailed} />
      )}
    </div>
  ) : null;
  return <OrgChart content={content.chart} locale={locale} units={structure.units} positions={structure.positions} unitTypes={lookups.unitTypes} edit={edit} form={panel} />;
}

function Tree({ content, locale, superuser, onDone, onFailed, version, lookups, structure }: SectionProps & { version: Version | null; lookups: Lookups; structure: NonNullable<Structure> }) {
  const [form, setForm] = useState<Form>(null);
  const [folded, setFolded] = useState<Set<number>>(() => new Set());
  if (!version) return <div className={rec.state}><Network size={32} strokeWidth={1.4} aria-hidden /><p>{content.noVersions}</p></div>;
  const byId = new Map(structure.units.map((unit) => [unit.id, unit]));
  const children = new Map<number, number>();
  for (const unit of structure.units) if (unit.parent !== null) children.set(unit.parent, (children.get(unit.parent) ?? 0) + 1);
  const hidden = (unit: Unit) => {
    for (let parent = unit.parent; parent !== null; parent = byId.get(parent)?.parent ?? null) if (folded.has(parent)) return true;
    return false;
  };
  const toggle = (id: number) => setFolded((current) => {
    const next = new Set(current);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    return next;
  });
  const rows = unitTree(structure.units).filter(({ unit }) => !hidden(unit));
  const typeName = (id: number) => {
    const row = lookups.unitTypes.find((type) => type.id === id);
    return row ? named(row, locale) : "";
  };
  const close = (text: string) => {
    setForm(null);
    onDone(text);
  };
  const editable = !version.effective_to;

  return (
    <>
      <div className={rec.toolbar}>
        <span className={rec.count}>{structure.units.length}</span>
        <span className={rec.spacer} />
        {superuser && editable ? (
          <button type="button" className={forms.primaryButton} onClick={() => setForm({ kind: "unit", parent: null })}>
            <Building2 size={17} aria-hidden />
            {content.addRootUnit}
          </button>
        ) : null}
      </div>
      {form?.kind === "unit" && form.parent === null ? (
        <div className={rec.formCard}>
          <UnitForm content={content} version={version} unitTypes={lookups.unitTypes} parent={null} onCancel={() => setForm(null)} onDone={close} onFailed={onFailed} />
        </div>
      ) : null}
      {rows.length === 0 ? <div className={rec.state}><Network size={32} strokeWidth={1.4} aria-hidden /><p>{content.noUnits}</p></div> : null}
      <ul className={tree.tree}>
        {rows.map(({ unit, depth }, index) => {
          const positions = structure.positions.filter((position) => position.unit === unit.id);
          const count = children.get(unit.id) ?? 0;
          const Icon = depth === 0 ? Building2 : Network;
          return (
            <li
              key={unit.id}
              className={tree.unit}
              data-inactive={!unit.is_active || undefined}
              data-nested={depth > 0 || undefined}
              style={{ "--depth": depth, "--i": index } as CSSProperties}
            >
              <div className={tree.head}>
                {count ? (
                  <button type="button" className={tree.fold} aria-expanded={!folded.has(unit.id)} aria-label={named(unit, locale)} onClick={() => toggle(unit.id)}>
                    <ChevronDown size={16} aria-hidden />
                  </button>
                ) : <span className={tree.foldSpace} aria-hidden />}
                <span className={`${rec.avatar} ${tree.avatarSmall}`} data-tone={depth === 0 ? undefined : "soft"} aria-hidden><Icon size={17} strokeWidth={1.8} /></span>
                <div className={tree.title}>
                  <span className={tree.nameLine}>
                    <span className={rec.name}>{named(unit, locale)}</span>
                    <span className={tree.dot} data-off={!unit.is_active || undefined} title={unit.is_active ? content.active : content.inactive} />
                  </span>
                  <span className={tree.meta}>
                    {typeName(unit.unit_type)}
                    <span className={tree.code} dir="ltr">{unit.code}</span>
                    {count ? <span className={tree.metaItem}><Network size={12} aria-hidden /> {count}</span> : null}
                  </span>
                </div>
                {editable ? (
                  <RowMenu label={named(unit, locale)}>
                    {superuser ? (
                      <>
                        <button type="button" onClick={() => setForm({ kind: "unit", parent: unit.id })}><Plus size={15} aria-hidden /> {content.addChild}</button>
                        <button type="button" onClick={() => setForm({ kind: "position", unit })}><BriefcaseBusiness size={15} aria-hidden /> {content.addPosition}</button>
                        <button type="button" onClick={() => setForm({ kind: "rename", unit })}><Pencil size={15} aria-hidden /> {content.rename}</button>
                      </>
                    ) : null}
                    <button type="button" onClick={() => setForm({ kind: "move", unit })}><Move size={15} aria-hidden /> {content.move}</button>
                    {superuser ? (
                      <button
                        type="button"
                        data-danger={unit.is_active || undefined}
                        onClick={async () => {
                          if (unit.is_active && !window.confirm(content.confirmDeactivateUnit.replace("{name}", named(unit, locale)))) return;
                          const result = await organisationApi.setUnitActive(unit.id, !unit.is_active);
                          if (result.ok) onDone(unit.is_active ? content.unitDeactivated : content.unitReactivated);
                          else onFailed(result.error);
                        }}
                      >
                        <Power size={15} aria-hidden /> {unit.is_active ? content.deactivate : content.reactivate}
                      </button>
                    ) : null}
                  </RowMenu>
                ) : null}
              </div>
              {positions.length ? (
                <ul className={tree.positions}>
                  {positions.map((position) => (
                    <li key={position.id} className={tree.position} data-inactive={!position.is_active || undefined}>
                      <BriefcaseBusiness size={15} className={tree.positionIcon} aria-hidden />
                      <span className={tree.positionName}>{named(position, locale)}</span>
                      {position.holders.length ? (
                        position.holders.map((holder) => (
                          <span key={holder.assignment} className={tree.holder}>
                            <span className={tree.holderAvatar} aria-hidden>{holder.name.trim().slice(0, 1)}</span>
                            {holder.name}
                          </span>
                        ))
                      ) : (
                        <span className={tree.vacant}>{content.vacant}</span>
                      )}
                      {position.is_active ? null : <span className={forms.badgeInactive}>{content.inactive}</span>}
                      <span className={tree.positionActions}>
                        {position.is_active && unit.is_active ? (
                          <button type="button" className={tree.textButton} onClick={() => setForm({ kind: "assign", position })}>
                            <UserPlus size={14} aria-hidden />
                            {content.assign}
                          </button>
                        ) : null}
                        {superuser && editable ? (
                          <button
                            type="button"
                            className={tree.textButton}
                            data-danger={position.is_active || undefined}
                            title={position.is_active ? content.deactivate : content.reactivate}
                            aria-label={position.is_active ? content.deactivate : content.reactivate}
                            onClick={async () => {
                              const result = await organisationApi.setPositionActive(position.id, !position.is_active);
                              if (result.ok) onDone(position.is_active ? content.positionDeactivated : content.positionReactivated);
                              else onFailed(result.error);
                            }}
                          >
                            <Power size={14} aria-hidden />
                          </button>
                        ) : null}
                      </span>
                    </li>
                  ))}
                </ul>
              ) : null}
              {form?.kind === "unit" && form.parent === unit.id ? (
                <UnitForm content={content} version={version} unitTypes={lookups.unitTypes} parent={unit} onCancel={() => setForm(null)} onDone={close} onFailed={onFailed} />
              ) : null}
              {form?.kind === "rename" && form.unit.id === unit.id ? (
                <RenameForm content={content} unit={unit} onCancel={() => setForm(null)} onDone={close} onFailed={onFailed} />
              ) : null}
              {form?.kind === "move" && form.unit.id === unit.id ? (
                <MoveForm content={content} locale={locale} unit={unit} units={structure.units} onCancel={() => setForm(null)} onDone={close} onFailed={onFailed} />
              ) : null}
              {form?.kind === "position" && form.unit.id === unit.id ? (
                <PositionForm content={content} locale={locale} unit={unit} kinds={lookups.kinds} onCancel={() => setForm(null)} onDone={close} onFailed={onFailed} />
              ) : null}
              {form?.kind === "assign" && form.position.unit === unit.id ? (
                <AssignForm content={content} position={form.position} onCancel={() => setForm(null)} onDone={close} />
              ) : null}
            </li>
          );
        })}
      </ul>
    </>
  );
}

function RowMenu({ label, children }: { label: string; children: React.ReactNode }) {
  const [open, setOpen] = useState(false);
  const [up, setUp] = useState(false);
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const outside = (event: MouseEvent) => !ref.current?.contains(event.target as Node) && setOpen(false);
    const escape = (event: KeyboardEvent) => event.key === "Escape" && setOpen(false);
    document.addEventListener("mousedown", outside);
    document.addEventListener("keydown", escape);
    return () => {
      document.removeEventListener("mousedown", outside);
      document.removeEventListener("keydown", escape);
    };
  }, [open]);

  return (
    <div ref={ref} className={tree.menu}>
      <button type="button" className={tree.menuButton} aria-haspopup="menu" aria-expanded={open} aria-label={label} onClick={() => {
        const box = ref.current?.getBoundingClientRect();
        setUp(!!box && window.innerHeight - box.bottom < 260);
        setOpen((value) => !value);
      }}>
        <Ellipsis size={18} aria-hidden />
      </button>
      {open ? (
        <div className={tree.menuList} data-up={up || undefined} role="menu" onClick={() => setOpen(false)}>
          {children}
        </div>
      ) : null}
    </div>
  );
}

type FormProps = { content: Content; onCancel: () => void; onDone: (text: string) => void; onFailed: (error: ApiError) => void };

function Head({ icon: Icon, title, onCancel, label }: { icon: typeof Plus; title: string; onCancel: () => void; label: string }) {
  return (
    <header className={forms.head}>
      <span className={forms.headIcon} aria-hidden><Icon size={18} /></span>
      <strong>{title}</strong>
      <button type="button" className={forms.close} onClick={onCancel} aria-label={label}><X size={16} /></button>
    </header>
  );
}

function Buttons({ content, disabled, onCancel }: { content: Content; disabled?: boolean; onCancel: () => void }) {
  return (
    <div className={forms.formActions}>
      <button type="button" className={forms.linkButton} onClick={onCancel}>
        <X size={16} aria-hidden /> {content.cancel}
      </button>
      <button type="submit" className={forms.primaryButton} disabled={disabled}>
        <Save size={16} aria-hidden /> {content.save}
      </button>
    </div>
  );
}

export function UnitForm({ content, version, unitTypes, parent, onCancel, onDone, onFailed }: FormProps & { version: Version; unitTypes: UnitType[]; parent: Unit | null }) {
  const [input, setInput] = useState({ code: "", name_en: "", name_ar: "", unit_type: unitTypes.find((type) => type.is_active)?.id ?? 0 });
  async function submit(event: FormEvent) {
    event.preventDefault();
    const result = await organisationApi.createUnit({ ...input, structure_version: version.id, parent: parent?.id ?? null });
    if (result.ok) onDone(content.unitCreated);
    else onFailed(result.error);
  }
  return (
    <form className={forms.form} onSubmit={submit}>
      <Head icon={Building2} title={parent ? `${content.addChild} — ${parent.name_ar || parent.name_en}` : content.addRootUnit} onCancel={onCancel} label={content.cancel} />
      <label className={forms.field}>
        <span>{content.unitType}</span>
        <select value={input.unit_type} onChange={(event) => setInput({ ...input, unit_type: Number(event.target.value) })}>
          {unitTypes
            .filter((type) => type.is_active)
            .map((type) => (
              <option key={type.id} value={type.id}>
                {type.name_en}
              </option>
            ))}
        </select>
        {unitTypes.length === 0 ? <small className={forms.hint}>{content.noUnitTypes}</small> : null}
      </label>
      {(["code", "name_en", "name_ar"] as const).map((name) => (
        <label key={name} className={forms.field}>
          <span>{content.fields[name]}</span>
          <input value={input[name]} onChange={(event) => setInput({ ...input, [name]: event.target.value })} dir={name === "name_ar" ? undefined : "ltr"} />
        </label>
      ))}
      <Buttons content={content} disabled={!input.code || !input.name_en || !input.unit_type} onCancel={onCancel} />
    </form>
  );
}

export function RenameForm({ content, unit, onCancel, onDone, onFailed }: FormProps & { unit: Unit }) {
  const [input, setInput] = useState({ code: unit.code, name_en: unit.name_en, name_ar: unit.name_ar ?? "" });
  async function submit(event: FormEvent) {
    event.preventDefault();
    const result = await organisationApi.renameUnit(unit.id, input);
    if (result.ok) onDone(content.unitRenamed);
    else onFailed(result.error);
  }
  return (
    <form className={forms.form} onSubmit={submit}>
      <Head icon={Pencil} title={`${content.rename} — ${unit.name_ar || unit.name_en}`} onCancel={onCancel} label={content.cancel} />
      {(["code", "name_en", "name_ar"] as const).map((name) => (
        <label key={name} className={forms.field}>
          <span>{content.fields[name]}</span>
          <input value={input[name]} onChange={(event) => setInput({ ...input, [name]: event.target.value })} dir={name === "name_ar" ? undefined : "ltr"} />
        </label>
      ))}
      <Buttons content={content} disabled={!input.code || !input.name_en} onCancel={onCancel} />
    </form>
  );
}

export function MoveForm({ content, locale, unit, units, onCancel, onDone, onFailed }: FormProps & { locale: Locale; unit: Unit; units: Unit[] }) {
  const [parent, setParent] = useState(unit.parent === null ? "" : String(unit.parent));
  async function submit(event: FormEvent) {
    event.preventDefault();
    const result = await organisationApi.moveUnit(unit.id, parent ? Number(parent) : null);
    if (result.ok) onDone(content.unitMoved);
    else onFailed(result.error);
  }
  return (
    <form className={forms.form} onSubmit={submit}>
      <Head icon={Move} title={`${content.move} — ${unit.name_ar || unit.name_en}`} onCancel={onCancel} label={content.cancel} />
      <label className={forms.field}>
        <span>{content.newParent}</span>
        <select value={parent} onChange={(event) => setParent(event.target.value)}>
          <option value="">{content.topLevel}</option>
          {moveTargets(units, unit.id).map((row) => (
            <option key={row.id} value={row.id}>
              {named(row, locale)} ({row.code})
            </option>
          ))}
        </select>
      </label>
      <Buttons content={content} onCancel={onCancel} />
    </form>
  );
}

export function PositionForm({ content, locale, unit, kinds, onCancel, onDone, onFailed }: FormProps & { locale: Locale; unit: Unit; kinds: PositionKind[] }) {
  const [input, setInput] = useState({ code: "", name_en: "", name_ar: "", kind: "" });
  async function submit(event: FormEvent) {
    event.preventDefault();
    const result = await organisationApi.createPosition({ ...input, unit: unit.id, kind: input.kind ? Number(input.kind) : null });
    if (result.ok) onDone(content.positionCreated);
    else onFailed(result.error);
  }
  return (
    <form className={forms.form} onSubmit={submit}>
      <Head icon={BriefcaseBusiness} title={`${content.addPosition} — ${unit.name_ar || unit.name_en}`} onCancel={onCancel} label={content.cancel} />
      <label className={forms.field}>
        <span>{content.positionKind}</span>
        <select value={input.kind} onChange={(event) => setInput({ ...input, kind: event.target.value })}>
          <option value="">—</option>
          {kinds.map((kind) => (
            <option key={kind.id} value={kind.id}>
              {named(kind, locale)}
            </option>
          ))}
        </select>
      </label>
      {(["code", "name_en", "name_ar"] as const).map((name) => (
        <label key={name} className={forms.field}>
          <span>{content.fields[name]}</span>
          <input value={input[name]} onChange={(event) => setInput({ ...input, [name]: event.target.value })} dir={name === "name_ar" ? undefined : "ltr"} />
        </label>
      ))}
      <Buttons content={content} disabled={!input.code || !input.name_en} onCancel={onCancel} />
    </form>
  );
}

export function AssignForm({ content, position, onCancel, onDone }: { content: Content; position: Position; onCancel: () => void; onDone: (text: string) => void }) {
  // الأصالة لأعضاء وحدة المنصب فقط (يفرضه الخادم أيضاً)؛ البحث في كل الحسابات للوكالة من خارج الوحدة، بسبب ورقم أمر إلزاميين.
  const [members, setMembers] = useState<Membership["person"][] | null>(null);
  const [outside, setOutside] = useState(false);
  const [search, setSearch] = useState("");
  const [found, setFound] = useState<ManagedUser[]>([]);
  const [person, setPerson] = useState("");
  const [input, setInput] = useState({ start_date: "", end_date: "", assignment_type: "REGULAR" as AssignmentType });
  const [waiver, setWaiver] = useState({ reason: "", reference: "" });
  const [error, setError] = useState<ApiError | null>(null);
  const { fields, general } = userFieldErrors(error);
  const messages = error && error.kind !== "validation" ? [userMessage(error, content)] : [...general, ...Object.values(fields)];
  const acting = input.assignment_type === "ACTING";
  const external = acting && outside;
  const waiverMissing = external && (!waiver.reason.trim() || !waiver.reference.trim());

  useEffect(() => {
    if (position.unit === null) return;
    void organisationApi.memberships({ unit: position.unit, is_active: true }).then((result) => {
      setMembers(result.ok ? currentMembers(result.data, new Date().toISOString().slice(0, 10)) : []);
    });
  }, [position.unit]);

  async function find(event: FormEvent) {
    event.preventDefault();
    setError(null);
    const result = await usersApi.page({ search: search.trim() || undefined });
    if (result.ok) setFound(result.data.results);
    else setError(result.error);
  }
  async function submit() {
    setError(null);
    const result = await organisationApi.assign({
      ...input, end_date: input.end_date || null, user: Number(person), position: position.id,
      ...(external ? { waiver_reason: waiver.reason.trim(), waiver_reference: waiver.reference.trim() } : {}),
    });
    if (result.ok) onDone(content.assigned);
    else setError(result.error);
  }
  function setType(type: AssignmentType) {
    setInput({ ...input, assignment_type: type });
    if (type === "REGULAR" && outside) {
      setOutside(false);
      setPerson("");
    }
  }

  return (
    <div className={forms.form}>
      <Head icon={UserPlus} title={content.assignTo.replace("{position}", position.name_ar || position.name_en)} onCancel={onCancel} label={content.cancel} />
      <label className={forms.field}>
        <span>{content.assignmentType}</span>
        <select value={input.assignment_type} onChange={(event) => setType(event.target.value as AssignmentType)}>
          <option value="REGULAR">{content.types.REGULAR}</option>
          <option value="ACTING">{content.types.ACTING}</option>
        </select>
      </label>
      {!outside ? (
        <label className={forms.field}>
          <span>{content.membership.unitMembers}</span>
          <select value={person} onChange={(event) => setPerson(event.target.value)} disabled={members === null}>
            <option value="">{members === null ? content.loading : members.length ? "—" : content.membership.noMembers}</option>
            {(members ?? []).map((row) => (
              <option key={row.user_id} value={row.user_id}>{row.name || row.username} ({row.username})</option>
            ))}
          </select>
          <small className={forms.hint}>{content.membership.regularHint}</small>
        </label>
      ) : null}
      {acting ? (
        <label className={forms.field}>
          <span>
            <input type="checkbox" checked={outside} onChange={(event) => { setOutside(event.target.checked); setPerson(""); }} />{" "}
            {content.membership.outside}
          </span>
        </label>
      ) : null}
      {external ? (
        <>
          <form className={forms.formActions} onSubmit={find} role="search">
            <label className={forms.field}>
              <span>{content.person}</span>
              <input value={search} onChange={(event) => setSearch(event.target.value)} placeholder={content.findPerson} />
            </label>
            <button type="submit" className={shell.secondaryButton}>
              {content.find}
            </button>
          </form>
          {found.length ? (
            <label className={forms.field}>
              <span>{content.choosePerson}</span>
              <select value={person} onChange={(event) => setPerson(event.target.value)}>
                <option value="">—</option>
                {found.map((row) => (
                  <option key={row.id} value={row.id}>
                    {row.display_name || row.username} ({row.username})
                  </option>
                ))}
              </select>
            </label>
          ) : null}
          <label className={forms.field}>
            <span>{content.membership.waiverReason} *</span>
            <textarea rows={2} value={waiver.reason} onChange={(event) => setWaiver({ ...waiver, reason: event.target.value })} />
          </label>
          <label className={forms.field}>
            <span>{content.membership.waiverReference} *</span>
            <input value={waiver.reference} onChange={(event) => setWaiver({ ...waiver, reference: event.target.value })} />
          </label>
          {waiverMissing ? <small className={forms.hint}>{content.membership.waiverRequired}</small> : null}
        </>
      ) : null}
      <label className={forms.field}>
        <span>{content.startDate}</span>
        <input type="date" value={input.start_date} onChange={(event) => setInput({ ...input, start_date: event.target.value })} />
      </label>
      <label className={forms.field}>
        <span>{content.endDate}</span>
        <input type="date" value={input.end_date} onChange={(event) => setInput({ ...input, end_date: event.target.value })} />
      </label>
      {messages.length ? (
        <p className={forms.error} role="alert">
          {messages.join(" ")}
        </p>
      ) : null}
      <div className={forms.formActions}>
        <button type="button" className={forms.primaryButton} disabled={!person || !input.start_date || waiverMissing} onClick={() => void submit()}>
          {content.assign}
        </button>
        <button type="button" className={shell.secondaryButton} onClick={onCancel}>
          {content.cancel}
        </button>
      </div>
    </div>
  );
}

export function Assignments({ content, locale, superuser, onDone, onFailed, assignments }: SectionProps & { assignments: Assignment[] }) {
  if (assignments.length === 0) return <p className={forms.empty}>{content.noAssignments}</p>;
  return (
    <ul className={forms.list}>
      {assignments.map((row) => (
        <li key={row.id} className={forms.row} data-inactive={!row.is_active || undefined}>
          <div className={forms.rowText}>
            <span className={forms.rowValue}>
              {row.person.name || row.person.username} ← {named(row.position, locale)}
            </span>
            <span className={forms.rowType}>
              {named(row.organisation_unit, locale)} · {content.types[row.assignment_type]}
            </span>
            <span className={forms.rowMeta}>
              {content.period.replace("{from}", row.start_date).replace("{until}", row.end_date ?? content.noEnd)}
              {row.cancellation_reason ? ` · ${content.cancelledFor.replace("{reason}", row.cancellation_reason)}` : ""}
            </span>
          </div>
          <span className={row.is_active ? forms.badgeActive : forms.badgeInactive}>{row.is_active ? content.active : content.cancelled}</span>
          {superuser && row.is_active ? (
            <div className={forms.rowActions}>
              <button
                type="button"
                className={forms.linkButton}
                onClick={async () => {
                  const date = window.prompt(content.endPrompt, new Date().toISOString().slice(0, 10));
                  if (date === null) return;
                  const result = await organisationApi.endAssignment(row.id, date.trim() || null);
                  if (result.ok) onDone(content.ended);
                  else onFailed(result.error);
                }}
              >
                {content.end}
              </button>
              <button
                type="button"
                className={forms.linkButton}
                onClick={async () => {
                  const reason = window.prompt(content.cancelPrompt)?.trim();
                  if (!reason) return;
                  const result = await organisationApi.cancelAssignment(row.id, reason);
                  if (result.ok) onDone(content.cancelledDone);
                  else onFailed(result.error);
                }}
              >
                {content.cancelAssignment}
              </button>
            </div>
          ) : null}
        </li>
      ))}
    </ul>
  );
}
