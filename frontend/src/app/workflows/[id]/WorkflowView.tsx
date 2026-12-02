"use client";

import { CircleCheck, LoaderCircle, Plus, TriangleAlert } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import type { Locale } from "@/i18n/dictionaries";
import type { ApiError, ApiResult } from "@/lib/api";
import { userMessage } from "@/lib/users";
import {
  ESCALATING_STRATEGY,
  localName,
  seatNeeds,
  stepValues,
  workflowApi,
  type Choices,
  type DefinitionDetail,
  type StepRow,
} from "@/lib/workflow-manage";
import forms from "../../contact-methods/contact-methods.module.css";
import shell from "../../home.module.css";
import { Denied, subjectName, WorkflowsFrame, type Content, type PageProps } from "../shared";

// أسماء خيارات المحرّر من قاموس الواجهة (الخادم يرسلها بالإنكليزية)، وما لم يُترجم يبقى كما جاء
function translated(choices: Choices, content: Content): Choices {
  const named = (list: Choices["actions"], names: Record<string, string>) =>
    list.map((row) => ({ ...row, label: names[row.value] ?? row.label }));
  return {
    ...choices,
    step_types: named(choices.step_types, content.stepTypes),
    strategies: named(choices.strategies, content.strategies),
    actions: named(choices.actions, content.actionNames),
    withdraw_policies: named(choices.withdraw_policies, content.policies),
  };
}

type Load =
  | { status: "loading" }
  | { status: "denied" }
  | { status: "missing" }
  | { status: "unavailable"; message: string }
  | { status: "ready"; detail: DefinitionDetail; choices: Choices };
type Notice = { tone: "success" | "error"; text: string } | null;

export default function WorkflowView({ id, ...props }: PageProps & { id: number }) {
  return (
    <WorkflowsFrame {...props} crumb={`#${id}`}>
      {() => <Editor id={id} content={props.dictionary.workflows} locale={props.locale} />}
    </WorkflowsFrame>
  );
}

function Editor({ id, content, locale }: { id: number; content: Content; locale: Locale }) {
  const router = useRouter();
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [notice, setNotice] = useState<Notice>(null);
  const [stepForm, setStepForm] = useState<{ row: StepRow | null } | null>(null);
  const [addingTransition, setAddingTransition] = useState(false);

  const failed = useCallback(
    (error: ApiError) => {
      if (error.kind === "unauthenticated") return router.replace("/login");
      setNotice({ tone: "error", text: userMessage(error, content) });
    },
    [router, content],
  );

  const reload = useCallback(async () => {
    const [detail, choices] = await Promise.all([workflowApi.get(id), workflowApi.choices()]);
    if (detail.ok && choices.ok) return setLoad({ status: "ready", detail: detail.data, choices: translated(choices.data, content) });
    const error = !detail.ok ? detail.error : !choices.ok ? choices.error : null;
    if (error?.kind === "unauthenticated") return router.replace("/login");
    if (error?.kind === "forbidden") return setLoad({ status: "denied" });
    if (error?.kind === "not_found") return setLoad({ status: "missing" });
    setLoad({ status: "unavailable", message: error ? userMessage(error, content) : content.unavailable });
  }, [id, content, router]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void reload();
  }, [reload]);

  // كل تعديل يعيد التعريف كاملاً بمشاكله، فتتحدث اللوحة مباشرة.
  const applied = (result: ApiResult<DefinitionDetail | undefined>, text: string) => {
    if (!result.ok) return failed(result.error), false;
    setNotice({ tone: "success", text });
    void reload();
    return true;
  };

  if (load.status === "loading") {
    return (
      <section className={shell.panel}>
        <p className={forms.hint} role="status">
          <LoaderCircle className={shell.spinner} size={18} aria-hidden /> {content.loading}
        </p>
      </section>
    );
  }
  if (load.status === "denied") return <Denied text={content.denied} />;
  if (load.status === "missing") return <Denied text={content.notFound} />;
  if (load.status === "unavailable") {
    return (
      <section className={shell.panel} role="alert">
        <p className={forms.error}>{load.message}</p>
        <button type="button" className={shell.secondaryButton} onClick={() => void reload()}>
          {content.retry}
        </button>
      </section>
    );
  }

  const { detail, choices } = load;
  const draft = detail.status === "DRAFT";
  const name = localName(detail, locale);
  const label = (list: { value: string; label: string }[], value: string) => list.find((row) => row.value === value)?.label ?? value;
  const stepName = (stepId: number) => {
    const step = detail.steps.find((row) => row.id === stepId);
    return step ? localName(step, locale) : `#${stepId}`;
  };
  const subject = subjectName(content, detail.subject_type,
    choices.subjects.find((row) => row.key === detail.subject_type)?.label ?? detail.subject_type);

  return (
    <>
      <section className={shell.panel}>
        <p>
          <Link href="/workflows" className={forms.linkButton}>
            {content.back}
          </Link>
        </p>
        <div className={forms.rowText}>
          <span className={forms.rowValue}>{name}</span>
          <span className={forms.rowType} dir="ltr">
            {detail.code} · v{detail.version}
          </span>
          <span className={forms.rowMeta}>
            {content.subject}: {subject}
          </span>
          <span className={draft ? forms.badgeInactive : forms.badgeActive}>{content.status[detail.status]}</span>
        </div>
        {notice ? (
          <p className={notice.tone === "success" ? forms.success : forms.error} role={notice.tone === "success" ? "status" : "alert"}>
            {notice.text}
          </p>
        ) : null}
        {draft ? (
          <>
            <h2 className={shell.settingsTitle}>{content.problems}</h2>
            {detail.problems.length === 0 ? (
              <p className={forms.success}>
                <CircleCheck size={16} aria-hidden /> {content.noProblems}
              </p>
            ) : (
              <ul className={forms.list}>
                {detail.problems.map((problem, index) => (
                  <li key={`${problem.code}-${problem.ref}-${index}`} className={forms.error}>
                    <TriangleAlert size={14} aria-hidden /> {problem.message}
                  </li>
                ))}
              </ul>
            )}
            <div className={forms.formActions}>
              <button
                type="button"
                className={forms.primaryButton}
                disabled={detail.problems.length > 0}
                onClick={async () => {
                  if (!window.confirm(content.confirmPublish.replace("{name}", name))) return;
                  applied(await workflowApi.publish(id), content.published);
                }}
              >
                {content.publish}
              </button>
              <button
                type="button"
                className={shell.secondaryButton}
                onClick={async () => {
                  if (!window.confirm(content.confirmDeleteDraft.replace("{name}", name))) return;
                  const result = await workflowApi.deleteDraft(id);
                  if (result.ok) router.push("/workflows");
                  else failed(result.error);
                }}
              >
                {content.deleteDraft}
              </button>
            </div>
          </>
        ) : (
          <>
            <p className={forms.hint}>{content.readOnly.replace("{status}", content.status[detail.status])}</p>
            <button
              type="button"
              className={forms.primaryButton}
              onClick={async () => {
                const result = await workflowApi.newVersion(id);
                if (result.ok) router.push(`/workflows/${result.data.id}`);
                else failed(result.error);
              }}
            >
              {content.newVersion}
            </button>
          </>
        )}
      </section>

      <Settings content={content} detail={detail} draft={draft}
        onSave={async (values) => applied(await workflowApi.rename(id, values), content.saved)} />

      <section className={shell.panel}>
        <h2 className={shell.settingsTitle}>{content.steps}</h2>
        {detail.steps.length === 0 ? <p className={forms.empty}>{content.noSteps}</p> : null}
        <ul className={forms.list}>
          {detail.steps.map((step) => (
            <li key={step.id} className={forms.row}>
              {stepForm?.row?.id === step.id ? (
                <StepForm content={content} choices={choices} row={step} onCancel={() => setStepForm(null)}
                  onSubmit={async (values) => {
                    const result = await workflowApi.updateStep(id, step.id, values);
                    if (result.ok) {
                      setStepForm(null);
                      applied(result, content.saved);
                    }
                    return result;
                  }} />
              ) : (
                <>
                  <div className={forms.rowText}>
                    <span className={forms.rowValue}>{localName(step, locale)}</span>
                    <span className={forms.rowType} dir="ltr">
                      {step.code}
                    </span>
                    <span className={forms.rowMeta}>{label(choices.step_types, step.step_type)}</span>
                    <span className={forms.rowMeta}>
                      {content.fields.assignment_strategy}: {label(choices.strategies, step.assignment_strategy)}
                      {step.unit ? ` — ${localName(step.unit, locale)}` : ""}
                      {step.position ? ` — ${localName(step.position, locale)}` : ""}
                      {step.position_kind ? ` — ${localName(step.position_kind, locale)}` : ""}
                    </span>
                    {step.escalate_own ? <span className={forms.rowMeta}>{content.escalates}</span> : null}
                    {step.due_days ? (
                      <span className={forms.rowMeta}>
                        {content.fields.due_days}: {step.due_days}
                      </span>
                    ) : null}
                  </div>
                  {draft ? (
                    <div className={forms.rowActions}>
                      <button type="button" className={forms.linkButton} onClick={() => setStepForm({ row: step })}>
                        {content.edit}
                      </button>
                      <button
                        type="button"
                        className={forms.linkButton}
                        onClick={async () => {
                          if (detail.transitions.some((row) => row.from_step === step.id || row.to_step === step.id)) {
                            return setNotice({ tone: "error", text: content.stepHasTransitions });
                          }
                          if (!window.confirm(content.confirmDeleteStep.replace("{name}", localName(step, locale)))) return;
                          applied(await workflowApi.deleteStep(id, step.id), content.removed);
                        }}
                      >
                        {content.remove}
                      </button>
                    </div>
                  ) : null}
                </>
              )}
            </li>
          ))}
        </ul>
        {draft ? (
          stepForm && stepForm.row === null ? (
            <StepForm content={content} choices={choices} row={null} onCancel={() => setStepForm(null)}
              onSubmit={async (values) => {
                const result = await workflowApi.addStep(id, values);
                if (result.ok) {
                  setStepForm(null);
                  applied(result, content.saved);
                }
                return result;
              }} />
          ) : (
            <button type="button" className={forms.primaryButton} onClick={() => setStepForm({ row: null })}>
              <Plus size={18} aria-hidden />
              {content.addStep}
            </button>
          )
        ) : null}
      </section>

      <section className={shell.panel}>
        <h2 className={shell.settingsTitle}>{content.transitions}</h2>
        {detail.transitions.length === 0 ? <p className={forms.empty}>{content.noTransitions}</p> : null}
        <ul className={forms.list}>
          {detail.transitions.map((row) => (
            <li key={row.id} className={forms.row}>
              <div className={forms.rowText}>
                <span className={forms.rowValue}>
                  {stepName(row.from_step)} ← {label(choices.actions, row.action)} ← {stepName(row.to_step)}
                </span>
                {row.requires_comment ? <span className={forms.rowMeta}>{content.fields.requires_comment}</span> : null}
                {row.conditions ? (
                  <span className={forms.rowMeta}>
                    {row.conditions} {content.conditions}
                  </span>
                ) : null}
              </div>
              {draft ? (
                <div className={forms.rowActions}>
                  <label className={forms.rowMeta}>
                    <input
                      type="checkbox"
                      checked={row.requires_comment}
                      onChange={async (event) =>
                        applied(await workflowApi.updateTransition(id, row.id, { requires_comment: event.target.checked }), content.saved)
                      }
                    />{" "}
                    {content.fields.requires_comment}
                  </label>
                  <button type="button" className={forms.linkButton}
                    onClick={async () => applied(await workflowApi.deleteTransition(id, row.id), content.removed)}>
                    {content.remove}
                  </button>
                </div>
              ) : null}
            </li>
          ))}
        </ul>
        {draft ? (
          addingTransition ? (
            <TransitionForm content={content} choices={choices} detail={detail} locale={locale} onCancel={() => setAddingTransition(false)}
              onSubmit={async (values) => {
                const result = await workflowApi.addTransition(id, values);
                if (result.ok) {
                  setAddingTransition(false);
                  applied(result, content.saved);
                }
                return result;
              }} />
          ) : (
            <button type="button" className={forms.primaryButton} onClick={() => setAddingTransition(true)}>
              <Plus size={18} aria-hidden />
              {content.addTransition}
            </button>
          )
        ) : null}
        <p className={forms.hint}>{content.conditionsNote}</p>
      </section>
    </>
  );
}

type Submit = (values: Record<string, string | number | boolean | null>) => Promise<ApiResult<DefinitionDetail>>;

function useFormErrors(content: Content) {
  const [error, setError] = useState<ApiError | null>(null);
  const errors = error?.kind === "validation" ? error.fields : {};
  const general = error && error.kind !== "validation" ? [userMessage(error, content)] : error?.kind === "validation" && error.detail ? [error.detail] : [];
  return { setError, errors, general };
}

function Actions({ content, general, onCancel }: { content: Content; general: string[]; onCancel: () => void }) {
  return (
    <>
      {general.length ? (
        <p className={forms.error} role="alert">
          {general.join(" ")}
        </p>
      ) : null}
      <div className={forms.formActions}>
        <button type="submit" className={forms.primaryButton}>
          {content.save}
        </button>
        <button type="button" className={shell.secondaryButton} onClick={onCancel}>
          {content.cancel}
        </button>
      </div>
    </>
  );
}

function StepForm({ content, choices, row, onCancel, onSubmit }: {
  content: Content;
  choices: Choices;
  row: StepRow | null;
  onCancel: () => void;
  onSubmit: Submit;
}) {
  const [input, setInput] = useState<Record<string, string>>({
    code: row?.code ?? "",
    name_ar: row?.name_ar ?? "",
    name_en: row?.name_en ?? "",
    step_type: row?.step_type ?? "NORMAL",
    assignment_strategy: row?.assignment_strategy ?? "NONE",
    unit: row?.unit ? String(row.unit.id) : "",
    position: row?.position ? String(row.position.id) : "",
    position_kind: row?.position_kind ? String(row.position_kind.id) : "",
    due_days: row?.due_days ? String(row.due_days) : "",
    order: String(row?.order ?? 0),
    escalate_own: row?.escalate_own ? "true" : "",
  });
  const { setError, errors, general } = useFormErrors(content);
  const needs = seatNeeds(input.assignment_strategy);
  const set = (name: string) => (event: { target: { value: string } }) => setInput({ ...input, [name]: event.target.value });
  const fieldError = (name: string) => (errors[name] ? <small className={forms.fieldError}>{errors[name].join(" ")}</small> : null);

  async function submit(event: FormEvent) {
    event.preventDefault();
    setError(null);
    const result = await onSubmit(stepValues(input, row === null));
    if (!result.ok) setError(result.error);
  }

  const select = (name: string, options: { value: string; label: string }[], ltr = false) => (
    <label className={forms.field}>
      <span>{content.fields[name as keyof Content["fields"]]}</span>
      <select value={input[name]} onChange={set(name)} dir={ltr ? "ltr" : undefined} aria-invalid={!!errors[name] || undefined}>
        {options.map((option) => (
          <option key={option.value} value={option.value}>
            {option.label}
          </option>
        ))}
      </select>
      {fieldError(name)}
    </label>
  );
  const text = (name: string, ltr = false, type = "text") => (
    <label className={forms.field}>
      <span>{content.fields[name as keyof Content["fields"]]}</span>
      <input type={type} value={input[name]} onChange={set(name)} dir={ltr ? "ltr" : undefined} aria-invalid={!!errors[name] || undefined} />
      {fieldError(name)}
    </label>
  );

  return (
    <form className={forms.form} onSubmit={submit} noValidate>
      {row === null ? text("code", true) : <p className={forms.rowType} dir="ltr">{row.code}</p>}
      {text("name_ar")}
      {text("name_en", true)}
      {select("step_type", choices.step_types)}
      {select("assignment_strategy", choices.strategies)}
      {needs.unit ? select("unit", [{ value: "", label: content.choose }, ...choices.units.map((u) => ({ value: String(u.id), label: u.name_ar || u.name_en }))]) : null}
      {needs.position
        ? select("position", [{ value: "", label: content.choose }, ...choices.positions.map((p) => ({ value: String(p.id), label: p.name_ar || p.name_en }))])
        : null}
      {needs.kind
        ? select("position_kind", [{ value: "", label: content.choose }, ...choices.position_kinds.map((k) => ({ value: String(k.id), label: k.name_ar || k.name_en }))])
        : null}
      {input.assignment_strategy === ESCALATING_STRATEGY ? (
        <label className={forms.rowMeta}>
          <input type="checkbox" checked={input.escalate_own === "true"}
            onChange={(event) => setInput({ ...input, escalate_own: event.target.checked ? "true" : "" })} />{" "}
          {content.escalate}
        </label>
      ) : null}
      {text("due_days", true, "number")}
      {text("order", true, "number")}
      <Actions content={content} general={general} onCancel={onCancel} />
    </form>
  );
}

function TransitionForm({ content, choices, detail, locale, onCancel, onSubmit }: {
  content: Content;
  choices: Choices;
  detail: DefinitionDetail;
  locale: Locale;
  onCancel: () => void;
  onSubmit: Submit;
}) {
  const [input, setInput] = useState({ from_step: "", to_step: "", action: "", requires_comment: false });
  const { setError, errors, general } = useFormErrors(content);
  const steps = [{ value: "", label: content.choose }, ...detail.steps.map((step) => ({ value: String(step.id), label: localName(step, locale) }))];

  async function submit(event: FormEvent) {
    event.preventDefault();
    setError(null);
    const result = await onSubmit({
      from_step: input.from_step ? Number(input.from_step) : null,
      to_step: input.to_step ? Number(input.to_step) : null,
      action: input.action || null,
      requires_comment: input.requires_comment,
    });
    if (!result.ok) setError(result.error);
  }

  const select = (name: "from_step" | "to_step" | "action", options: { value: string; label: string }[]) => (
    <label className={forms.field}>
      <span>{content.fields[name]}</span>
      <select value={input[name]} onChange={(event) => setInput({ ...input, [name]: event.target.value })} aria-invalid={!!errors[name] || undefined}>
        {options.map((option) => (
          <option key={option.value} value={option.value}>
            {option.label}
          </option>
        ))}
      </select>
      {errors[name] ? <small className={forms.fieldError}>{errors[name].join(" ")}</small> : null}
    </label>
  );

  return (
    <form className={forms.form} onSubmit={submit} noValidate>
      {select("from_step", steps)}
      {select("action", [{ value: "", label: content.choose }, ...choices.actions])}
      {select("to_step", steps)}
      <label className={forms.rowMeta}>
        <input type="checkbox" checked={input.requires_comment} onChange={(event) => setInput({ ...input, requires_comment: event.target.checked })} />{" "}
        {content.fields.requires_comment}
      </label>
      <Actions content={content} general={general} onCancel={onCancel} />
    </form>
  );
}

function Settings({ content, detail, draft, onSave }: {
  content: Content;
  detail: DefinitionDetail;
  draft: boolean;
  onSave: (values: { withdraw_policy: string; past_handlers_see: boolean }) => Promise<unknown>;
}) {
  const [policy, setPolicy] = useState(detail.withdraw_policy);
  const [past, setPast] = useState(detail.past_handlers_see);
  const policies = content.policies as Record<string, string>;
  const changed = policy !== detail.withdraw_policy || past !== detail.past_handlers_see;

  return (
    <section className={shell.panel}>
      <h2 className={shell.settingsTitle}>{content.settings}</h2>
      <label className={forms.field}>
        <span>{content.withdrawPolicy}</span>
        <select value={policy} disabled={!draft} onChange={(event) => setPolicy(event.target.value)}>
          {Object.keys(policies).map((value) => (
            <option key={value} value={value}>
              {policies[value]}
            </option>
          ))}
        </select>
      </label>
      <label className={forms.rowMeta}>
        <input type="checkbox" checked={past} disabled={!draft} onChange={(event) => setPast(event.target.checked)} /> {content.pastHandlers}
      </label>
      {draft ? (
        <div className={forms.formActions}>
          <button type="button" className={forms.primaryButton} disabled={!changed}
            onClick={() => void onSave({ withdraw_policy: policy, past_handlers_see: past })}>
            {content.saveSettings}
          </button>
        </div>
      ) : null}
    </section>
  );
}
