"use client";

import Denied from "@/components/status/Denied";
import { Contact, LoaderCircle, Plus } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import {
  canView,
  changesFrom,
  contactMethodsApi,
  failureOf,
  fieldErrors,
  listLoad,
  messageFor,
  offersFor,
  sortMethods,
  typeName,
  type ContactMethod,
  type ContactMethodInput,
  type ContactMethodType,
  type ListLoad,
  type Offers,
} from "@/lib/contact-methods";
import { PageBanner } from "../profile/DocumentsHome";
import { kit } from "@/components/admin/Kit";
import shell from "../home.module.css";
import AppShell, { type ShellDictionary } from "../home/AppShell";
import styles from "./contact-methods.module.css";

type Content = Dictionary["contactMethods"];
type Props = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "contactMethods"> };

type Load = { status: "loading" } | Exclude<ListLoad, { status: "signedOut" }>;

type Notice = { tone: "success" | "error"; text: string } | null;

export default function ContactMethodsView({ locale, dictionary }: Props) {
  const { contactMethods: content, home } = dictionary;

  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {({ permissions }) => (
        <div className={shell.systemPage}>
          <nav aria-label={content.breadcrumb}>
            <ol className={shell.breadcrumb}>
              <li>
                <Link href="/">{home.nav.home}</Link>
              </li>
              <li aria-current="page">{content.title}</li>
            </ol>
          </nav>
          <PageBanner title={content.title} subtitle={content.description} icon={Contact} />

          <div className={kit.themed}>
            {canView(permissions) ? (
              <ContactMethods content={content} locale={locale} offers={offersFor(permissions)} />
            ) : (
              <Denied text={content.deniedList} />
            )}
          </div>
        </div>
      )}
    </AppShell>
  );
}

function ContactMethods({ content, locale, offers }: { content: Content; locale: Locale; offers: Offers }) {
  const router = useRouter();
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [notice, setNotice] = useState<Notice>(null);
  const [adding, setAdding] = useState(false);
  const [editing, setEditing] = useState<number | null>(null);
  const [busy, setBusy] = useState<number | null>(null);

  const signedOut = useCallback(
    (error: ApiError) => {
      if (error.kind !== "unauthenticated") return false;
      router.replace("/login");
      return true;
    },
    [router],
  );

  const reload = useCallback(async () => {
    setLoad({ status: "loading" });
    const [methods, types] = await Promise.all([contactMethodsApi.list(), contactMethodsApi.types()]);
    const next = listLoad(methods, types, content);
    if (next.status === "signedOut") {
      router.replace("/login");
      return;
    }
    setLoad(next);
  }, [content, router]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void reload();
  }, [reload]);

  function replaceRow(row: ContactMethod) {
    setLoad((current) =>
      current.status === "ready"
        ? { ...current, methods: sortMethods(current.methods.map((method) => (method.id === row.id ? row : method))) }
        : current,
    );
  }

  async function toggle(method: ContactMethod) {
    if (method.is_active && !window.confirm(content.confirmDeactivate)) return;
    setBusy(method.id);
    setNotice(null);
    const result = method.is_active ? await contactMethodsApi.deactivate(method.id) : await contactMethodsApi.reactivate(method.id);
    setBusy(null);
    if (result.ok) {
      replaceRow(result.data);
      setNotice({ tone: "success", text: method.is_active ? content.deactivated : content.reactivated });
      return;
    }
    const failure = failureOf(result.error, content);
    if (failure.signedOut) router.replace("/login");
    else setNotice({ tone: "error", text: failure.text });
  }

  if (load.status === "loading") {
    return (
      <div className={`${shell.panel} ${styles.state}`} role="status">
        <LoaderCircle className={shell.spinner} size={26} aria-hidden />
        <p>{content.loading}</p>
      </div>
    );
  }
  if (load.status === "denied") return <Denied text={content.deniedList} />;
  if (load.status === "unavailable") {
    return (
      <div className={`${shell.panel} ${styles.state}`} role="alert">
        <p>{load.message}</p>
        <button type="button" className={shell.secondaryButton} onClick={() => void reload()}>
          {content.retry}
        </button>
      </div>
    );
  }

  const { methods, types } = load;
  const profiles = new Set(methods.map((method) => method.profile));

  return (
    <section className={shell.panel}>
      {notice ? (
        <p className={notice.tone === "success" ? styles.success : styles.error} role={notice.tone === "success" ? "status" : "alert"}>
          {notice.text}
        </p>
      ) : null}

      {offers.add ? (
        types.length === 0 ? (
          <p className={styles.hint}>{content.noTypes}</p>
        ) : adding ? (
          <MethodForm
            content={content}
            locale={locale}
            types={types}
            onCancel={() => setAdding(false)}
            onSubmit={async (input) => {
              const result = await contactMethodsApi.create(input);
              if (result.ok) {
                const created = result.data;
                setLoad((current) => (current.status === "ready" ? { ...current, methods: sortMethods([created, ...current.methods]) } : current));
                setAdding(false);
                setNotice({ tone: "success", text: content.created });
              }
              return result.ok ? null : result.error;
            }}
            signedOut={signedOut}
          />
        ) : (
          <button type="button" className={styles.primaryButton} onClick={() => {
              setAdding(true);
              setNotice(null);
            }}>
            <Plus size={18} aria-hidden />
            {content.add}
          </button>
        )
      ) : null}

      {methods.length === 0 ? (
        <p className={styles.empty}>{content.empty}</p>
      ) : (
        <ul className={styles.list}>
          {methods.map((method) => (
            <li key={method.id} className={styles.row} data-inactive={!method.is_active || undefined}>
              {editing === method.id ? (
                <MethodForm
                  content={content}
                  locale={locale}
                  types={types}
                  method={method}
                  onCancel={() => setEditing(null)}
                  onSubmit={async (input) => {
                    const changes = changesFrom(method, input);
                    if (Object.keys(changes).length === 0) {
                      setEditing(null);
                      setNotice({ tone: "success", text: content.noChanges });
                      return null;
                    }
                    const result = await contactMethodsApi.update(method.id, changes);
                    if (result.ok) {
                      replaceRow(result.data);
                      setEditing(null);
                      setNotice({ tone: "success", text: content.updated });
                    }
                    return result.ok ? null : result.error;
                  }}
                  signedOut={signedOut}
                />
              ) : (
                <>
                  <div className={styles.rowText}>
                    <span className={styles.rowType}>{typeName(method.contact_method_type, locale)}</span>
                    <span className={styles.rowValue} dir="ltr">
                      {method.resolved_value}
                    </span>
                    {profiles.size > 1 ? (
                      <span className={styles.rowMeta}>{content.otherProfile.replace("{id}", String(method.profile))}</span>
                    ) : null}
                  </div>
                  <span className={method.is_active ? styles.badgeActive : styles.badgeInactive}>
                    {method.is_active ? content.active : content.inactive}
                  </span>
                  <div className={styles.rowActions}>
                    {offers.change && method.is_active ? (
                      <button type="button" className={styles.linkButton} onClick={() => {
                          setEditing(method.id);
                          setNotice(null);
                        }}>
                        {content.edit}
                      </button>
                    ) : null}
                    {(method.is_active ? offers.deactivate : offers.change) ? (
                      <button type="button" className={styles.linkButton} disabled={busy === method.id} onClick={() => void toggle(method)}>
                        {busy === method.id ? content.saving : method.is_active ? content.deactivate : content.reactivate}
                      </button>
                    ) : null}
                  </div>
                </>
              )}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

type FormProps = {
  content: Content;
  locale: Locale;
  types: ContactMethodType[];
  method?: ContactMethod;
  onCancel: () => void;
  onSubmit: (input: ContactMethodInput) => Promise<ApiError | null>;
  signedOut: (error: ApiError) => boolean;
};

function MethodForm({ content, locale, types, method, onCancel, onSubmit, signedOut }: FormProps) {
  const [type, setType] = useState(method ? String(method.contact_method_type.id) : "");
  const [value, setValue] = useState(method?.value ?? "");
  const [error, setError] = useState<ApiError | null>(null);
  const [saving, setSaving] = useState(false);
  const linkedPhone = method !== undefined && method.phone_number !== null;
  const fields = fieldErrors(error);
  const choices = method && !types.some((item) => item.id === method.contact_method_type.id) ? [method.contact_method_type, ...types] : types;

  async function submit(event: FormEvent) {
    event.preventDefault();
    setSaving(true);
    setError(null);
    const failure = await onSubmit({ contact_method_type: Number(type), value });
    setSaving(false);
    if (failure && !signedOut(failure)) setError(failure);
  }

  const general = generalMessages(error, fields, content);

  return (
    <form className={styles.form} onSubmit={submit} noValidate>
      <label className={styles.field}>
        <span>{content.type}</span>
        <select value={type} onChange={(event) => setType(event.target.value)} required aria-invalid={!!fields.type || undefined}>
          <option value="" disabled>
            {content.chooseType}
          </option>
          {choices.map((item) => (
            <option key={item.id} value={item.id}>
              {typeName(item, locale)}
            </option>
          ))}
        </select>
        {fields.type ? <small className={styles.fieldError}>{fields.type}</small> : null}
      </label>

      <label className={styles.field}>
        <span>{content.value}</span>
        <input
          value={linkedPhone ? method.resolved_value : value}
          onChange={(event) => setValue(event.target.value)}
          disabled={linkedPhone}
          maxLength={255}
          dir="ltr"
          aria-invalid={!!fields.value || undefined}
        />
        {linkedPhone ? <small className={styles.hint}>{content.linkedPhone}</small> : null}
        {fields.value ? <small className={styles.fieldError}>{fields.value}</small> : null}
      </label>

      {general.length ? (
        <p className={styles.error} role="alert">
          {general.join(" ")}
        </p>
      ) : null}

      <div className={styles.formActions}>
        <button type="submit" className={styles.primaryButton} disabled={saving || !type}>
          {saving ? content.saving : content.save}
        </button>
        <button type="button" className={shell.secondaryButton} onClick={onCancel} disabled={saving}>
          {content.cancel}
        </button>
      </div>
    </form>
  );
}

function generalMessages(error: ApiError | null, fields: ReturnType<typeof fieldErrors>, content: Content) {
  if (!error) return [];
  if (error.kind !== "validation") return [messageFor(error, content)];
  const shown = [...fields.general, ...(error.detail ? [error.detail] : [])];
  return shown.length || fields.type || fields.value ? shown : [content.failed];
}

