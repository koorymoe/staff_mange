"use client";

import {
  ArrowRight, BriefcaseBusiness, Building2, CalendarDays, Crown, FileText, History, Mail, Move, Network, Pencil, Plus, Power, Settings2, Trash2, UserPlus, UserRound, Users,
} from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import {
  named,
  organisationApi,
  type Assignment,
  type Membership,
  type MembershipType,
  type Position,
  type PositionKind,
  type Unit,
  type UnitType,
  type Version,
} from "@/lib/organisation";
import { hasPermission, type Permissions } from "@/lib/permissions";
import { userMessage } from "@/lib/users";
import { archiveApi, type LetterRow } from "@/lib/archive";
import forms from "../../../contact-methods/contact-methods.module.css";
import shell from "../../../home.module.css";
import AppShell, { type ShellDictionary } from "../../../home/AppShell";
import rec from "../../../records.module.css";
import { AssignForm, Assignments, MoveForm, PositionForm, RenameForm, UnitForm } from "../../OrganisationView";
import Members, { inForce } from "./Members";
import styles from "./unit.module.css";

type Content = Dictionary["organisation"];
type Props = { id: number; locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "organisation"> };
type Data = {
  units: Unit[]; positions: Position[]; history: Assignment[]; types: UnitType[]; kinds: PositionKind[]; versions: Version[];
  members: Membership[]; everyone: Membership[]; memberTypes: MembershipType[]; letters: { count: number; rows: LetterRow[] } | null;
};
type Form =
  | { kind: "rename" } | { kind: "move" } | { kind: "child" } | { kind: "position" }
  | { kind: "assign"; position: Position } | { kind: "renamePosition"; position: Position } | null;

const today = () => new Date().toISOString().slice(0, 10);

// تكليف قائم اليوم: غير ملغى، بدأ، ولم ينته.
function current(row: Assignment) {
  const now = today();
  return row.is_active && row.start_date <= now && (row.end_date === null || row.end_date >= now);
}

export default function UnitView({ id, locale, dictionary }: Props) {
  const { organisation: content, home } = dictionary;
  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {({ user, permissions }) => (
        <div className={shell.systemPage}>
          <UnitPage id={id} content={content} home={home.nav.home} locale={locale} superuser={user.is_superuser === true}
            permissions={permissions} />
        </div>
      )}
    </AppShell>
  );
}

function UnitPage({ id, content, home, locale, superuser, permissions }: {
  id: number; content: Content; home: string; locale: Locale; superuser: boolean; permissions: Permissions;
}) {
  const page = content.unitPage;
  const router = useRouter();
  const [data, setData] = useState<Data | null>(null);
  const [problem, setProblem] = useState<string | null>(null);
  const [notice, setNotice] = useState<{ tone: "success" | "error"; text: string } | null>(null);
  const [form, setForm] = useState<Form>(null);
  const [below, setBelow] = useState(false);

  const failed = useCallback((error: ApiError) => {
    if (error.kind === "unauthenticated") return router.replace("/login");
    setNotice({ tone: "error", text: userMessage(error, content) });
  }, [router, content]);

  const load = useCallback(async () => {
    const results = await Promise.all([
      organisationApi.allUnits(), organisationApi.positions(), organisationApi.assignments({ unit: id }),
      organisationApi.unitTypes(), organisationApi.positionKinds(), organisationApi.versions(),
      organisationApi.memberships({ unit: id }), organisationApi.memberships({ is_active: true }), organisationApi.membershipTypes(),
    ]);
    // الكتب من تطبيق الأرشيف المستقل، بلا نسخ: ما يحق للحساب رؤيته فقط، وإن لم يحق له شيء يختفي القسم.
    const letters = await archiveApi.letters({ owning_unit: id, ordering: "-letter_date" });
    for (const result of results) {
      if (result.ok) continue;
      if (result.error.kind === "unauthenticated") return router.replace("/login");
      return setProblem(userMessage(result.error, content));
    }
    const [units, positions, history, types, kinds, versions, members, everyone, memberTypes] = results;
    if (units.ok && positions.ok && history.ok && types.ok && kinds.ok && versions.ok && members.ok && everyone.ok && memberTypes.ok) {
      setData({
        units: units.data, positions: positions.data, history: history.data, types: types.data, kinds: kinds.data, versions: versions.data,
        members: members.data as Membership[], everyone: everyone.data as Membership[], memberTypes: memberTypes.data as MembershipType[],
        letters: letters.ok ? { count: letters.data.count, rows: letters.data.results.slice(0, 5) } : null,
      });
    }
  }, [id, content, router]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void load();
  }, [load]);

  const done = (text: string) => {
    setForm(null);
    setNotice({ tone: "success", text });
    void load();
  };

  const view = useMemo(() => {
    if (!data) return null;
    const unit = data.units.find((row) => row.id === id);
    if (!unit) return null;
    const byId = new Map(data.units.map((row) => [row.id, row]));
    const path: Unit[] = [];
    for (let row: Unit | undefined = unit; row; row = row.parent !== null ? byId.get(row.parent) : undefined) {
      if (path.includes(row)) break;
      path.unshift(row);
    }
    const kids = (parent: number) => data.units.filter((row) => row.parent === parent)
      .sort((a, b) => a.sort_order - b.sort_order || a.id - b.id);
    const descendants = (parent: number): Unit[] => kids(parent).flatMap((row) => [row, ...descendants(row.id)]);
    const ranked = (rows: Position[]) => [...rows].sort((a, b) =>
      Number(b.is_leadership) - Number(a.is_leadership) || a.authority_rank - b.authority_rank || a.sort_order - b.sort_order);
    const positionsOf = (unitId: number) => ranked(data.positions.filter((row) => row.unit === unitId));
    return {
      unit, path, byId, kids, descendants, positionsOf,
      version: data.versions.find((row) => row.id === unit.structure_version) ?? null,
      type: data.types.find((row) => row.id === unit.unit_type),
      positions: positionsOf(unit.id),
    };
  }, [data, id]);

  if (problem) {
    return (
      <div className={shell.panel} role="alert">
        <p className={forms.error}>{problem}</p>
        <button type="button" className={shell.secondaryButton} onClick={() => { setProblem(null); void load(); }}>{content.retry}</button>
      </div>
    );
  }
  if (!data) {
    return <div className={`${shell.panel} ${rec.list}`} role="status" aria-label={content.loading}>{[0, 1, 2].map((key) => <div key={key} className={rec.skeleton} />)}</div>;
  }
  if (!view) {
    return (
      <div className={shell.panel} role="alert">
        <p className={forms.error}>{page.notFound}</p>
        <Link href="/organisation?tab=chart" className={shell.secondaryButton}>{page.back}</Link>
      </div>
    );
  }

  const { unit, path, kids, descendants, positionsOf, version, type, positions } = view;
  const editable = superuser && !!version && !version.effective_to;
  // التفويض للعرض فقط: من يحمل الرمز يرى الأزرار، والخادم يقرر بالنطاق إن كانت هذه الوحدة داخله.
  const open = !!version && !version.effective_to;
  const canMembers = open && (superuser || hasPermission(permissions, "organisation.manage_unitmembership"));
  const canSettings = open && (superuser || hasPermission(permissions, "organisation.change_unit_settings"));
  const children = kids(unit.id);
  const history = data.history;
  const currentRows = history.filter(current);
  const seatOf = (position: Position) => currentRows.filter((row) => row.position.id === position.id);
  const leader = positions[0];
  // تنبيهات فقط: الإعدادات لا تمنع الحفظ أبداً.
  const headMissing = unit.requires_head && !(leader && leader.is_active && leader.holders.length);
  const emailMissing = unit.requires_official_email && !unit.official_email;
  const holdersNow = positions.reduce((sum, position) => sum + position.holders.length, 0);
  const vacant = positions.filter((position) => position.is_active && !position.holders.length).length;

  const period = (from: string) => {
    const start = new Date(from), now = new Date();
    let months = (now.getFullYear() - start.getFullYear()) * 12 + now.getMonth() - start.getMonth();
    if (now.getDate() < start.getDate()) months -= 1;
    if (months < 1) return page.days.replace("{n}", String(Math.max(0, Math.round((now.getTime() - start.getTime()) / 86400000))));
    const years = Math.floor(months / 12), rest = months % 12;
    return [years ? page.years.replace("{n}", String(years)) : "", rest ? page.months.replace("{n}", String(rest)) : ""].filter(Boolean).join(page.and);
  };
  const before = (row: Assignment) => history.filter((other) => other.id !== row.id && other.position.id === row.position.id && other.start_date < row.start_date && other.is_active);
  const holderCard = (row: Assignment) => {
    const earlier = before(row);
    const sameAgain = earlier.filter((other) => other.person.user_id === row.person.user_id).length;
    const previous = [...earlier].sort((a, b) => b.start_date.localeCompare(a.start_date)).find((other) => other.person.user_id !== row.person.user_id);
    return (
      <div key={row.id} className={styles.holder}>
        <span className={styles.avatar} aria-hidden>{(row.person.name || row.person.username).slice(0, 1)}</span>
        <div>
          <strong>{row.person.name || row.person.username}</strong>
          {(() => {
            // التكليف بالمنصب لا يغيّر الانتماء: إن كان انتماؤه الأساسي في وحدة أخرى يُذكر ذلك.
            const home = data.everyone.find((membership) => inForce(membership) && membership.membership_type.is_primary
              && membership.person.user_id === row.person.user_id);
            return home && home.organisation_unit.id !== unit.id ? (
              <Link className={styles.homeTag} href={`/organisation/units/${home.organisation_unit.id}`}>
                {page.members.primaryElsewhere.replace("{unit}", named(home.organisation_unit, locale))}
              </Link>
            ) : null;
          })()}
          <span className={styles.tags}>
            <span data-type={row.assignment_type}>{content.types[row.assignment_type]}</span>
            <span><CalendarDays size={12} aria-hidden /> {page.since.replace("{date}", row.start_date)}</span>
            <span>{row.end_date ? page.until.replace("{date}", row.end_date) : page.openEnded}</span>
          </span>
          <small>{page.tenure.replace("{period}", period(row.start_date))} · {sameAgain ? page.repeated.replace("{n}", String(sameAgain)) : page.firstTime}</small>
          <small>
            {previous
              ? page.previous.replace("{name}", previous.person.name || previous.person.username).replace("{from}", previous.start_date).replace("{until}", previous.end_date ?? "…")
              : page.noPrevious}
          </small>
        </div>
      </div>
    );
  };

  const staffUnits = below ? [unit, ...descendants(unit.id)] : [unit];
  const staff = staffUnits.flatMap((row) => positionsOf(row.id).flatMap((position) =>
    position.holders.map((holder) => ({ holder, position, unit: row }))));

  const remove = async () => {
    if (!window.confirm(page.confirmDelete.replace("{name}", named(unit, locale)))) return;
    const result = await organisationApi.deleteUnit(unit.id);
    if (!result.ok) return failed(result.error);
    router.push(unit.parent !== null ? `/organisation/units/${unit.parent}` : "/organisation?tab=chart");
  };

  return (
    <>
      <nav aria-label={content.breadcrumb}>
        <ol className={shell.breadcrumb}>
          <li><Link href="/">{home}</Link></li>
          <li><Link href="/organisation?tab=chart">{content.title}</Link></li>
          {path.slice(0, -1).map((row) => <li key={row.id}><Link href={`/organisation/units/${row.id}`}>{named(row, locale)}</Link></li>)}
          <li aria-current="page">{named(unit, locale)}</li>
        </ol>
      </nav>

      <header className={styles.hero} data-inactive={!unit.is_active || undefined}>
        <span className={styles.heroIcon} aria-hidden>{unit.parent === null ? <Building2 size={26} /> : <Network size={26} />}</span>
        <div className={styles.heroText}>
          <span className={styles.kicker}>{type ? named(type, locale) : ""}</span>
          <h1>{named(unit, locale)}</h1>
          <span className={styles.meta}>
            <span dir="ltr">{unit.code}</span>
            {version ? <span>{page.version}: {named(version, locale)}</span> : null}
            <span className={styles.state} data-off={!unit.is_active || undefined}>{unit.is_active ? content.active : content.inactive}</span>
          </span>
        </div>
        <Link href="/organisation?tab=chart" className={styles.backLink}><ArrowRight size={15} aria-hidden /> {page.back}</Link>
      </header>

      {version?.effective_to ? <p className={styles.note}>{page.archivedNote}</p> : version && !version.is_active ? <p className={styles.note}>{page.inactiveVersionNote}</p> : null}
      {notice ? <p className={notice.tone === "success" ? forms.success : forms.error} role={notice.tone === "success" ? "status" : "alert"}>{notice.text}</p> : null}

      {headMissing || emailMissing ? (
        <ul className={styles.warnings} role="status">
          {headMissing ? <li>{page.settings.headMissing}</li> : null}
          {emailMissing ? <li>{page.settings.emailMissing}</li> : null}
        </ul>
      ) : null}

      <dl className={styles.facts}>
        <div><dt>{page.facts.children}</dt><dd>{children.length}</dd></div>
        <div><dt>{page.facts.below}</dt><dd>{descendants(unit.id).length}</dd></div>
        <div><dt>{page.facts.positions}</dt><dd>{positions.length}</dd></div>
        <div><dt>{page.facts.holders}</dt><dd>{holdersNow}</dd></div>
        <div data-alert={vacant > 0 || undefined}><dt>{page.facts.vacant}</dt><dd>{vacant}</dd></div>
      </dl>

      {editable ? (
        <section className={styles.toolbar} aria-label={page.actions}>
          <button type="button" onClick={() => setForm({ kind: "rename" })}><Pencil size={15} aria-hidden /> {content.rename}</button>
          <button type="button" onClick={() => setForm({ kind: "move" })}><Move size={15} aria-hidden /> {content.move}</button>
          <button type="button" onClick={() => setForm({ kind: "child" })}><Plus size={15} aria-hidden /> {content.addChild}</button>
          <button type="button" onClick={() => setForm({ kind: "position" })}><BriefcaseBusiness size={15} aria-hidden /> {content.addPosition}</button>
          <button type="button" onClick={async () => {
            if (unit.is_active && !window.confirm(content.confirmDeactivateUnit.replace("{name}", named(unit, locale)))) return;
            const result = await organisationApi.setUnitActive(unit.id, !unit.is_active);
            if (result.ok) done(unit.is_active ? content.unitDeactivated : content.unitReactivated);
            else failed(result.error);
          }}><Power size={15} aria-hidden /> {unit.is_active ? content.deactivate : content.reactivate}</button>
          <button type="button" className={styles.danger} onClick={() => void remove()}><Trash2 size={15} aria-hidden /> {page.delete}</button>
        </section>
      ) : null}

      {form && version ? (
        <div className={rec.formCard}>
          {form.kind === "rename" ? <RenameForm content={content} unit={unit} onCancel={() => setForm(null)} onDone={done} onFailed={failed} /> : null}
          {form.kind === "move" ? <MoveForm content={content} locale={locale} unit={unit} units={data.units.filter((row) => row.structure_version === unit.structure_version)} onCancel={() => setForm(null)} onDone={done} onFailed={failed} /> : null}
          {form.kind === "child" ? <UnitForm content={content} version={version} unitTypes={data.types} parent={unit} onCancel={() => setForm(null)} onDone={done} onFailed={failed} /> : null}
          {form.kind === "position" ? <PositionForm content={content} locale={locale} unit={unit} kinds={data.kinds} onCancel={() => setForm(null)} onDone={done} onFailed={failed} /> : null}
          {form.kind === "assign" ? <AssignForm content={content} position={form.position} onCancel={() => setForm(null)} onDone={done} /> : null}
          {form.kind === "renamePosition" ? <PositionRename content={content} position={form.position} onCancel={() => setForm(null)} onDone={done} onFailed={failed} /> : null}
        </div>
      ) : null}

      <div className={styles.grid}>
        <section className={`${styles.card} ${styles.lead}`}>
          <h2><Crown size={18} aria-hidden /> {page.leadership}</h2>
          {!leader ? <p className={styles.muted}>{page.noLeaderPosition}</p> : (
            <>
              <p className={styles.seat}>{named(leader, locale)}</p>
              {seatOf(leader).length ? seatOf(leader).map(holderCard) : (
                <div className={styles.vacant}>
                  <span>{page.leaderVacant}</span>
                  {editable && leader.is_active ? <button type="button" onClick={() => setForm({ kind: "assign", position: leader })}><UserPlus size={15} aria-hidden /> {content.assign}</button> : null}
                </div>
              )}
            </>
          )}
        </section>

        <section className={styles.card}>
          <header className={styles.cardHead}>
            <h2><Users size={18} aria-hidden /> {page.staff}</h2>
            <label className={styles.toggle}><input type="checkbox" checked={below} onChange={(event) => setBelow(event.target.checked)} /> {page.includeBelow}</label>
          </header>
          <p className={styles.muted}>{page.staffHint}</p>
          {staff.length ? (
            <ul className={styles.people}>
              {staff.map(({ holder, position, unit: row }) => (
                <li key={`${holder.assignment}`}>
                  <span className={styles.avatar} aria-hidden>{holder.name.slice(0, 1)}</span>
                  <span>
                    <strong>{holder.name}</strong>
                    <small>{named(position, locale)}{row.id !== unit.id ? ` · ${named(row, locale)}` : ""} · {content.types[holder.type as keyof typeof content.types] ?? holder.type}</small>
                  </span>
                </li>
              ))}
            </ul>
          ) : <p className={styles.muted}>{page.noStaff}</p>}
          <p className={styles.footnote}>{page.staffNote}</p>
        </section>
      </div>

      <Members content={content} locale={locale} unit={unit} rows={data.members} types={data.memberTypes} editable={canMembers}
        onDone={done} onFailed={failed} />

      <UnitSettings key={`${unit.id}-${unit.requires_head}-${unit.requires_official_email}-${unit.official_email}`} content={content} unit={unit} editable={canSettings} onDone={done} onFailed={failed} />

      <section className={styles.card}>
        <h2><BriefcaseBusiness size={18} aria-hidden /> {page.positions}</h2>
        {positions.length ? (
          <ul className={styles.positions}>
            {positions.map((position) => (
              <li key={position.id} data-inactive={!position.is_active || undefined}>
                <div className={styles.positionHead}>
                  <strong>{named(position, locale)}</strong>
                  {position.is_leadership ? <span className={styles.badge}>{page.leadershipBadge}</span> : null}
                  {position.allows_multiple_holders ? <span className={styles.badgeSoft}>{page.multiple}</span> : null}
                  {!position.is_active ? <span className={styles.badgeSoft}>{content.inactive}</span> : null}
                  {editable ? (
                    <span className={styles.rowActions}>
                      {position.is_active && (position.allows_multiple_holders || !position.holders.length)
                        ? <button type="button" onClick={() => setForm({ kind: "assign", position })}><UserPlus size={14} aria-hidden /> {content.assign}</button> : null}
                      <button type="button" onClick={() => setForm({ kind: "renamePosition", position })}><Pencil size={14} aria-hidden /> {content.rename}</button>
                      <button type="button" onClick={async () => {
                        const result = await organisationApi.setPositionActive(position.id, !position.is_active);
                        if (result.ok) done(position.is_active ? content.positionDeactivated : content.positionReactivated);
                        else failed(result.error);
                      }}><Power size={14} aria-hidden /> {position.is_active ? content.deactivate : content.reactivate}</button>
                      <button type="button" className={styles.danger} onClick={async () => {
                        if (!window.confirm(page.confirmDeletePosition.replace("{name}", named(position, locale)))) return;
                        const result = await organisationApi.deletePosition(position.id);
                        if (result.ok) done(page.positionDeleted);
                        else failed(result.error);
                      }}><Trash2 size={14} aria-hidden /> {page.delete}</button>
                    </span>
                  ) : null}
                </div>
                {seatOf(position).length ? <div className={styles.holders}>{seatOf(position).map(holderCard)}</div> : <p className={styles.vacantLine}>{content.vacant}</p>}
              </li>
            ))}
          </ul>
        ) : <p className={styles.muted}>{page.noPositions}</p>}
      </section>

      <section className={styles.card}>
        <h2><Network size={18} aria-hidden /> {page.children}</h2>
        {children.length ? (
          <ul className={styles.children}>
            {children.map((child) => {
              const top = positionsOf(child.id)[0];
              return (
                <li key={child.id} data-inactive={!child.is_active || undefined}>
                  <Link href={`/organisation/units/${child.id}`}>
                    <strong>{named(child, locale)}</strong>
                    <small>{named(data.types.find((row) => row.id === child.unit_type) ?? { name_en: "" }, locale)}</small>
                    <span className={styles.childLead}>
                      <UserRound size={13} aria-hidden />
                      {top ? `${named(top, locale)}: ${top.holders.map((holder) => holder.name).join("، ") || content.vacant}` : page.noLeaderPosition}
                    </span>
                    <span className={styles.childCount}>{page.facts.below}: {descendants(child.id).length}</span>
                  </Link>
                </li>
              );
            })}
          </ul>
        ) : <p className={styles.muted}>{page.noChildren}</p>}
      </section>

      {data.letters ? (
        <section className={styles.card}>
          <header className={styles.cardHead}>
            <h2><FileText size={18} aria-hidden /> {page.letters.title}</h2>
            <span className={styles.badge}>{page.letters.count.replace("{count}", String(data.letters.count))}</span>
          </header>
          <p className={styles.muted}>{page.letters.hint}</p>
          {data.letters.rows.length ? (
            <ul className={styles.letters}>
              {data.letters.rows.map((letter) => (
                <li key={letter.id}>
                  <Link href={`/archive/${letter.id}`}>
                    <strong>{letter.subject}</strong>
                    <small>{[letter.registry_number, letter.letter_date].filter(Boolean).join(" · ")}</small>
                  </Link>
                </li>
              ))}
            </ul>
          ) : <p className={styles.muted}>{page.letters.none}</p>}
        </section>
      ) : null}

      <section className={styles.card}>
        <h2><History size={18} aria-hidden /> {page.history}</h2>
        <p className={styles.muted}>{page.historyHint}</p>
        <Assignments content={content} locale={locale} superuser={superuser} onDone={done} onFailed={failed} assignments={history} />
      </section>
    </>
  );
}

// إعدادات الوحدة: هل تحتاج مسؤولاً، وهل تحتاج بريداً رسمياً مستقلاً وما هو. للمدير العام فقط، ولا تمنح صلاحية.
function UnitSettings({ content, unit, editable, onDone, onFailed }: {
  content: Content; unit: Unit; editable: boolean; onDone: (text: string) => void; onFailed: (error: ApiError) => void;
}) {
  const page = content.unitPage.settings;
  const [input, setInput] = useState({
    requires_head: unit.requires_head, requires_official_email: unit.requires_official_email, official_email: unit.official_email,
  });
  const changed = input.requires_head !== unit.requires_head || input.requires_official_email !== unit.requires_official_email
    || input.official_email.trim() !== unit.official_email;
  async function submit(event: FormEvent) {
    event.preventDefault();
    const result = await organisationApi.renameUnit(unit.id, { ...input, official_email: input.official_email.trim() });
    if (result.ok) onDone(page.saved);
    else onFailed(result.error);
  }
  return (
    <section className={styles.card}>
      <h2><Settings2 size={18} aria-hidden /> {page.title}</h2>
      <form className={styles.settings} onSubmit={submit}>
        <label className={styles.switch}>
          <input type="checkbox" checked={input.requires_head} disabled={!editable}
            onChange={(event) => setInput({ ...input, requires_head: event.target.checked })} />
          <span><strong>{page.requiresHead}</strong><small>{page.requiresHeadHint}</small></span>
        </label>
        <label className={styles.switch}>
          <input type="checkbox" checked={input.requires_official_email} disabled={!editable}
            onChange={(event) => setInput({ ...input, requires_official_email: event.target.checked })} />
          <span><strong>{page.requiresEmail}</strong><small>{page.requiresEmailHint}</small></span>
        </label>
        <label className={forms.field}>
          <span><Mail size={14} aria-hidden /> {page.email}</span>
          <input type="email" dir="ltr" value={input.official_email} disabled={!editable} placeholder="unit@example.edu.iq"
            onChange={(event) => setInput({ ...input, official_email: event.target.value })} />
        </label>
        {editable ? (
          <div className={forms.formActions}>
            <button type="submit" className={forms.primaryButton} disabled={!changed}>{content.save}</button>
          </div>
        ) : null}
      </form>
    </section>
  );
}

function PositionRename({ content, position, onCancel, onDone, onFailed }: {
  content: Content; position: Position; onCancel: () => void; onDone: (text: string) => void; onFailed: (error: ApiError) => void;
}) {
  const [input, setInput] = useState({ code: position.code, name_en: position.name_en, name_ar: position.name_ar ?? "" });
  async function submit(event: FormEvent) {
    event.preventDefault();
    const result = await organisationApi.updatePosition(position.id, input);
    if (result.ok) onDone(content.unitPage.positionRenamed);
    else onFailed(result.error);
  }
  return (
    <form className={forms.form} onSubmit={submit}>
      {(["code", "name_en", "name_ar"] as const).map((name) => (
        <label key={name} className={forms.field}>
          <span>{content.fields[name]}</span>
          <input value={input[name]} onChange={(event) => setInput({ ...input, [name]: event.target.value })} dir={name === "name_ar" ? undefined : "ltr"} />
        </label>
      ))}
      <div className={forms.formActions}>
        <button type="submit" className={forms.primaryButton} disabled={!input.code || !input.name_en}>{content.save}</button>
        <button type="button" className={shell.secondaryButton} onClick={onCancel}>{content.cancel}</button>
      </div>
    </form>
  );
}
