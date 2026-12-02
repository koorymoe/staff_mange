"use client";

import { BriefcaseBusiness, Building2, ChevronDown, ArrowDown, ArrowUp, ChevronLeft, Crosshair, Crown, Expand, Maximize, Minimize, Minus, Plus, Search, UserRound, Users, X } from "lucide-react";
import { useEffect, useMemo, useRef, useState, useSyncExternalStore } from "react";
import { createPortal } from "react-dom";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { named, type Position, type Unit, type UnitType } from "@/lib/organisation";
import styles from "./orgchart.module.css";

type Content = Dictionary["organisation"]["chart"];
export type ChartEdit = {
  labels: { addRoot: string; addChild: string; addPosition: string };
  onAddRoot: () => void; onAddChild: (unit: Unit) => void; onAddPosition: (unit: Unit) => void;
  onReorder: (unit: Unit, index: number) => void;
};
type Node = { unit: Unit; children: Node[]; positions: Position[] };

const subscribeNothing = () => () => {};

// بحث متسامح بالعربية: بلا تشكيل، والألف والياء والتاء المربوطة بصيغة واحدة.
function fold(text: string) {
  return text.normalize("NFKD").replace(/[\u064B-\u065F\u0670\u0640]/g, "")
    .replace(/[أإآٱ]/g, "ا").replace(/ى/g, "ي").replace(/ة/g, "ه").toLowerCase().trim();
}
const ZOOMS = [0.3, 0.4, 0.5, 0.6, 0.7, 0.8, 0.9, 1, 1.15];
const MIN_FIT = 0.3;
// الملاءمة التلقائية لا تنزل تحت هذا الحد حتى يبقى الخط مقروءاً؛ الباقي يُتصفح بالتمرير. زر «ملاءمة» يصغّر للكل.
const READABLE = 0.85;

function build(units: Unit[], positions: Position[], showInactive: boolean): Node[] {
  const visible = units.filter((unit) => showInactive || unit.is_active);
  const ids = new Set(visible.map((unit) => unit.id));
  const nodes = new Map<number, Node>(visible.map((unit) => [unit.id, {
    unit, children: [],
    positions: positions.filter((position) => position.unit === unit.id && (showInactive || position.is_active))
      .sort((a, b) => Number(b.is_leadership) - Number(a.is_leadership) || a.authority_rank - b.authority_rank || a.sort_order - b.sort_order),
  }]));
  const roots: Node[] = [];
  const ordered = [...nodes.values()].sort((a, b) => a.unit.sort_order - b.unit.sort_order || a.unit.id - b.unit.id);
  for (const node of ordered) {
    const parent = node.unit.parent !== null && ids.has(node.unit.parent) ? nodes.get(node.unit.parent) : undefined;
    if (parent) parent.children.push(node);
    else roots.push(node);
  }
  return roots;
}

function count(nodes: Node[]): number {
  return nodes.reduce((sum, node) => sum + 1 + count(node.children), 0);
}

// --- مطابقة الورقة الرسمية لفرع بعينه: أي جهة من الخط النازل تأخذ كل وحدة وبأي ترتيب (بالاسم العربي).
// «inner» = الجهة الملاصقة لوسط المخطط (يمين الخط في الورقة)، و«outer» = الجهة الأخرى. ما لم يُذكر يُوزَّع بالتناوب كالمعتاد. ---
const PAPER_SPLIT: Record<string, { outer: string[]; inner: string[]; innerAtBottom?: boolean; balance?: boolean }> = {
  "معاون العميد للشؤون العلمية": {
    outer: ["مكتب المعاون العلمي", "شعبة التسجيل وشؤون الطلبة", "شعبة الشؤون العلمية", "شعبة الدراسات والتخطيط والإحصاء",
      "شعبة التعليم المستمر", "شعبة الأنظمة الدراسية", "شعبة الأنشطة الطلابية", "وحدة الحاضنة التكنولوجية والنظام البيئي",
      "وحدة التأهيل والتوظيف والمتابعة", "وحدة السلامة والأمن الكيميائي والبايولوجي والإشعاعي"],
    inner: ["شعبة المكتبة", "وحدة البرنامج الحكومي", "وحدة حقوق الإنسان"],
    // توازن الجهتين: بترتيب الورقة، كل عنصر (مع وحداته) يذهب للجهة الأقصر، فلا يبقى فراغ ولا عمود طويل
    balance: true,
  },
};

function paperHalves<T extends { unit: { name_ar?: string | null }; children: unknown[] }>(branchName: string, items: T[], size: (item: T) => number) {
  const plan = PAPER_SPLIT[branchName.trim()];
  if (!plan) return null;
  const pick = (names: string[]) => names.map((name) => items.find((item) => (item.unit.name_ar ?? "").trim() === name)).filter(Boolean) as T[];
  const outer = pick(plan.outer), inner = pick(plan.inner);
  const placed = new Set([...outer, ...inner]);
  items.filter((item) => !placed.has(item)).forEach((item, index) => (index % 2 ? inner : outer).push(item));
  if (plan.balance) {
    const left: T[] = [], right: T[] = [];
    let a = 0, b = 0;
    for (const item of [...outer, ...inner]) {
      const weight = 1 + size(item);
      if (a <= b) { left.push(item); a += weight; } else { right.push(item); b += weight; }
    }
    return { outer: left, inner: right, innerAtBottom: false };
  }
  return { outer, inner, innerAtBottom: plan.innerAtBottom === true };
}

// السلسلة العليا: من الجذر نزولاً ما دام لكل وحدة فرع واحد (مجلس الكلية ← العميد)، وتنتهي بالمحور الذي تتفرع منه الشجرة.
function spine(root: Node): Node[] {
  const chain = [root];
  while (chain[chain.length - 1].children.length === 1 && chain[chain.length - 1].children[0].children.length) {
    chain.push(chain[chain.length - 1].children[0]);
  }
  return chain;
}

// عدد صفوف الفرع تقريباً: الفرع المقسوم نصفين يأخذ نصف الصفوف.
function rows(branch: Node) {
  const below = count(branch.children);
  const split = branch.children.length >= 4 && branch.children.some((child) => child.children.length);
  return 2 + (split ? Math.ceil(below / 2) : below);
}

// الفروع الصغيرة المتتالية (كل ما تحتها وحدات بلا فروع) تُرصّ فوق بعضها في مسار واحد بطول أطول فرع، كالعمود الأوسط في الورقة.
function lanes(branches: Node[]) {
  const limit = Math.max(10, ...branches.map(rows));
  const result: Node[][] = [];
  let lane: Node[] = [], used = 0;
  for (const branch of branches) {
    // الوحدة بلا فروع تأخذ صفاً واحداً وتُعامل كفرع صغير.
    const small = branch.children.every((child) => !child.children.length);
    if (small && lane.length && used + rows(branch) <= limit) {
      lane.push(branch);
      used += rows(branch);
      continue;
    }
    if (lane.length) result.push(lane);
    lane = [branch];
    used = rows(branch);
    if (!small) {
      result.push(lane);
      lane = [];
      used = 0;
    }
  }
  if (lane.length) result.push(lane);
  return result;
}

// --- المخطط التنظيمي: السلسلة العليا في الوسط، ثم كل فرع رئيسي في لوحة مستقلة بشجرته الداخلية عمودياً ---

export default function OrgChart({ content, locale, units, positions, unitTypes, edit, form }: {
  content: Content; locale: Locale; units: Unit[]; positions: Position[]; unitTypes: UnitType[];
  edit?: ChartEdit; form?: React.ReactNode;
}) {
  const [zoom, setZoom] = useState(1);
  const wrapRef = useRef<HTMLElement>(null);
  // العرض الكامل: المخطط يملأ نافذة الحاسبة كلها فوق الصفحة، وهو الوضع الافتراضي؛ Esc أو الزر للرجوع.
  const [full, setFull] = useState(true);
  const browser = useSyncExternalStore(subscribeNothing, () => true, () => false);
  useEffect(() => {
    if (!full) return;
    const escape = (event: KeyboardEvent) => event.key === "Escape" && setFull(false);
    const overflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    document.addEventListener("keydown", escape);
    return () => {
      document.body.style.overflow = overflow;
      document.removeEventListener("keydown", escape);
    };
  }, [full]);
  const toggleFull = () => setFull((value) => !value);
  // ملاءمة الشاشة: أصغر نسبة تجعل الشجرة كلها (عرضاً وارتفاعاً) داخل المساحة المتاحة.
  const canvasRef = useRef<HTMLDivElement>(null);
  const chartRef = useRef<HTMLDivElement>(null);
  // ملاءمة: أكبر نسبة (حتى 100%) تُدخل الشجرة كلها في المساحة: العرض دائماً، والارتفاع أيضاً في ملء الشاشة.
  const fit = (all = false) => {
    const canvas = canvasRef.current, chart = chartRef.current;
    if (!canvas || !chart) return;
    const current = Number(chart.style.zoom) || 1;
    // المقاس المرسوم يشمل التكبير الحالي، فيُقسم عليه للحصول على المقاس الطبيعي.
    const box = chart.getBoundingClientRect();
    const width = box.width / current, height = box.height / current;
    const style = getComputedStyle(canvas);
    const roomX = canvas.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight);
    const roomY = canvas.clientHeight - parseFloat(style.paddingTop) - parseFloat(style.paddingBottom);
    const scale = Math.min(roomX / width, full ? roomY / height : Infinity, 1);
    setZoom(Math.max(all ? MIN_FIT : READABLE, Math.min(1, Math.floor(scale * 100) / 100)));
  };
  const fitRef = useRef(fit);
  useEffect(() => {
    fitRef.current = fit;
  });
  // تغيّر مقاس الإطار (نافذة، لوحة التفاصيل) يعيد الملاءمة.
  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas || typeof ResizeObserver === "undefined") return;
    let width = canvas.clientWidth;
    const observer = new ResizeObserver(() => {
      if (Math.abs(canvas.clientWidth - width) < 4) return;
      width = canvas.clientWidth;
      fitRef.current();
    });
    observer.observe(canvas);
    return () => observer.disconnect();
  }, [full]);
  const [collapsed, setCollapsed] = useState<Set<number>>(new Set());
  const [query, setQuery] = useState("");
  const [selected, setSelected] = useState<number | null>(null);
  const [focus, setFocus] = useState<number | null>(null);
  const [jump, setJump] = useState(0);
  const [showInactive, setShowInactive] = useState(false);
  const [showPositions, setShowPositions] = useState(true);
  // تُعاد الملاءمة عند فتح الصفحة، وتبديل ملء الشاشة، وتغيّر البيانات أو الخيارات أو الطيّ.
  useEffect(() => {
    const frame = requestAnimationFrame(() => fitRef.current());
    return () => cancelAnimationFrame(frame);
  }, [full, units, positions, showPositions, showInactive, focus, collapsed]);
  const allRoots = useMemo(() => build(units, positions, showInactive), [units, positions, showInactive]);
  const index = useMemo(() => {
    const nodes = new Map<number, Node>();
    const walk = (node: Node) => {
      nodes.set(node.unit.id, node);
      node.children.forEach(walk);
    };
    allRoots.forEach(walk);
    return nodes;
  }, [allRoots]);
  const focused = focus !== null ? index.get(focus) : undefined;
  const roots = focused ? [focused] : allRoots;
  const byId = useMemo(() => new Map(units.map((unit) => [unit.id, unit])), [units]);
  const pathOf = (id: number) => {
    const chain: Unit[] = [];
    for (let unit = byId.get(id); unit; unit = unit.parent !== null ? byId.get(unit.parent) : undefined) {
      if (chain.includes(unit)) break;
      chain.unshift(unit);
    }
    return chain;
  };
  // نتائج البحث: الاسم بالعربية أو الإنجليزية، أو اسم شاغل أحد مناصب الوحدة.
  const needle = fold(query);
  const matches = useMemo(() => {
    if (needle.length < 2) return [];
    return [...index.values()].filter((node) =>
      [node.unit.name_ar ?? "", node.unit.name_en, ...node.positions.flatMap((position) => position.holders.map((holder) => holder.name))]
        .some((text) => fold(text).includes(needle)));
  }, [index, needle]);
  const hits = new Set(matches.map((node) => node.unit.id));
  // اختيار وحدة: تُفتح فروع آبائها، وتُعلَّم، ويتحرك المخطط إليها.
  const reveal = (id: number) => {
    const ancestors = pathOf(id).map((unit) => unit.id);
    setCollapsed((current) => new Set([...current].filter((item) => !ancestors.includes(item) || item === id)));
    if (focus !== null && !ancestors.includes(focus)) setFocus(null);
    setSelected(id);
    setJump((value) => value + 1);
  };
  useEffect(() => {
    if (selected === null || !jump) return;
    const frame = requestAnimationFrame(() => {
      wrapRef.current?.querySelector(`[data-unit="${selected}"]`)?.scrollIntoView({ behavior: "smooth", block: "center", inline: "center" });
    });
    return () => cancelAnimationFrame(frame);
  }, [selected, jump]);
  const pick = (id: number) => (event: React.MouseEvent | React.KeyboardEvent) => {
    if ((event.target as HTMLElement).closest("button")) return;
    if ("key" in event && event.key !== "Enter" && event.key !== " ") return;
    event.preventDefault();
    setSelected((current) => (current === id ? null : id));
  };
  const mark = (id: number) => ({
    "data-unit": id,
    "data-hit": hits.has(id) || undefined,
    "data-selected": selected === id || undefined,
    role: "button",
    tabIndex: 0,
    onClick: pick(id),
    onKeyDown: pick(id),
  });
  const typeName = (id: number) => {
    const row = unitTypes.find((type) => type.id === id);
    return row ? named(row, locale) : "";
  };
  const toggle = (id: number) => setCollapsed((current) => {
    const next = new Set(current);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    return next;
  });

  const addRoot = edit ? (
    <button type="button" className={styles.addRoot} onClick={edit.onAddRoot}><Building2 size={15} aria-hidden /> {edit.labels.addRoot}</button>
  ) : null;
  if (!allRoots.length) return <div className={styles.wrap}>{form}<div className={styles.empty}><p>{content.empty}</p>{addRoot}</div></div>;

  const leaderOf = (node: Node) => {
    const leader = node.positions.find((position) => position.is_leadership) ?? node.positions[0];
    return { leader, others: node.positions.filter((position) => position !== leader) };
  };
  const actions = (node: Node) => edit && node.unit.is_active ? (
    <span className={styles.actions}>
      <button type="button" onClick={() => edit.onAddChild(node.unit)} title={edit.labels.addChild} aria-label={`${edit.labels.addChild} — ${named(node.unit, locale)}`}><Plus size={13} aria-hidden /></button>
      <button type="button" onClick={() => edit.onAddPosition(node.unit)} title={edit.labels.addPosition} aria-label={`${edit.labels.addPosition} — ${named(node.unit, locale)}`}><BriefcaseBusiness size={13} aria-hidden /></button>
    </span>
  ) : null;
  const holders = (position: Position) => (
    <em data-vacant={!position.holders.length || undefined}>
      {position.holders.length ? position.holders.map((holder) => holder.name).join("، ") : content.vacant}
    </em>
  );

  // بطاقة كبيرة: للسلسلة العليا ورؤوس اللوحات.
  const card = (node: Node, tone: "top" | "head") => {
    const { leader, others } = leaderOf(node);
    return (
      <div className={styles.card} data-tone={tone} data-inactive={!node.unit.is_active || undefined} {...mark(node.unit.id)}>
        <span className={styles.icon} aria-hidden>{tone === "top" ? <Building2 size={16} /> : <Users size={15} />}</span>
        <strong className={styles.name}>{named(node.unit, locale)}</strong>
        <span className={styles.type}>{typeName(node.unit.unit_type)}{!node.unit.is_active ? ` · ${content.inactive}` : ""}</span>
        {showPositions && leader ? <span className={styles.leader}><Crown size={12} aria-hidden /> {named(leader, locale)}{holders(leader)}</span> : null}
        {showPositions && others.length ? (
          <span className={styles.more} title={others.map((position) => named(position, locale)).join("\n")}>
            <UserRound size={11} aria-hidden /> {content.morePositions.replace("{count}", String(others.length))}
          </span>
        ) : null}
        {actions(node)}
      </div>
    );
  };

  // صف داخل اللوحة: شجرة عمودية بخطوط جانبية، وكل مستوى بإزاحة.
  const row = (node: Node, depth: number, direct = false) => {
    const closed = collapsed.has(node.unit.id);
    const { leader } = leaderOf(node);
    return (
      <li key={node.unit.id} data-inactive={!node.unit.is_active || undefined}>
        <div className={styles.row} data-depth={Math.min(depth, 3)} data-group={node.children.length > 0 || undefined} data-direct={direct || undefined} {...mark(node.unit.id)}>
          {node.children.length ? (
            <button type="button" className={styles.fold} onClick={() => toggle(node.unit.id)} aria-expanded={!closed}
              aria-label={closed ? content.expandCount.replace("{count}", String(count(node.children))) : content.collapse}>
              <ChevronDown size={14} aria-hidden />
            </button>
          ) : null}
          <span className={styles.rowText}>
            <strong>{named(node.unit, locale)}</strong>
            {showPositions && leader ? <small>{named(leader, locale)}: {holders(leader)}</small> : null}
          </span>
          {closed ? <span className={styles.badge}>{count(node.children)}</span> : null}
          {actions(node)}
        </div>
        {node.children.length && !closed ? <ul>{node.children.map((child) => row(child, depth + 1))}</ul> : null}
      </li>
    );
  };

  // عمود فرع على الخط الأفقي، كما في المخطط الورقي: رأس الفرع ثم ما تحته عمودياً.
  // الفرع الكبير (فيه شعب لها وحدات) يُقسم كما في الورقة: نصفان على جانبي خط نازل من رأسه، وكل شعبة بوحداتها في مكانها.
  // شعبة مرتبطة بالعميد مباشرة: تُميَّز بلونها الخاص.
  const isDivision = (node: Node) =>
    /^شعب/.test(node.unit.name_ar ?? "") || /^شعب/.test(typeName(node.unit.unit_type)) || /division/i.test(node.unit.name_en);
  const column = (branch: Node, accent: number) => {
    const items = branch.children;
    const split = items.length >= 4 && items.some((child) => child.children.length);
    // وحدات تابعة لرأس الفرع مباشرة (مثل مكتب المعاون) وسط شعب لها وحدات: تُميَّز عنها.
    const mixed = items.some((child) => child.children.length > 0);
    const paper = paperHalves(branch.unit.name_ar ?? "", items, (item) => count(item.children));
    const half = (rest: number) => (paper ? (rest === 0 ? paper.inner : paper.outer) : items.filter((_, index) => index % 2 === rest));
    return (
      <section key={branch.unit.id} className={styles.column} data-accent={accent % 4} data-wide={split || undefined}
        data-dean={isDivision(branch) || undefined}
        data-departments={/الأقسام|أقسام|departments/i.test(`${branch.unit.name_ar ?? ""} ${branch.unit.name_en ?? ""}`) || undefined}>
        {card(branch, "head")}
        {collapsed.has(branch.unit.id) ? null : split ? (
          <div className={styles.split} data-inner-bottom={paper?.innerAtBottom || undefined}>
            <ul className={styles.list}>{half(0).map((child) => row(child, 0, mixed && !child.children.length))}</ul>
            <span className={styles.splitTrunk} aria-hidden />
            <ul className={styles.list}>{half(1).map((child) => row(child, 0, mixed && !child.children.length))}</ul>
          </div>
        ) : <ul className={styles.list}>{items.map((child) => row(child, 0, mixed && !child.children.length))}</ul>}
      </section>
    );
  };
  const box = (node: Node) => {
    const { leader } = leaderOf(node);
    return (
      <div key={node.unit.id} className={styles.box} data-inactive={!node.unit.is_active || undefined} {...mark(node.unit.id)}>
        <strong>{named(node.unit, locale)}</strong>
        {showPositions && leader ? <small>{named(leader, locale)}: {holders(leader)}</small> : null}
        {actions(node)}
      </div>
    );
  };

  // لوحة التفاصيل الجانبية للوحدة المختارة.
  const chosen = selected !== null ? index.get(selected) : undefined;
  const details = chosen ? (
    <aside className={styles.details} aria-label={named(chosen.unit, locale)}>
      <header>
        <div>
          <span className={styles.type}>{typeName(chosen.unit.unit_type)}</span>
          <h3>{named(chosen.unit, locale)}</h3>
          <span className={styles.status} data-off={!chosen.unit.is_active || undefined}>{chosen.unit.is_active ? content.active : content.inactive}</span>
        </div>
        <button type="button" onClick={() => setSelected(null)} aria-label={content.close}><X size={16} /></button>
      </header>
      <nav className={styles.path} aria-label={content.path}>
        {pathOf(chosen.unit.id).map((unit, position, chain) => (
          <span key={unit.id}>
            {position < chain.length - 1 ? (
              <><button type="button" onClick={() => reveal(unit.id)}>{named(unit, locale)}</button><ChevronLeft size={12} aria-hidden /></>
            ) : <strong>{named(unit, locale)}</strong>}
          </span>
        ))}
      </nav>
      <dl className={styles.facts}>
        <div><dt>{content.directChildren}</dt><dd>{chosen.children.length}</dd></div>
        <div><dt>{content.allBelow}</dt><dd>{count(chosen.children)}</dd></div>
        <div><dt>{content.positionsCount}</dt><dd>{chosen.positions.length}</dd></div>
      </dl>
      <section>
        <h4>{content.positionsTitle}</h4>
        {chosen.positions.length ? (
          <ul className={styles.seats}>
            {chosen.positions.map((position) => (
              <li key={position.id}>
                {position.is_leadership ? <Crown size={13} aria-hidden /> : <UserRound size={13} aria-hidden />}
                <span>{named(position, locale)}</span>
                {holders(position)}
              </li>
            ))}
          </ul>
        ) : <p className={styles.muted}>{content.noPositions}</p>}
      </section>
      {chosen.children.length ? (
        <section>
          <h4>{content.childrenTitle}</h4>
          <ul className={styles.kids}>
            {chosen.children.map((child) => (
              <li key={child.unit.id}><button type="button" onClick={() => reveal(child.unit.id)}>{named(child.unit, locale)}</button></li>
            ))}
          </ul>
        </section>
      ) : null}
      <footer>
        <a className={styles.openPage} href={`/organisation/units/${chosen.unit.id}`}>{content.openPage}</a>
        <button type="button" onClick={() => { setFocus(chosen.unit.id); setJump((value) => value + 1); }} disabled={focus === chosen.unit.id}>
          <Crosshair size={14} aria-hidden /> {content.focus}
        </button>
        {edit ? (() => {
          const siblings = chosen.unit.parent !== null ? index.get(chosen.unit.parent)?.children ?? [] : roots;
          const at = siblings.findIndex((node) => node.unit.id === chosen.unit.id);
          return siblings.length > 1 ? (
            <span className={styles.order}>
              <button type="button" onClick={() => edit.onReorder(chosen.unit, at - 1)} disabled={at <= 0} title={content.moveBefore}>
                <ArrowUp size={14} aria-hidden /> {content.moveBefore}
              </button>
              <button type="button" onClick={() => edit.onReorder(chosen.unit, at + 1)} disabled={at >= siblings.length - 1} title={content.moveAfter}>
                <ArrowDown size={14} aria-hidden /> {content.moveAfter}
              </button>
              <small>{content.orderOf.replace("{at}", String(at + 1)).replace("{count}", String(siblings.length))}</small>
            </span>
          ) : null;
        })() : null}
        {edit && chosen.unit.is_active ? (
          <>
            <button type="button" onClick={() => edit.onAddChild(chosen.unit)}><Plus size={14} aria-hidden /> {edit.labels.addChild}</button>
            <button type="button" onClick={() => edit.onAddPosition(chosen.unit)}><BriefcaseBusiness size={14} aria-hidden /> {edit.labels.addPosition}</button>
          </>
        ) : null}
      </footer>
    </aside>
  ) : null;

  const view = (
    <section ref={wrapRef} className={styles.wrap} data-full={full || undefined} aria-label={content.title}>
      <div className={styles.toolbar}>
        <span className={styles.total}>{content.total.replace("{count}", String(count(allRoots)))}</span>
        <div className={styles.search}>
          <Search size={15} aria-hidden />
          <input type="search" value={query} onChange={(event) => setQuery(event.target.value)} placeholder={content.searchPlaceholder}
            aria-label={content.searchPlaceholder}
            onKeyDown={(event) => {
              if (event.key === "Enter" && matches[0]) reveal(matches[0].unit.id);
              if (event.key === "Escape") { event.stopPropagation(); setQuery(""); }
            }} />
          {needle.length >= 2 ? (
            <div className={styles.results} role="listbox">
              {matches.length ? matches.slice(0, 8).map((node) => (
                <button key={node.unit.id} type="button" role="option" aria-selected={selected === node.unit.id}
                  onClick={() => { reveal(node.unit.id); setQuery(""); }}>
                  <strong>{named(node.unit, locale)}</strong>
                  <small>{pathOf(node.unit.id).slice(0, -1).map((unit) => named(unit, locale)).join(" ← ") || "—"}</small>
                </button>
              )) : <p>{content.noMatches}</p>}
              {matches.length > 8 ? <p>{content.moreMatches.replace("{count}", String(matches.length - 8))}</p> : null}
            </div>
          ) : null}
        </div>
        <label className={styles.check}>
          <input type="checkbox" checked={showPositions} onChange={(event) => setShowPositions(event.target.checked)} /> {content.showPositions}
        </label>
        <label className={styles.check}>
          <input type="checkbox" checked={showInactive} onChange={(event) => setShowInactive(event.target.checked)} /> {content.showInactive}
        </label>
        <span className={styles.spacer} />
        {addRoot}
        <button type="button" onClick={() => setCollapsed(new Set())}>{content.expandAll}</button>
        <button type="button" onClick={() => setCollapsed(new Set(units.filter((unit) => units.some((child) => child.parent === unit.id)).map((unit) => unit.id)))}>
          {content.collapseAll}
        </button>
        <span className={styles.zoom} role="group" aria-label={content.zoom}>
          <button type="button" onClick={() => setZoom((value) => [...ZOOMS].reverse().find((step) => step < value - 0.01) ?? value)} disabled={zoom <= ZOOMS[0]} aria-label={content.zoomOut}><Minus size={14} /></button>
          <button type="button" className={styles.percent} onClick={() => setZoom(1)} title={content.reset}>{Math.round(zoom * 100)}%</button>
          <button type="button" onClick={() => setZoom((value) => ZOOMS.find((step) => step > value + 0.01) ?? value)} disabled={zoom >= ZOOMS[ZOOMS.length - 1]} aria-label={content.zoomIn}><Plus size={14} /></button>
          <button type="button" onClick={() => fit(true)} title={content.fit}><Expand size={14} aria-hidden /> {content.fit}</button>
        </span>
        <button type="button" onClick={toggleFull} title={full ? content.exitFull : content.full}>
          {full ? <Minimize size={14} aria-hidden /> : <Maximize size={14} aria-hidden />} {full ? content.exitFull : content.full}
        </button>
      </div>
      {form}
      {focused ? (
        <div className={styles.focusBar}>
          <Crosshair size={15} aria-hidden /> {content.focusing.replace("{name}", named(focused.unit, locale))}
          <button type="button" onClick={() => setFocus(null)}>{content.showAll}</button>
        </div>
      ) : null}
      <div className={styles.stage}>
      {details}
      <div ref={canvasRef} className={styles.canvas}>
        <div ref={chartRef} className={styles.chart} style={{ zoom } as React.CSSProperties}>
          {roots.map((root) => {
            const chain = spine(root);
            const hub = chain[chain.length - 1];
            // ترتيب الورقة: الوحدات قبل أول فرع حول العميد، وما بعده على الخط الأفقي؛ ما بين الفروع يدخل مسارها.
            const first = hub.children.findIndex((child) => child.children.length);
            const direct = first < 0 ? hub.children : hub.children.slice(0, first);
            const branches = first < 0 ? [] : hub.children.slice(first);
            return (
              <div key={root.unit.id} className={styles.org}>
                <div className={styles.top}>
                  <div className={styles.side} aria-label={content.direct.replace("{name}", named(hub.unit, locale))}>
                    {direct.filter((_, index) => index % 2 === 0).map(box)}
                  </div>
                  <div className={styles.center}>
                    <div className={styles.spine}>
                      {chain.map((node) => <div key={node.unit.id} className={styles.spineItem}>{card(node, "top")}</div>)}
                    </div>
                  </div>
                  <div className={styles.side}>{direct.filter((_, index) => index % 2 === 1).map(box)}</div>
                </div>
                {branches.length ? (
                  <div className={styles.columns}>
                    {lanes(branches).map((lane, index) => lane.length === 1 && lane[0].children.length
                      ? column(lane[0], index)
                      : (
                        <div key={lane[0].unit.id} className={styles.lane}>
                          {lane.map((item, offset) => item.children.length ? column(item, index + offset) : box(item))}
                        </div>
                      ))}
                  </div>
                ) : null}
              </div>
            );
          })}
        </div>
      </div>
      </div>
      <p className={styles.hint}>{content.hint}</p>
    </section>
  );
  // العرض الكامل يُرسم في body مباشرة؛ داخل الصفحة يحبسه أي أب عليه transform (حركة الانتقال) فلا يغطي النافذة.
  return full && browser ? createPortal(view, document.body) : view;
}
