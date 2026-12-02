"use client";

import { LoaderCircle } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import { organisationApi, type Position } from "@/lib/organisation";
import { localName, requestsApi, type RequestDetail } from "@/lib/requests";
import { ItemsTable } from "../../requests/ItemPicker";
import { actionProblem, isOverdue, requestIdOf, tasksApi, type OfferedAction, type TaskDetail } from "@/lib/tasks";
import { userMessage } from "@/lib/users";
import forms from "../../contact-methods/contact-methods.module.css";
import shell from "../../home.module.css";
import { formatDate } from "../../requests/shared";
import { TasksFrame, type Content, type PageProps } from "../shared";

type Load =
  | { status: "loading" }
  | { status: "missing" }
  | { status: "unavailable"; message: string }
  | { status: "ready"; task: TaskDetail; request: RequestDetail | null };

export default function TaskView({ id, ...props }: PageProps & { id: number }) {
  return (
    <TasksFrame {...props} crumb={`#${id}`}>
      <Handle id={id} content={props.dictionary.inbox} requestText={props.dictionary.myRequests} locale={props.locale} />
    </TasksFrame>
  );
}

function Handle({ id, content, requestText, locale }: {
  id: number;
  content: Content;
  requestText: Dictionary["myRequests"];
  locale: Locale;
}) {
  const router = useRouter();
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [error, setError] = useState<string | null>(null);
  const [panel, setPanel] = useState<"none" | "reassign" | "cancel">("none");

  const reload = useCallback(async () => {
    const task = await tasksApi.get(id);
    if (!task.ok) {
      if (task.error.kind === "unauthenticated") return router.replace("/login");
      if (task.error.kind === "not_found") return setLoad({ status: "missing" });
      return setLoad({ status: "unavailable", message: userMessage(task.error, content) });
    }
    const requestId = requestIdOf(task.data);
    const request = requestId ? await requestsApi.get(requestId) : null;
    setLoad({ status: "ready", task: task.data, request: request?.ok ? request.data : null });
  }, [id, content, router]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void reload();
  }, [reload]);

  // بعد أي إجراء ناجح تخرج المهمة من يده غالباً: يعود إلى الصندوق.
  const finished = () => router.push("/tasks");
  const failed = (failure: ApiError) => {
    if (failure.kind === "unauthenticated") return router.replace("/login");
    setError(userMessage(failure, content));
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
  if (load.status === "missing" || load.status === "unavailable") {
    return (
      <section className={shell.panel} role="alert">
        <p className={forms.error}>{load.status === "missing" ? content.notFound : load.message}</p>
        <Link href="/tasks" className={forms.linkButton}>
          {content.back}
        </Link>
      </section>
    );
  }

  const { task, request } = load;
  const requestId = requestIdOf(task);

  return (
    <>
      <section className={shell.panel}>
        <p>
          <Link href="/tasks" className={forms.linkButton}>
            {content.back}
          </Link>
        </p>
        <div className={forms.rowText}>
          <span className={forms.rowValue}>{request?.title ?? `${localName(task.run.definition, locale)} #${task.run.subject_id}`}</span>
          {request ? (
            <span className={forms.rowMeta}>
              {localName(request.request_type, locale)} · {localName(request.organisation_unit, locale)}
            </span>
          ) : null}
          <span className={forms.rowMeta}>
            {localName(task.step, locale)} · {content.arrived}: {formatDate(task.opened_at, locale)}
            {task.due_at ? ` · ${content.due}: ${formatDate(task.due_at, locale)}` : ""}
          </span>
          {task.status === "BLOCKED" ? <span className={forms.badgeInactive}>{content.blocked}</span> : null}
          {task.status !== "BLOCKED" && isOverdue(task) ? <span className={forms.badgeInactive}>{content.overdue}</span> : null}
        </div>
        {request ? <ItemsTable content={requestText} items={request.items} /> : null}
        {request ? <p style={{ whiteSpace: "pre-wrap" }}>{request.body}</p> : null}
        {requestId ? (
          <Link href={`/requests/${requestId}`} className={forms.linkButton}>
            {content.openRequest}
          </Link>
        ) : null}
        {error ? (
          <p className={forms.error} role="alert">
            {error}
          </p>
        ) : null}
      </section>

      <section className={shell.panel}>
        {task.available_actions.length === 0 ? (
          <p className={forms.hint}>{content.noActions}</p>
        ) : (
          <ActionForm content={content} actions={task.available_actions} labels={requestText.actions}
            onSubmit={async (action, comment) => {
              setError(null);
              const result = await tasksApi.act(task.id, action, comment);
              if (result.ok) finished();
              else failed(result.error);
            }} />
        )}
        {task.status === "BLOCKED" ? (
          <button type="button" className={shell.secondaryButton}
            onClick={async () => {
              const result = await tasksApi.retry(task.id);
              if (result.ok) void reload();
              else failed(result.error);
            }}>
            {content.retryTask}
          </button>
        ) : null}
        <div className={forms.formActions}>
          {task.can_reassign ? (
            <button type="button" className={shell.secondaryButton} onClick={() => setPanel(panel === "reassign" ? "none" : "reassign")}>
              {content.reassign}
            </button>
          ) : null}
          {task.can_cancel ? (
            <button type="button" className={shell.secondaryButton} onClick={() => setPanel(panel === "cancel" ? "none" : "cancel")}>
              {content.cancelRun}
            </button>
          ) : null}
        </div>
        {panel === "reassign" ? (
          <ReassignForm content={content} locale={locale} onCancel={() => setPanel("none")}
            onSubmit={async (position, reason) => {
              const result = await tasksApi.reassign(task.id, { position, unit: null, reason });
              if (result.ok) finished();
              else failed(result.error);
            }} />
        ) : null}
        {panel === "cancel" ? (
          <ReasonForm content={content} label={content.cancelRun} onCancel={() => setPanel("none")}
            onSubmit={async (reason) => {
              if (!window.confirm(content.confirmCancel)) return;
              const result = await tasksApi.cancelRun(task.run.id, reason);
              if (result.ok) finished();
              else failed(result.error);
            }} />
        ) : null}
      </section>

      {request ? (
        <section className={shell.panel}>
          <h2 className={shell.settingsTitle}>{requestText.history}</h2>
          <ol className={forms.list}>
            {request.history.map((event, index) => (
              <li key={`${event.at}-${index}`} className={forms.row}>
                <div className={forms.rowText}>
                  <span className={forms.rowValue}>
                    {event.action
                      ? requestText.actions[event.action as keyof Dictionary["myRequests"]["actions"]] ?? event.action
                      : requestText.events[event.event as keyof Dictionary["myRequests"]["events"]] ?? event.event}
                  </span>
                  <span className={forms.rowMeta}>
                    {event.actor ? `${event.actor} · ` : ""}
                    {formatDate(event.at, locale)}
                  </span>
                  {event.comment ? <span className={forms.rowMeta}>{event.comment}</span> : null}
                </div>
              </li>
            ))}
          </ol>
        </section>
      ) : null}
    </>
  );
}

function ActionForm({ content, actions, labels, onSubmit }: {
  content: Content;
  actions: OfferedAction[];
  labels: Dictionary["myRequests"]["actions"];
  onSubmit: (action: string, comment: string) => Promise<void>;
}) {
  const [comment, setComment] = useState("");
  const [problem, setProblem] = useState<string | null>(null);
  const needsComment = actions.some((action) => action.requires_comment);
  // الخادم يرسل اسم الإجراء بالإنكليزية؛ نعرضه بلغة الواجهة متى كان معروفاً
  const labelOf = (action: OfferedAction) => labels[action.action as keyof typeof labels] ?? action.label;

  async function take(action: OfferedAction) {
    if (actionProblem(action, comment)) return setProblem(content.commentRequired);
    if (!window.confirm(content.confirmAction.replace("{action}", labelOf(action)))) return;
    setProblem(null);
    await onSubmit(action.action, comment.trim());
  }

  return (
    <div className={forms.form}>
      <label className={forms.field}>
        <span>
          {content.comment}
          {needsComment ? " *" : ""}
        </span>
        <textarea rows={3} maxLength={2000} value={comment} onChange={(event) => setComment(event.target.value)} aria-invalid={!!problem || undefined} />
        {problem ? <small className={forms.fieldError}>{problem}</small> : null}
      </label>
      <div className={forms.formActions}>
        {actions.map((action) => (
          <button key={action.action} type="button" className={action.action === "APPROVE" ? forms.primaryButton : shell.secondaryButton}
            onClick={() => void take(action)}>
            {labelOf(action)}
            {action.requires_comment ? " *" : ""}
          </button>
        ))}
      </div>
    </div>
  );
}

function ReasonForm({ content, label, onCancel, onSubmit, children }: {
  content: Content;
  label: string;
  onCancel: () => void;
  onSubmit: (reason: string) => Promise<void>;
  children?: React.ReactNode;
}) {
  const [reason, setReason] = useState("");
  const [problem, setProblem] = useState<string | null>(null);

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (!reason.trim()) return setProblem(content.reasonRequired);
    setProblem(null);
    await onSubmit(reason.trim());
  }

  return (
    <form className={forms.form} onSubmit={submit} noValidate>
      {children}
      <label className={forms.field}>
        <span>{content.reason}</span>
        <textarea rows={2} maxLength={500} value={reason} onChange={(event) => setReason(event.target.value)} aria-invalid={!!problem || undefined} />
        {problem ? <small className={forms.fieldError}>{problem}</small> : null}
      </label>
      <div className={forms.formActions}>
        <button type="submit" className={forms.primaryButton}>
          {label}
        </button>
        <button type="button" className={shell.secondaryButton} onClick={onCancel}>
          {content.cancel}
        </button>
      </div>
    </form>
  );
}

function ReassignForm({ content, locale, onCancel, onSubmit }: {
  content: Content;
  locale: Locale;
  onCancel: () => void;
  onSubmit: (position: number, reason: string) => Promise<void>;
}) {
  const [positions, setPositions] = useState<Position[]>([]);
  const [position, setPosition] = useState("");
  const [problem, setProblem] = useState<string | null>(null);

  useEffect(() => {
    void organisationApi.positions().then((result) => {
      if (result.ok) setPositions(result.data.filter((row) => row.is_active));
    });
  }, []);

  return (
    <>
      <p className={forms.hint}>{content.reassignHint}</p>
      <ReasonForm content={content} label={content.reassign} onCancel={onCancel}
        onSubmit={async (reason) => {
          if (!position) return setProblem(content.choose);
          setProblem(null);
          await onSubmit(Number(position), reason);
        }}>
        <label className={forms.field}>
          <span>{content.position}</span>
          <select value={position} onChange={(event) => setPosition(event.target.value)} aria-invalid={!!problem || undefined}>
            <option value="">{content.choose}</option>
            {positions.map((row) => (
              <option key={row.id} value={row.id}>
                {localName(row, locale)}
              </option>
            ))}
          </select>
          {problem ? <small className={forms.fieldError}>{problem}</small> : null}
        </label>
      </ReasonForm>
    </>
  );
}
