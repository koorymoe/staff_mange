"use client";

// نمط «إضافة شهادة» المشترك لكل نماذج الإضافة والتعديل في النظام.
import { X, type LucideIcon } from "lucide-react";
import type { FormEvent, ReactNode } from "react";
import items from "@/app/administration/hr/items.module.css";
import forms from "@/app/contact-methods/contact-methods.module.css";

export function Group({ number, icon: Icon, title, hint, children }: { number: number; icon: LucideIcon; title: string; hint?: string; children: ReactNode }) {
  return (
    <section className={items.formGroup}>
      <h4><b>{number}</b><span><Icon size={18} aria-hidden /> {title}</span></h4>
      {hint ? <p className={items.blockHint}>{hint}</p> : null}
      <div className={items.grid3}>{children}</div>
    </section>
  );
}

export function Field({ icon: Icon, label, error, hint, wide, children }: {
  icon: LucideIcon; label: string; error?: string[] | string; hint?: ReactNode; wide?: boolean; children: ReactNode;
}) {
  const message = Array.isArray(error) ? error.join(" ") : error;
  return (
    <label className={`${items.field} ${wide ? items.wide : ""}`}>
      <span><i className={items.labelIcon} aria-hidden><Icon size={14} /></i> {label}</span>
      {children}
      {hint ? <small className={forms.hint}>{hint}</small> : null}
      {message ? <small className={forms.fieldError}>{message}</small> : null}
    </label>
  );
}

export function Choice({ icon: Icon, label, children }: { icon?: LucideIcon; label: ReactNode; children: ReactNode }) {
  return <label className={items.choice}>{children}{Icon ? <Icon size={14} aria-hidden /> : null} {label}</label>;
}

export function QualForm({ title, icon: Icon, onSubmit, onCancel, cancel, submit, disabled, general, children }: {
  title: string; icon: LucideIcon; onSubmit: (event: FormEvent) => void; onCancel?: () => void; cancel?: string; submit: ReactNode;
  disabled?: boolean; general?: ReactNode; children: ReactNode;
}) {
  return (
    <form className={`${items.editor} ${items.qualForm}`} onSubmit={onSubmit} noValidate>
      <header className={items.editorHead}>
        <span className={items.editorIcon} aria-hidden><Icon size={18} /></span>
        <h3>{title}</h3>
        {onCancel ? <button type="button" className={items.iconButton} onClick={onCancel} aria-label={cancel}><X size={16} /></button> : null}
      </header>
      <div className={items.body}>{children}</div>
      {general ? (typeof general === "string" ? <p className={forms.error} role="alert">{general}</p> : general) : null}
      <footer className={items.editorFoot}>
        {onCancel ? <button type="button" className={forms.linkButton} onClick={onCancel}><X size={16} aria-hidden /> {cancel}</button> : <span />}
        <button type="submit" className={forms.primaryButton} disabled={disabled}>{submit}</button>
      </footer>
    </form>
  );
}
