"use client";

import {
  BadgeCheck, Building2, Check, ChevronLeft, Info, KeyRound, LoaderCircle, Lock, Search, ShieldAlert, ShieldCheck, Sparkles, UserMinus,
  UserPlus, UserRound, UsersRound,
} from "lucide-react";
import { useCallback, useEffect, useMemo, useState } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import {
  BUNDLES, accessApi, applyBundle, bundlePlan, filterPermissions, groupByApp, hasBundle, type Bundle, type Holders, type PersonAccess,
} from "@/lib/access";
import type { ApiError } from "@/lib/api";
import { authorizationApi, type Anchor, type Permission, type Role, type ScopeType } from "@/lib/authorization";
import { usersApi, type ManagedUser } from "@/lib/users";
import styles from "./access.module.css";
import { NewUserWizard } from "./NewUserWizard";
import DirectPermissions from "./DirectPermissions";
import { CustomRoleForm, PlacesPanel } from "./PersonLinks";

type Content = Dictionary["roles"];
type Data = { permissions: Permission[]; roles: Role[]; anchors: { organisations: Anchor[]; units: Anchor[] } };
type Props = { content: Content; locale: Locale; data: Data; onDone: (text: string) => void; onFailed: (error: ApiError) => void };

function initials(name: string) {
  return name.trim().split(/\s+/).slice(0, 2).map((part) => part[0]).join("").toUpperCase();
}

function anchorName(row: Anchor, locale: Locale) {
  return (locale === "ar" ? row.name_ar : null) || row.name_en || row.code;
}

// --- الأشخاص ---

export function PeopleCenter({ content, locale, data, onDone, onFailed }: Props) {
  const text = content.center;
  const [search, setSearch] = useState("");
  const [people, setPeople] = useState<ManagedUser[] | null>(null);
  const [open, setOpen] = useState(false);
  const [picked, setPicked] = useState<{ id: number; name: string } | null>(null);
  const [creating, setCreating] = useState(false);

  useEffect(() => {
    const timer = setTimeout(() => {
      void usersApi.page({ search: search.trim() || undefined, page_size: 12 }).then((result) => {
        if (result.ok) setPeople(result.data.results);
        else onFailed(result.error);
      });
    }, 250);
    return () => clearTimeout(timer);
  }, [search, onFailed]);

  function choose(person: { id: number; name: string }) {
    setPicked(person);
    setCreating(false);
    setOpen(false);
    setSearch("");
  }

  return (
    <div className={styles.center}>
      <div className={styles.picker}>
        <div className={styles.pickerSearch} onBlur={(event) => { if (!event.currentTarget.contains(event.relatedTarget)) setOpen(false); }}>
          <label className={styles.search}>
            <Search size={17} aria-hidden />
            <input type="search" placeholder={text.findPerson} aria-label={text.findPerson} value={search} role="combobox" aria-expanded={open} aria-controls="access-picker"
              onFocus={() => setOpen(true)} onChange={(event) => { setSearch(event.target.value); setOpen(true); }} />
          </label>
          {open ? (
            <ul id="access-picker" className={styles.dropdown} role="listbox">
              {people === null ? <li className={styles.muted}><LoaderCircle size={15} className={styles.spin} aria-hidden /> {content.loading}</li> : null}
              {people?.length === 0 ? <li className={styles.muted}>{content.noMatches}</li> : null}
              {(people ?? []).map((person) => {
                const name = person.display_name || person.username;
                return (
                  <li key={person.id}>
                    <button type="button" className={styles.personButton} role="option" aria-selected={picked?.id === person.id}
                      onClick={() => choose({ id: person.id, name })}>
                      <span className={styles.avatar} aria-hidden>{initials(name)}</span>
                      <span className={styles.personText}>
                        <strong>{name}</strong>
                        <span className={styles.muted}>{person.username}{person.employee_number ? ` · ${person.employee_number}` : ""}</span>
                      </span>
                      {person.is_superuser ? <span className={styles.badge} data-tone="gold">{text.superuser}</span> : null}
                      {!person.is_active ? <span className={styles.badge} data-tone="muted">{content.inactive}</span> : null}
                    </button>
                  </li>
                );
              })}
            </ul>
          ) : null}
        </div>
        <button type="button" className={styles.primary} onClick={() => { setCreating(true); setPicked(null); }}>
          <UserPlus size={17} aria-hidden /> {text.newUser}
        </button>
      </div>

      {creating ? (
        <NewUserWizard content={content} locale={locale} data={data} onCancel={() => setCreating(false)}
          onCreated={(person) => { onDone(text.wizard.created.replace("{name}", person.name)); choose(person); }} onFailed={onFailed} />
      ) : picked === null ? (
        <div className={styles.placeholder}>
          <span className={styles.placeholderIcon} aria-hidden><UsersRound size={30} /></span>
          <strong>{text.pickTitle}</strong>
          <p>{text.pickHint}</p>
          <p className={styles.adminNote}><Info size={15} aria-hidden /> {text.adminNote}</p>
        </div>
      ) : (
        <Profile key={picked.id} userId={picked.id} content={content} locale={locale} data={data} onDone={onDone} onFailed={onFailed} />
      )}
    </div>
  );
}

type ProfileTab = "bundles" | "direct" | "effective" | "roles" | "places";
const PROFILE_TABS: { key: ProfileTab; icon: typeof KeyRound }[] = [
  { key: "bundles", icon: Sparkles }, { key: "direct", icon: KeyRound }, { key: "effective", icon: ShieldCheck },
  { key: "roles", icon: UserRound }, { key: "places", icon: Building2 },
];
const TAB_LABELS = {
  ar: { bundles: "الباقات الجاهزة", direct: "اختيار صلاحيات", effective: "صلاحياته الآن", roles: "أدواره", places: "الوحدة والمنصب",
    pickBundle: "اختر الباقة", choose: "— اختر باقة —" },
  en: { bundles: "Ready bundles", direct: "Pick permissions", effective: "Current access", roles: "Roles", places: "Unit and position",
    pickBundle: "Choose a bundle", choose: "— choose a bundle —" },
};

function BundleCard({ bundle, access, content, locale, data, granting, onGrant, onCancel, onDone, onFailed }: {
  bundle: Bundle; access: PersonAccess; content: Content; locale: Locale; data: Data; granting: Bundle | null;
  onGrant: () => void; onCancel: () => void; onDone: () => void; onFailed: (error: ApiError) => void;
}) {
  const text = content.center;
  const plan = bundlePlan(bundle, data.roles, data.permissions);
  const owned = hasBundle(bundle, access.permissions);
  const labels = text.bundles[bundle.key];
  return (
    <article className={styles.bundle} data-owned={owned || undefined}>
      <div className={styles.bundleHead}>
        <strong>{labels.name}</strong>
        {owned ? <span className={styles.badge} data-tone="success"><Check size={13} aria-hidden /> {text.owned}</span> : null}
      </div>
      <p className={styles.bundleText}>{labels.description}</p>
      <div className={styles.codes}>{bundle.codes.map((code) => <code key={code}>{code}</code>)}</div>
      {!plan.ready ? (
        <span className={styles.warn}><Lock size={13} aria-hidden /> {text.missingCodes}: {plan.missingCodes.join("، ")}</span>
      ) : granting ? (
        <GrantForm bundle={granting} userId={access.user.id} content={content} locale={locale} data={data}
          onCancel={onCancel} onDone={onDone} onFailed={onFailed} />
      ) : (
        <button type="button" className={styles.grantButton} onClick={onGrant} disabled={!access.user.is_active}>
          {owned ? text.grantAgain : text.grant} <ChevronLeft size={15} aria-hidden />
        </button>
      )}
    </article>
  );
}

function Profile({ userId, content, locale, data, onDone, onFailed }: Props & { userId: number }) {
  const text = content.center;
  const [access, setAccess] = useState<PersonAccess | null>(null);
  const [filter, setFilter] = useState("");
  const [granting, setGranting] = useState<Bundle | null>(null);
  const [picked, setPicked] = useState<Bundle | null>(null);
  const [tab, setTab] = useState<ProfileTab>("bundles");

  const reload = useCallback(async () => {
    const result = await accessApi.person(userId);
    if (result.ok) setAccess(result.data);
    else onFailed(result.error);
  }, [userId, onFailed]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void reload();
  }, [reload]);

  if (access === null) return <p className={styles.muted}><LoaderCircle size={16} className={styles.spin} aria-hidden /> {content.loading}</p>;

  const changed = (message: string) => {
    onDone(message);
    setGranting(null);
    void reload();
  };

  async function revoke(id: number) {
    const reason = window.prompt(content.revokeReason)?.trim();
    if (!reason) return;
    const result = await authorizationApi.revoke(id, reason);
    if (result.ok) changed(content.revoked);
    else onFailed(result.error);
  }

  const shown = filterPermissions(access.permissions, filter);
  const currentRoles = access.direct_roles.filter((row) => row.current);
  const pastRoles = access.direct_roles.filter((row) => !row.current);

  return (
    <div className={styles.profile}>
      <header className={styles.profileHead}>
        <span className={styles.bigAvatar} aria-hidden>{initials(access.user.name)}</span>
        <div className={styles.profileTitle}>
          <h2>{access.user.name}</h2>
          <span className={styles.muted}>@{access.user.username}</span>
          <div className={styles.badges}>
            {access.user.is_superuser ? <span className={styles.badge} data-tone="gold"><ShieldCheck size={13} aria-hidden /> {text.superuser}</span> : null}
            {!access.user.is_active ? <span className={styles.badge} data-tone="muted">{content.inactive}</span> : null}
            {!access.user.has_profile ? <span className={styles.badge} data-tone="danger">{text.noProfile}</span> : null}
          </div>
        </div>
        <div className={styles.counters}>
          <span><strong>{access.permissions.length}</strong>{text.counters.permissions}</span>
          <span><strong>{currentRoles.length}</strong>{text.counters.roles}</span>
          <span><strong>{access.positions.filter((row) => row.current).length}</strong>{text.counters.positions}</span>
          <span><strong>{access.current_memberships}</strong>{text.counters.units}</span>
        </div>
      </header>

      {access.user.is_superuser ? <p className={styles.note}><ShieldAlert size={16} aria-hidden /> {text.superuserNote}</p> : null}
      {access.current_memberships === 0 ? <p className={styles.note} data-tone="warning"><Building2 size={16} aria-hidden /> {text.noUnitNote}</p> : null}

      <nav className={styles.profileTabs} role="tablist">
        {PROFILE_TABS.map(({ key, icon: Icon }) => (
          <button key={key} type="button" role="tab" aria-selected={tab === key} className={styles.profileTab} onClick={() => setTab(key)}>
            <Icon size={16} aria-hidden /> {TAB_LABELS[locale][key]}
            {key === "effective" ? <span className={styles.tabCount}>{access.permissions.length}</span> : null}
            {key === "roles" ? <span className={styles.tabCount}>{currentRoles.length}</span> : null}
          </button>
        ))}
      </nav>

      {tab === "bundles" ? (
        <section className={styles.block}>
          <p className={styles.muted}>{text.bundlesHint}</p>
          <label className={styles.bundleSelect}>
            <span>{TAB_LABELS[locale].pickBundle}</span>
            <select value={picked?.key ?? ""} onChange={(event) => { setPicked(BUNDLES.find((row) => row.key === event.target.value) ?? null); setGranting(null); }}>
              <option value="">{TAB_LABELS[locale].choose}</option>
              {(["everyone", "approval", "hr", "admin"] as const).map((group) => (
                <optgroup key={group} label={text.groups[group]}>
                  {BUNDLES.filter((bundle) => bundle.group === group).map((bundle) => (
                    <option key={bundle.key} value={bundle.key}>
                      {text.bundles[bundle.key].name}{hasBundle(bundle, access.permissions) ? ` ✓ ${text.owned}` : ""}
                    </option>
                  ))}
                </optgroup>
              ))}
            </select>
          </label>
          {picked ? (
            <BundleCard bundle={picked} access={access} content={content} locale={locale} data={data} granting={granting}
              onGrant={() => setGranting(picked)} onCancel={() => setGranting(null)}
              onDone={() => changed(text.granted.replace("{name}", access.user.name))} onFailed={onFailed} />
          ) : null}
        </section>
      ) : tab === "direct" ? (
        <DirectPermissions key={access.user.id} userId={access.user.id} locale={locale} permissions={data.permissions}
          units={data.anchors.units} organisations={data.anchors.organisations} disabled={!access.user.is_active || !access.user.has_profile}
          onSaved={changed} onFailed={onFailed} />
      ) : tab === "effective" ? (
        <section className={styles.block}>
          <div className={styles.blockHead}>
            <p className={styles.muted}>{text.effectiveHint}</p>
            <label className={styles.search} data-small>
              <Search size={14} aria-hidden />
              <input type="search" placeholder={text.filterCodes} aria-label={text.filterCodes} value={filter} onChange={(event) => setFilter(event.target.value)} />
            </label>
          </div>
          {shown.length === 0 ? <p className={styles.empty}>{access.permissions.length ? text.noFilterMatch : text.nothing}</p> : (
            groupByApp(shown).map(([app, rows]) => (
              <details key={app} className={styles.appFold} open={Boolean(filter)}>
                <summary>{text.apps[app as keyof typeof text.apps] ?? app} <span className={styles.tabCount}>{rows.length}</span></summary>
                <ul className={styles.compact}>
                  {rows.map((row) => (
                    <li key={row.code}>
                      <span className={styles.rowText}>
                        <strong>{(locale === "ar" ? row.name_ar : row.name_en) || row.code}</strong>
                        <code className={styles.muted}>{row.code}</code>
                      </span>
                      <span className={styles.sources}>
                        {row.sources.map((source, index) => (
                          <span key={index} className={styles.source} data-via={source.via} data-dead={!source.active || undefined}
                            title={source.inactive_reason ?? undefined}>
                            {source.via === "position" ? <BadgeCheck size={12} aria-hidden /> : <UserRound size={12} aria-hidden />}
                            {content.scopeTypes[source.scope.type]}{source.scope.anchor ? `: ${source.scope.anchor}` : ""}
                          </span>
                        ))}
                      </span>
                    </li>
                  ))}
                </ul>
              </details>
            ))
          )}
        </section>
      ) : tab === "roles" ? (
        <section className={styles.block}>
          {currentRoles.length === 0 ? <p className={styles.empty}>{text.noDirect}</p> : (
            <ul className={styles.compact}>
              {currentRoles.map((row) => (
                <li key={row.id}>
                  <span className={styles.rowText}>
                    <strong>{row.role.name || row.role.code}</strong>
                    <span className={styles.muted}>{content.scopeTypes[row.scope.type]}{row.scope.anchor ? `: ${row.scope.anchor}` : ""} ·
                      {" "}{row.valid_until ? `${text.until} ${row.valid_until}` : content.noEnd}</span>
                  </span>
                  <button type="button" className={styles.dangerLink} onClick={() => void revoke(row.id)}>
                    <UserMinus size={14} aria-hidden /> {content.revoke}
                  </button>
                </li>
              ))}
            </ul>
          )}
          {pastRoles.length ? <p className={styles.muted}>{text.history.replace("{n}", String(pastRoles.length))}</p> : null}
          <CustomRoleForm access={access} content={content} locale={locale} data={data} onChanged={changed} onFailed={onFailed} />
        </section>
      ) : (
        <PlacesPanel access={access} content={content} locale={locale} data={data} onChanged={changed} onFailed={onFailed} />
      )}
    </div>
  );
}

function GrantForm({ bundle, userId, content, locale, data, onCancel, onDone, onFailed }: {
  bundle: Bundle; userId: number; content: Content; locale: Locale; data: Data; onCancel: () => void; onDone: () => void;
  onFailed: (error: ApiError) => void;
}) {
  const text = content.center;
  const [scope, setScope] = useState<ScopeType>(bundle.scope);
  const [unit, setUnit] = useState<number | null>(null);
  const [organisation, setOrganisation] = useState<number | null>(data.anchors.organisations[0]?.id ?? null);
  const [until, setUntil] = useState("");
  const [busy, setBusy] = useState(false);
  const needsUnit = scope === "UNIT" || scope === "SUBTREE";
  const units = useMemo(() => [...data.anchors.units].sort((a, b) => anchorName(a, locale).localeCompare(anchorName(b, locale))), [data, locale]);

  async function submit() {
    setBusy(true);
    const labels = text.bundles[bundle.key];
    const result = await applyBundle({
      bundle, labels: { name_ar: labels.name, name_en: labels.nameEn, description: labels.description }, roles: data.roles,
      permissions: data.permissions, user: userId, scopeType: scope, organisation, unit, validUntil: until,
    });
    setBusy(false);
    if (result.ok) onDone();
    else if ("error" in result && result.error) onFailed(result.error);
  }

  return (
    <div className={styles.grantForm} role="dialog" aria-label={text.bundles[bundle.key].name}>
      <strong>{text.grantTitle.replace("{name}", text.bundles[bundle.key].name)}</strong>
      <div className={styles.formRow}>
        <label>
          <span>{content.scope}</span>
          <select value={scope} onChange={(event) => setScope(event.target.value as ScopeType)}>
            {bundle.scopes.map((type) => <option key={type} value={type}>{content.scopeTypes[type]} — {content.scopeHelp[type]}</option>)}
          </select>
        </label>
        {needsUnit ? (
          <label>
            <span>{content.unit}</span>
            <select value={unit ?? ""} onChange={(event) => setUnit(event.target.value ? Number(event.target.value) : null)}>
              <option value="">{text.chooseUnit}</option>
              {units.map((row) => <option key={row.id} value={row.id}>{anchorName(row, locale)}</option>)}
            </select>
          </label>
        ) : null}
        {scope === "ORGANISATION" ? (
          <label>
            <span>{content.organisation}</span>
            <select value={organisation ?? ""} onChange={(event) => setOrganisation(event.target.value ? Number(event.target.value) : null)}>
              {data.anchors.organisations.map((row) => <option key={row.id} value={row.id}>{anchorName(row, locale)}</option>)}
            </select>
          </label>
        ) : null}
        <label>
          <span>{content.validUntil}</span>
          <input type="date" value={until} onChange={(event) => setUntil(event.target.value)} />
        </label>
      </div>
      <div className={styles.formActions}>
        <button type="button" className={styles.primary} disabled={busy || (needsUnit && unit === null)} onClick={() => void submit()}>
          {busy ? <LoaderCircle size={15} className={styles.spin} aria-hidden /> : <Check size={15} aria-hidden />} {text.confirmGrant}
        </button>
        <button type="button" className={styles.secondary} onClick={onCancel}>{content.cancel}</button>
      </div>
    </div>
  );
}

// --- من يملك صلاحية؟ ---

export function HoldersCenter({ content, locale, data, onFailed }: Props) {
  const text = content.center;
  const [code, setCode] = useState("");
  const [found, setFound] = useState<Holders | null>(null);
  const [query, setQuery] = useState("");
  const options = useMemo(() => {
    const term = query.trim().toLowerCase();
    return data.permissions.filter((row) => !term || [row.code, row.name_ar, row.name_en].some((value) => value.toLowerCase().includes(term)));
  }, [data.permissions, query]);

  useEffect(() => {
    if (!code) return;
    void accessApi.holders(code).then((result) => (result.ok ? setFound(result.data) : onFailed(result.error)));
  }, [code, onFailed]);

  const [open, setOpen] = useState(false);
  return (
    <div className={styles.center}>
      <div className={styles.picker}>
        <div className={styles.pickerSearch} onBlur={(event) => { if (!event.currentTarget.contains(event.relatedTarget)) setOpen(false); }}>
          <label className={styles.search}>
            <Search size={17} aria-hidden />
            <input type="search" placeholder={text.findCode} aria-label={text.findCode} value={query} role="combobox" aria-expanded={open} aria-controls="access-picker"
              onFocus={() => setOpen(true)} onChange={(event) => { setQuery(event.target.value); setOpen(true); }} />
          </label>
          {open ? (
            <ul id="access-picker" className={styles.dropdown} role="listbox">
              {options.length === 0 ? <li className={styles.muted}>{content.noMatches}</li> : null}
              {options.slice(0, 40).map((row) => (
                <li key={row.code}>
                  <button type="button" className={styles.personButton} role="option" aria-selected={code === row.code}
                    onClick={() => { setCode(row.code); setOpen(false); setQuery(""); }}>
                    <span className={styles.personText}>
                      <strong>{(locale === "ar" ? row.name_ar : row.name_en) || row.code}</strong>
                      <code className={styles.muted}>{row.code}</code>
                    </span>
                  </button>
                </li>
              ))}
            </ul>
          ) : null}
        </div>
      </div>
      {!found ? (
          <div className={styles.placeholder}>
            <span className={styles.placeholderIcon} aria-hidden><KeyRound size={30} /></span>
            <strong>{text.holdersTitle}</strong>
            <p>{text.holdersHint}</p>
          </div>
        ) : (
          <div className={styles.profile}>
            <header className={styles.profileHead}>
              <span className={styles.bigAvatar} aria-hidden><KeyRound size={22} /></span>
              <div className={styles.profileTitle}>
                <h2>{(locale === "ar" ? found.permission.name_ar : found.permission.name_en) || found.permission.code}</h2>
                <code className={styles.muted}>{found.permission.code}</code>
              </div>
              <div className={styles.counters}>
                <span><strong>{new Set(found.holders.map((row) => row.user.id)).size}</strong>{text.counters.people}</span>
                <span><strong>{found.roles.length}</strong>{text.counters.roles}</span>
              </div>
            </header>
            <section className={styles.block}>
              <h3 className={styles.blockTitle}><UsersRound size={17} aria-hidden /> {text.holdersList}</h3>
              {found.holders.length === 0 ? <p className={styles.empty}>{text.noHolders}</p> : (
                <ul className={styles.rows}>
                  {found.holders.map((row, index) => (
                    <li key={index}>
                      <span className={styles.avatar} aria-hidden>{initials(row.user.name)}</span>
                      <span className={styles.rowText}>
                        <strong>{row.user.name}</strong>
                        <span className={styles.muted}>{row.role} · {content.scopeTypes[row.scope.type]}{row.scope.anchor ? `: ${row.scope.anchor}` : ""}</span>
                      </span>
                      <span className={styles.badge} data-tone={row.via === "position" ? "success" : undefined}>
                        {row.via === "position" ? `${text.position}: ${row.position ?? ""}` : text.directRole}
                      </span>
                    </li>
                  ))}
                </ul>
              )}
              {found.superusers.length ? <p className={styles.muted}>{text.superusersToo.replace("{names}", found.superusers.map((row) => row.username).join("، "))}</p> : null}
            </section>
          </div>
        )}
    </div>
  );
}
