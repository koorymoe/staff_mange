import Link from "next/link";

import { Icon, type IconName } from "./Icon";

export { PageHeader } from "./PageHeader";

export function Card({ title, description, actions, children, flush }: {
  title?: React.ReactNode;
  description?: React.ReactNode;
  actions?: React.ReactNode;
  children: React.ReactNode;
  /** No inner padding: for a table that runs edge to edge. */
  flush?: boolean;
}) {
  return (
    <section className="card">
      {(title || actions) && (
        <div className="card-head">
          <div>
            {title && <h2>{title}</h2>}
            {description && <p>{description}</p>}
          </div>
          {actions}
        </div>
      )}
      <div className={flush ? "card-body flush" : "card-body"}>{children}</div>
    </section>
  );
}

export function Stat({ label, value, icon, tone = "green", href }: {
  label: string;
  value: React.ReactNode;
  icon: IconName;
  tone?: "green" | "gold" | "red" | "blue";
  href?: string;
}) {
  const body = (
    <>
      <span className={`stat-icon ${tone}`}>
        <Icon name={icon} size={20} />
      </span>
      <span className="stat-value">{value}</span>
      <span className="stat-label">{label}</span>
    </>
  );
  return href ? (
    <Link className="stat" href={href}>
      {body}
    </Link>
  ) : (
    <div className="stat">{body}</div>
  );
}

export function Badge({ tone, children }: { tone: "green" | "gold" | "red" | "gray" | "blue"; children: React.ReactNode }) {
  return <span className={`badge ${tone}`}>{children}</span>;
}

export function Empty({ icon = "box", children }: { icon?: IconName; children: React.ReactNode }) {
  return (
    <div className="empty">
      <Icon name={icon} size={28} />
      <p>{children}</p>
    </div>
  );
}

/** A code like 13401-001, kept left to right inside Arabic text. */
export function Code({ children }: { children: React.ReactNode }) {
  return <bdi className="code">{children}</bdi>;
}
