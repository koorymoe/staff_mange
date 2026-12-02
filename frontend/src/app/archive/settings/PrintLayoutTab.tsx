"use client";

import { FONTS } from "@/lib/fonts";
import { ArrowDown, ArrowUp, Check, ChevronDown, Printer, FileText, Image as ImageIcon, ListOrdered, PanelBottom, PanelTop, Plus, QrCode, Save, Star, Trash2 } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import type { Locale } from "@/i18n/dictionaries";
import { archiveMessage } from "@/lib/archive";
import { DEFAULT_LAYOUT, PRINT_FIELDS, printLayoutsApi, type LayoutConfig, type PrintField, type PrintLayout } from "@/lib/print-layout";
import forms from "../../contact-methods/contact-methods.module.css";
import shell from "../../home.module.css";
import PrintPaper, { Editable, type PaperData } from "../../print/archive/PrintPaper";
import RichEditor from "@/components/editor/RichEditor";
import styles from "../archive.module.css";
import type { Content } from "../shared";

// --- تصميم ورقة طباعة الكتاب: إعدادات على اليمين، ومعاينة مباشرة بنفس ورقة الطباعة على اليسار ---

const T = {
  logo: "الشعار", show: "إظهار", position: "المكان", size: "الحجم", right: "يمين", center: "وسط", left: "يسار",
  header: "رأس الورقة", headerHint: "سطر في كل خانة؛ اتركها فارغة إن لم تردها.", college: "اسم الكلية وكلمة «الأرشيف» بالوسط",
  qr: "الباركود (QR)", caption: "الجملة بجانبه", footer: "تذييل الورقة", footerHint: "سطر اختياري مثل العنوان أو الهاتف.",
  look: "الورقة والخط", paper: "حجم الورق", font: "حجم الخط", family: "نوع الخط", systemFont: "خط النظام المعتاد", lines: "تباعد الأسطر",
  mm: "ملم", hidden: "مخفي", namePlaceholder: "مثال: الورقة الرسمية", linePlaceholder: "سطر في كل سطر…", up: "أعلى", down: "أسفل",
  fieldsHint: "فعّل الحقل ليظهر في جدول الورقة، ورتّبه بالأسهم.", margin: "الهامش", accent: "لون العناوين والخطوط",
  watermark: "علامة مائية (اسم الطابع والوقت)", files: "قائمة المرفقات", fields: "حقول الجدول",
  name: "اسم القالب", makeDefault: "القالب الافتراضي للطباعة", save: "حفظ القالب", saved: "حُفظ القالب.",
  newLayout: "قالب جديد", isDefault: "الافتراضي", remove: "حذف", preview: "معاينة الورقة",
  intro: "هنا تصمّم الورقة التي يُطبع عليها الكتاب من زر «طباعة». القالب الافتراضي يُستعمل في كل طباعة.",
  sample: "كتاب تجريبي للمعاينة", none: "—",
};

export default function PrintLayoutTab({ content, locale }: { content: Content; locale: Locale }) {
  const [layouts, setLayouts] = useState<PrintLayout[] | null>(null);
  const [selected, setSelected] = useState<number | "new">("new");
  const [name, setName] = useState("");
  const [config, setConfig] = useState<LayoutConfig>(DEFAULT_LAYOUT);
  const [isDefault, setIsDefault] = useState(false);
  const [message, setMessage] = useState<{ tone: "ok" | "error"; text: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const [trial, setTrial] = useState({ subject: "", body: "" });

  const pick = useCallback((row: PrintLayout | null) => {
    setSelected(row ? row.id : "new");
    setName(row ? row.name : "");
    setConfig(row ? row.config : DEFAULT_LAYOUT);
    setIsDefault(row ? row.is_default : false);
    setMessage(null);
  }, []);

  const load = useCallback(async (focus?: number) => {
    const result = await printLayoutsApi.list();
    if (!result.ok) return setMessage({ tone: "error", text: archiveMessage(result.error, content.errors) });
    setLayouts(result.data.results);
    const row = result.data.results.find((item) => item.id === focus) ?? result.data.results.find((item) => item.is_default) ?? null;
    pick(row);
  }, [content.errors, pick]);

  useEffect(() => {
    const timer = window.setTimeout(() => void load(), 0);
    return () => window.clearTimeout(timer);
  }, [load]);

  const set = <K extends keyof LayoutConfig>(key: K, value: LayoutConfig[K]) => setConfig((current) => ({ ...current, [key]: value }));
  const part = <K extends "logo" | "header" | "qr">(key: K, value: Partial<LayoutConfig[K]>) =>
    setConfig((current) => ({ ...current, [key]: { ...current[key], ...value } }));

  function toggleField(field: PrintField) {
    set("fields", config.fields.includes(field) ? config.fields.filter((item) => item !== field) : [...config.fields, field]);
  }
  function move(field: PrintField, step: -1 | 1) {
    const list = [...config.fields];
    const at = list.indexOf(field);
    const to = at + step;
    if (at < 0 || to < 0 || to >= list.length) return;
    [list[at], list[to]] = [list[to], list[at]];
    set("fields", list);
  }

  async function save() {
    setBusy(true);
    const result = selected === "new" ? await printLayoutsApi.create(name.trim(), config, isDefault)
      : await printLayoutsApi.update(selected, name.trim(), config, isDefault);
    setBusy(false);
    if (!result.ok) {
      const detail = result.error.kind === "validation" ? Object.values(result.error.fields).flat().join(" ") : "";
      return setMessage({ tone: "error", text: detail || archiveMessage(result.error, content.errors) });
    }
    await load(result.data.id);
    setMessage({ tone: "ok", text: T.saved });
  }

  async function remove() {
    if (selected === "new") return;
    const result = await printLayoutsApi.remove(selected);
    if (!result.ok) {
      const detail = result.error.kind === "validation" ? Object.values(result.error.fields).flat().join(" ") : "";
      return setMessage({ tone: "error", text: detail || archiveMessage(result.error, content.errors) });
    }
    await load();
  }

  const label = (field: PrintField) => content.fields[field];
  const sample: PaperData = {
    collegeName: locale === "ar" ? "كلية الأسباط الجامعة" : "Alasbat University College", archiveTitle: content.title, subject: trial.subject || T.sample,
    rows: Object.fromEntries(PRINT_FIELDS.map((field) => [field, [label(field), field === "registry_number" ? "IN-2026-0001"
      : field.includes("date") || field.includes("_on") ? "2026/10/29" : T.none]])),
    level: null, body: trial.body || " ", signatory: null, summaryLabel: content.fields.summary,
    summary: locale === "ar" ? "ملخص الكتاب يظهر هنا." : "The letter summary appears here.",
    filesLabel: content.detail.attachments, files: ["scan-0001.pdf"], watermark: "مدير النظام · 2026/10/29", note: "",
    printed: locale === "ar" ? "طُبع بواسطة مدير النظام" : "Printed by the administrator", qrUrl: null,
  };

  // طباعة تجريبية: تُطبع الورقة المعاينة وحدها، ولا يُحفظ شيء ولا يُسجَّل كتاب
  const printTrial = () => {
    document.body.dataset.printing = "trial";
    const done = () => { delete document.body.dataset.printing; window.removeEventListener("afterprint", done); };
    window.addEventListener("afterprint", done);
    window.print();
  };

  if (layouts === null) return <p className={forms.hint}>{content.loading}</p>;

  return (
    <div className={styles.designer}>
      <p className={forms.hint}>{T.intro}</p>
      <div className={styles.designerBar} role="tablist">
        {layouts.map((row) => (
          <button key={row.id} type="button" role="tab" aria-selected={selected === row.id} onClick={() => pick(row)}>
            {row.is_default ? <Star size={13} aria-label={T.isDefault} /> : null} {row.name}
          </button>
        ))}
        <button type="button" role="tab" aria-selected={selected === "new"} onClick={() => pick(null)}><Plus size={14} aria-hidden /> {T.newLayout}</button>
      </div>

      <div className={styles.designerBody}>
        <form className={styles.designerForm} onSubmit={(event) => { event.preventDefault(); void save(); }}>
          <label className={styles.dzName}>
            <span>{T.name}</span>
            <input value={name} maxLength={100} required placeholder={T.namePlaceholder} onChange={(event) => setName(event.target.value)} />
          </label>

          <Section icon={<FileText size={16} />} title={T.look} open>
            <Row label={T.paper}>
              <Segmented value={config.paper} options={[["A4", "A4"], ["A5", "A5"]]} onChange={(value) => set("paper", value as "A4" | "A5")} />
            </Row>
            <Row label={T.family}>
              <select className={styles.dzSelect} value={config.font_family ?? ""} onChange={(event) => set("font_family", event.target.value)}>
                <option value="">{T.systemFont}</option>
                {FONTS.map((font) => <option key={font.key} value={font.key} style={{ fontFamily: font.stack }}>{font.label}</option>)}
              </select>
            </Row>
            <Row label={T.font}>
              <Slider value={config.font_size} min={10} max={18} unit="px" onChange={(value) => set("font_size", value)} />
            </Row>
            <Row label={T.lines}>
              <Segmented value={config.line_height ?? "1.8"} options={["1.2", "1.5", "1.8", "2", "2.5"].map((value) => [value, value])}
                onChange={(value) => set("line_height", value)} />
            </Row>
            <Row label={T.margin}>
              <Slider value={config.margin_mm} min={8} max={30} unit={T.mm} onChange={(value) => set("margin_mm", value)} />
            </Row>
            <Row label={T.accent}>
              <span className={styles.dzColor}>
                <input type="color" value={config.accent} aria-label={T.accent} onChange={(event) => set("accent", event.target.value)} />
                <code dir="ltr">{config.accent}</code>
              </span>
            </Row>
            <Row label={T.watermark}><Switch checked={config.watermark} label={T.watermark} onChange={(value) => set("watermark", value)} /></Row>
            <Row label={T.files}><Switch checked={config.show_files} label={T.files} onChange={(value) => set("show_files", value)} /></Row>
          </Section>

          <Section icon={<ImageIcon size={16} />} title={T.logo} badge={config.logo.show ? undefined : T.hidden}>
            <Row label={T.show}><Switch checked={config.logo.show} label={T.logo} onChange={(value) => part("logo", { show: value })} /></Row>
            {config.logo.show ? (
              <>
                <Row label={T.position}>
                  <Segmented value={config.logo.position} options={[["right", T.right], ["center", T.center], ["left", T.left]]}
                    onChange={(value) => part("logo", { position: value as LayoutConfig["logo"]["position"] })} />
                </Row>
                <Row label={T.size}><Slider value={config.logo.size} min={40} max={180} unit="px" onChange={(value) => part("logo", { size: value })} /></Row>
              </>
            ) : null}
          </Section>

          <Section icon={<PanelTop size={16} />} title={T.header}>
            <Row label={T.college}><Switch checked={config.header.show_college} label={T.college} onChange={(value) => part("header", { show_college: value })} /></Row>
            <p className={styles.dzHint}>{T.headerHint}</p>
            <div className={styles.dzSides}>
              {(["right", "center", "left"] as const).map((side) => (
                <label key={side}>
                  <span>{T[side]}</span>
                  <textarea rows={2} maxLength={400} value={config.header[side]} placeholder={T.linePlaceholder}
                    onChange={(event) => part("header", { [side]: event.target.value })} />
                </label>
              ))}
            </div>
          </Section>

          <Section icon={<QrCode size={16} />} title={T.qr} badge={config.qr.show ? undefined : T.hidden}>
            <Row label={T.show}><Switch checked={config.qr.show} label={T.qr} onChange={(value) => part("qr", { show: value })} /></Row>
            {config.qr.show ? (
              <>
                <Row label={T.position}>
                  <Segmented value={config.qr.position} options={[["right", T.right], ["left", T.left]]}
                    onChange={(value) => part("qr", { position: value as "right" | "left" })} />
                </Row>
                <Row label={T.size}><Slider value={config.qr.size} min={60} max={180} unit="px" onChange={(value) => part("qr", { size: value })} /></Row>
                <label className={styles.dzStack}>
                  <span>{T.caption}</span>
                  <input value={config.qr.caption} maxLength={120} onChange={(event) => part("qr", { caption: event.target.value })} />
                </label>
              </>
            ) : null}
          </Section>

          <Section icon={<PanelBottom size={16} />} title={T.footer}>
            <label className={styles.dzStack}>
              <span>{T.footerHint}</span>
              <textarea rows={2} maxLength={300} value={config.footer} placeholder={T.linePlaceholder} onChange={(event) => set("footer", event.target.value)} />
            </label>
          </Section>

          <Section icon={<ListOrdered size={16} />} title={T.fields} badge={`${config.fields.length}/${PRINT_FIELDS.length}`}>
            <p className={styles.dzHint}>{T.fieldsHint}</p>
            <ul className={styles.dzFields}>
              {[...config.fields, ...PRINT_FIELDS.filter((field) => !config.fields.includes(field))].map((field) => {
                const on = config.fields.includes(field);
                const at = config.fields.indexOf(field);
                return (
                  <li key={field} data-off={!on || undefined}>
                    <span className={styles.dzOrder}>{on ? at + 1 : "–"}</span>
                    <span className={styles.dzFieldName}>{label(field)}</span>
                    {on ? (
                      <span className={styles.dzMove}>
                        <button type="button" aria-label={T.up} disabled={at === 0} onClick={() => move(field, -1)}><ArrowUp size={14} /></button>
                        <button type="button" aria-label={T.down} disabled={at === config.fields.length - 1} onClick={() => move(field, 1)}><ArrowDown size={14} /></button>
                      </span>
                    ) : null}
                    <Switch checked={on} label={label(field)} onChange={() => toggleField(field)} />
                  </li>
                );
              })}
            </ul>
          </Section>

          <div className={styles.dzSave}>
            <label className={styles.dzDefault}>
              <Switch checked={isDefault} label={T.makeDefault} onChange={setIsDefault} /> {T.makeDefault}
            </label>
            {message ? <p className={message.tone === "ok" ? forms.success : forms.error} role={message.tone === "ok" ? "status" : "alert"}>
              {message.tone === "ok" ? <Check size={14} aria-hidden /> : null} {message.text}</p> : null}
            <div className={styles.dzActions}>
              {selected !== "new" ? <button type="button" className={shell.secondaryButton} onClick={() => void remove()}><Trash2 size={15} aria-hidden /> {T.remove}</button> : null}
              <button type="submit" className={forms.primaryButton} disabled={busy || !name.trim()}><Save size={15} aria-hidden /> {T.save}</button>
            </div>
          </div>
        </form>

        <div className={styles.designerPreview} aria-label={T.preview}>
          <strong>{T.preview}</strong>
          <div className={styles.trialBar}>
            <span>اضغط على أي نص منقّط بالورقة واكتب. الموضوع والنص هنا كتاب تجريبي لا يُحفظ.</span>
            <button type="button" className={shell.secondaryButton} onClick={printTrial}><Printer size={15} aria-hidden /> طباعة تجريبية</button>
          </div>
          <div className={`${styles.previewScale} trial-paper`} dir="rtl"><PrintPaper layout={config} data={sample} preview slots={{
            subject: <Editable value={trial.subject || T.sample} placeholder={T.sample} onChange={(text) => setTrial((d) => ({ ...d, subject: text.replace(/\n/g, " ") }))} />,
            body: <RichEditor value={trial.body} onChange={(body) => setTrial((d) => ({ ...d, body }))} fontFamily={config.font_family} label="نص تجريبي" placeholder="اكتب نص كتاب تجريبي…" />,
          }} edit={{
            header: (side, text) => part("header", { [side]: text }),
            footer: (text) => set("footer", text),
            caption: (text) => part("qr", { caption: text }),
          }} /></div>
        </div>
      </div>
    </div>
  );
}


// --- عناصر الواجهة: قسم قابل للطي، وصف (عنوان يمين وأداة يسار)، ومفتاح، وأزرار اختيار، ومنزلق بقيمته ---

function Section({ icon, title, badge, open, children }: { icon: React.ReactNode; title: string; badge?: string; open?: boolean; children: React.ReactNode }) {
  return (
    <details className={styles.dzSection} open={open}>
      <summary>
        <span className={styles.dzIcon} aria-hidden>{icon}</span>
        <span className={styles.dzTitle}>{title}</span>
        {badge ? <span className={styles.dzBadge}>{badge}</span> : null}
        <ChevronDown size={16} className={styles.dzChevron} aria-hidden />
      </summary>
      <div className={styles.dzBody}>{children}</div>
    </details>
  );
}

function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return <div className={styles.dzRow}><span className={styles.dzLabel}>{label}</span><div className={styles.dzControl}>{children}</div></div>;
}

function Switch({ checked, label, onChange }: { checked: boolean; label: string; onChange: (value: boolean) => void }) {
  return (
    <button type="button" role="switch" aria-checked={checked} aria-label={label} className={styles.dzSwitch} onClick={() => onChange(!checked)}>
      <span aria-hidden />
    </button>
  );
}

function Segmented({ value, options, onChange }: { value: string; options: string[][]; onChange: (value: string) => void }) {
  return (
    <span className={styles.dzSegmented} role="radiogroup">
      {options.map(([key, text]) => (
        <button key={key} type="button" role="radio" aria-checked={value === key} onClick={() => onChange(key)}>{text}</button>
      ))}
    </span>
  );
}

function Slider({ value, min, max, unit, onChange }: { value: number; min: number; max: number; unit: string; onChange: (value: number) => void }) {
  return (
    <span className={styles.dzSlider}>
      <input type="range" min={min} max={max} value={value} onChange={(event) => onChange(Number(event.target.value))} />
      <output>{value} <small>{unit}</small></output>
    </span>
  );
}
