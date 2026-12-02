"use client";

import { Table, TableCell, TableHeader, TableRow } from "@tiptap/extension-table";
import TextAlign from "@tiptap/extension-text-align";
import { Color, FontFamily, TextStyle } from "@tiptap/extension-text-style";
import { EditorContent, Extension, Node, useEditor, type Editor } from "@tiptap/react";
import StarterKit from "@tiptap/starter-kit";
import {
  AlignCenter, AlignJustify, AlignLeft, AlignRight, Bold, Columns3, IndentDecrease, IndentIncrease, Italic, List, ListOrdered,
  Minus, Redo2, Rows3, SeparatorHorizontal, Strikethrough, Table as TableIcon, Trash2, Underline as UnderlineIcon, Undo2,
} from "lucide-react";
import { useEffect, useRef, type ReactNode } from "react";
import { FONTS, toRich } from "@/lib/fonts";
import styles from "./RichEditor.module.css";

// --- «وورد مصغّر» لنص الكتاب الرسمي: ما تحتاجه الكتب فقط. الناتج HTML ينظّفه الخادم بقائمة سماح ---

const SIZES = ["10pt", "11pt", "12pt", "13pt", "14pt", "16pt", "18pt", "20pt", "24pt"];
const LINES = ["1", "1.2", "1.5", "1.8", "2", "2.5"];
const COLORS = ["#000000", "#1f3864", "#0f4d34", "#c00000", "#7f6000", "#595959"];

export const LETTER_FIELDS = [
  { key: "number", label: "رقم الكتاب" }, { key: "date", label: "التاريخ" }, { key: "party", label: "الجهة" },
  { key: "subject", label: "الموضوع" }, { key: "signatory", label: "اسم الموقّع" }, { key: "signatory_title", label: "صفة الموقّع" },
];

const SNIPPETS = [
  { label: "م/ الموضوع", html: "<p><strong>م/ {{subject}}</strong></p>" },
  { label: "تحية طيبة…", html: "<p>تحية طيبة…</p>" },
  { label: "للتفضل بالاطلاع…", html: "<p>للتفضل بالاطلاع واتخاذ ما يلزم… مع التقدير.</p>" },
  { label: "إلى / الجهة", html: "<p><strong>إلى / {{party}}</strong></p>" },
  { label: "التوقيع", html: '<p style="text-align: left"><strong>{{signatory}}</strong></p><p style="text-align: left">{{signatory_title}}</p>' },
];

// حجم الخط ضمن textStyle
const FontSize = Extension.create({
  name: "fontSize",
  addGlobalAttributes() {
    return [{
      types: ["textStyle"],
      attributes: {
        fontSize: {
          default: null,
          parseHTML: (element: HTMLElement) => element.style.fontSize || null,
          renderHTML: (attributes: { fontSize?: string | null }) => (attributes.fontSize ? { style: `font-size: ${attributes.fontSize}` } : {}),
        },
      },
    }];
  },
});

// تباعد الأسطر والمسافة البادئة للفقرة والعنوان
const Paragraphs = Extension.create({
  name: "paragraphLayout",
  addGlobalAttributes() {
    return [{
      types: ["paragraph", "heading"],
      attributes: {
        lineHeight: {
          default: null,
          parseHTML: (element: HTMLElement) => element.style.lineHeight || null,
          renderHTML: (attributes: { lineHeight?: string | null }) => (attributes.lineHeight ? { style: `line-height: ${attributes.lineHeight}` } : {}),
        },
        indent: {
          default: 0,
          parseHTML: (element: HTMLElement) => Math.round((parseFloat(element.style.marginRight) || 0) / 2),
          renderHTML: (attributes: { indent?: number }) => (attributes.indent ? { style: `margin-right: ${attributes.indent * 2}em` } : {}),
        },
      },
    }];
  },
});

// فاصل صفحة: يبدأ ما بعده في صفحة جديدة عند الطباعة
const PageBreak = Node.create({
  name: "pageBreak",
  group: "block",
  atom: true,
  parseHTML: () => [{ tag: "div.page-break" }],
  renderHTML: () => ["div", { class: "page-break" }],
});

function Button({ label, active, onClick, children, disabled }: { label: string; active?: boolean; onClick: () => void; children: ReactNode; disabled?: boolean }) {
  return (
    <button type="button" className={styles.button} aria-label={label} title={label} aria-pressed={active ?? undefined} disabled={disabled}
      onMouseDown={(event) => event.preventDefault()} onClick={onClick}>
      {children}
    </button>
  );
}

function blockAttr(editor: Editor, name: "lineHeight" | "indent") {
  return editor.getAttributes("paragraph")[name] ?? editor.getAttributes("heading")[name];
}

function setBlock(editor: Editor, values: Record<string, unknown>) {
  editor.chain().focus().updateAttributes("paragraph", values).updateAttributes("heading", values).run();
}

function Toolbar({ editor }: { editor: Editor }) {
  const style = editor.getAttributes("textStyle") as { fontFamily?: string; fontSize?: string; color?: string };
  const indent = Number(blockAttr(editor, "indent") ?? 0);
  const inTable = editor.isActive("table");
  const chain = () => editor.chain().focus();
  return (
    <div className={styles.toolbar} role="toolbar" aria-label="أدوات التنسيق">
      <div className={styles.group}>
        <Button label="تراجع (Ctrl+Z)" onClick={() => chain().undo().run()} disabled={!editor.can().undo()}><Undo2 size={16} /></Button>
        <Button label="إعادة (Ctrl+Y)" onClick={() => chain().redo().run()} disabled={!editor.can().redo()}><Redo2 size={16} /></Button>
      </div>
      <div className={styles.group}>
        <select aria-label="نوع الخط" value={style.fontFamily ?? ""} onChange={(event) => (event.target.value
          ? chain().setFontFamily(event.target.value).run() : chain().unsetFontFamily().run())}>
          <option value="">خط الورقة</option>
          {FONTS.map((font) => <option key={font.key} value={font.key} style={{ fontFamily: font.stack }}>{font.label}</option>)}
        </select>
        <select aria-label="حجم الخط" value={style.fontSize ?? ""} onChange={(event) => chain().setMark("textStyle", { fontSize: event.target.value || null }).run()}>
          <option value="">الحجم</option>
          {SIZES.map((size) => <option key={size} value={size}>{size.replace("pt", "")}</option>)}
        </select>
        <select aria-label="نمط الفقرة" value={editor.isActive("heading", { level: 1 }) ? "1" : editor.isActive("heading", { level: 2 }) ? "2"
          : editor.isActive("heading", { level: 3 }) ? "3" : ""}
          onChange={(event) => (event.target.value ? chain().setHeading({ level: Number(event.target.value) as 1 | 2 | 3 }).run() : chain().setParagraph().run())}>
          <option value="">نص عادي</option><option value="1">عنوان كبير</option><option value="2">عنوان</option><option value="3">عنوان فرعي</option>
        </select>
      </div>
      <div className={styles.group}>
        <Button label="غامق (Ctrl+B)" active={editor.isActive("bold")} onClick={() => chain().toggleBold().run()}><Bold size={16} /></Button>
        <Button label="مائل (Ctrl+I)" active={editor.isActive("italic")} onClick={() => chain().toggleItalic().run()}><Italic size={16} /></Button>
        <Button label="تسطير (Ctrl+U)" active={editor.isActive("underline")} onClick={() => chain().toggleUnderline().run()}><UnderlineIcon size={16} /></Button>
        <Button label="يتوسطه خط" active={editor.isActive("strike")} onClick={() => chain().toggleStrike().run()}><Strikethrough size={16} /></Button>
        <span className={styles.colors} aria-label="لون النص">
          {COLORS.map((color) => (
            <button key={color} type="button" className={styles.swatch} style={{ background: color }} aria-label={`لون ${color}`}
              aria-pressed={style.color === color} onMouseDown={(event) => event.preventDefault()}
              onClick={() => (color === "#000000" ? chain().unsetColor().run() : chain().setColor(color).run())} />
          ))}
          <input type="color" aria-label="لون آخر" value={style.color ?? "#000000"} onChange={(event) => chain().setColor(event.target.value).run()} />
        </span>
      </div>
      <div className={styles.group}>
        <Button label="محاذاة لليمين" active={editor.isActive({ textAlign: "right" })} onClick={() => chain().setTextAlign("right").run()}><AlignRight size={16} /></Button>
        <Button label="توسيط" active={editor.isActive({ textAlign: "center" })} onClick={() => chain().setTextAlign("center").run()}><AlignCenter size={16} /></Button>
        <Button label="محاذاة لليسار" active={editor.isActive({ textAlign: "left" })} onClick={() => chain().setTextAlign("left").run()}><AlignLeft size={16} /></Button>
        <Button label="ضبط (توزيع)" active={editor.isActive({ textAlign: "justify" })} onClick={() => chain().setTextAlign("justify").run()}><AlignJustify size={16} /></Button>
        <select aria-label="تباعد الأسطر" value={blockAttr(editor, "lineHeight") ?? ""} onChange={(event) => setBlock(editor, { lineHeight: event.target.value || null })}>
          <option value="">تباعد الأسطر</option>
          {LINES.map((value) => <option key={value} value={value}>{value}</option>)}
        </select>
        <Button label="زيادة المسافة البادئة" onClick={() => setBlock(editor, { indent: Math.min(indent + 1, 8) })}><IndentIncrease size={16} /></Button>
        <Button label="إنقاص المسافة البادئة" onClick={() => setBlock(editor, { indent: Math.max(indent - 1, 0) })} disabled={!indent}><IndentDecrease size={16} /></Button>
      </div>
      <div className={styles.group}>
        <Button label="قائمة نقطية" active={editor.isActive("bulletList")} onClick={() => chain().toggleBulletList().run()}><List size={16} /></Button>
        <Button label="قائمة مرقّمة" active={editor.isActive("orderedList")} onClick={() => chain().toggleOrderedList().run()}><ListOrdered size={16} /></Button>
        <Button label="خط فاصل" onClick={() => chain().setHorizontalRule().run()}><Minus size={16} /></Button>
        <Button label="فاصل صفحة" onClick={() => chain().insertContent({ type: "pageBreak" }).run()}><SeparatorHorizontal size={16} /></Button>
      </div>
      <div className={styles.group}>
        <Button label="إدراج جدول (3×3)" onClick={() => chain().insertTable({ rows: 3, cols: 3, withHeaderRow: true }).run()}><TableIcon size={16} /></Button>
        {inTable ? (
          <>
            <Button label="إضافة صف" onClick={() => chain().addRowAfter().run()}><Rows3 size={16} /></Button>
            <Button label="إضافة عمود" onClick={() => chain().addColumnBefore().run()}><Columns3 size={16} /></Button>
            <Button label="حذف الصف" onClick={() => chain().deleteRow().run()}><span className={styles.mini}>−صف</span></Button>
            <Button label="حذف العمود" onClick={() => chain().deleteColumn().run()}><span className={styles.mini}>−عمود</span></Button>
            <Button label="دمج الخلايا المحددة" onClick={() => chain().mergeOrSplit().run()}><span className={styles.mini}>دمج</span></Button>
            <Button label="حذف الجدول" onClick={() => chain().deleteTable().run()}><Trash2 size={16} /></Button>
          </>
        ) : null}
      </div>
      <div className={styles.group}>
        <select aria-label="عبارات جاهزة" value="" onChange={(event) => { if (event.target.value) chain().insertContent(event.target.value).run(); }}>
          <option value="">عبارات جاهزة…</option>
          {SNIPPETS.map((row) => <option key={row.label} value={row.html}>{row.label}</option>)}
        </select>
        <select aria-label="حقل تلقائي" value="" onChange={(event) => { if (event.target.value) chain().insertContent(`{{${event.target.value}}}`).run(); }}>
          <option value="">حقل تلقائي…</option>
          {LETTER_FIELDS.map((row) => <option key={row.key} value={row.key}>{row.label}</option>)}
        </select>
      </div>
    </div>
  );
}

export default function RichEditor({ value, onChange, placeholder, fontFamily, label }: {
  value: string; onChange: (html: string) => void; placeholder?: string; fontFamily?: string; label?: string;
}) {
  const last = useRef(value);
  // المحرر يُنشأ مرة واحدة: آخر دالة تغيير تُقرأ من مرجع حتى لا تُحفظ قيم قديمة لبقية الحقول
  const notify = useRef(onChange);
  useEffect(() => { notify.current = onChange; }, [onChange]);
  const editor = useEditor({
    immediatelyRender: false,
    // v3 لا يعيد الرسم مع كل تغيير؛ شريط الأدوات يحتاجه حتى تظهر الأزرار الفعّالة.
    shouldRerenderOnTransaction: true,
    extensions: [
      StarterKit.configure({ heading: { levels: [1, 2, 3] }, link: false }),
      TextStyle, Color, FontFamily, FontSize, Paragraphs, PageBreak,
      TextAlign.configure({ types: ["heading", "paragraph"], alignments: ["right", "center", "left", "justify"] }),
      Table.configure({ resizable: false }), TableRow, TableHeader, TableCell,
    ],
    content: toRich(value),
    editorProps: { attributes: { dir: "rtl", class: `rich-text ${styles.page}`, "aria-label": label ?? "نص الكتاب", "data-placeholder": placeholder ?? "" } },
    onUpdate: ({ editor: current }) => {
      const html = current.isEmpty ? "" : current.getHTML();
      last.current = html;
      notify.current(html);
    },
  });

  // قيمة من الخارج (مثل تطبيق قالب): تُحمَّل في المحرر
  useEffect(() => {
    if (editor && value !== last.current) {
      last.current = value;
      editor.commands.setContent(toRich(value), { emitUpdate: false });
    }
  }, [editor, value]);

  return (
    <div className={styles.editor} style={fontFamily ? { fontFamily: FONTS.find((font) => font.key === fontFamily)?.stack } : undefined}>
      {editor ? <Toolbar editor={editor} /> : null}
      <EditorContent editor={editor} />
    </div>
  );
}
