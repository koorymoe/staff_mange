"use client";

import { useUrlId } from "@/lib/use-url-state";
import { Baby, BarChart3, BookOpen, Cake, ChevronDown, CircleCheck, CircleDashed, FileStack, GraduationCap, Home, Info, MapPin, MapPinned, RotateCcw, UsersRound, type LucideIcon } from "lucide-react";
import Image from "next/image";
import { useEffect, useMemo, useRef, useState } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { loadShapes, MAP_HEIGHT, MAP_WIDTH, project, type Shape } from "@/lib/geo-shapes";
import { hrApi, type Distribution, type DistributionCounts, type GeoBasis } from "@/lib/hr";
import forms from "../../../contact-methods/contact-methods.module.css";
import geo from "./geo.module.css";
import { GoldPin, Leaves, MapLabel, Palms } from "@/components/GeoStatsMap";
import g from "@/components/GeoStatsMap.module.css";
import d from "./geo-distribution.module.css";
import college from "../../../../../public/home/college.jpg";

type Content = Dictionary["home"]["hr"]["geo"];
type Metric = "total" | "employees" | "teaching" | "incomplete" | "postgrad" | "no_degree" | "no_documents" | "expired";
const GROUPS: { key: "profile" | "education" | "documents"; metrics: Metric[] }[] = [
  { key: "profile", metrics: ["total", "employees", "teaching", "incomplete"] },
  { key: "education", metrics: ["postgrad", "no_degree"] },
  { key: "documents", metrics: ["no_documents", "expired"] },
];
const STEPS = 5;
const CARD_ICONS: LucideIcon[] = [UsersRound, BookOpen, GraduationCap, CircleCheck, CircleDashed];
type Box = { x: number; y: number; width: number; height: number };
export type HomePlace = { ids: number[]; label: string };
const WIDTH = MAP_WIDTH;
const HEIGHT = MAP_HEIGHT;

export default function GeoDistribution({ content, locale, quiet = false, home }: { content: Content; locale: Locale; quiet?: boolean; home?: HomePlace }) {
  const pathRefs = useRef<Record<string, SVGPathElement | null>>({});
  const [boxes, setBoxes] = useState<Record<string, Box>>({});
  const [governorate, setGovernorate] = useUrlId("gov", ["district"]);
  const [district, setDistrict] = useUrlId("district");
  const [metric, setMetric] = useState<Metric>("total");
  const [basis, setBasis] = useState<GeoBasis>("residence");
  const [data, setData] = useState<Distribution | "error" | null>(null);
  const [shapes, setShapes] = useState<Shape[] | "missing" | null>(null);
  const [hover, setHover] = useState<string | null>(null);
  const [openGroup, setOpenGroup] = useState<string | null>(null);
  const [governorates, setGovernorates] = useState<Distribution["regions"]>([]);

  useEffect(() => {
    let live = true;
    void hrApi.distribution(governorate, district, basis).then((result) => {
      if (!live) return;
      setData(result.ok ? result.data : "error");
      if (result.ok && result.data.level === "governorate") setGovernorates(result.data.regions);
    });
    return () => {
      live = false;
    };
  }, [governorate, district, basis]);

  const level = governorate === null ? "governorate" : "district";
  const scopeCode = data && data !== "error" ? data.scope?.code : undefined;
  useEffect(() => {
    let live = true;
    void loadShapes(level).then((loaded) => {
      if (!live) return;
      if (!loaded) return setShapes("missing");
      setShapes(level === "district" ? loaded.regions.filter((shape) => shape.parent === scopeCode) : loaded.regions);
    });
    return () => {
      live = false;
    };
  }, [level, scopeCode]);

  const paths = useMemo(() => (Array.isArray(shapes) && shapes.length ? project(shapes) : []), [shapes]);
  const ready = data !== null && data !== "error";

  // حدود كل منطقة لوضع بطاقة الاسم فوقها.
  useEffect(() => {
    const next: Record<string, Box> = {};
    for (const { code } of paths) {
      const node = pathRefs.current[code];
      if (node) {
        const box = node.getBBox();
        next[code] = { x: box.x, y: box.y, width: box.width, height: box.height };
      }
    }
    // eslint-disable-next-line react-hooks/set-state-in-effect -- القياس يحتاج الرسم أولاً.
    setBoxes(next);
  }, [paths, ready]);
  const name = (row: { name_ar: string; name_en: string }) => (locale === "ar" ? row.name_ar : row.name_en);

  if (data === null) return quiet ? null : <p className={forms.hint}>{content.loading}</p>;
  if (data === "error") return quiet ? null : <p className={forms.error} role="alert">{content.failed}</p>;

  const byCode = new Map(data.regions.map((row) => [row.code, row]));
  const peak = Math.max(1, ...data.regions.map((row) => row[metric]));
  const step = (value: number) => (value === 0 ? 0 : Math.min(STEPS, Math.ceil((value / peak) * STEPS)));
  const picked = district !== null ? data.regions.find((row) => row.id === district) : undefined;
  const placed = data.regions.filter((row) => row.total > 0).length;
  const hovered = hover ? byCode.get(hover) : undefined;
  const shown: DistributionCounts = governorate !== null ? data.area : data.totals;
  const ranked = [...data.regions].sort((a, b) => b[metric] - a[metric] || a.name_ar.localeCompare(b.name_ar, "ar"));
  const empty = data.totals.total === 0;

  function choose(code: string) {
    const row = byCode.get(code);
    if (!row) return;
    if (level === "governorate") {
      setData(null);
      setGovernorate(row.id);
    } else pickDistrict(district === row.id ? null : row.id);
  }

  function pickDistrict(id: number | null) {
    setDistrict(id);
  }

  function reset() {
    setData(null);
    setGovernorate(null);
  }

  const cards: [keyof DistributionCounts, string][] = [
    ["total", content.cards.total], ["employees", content.cards.employees], ["teaching", content.cards.teaching],
    ["complete", content.cards.complete], ["incomplete", content.cards.incomplete],
  ];

  const top = ranked[0] && ranked[0][metric] > 0 ? ranked[0] : undefined;
  const labelRow = hovered ?? picked ?? top;
  const labelBox = labelRow ? boxes[labelRow.code] : undefined;
  const scopeName = picked ? name(picked) : data.scope ? name(data.scope) : content.allIraq;
  const homeIds = new Set(home?.ids ?? []);
  const unplacedText = data.unplaced.total
    ? (level === "governorate" ? (basis === "residence" ? content.unplacedHome : content.unplacedGovernorate) : content.unplacedDistrict).replace("{count}", String(data.unplaced.total))
    : "";

  return (
    <section className={g.wrap} aria-labelledby="geo-title">
      <header className={g.banner}>
        <span className={g.bannerPhoto} aria-hidden>
          <Image src={college} alt="" fill sizes="(max-width: 767px) 100vw, 55vw" className={g.bannerImage} />
        </span>
        <svg className={g.swoosh} viewBox="0 0 400 200" preserveAspectRatio="none" fill="none" aria-hidden>
          <path d="M400 0C300 40 230 120 200 200" stroke="#dcbf75" strokeWidth="6" />
          <path d="M360 0C280 50 240 130 228 200" stroke="#dcbf75" strokeOpacity="0.6" strokeWidth="2.5" />
        </svg>
        <GoldPin />
        <div className={g.bannerText}>
          <h2 id="geo-title">{content.title}</h2>
          <p>{basis === "residence" ? content.basisResidence : content.basis}</p>
          <div className={d.basis} role="radiogroup" aria-label={content.basisLabel}>
            {(["residence", "birth"] as const).map((key) => (
              <button key={key} type="button" role="radio" aria-checked={basis === key}
                onClick={() => { if (key !== basis) { setData(null); setBasis(key); } }}>
                {key === "residence" ? <Home size={14} aria-hidden /> : <Baby size={14} aria-hidden />} {content.bases[key]}
              </button>
            ))}
            {home?.label ? <span className={d.homeChip}><MapPin size={14} aria-hidden /> {home.label}</span> : null}
          </div>
        </div>
      </header>

      <dl className={g.cards}>
        {cards.map(([key, label], index) => {
          const Icon = CARD_ICONS[index];
          return (
            <div key={key} className={g.card} data-tone={index % 2 ? "gold" : "green"}>
              <span className={g.cardIcon} aria-hidden><Icon size={22} strokeWidth={1.7} /></span>
              <dt>{label}</dt>
              <dd>{shown[key]}</dd>
            </div>
          );
        })}
        <div className={g.card} data-tone="gold">
          <span className={g.cardIcon} aria-hidden><MapPin size={22} strokeWidth={1.7} /></span>
          <dt>{scopeName}</dt>
          <dd>{shown.total}</dd>
        </div>
      </dl>

      {empty ? <p className={geo.empty}>{content.empty}</p> : null}

      <div className={g.body}>
        <div className={g.mapPanel}>
          <div className={d.groups} aria-label={content.colorBy}>
            {GROUPS.map((group) => {
              const current = group.metrics.includes(metric);
              return (
                <div key={group.key} className={d.dropWrap}>
                  <button type="button" className={d.dropPill} data-active={current || undefined} aria-expanded={openGroup === group.key}
                    onClick={() => setOpenGroup(openGroup === group.key ? null : group.key)}>
                    {content.metricGroups[group.key]}{current ? <em>: {content.metrics[metric]}</em> : null}
                    <ChevronDown size={15} aria-hidden />
                  </button>
                  {openGroup === group.key ? (
                    <ul className={d.menu} role="listbox" aria-label={content.metricGroups[group.key]}>
                      {group.metrics.map((key) => (
                        <li key={key}>
                          <button type="button" role="option" aria-selected={metric === key} onClick={() => { setMetric(key); setOpenGroup(null); }}>
                            {content.metrics[key]}
                          </button>
                        </li>
                      ))}
                    </ul>
                  ) : null}
                </div>
              );
            })}
          </div>
          {shapes === null ? (
            <p className={geo.hintLine}>{content.loadingMap}</p>
          ) : shapes === "missing" || !paths.length ? (
            <div className={geo.noMap}>
              <MapPinned size={28} aria-hidden />
              <strong>{content.noMap}</strong>
              <p>{shapes === "missing" ? content.noMapNote : content.noDistrictShapes}</p>
            </div>
          ) : (
            <svg className={g.map} viewBox={`0 0 ${WIDTH} ${HEIGHT}`} role="img" aria-label={content.title}>
              <desc>{content.source}</desc>
              {paths.map(({ code, d: shape }) => {
                const row = byCode.get(code);
                return (
                  <path key={code} ref={(node) => { pathRefs.current[code] = node; }} d={shape} className={g.region}
                    data-step={row ? step(row[metric]) : "none"}
                    data-picked={(row && row.id === district) || undefined} data-home={(row && homeIds.has(row.id)) || undefined}
                    tabIndex={row ? 0 : -1}
                    onMouseEnter={() => setHover(code)} onMouseLeave={() => setHover(null)} onFocus={() => setHover(code)} onBlur={() => setHover(null)}
                    onClick={() => choose(code)} onKeyDown={(event) => { if (event.key === "Enter" || event.key === " ") { event.preventDefault(); choose(code); } }}>
                    <title>{row ? `${name(row)}: ${row[metric]}` : code}</title>
                  </path>
                );
              })}
              {labelRow && labelBox ? (
                <MapLabel box={labelBox} title={name(labelRow)} value={`${labelRow[metric]} ${content.metrics[metric]}`} />
              ) : null}
            </svg>
          )}
          {level === "governorate" ? <p className={`${geo.hintLine} ${d.clickHint}`}>{content.clickHint}</p> : null}
          <Palms className={g.palmsMap} />
          <span className={g.wave} aria-hidden />
        </div>

        <div className={g.rankPanel}>
          <header className={g.rankHead}>
            <h3><BarChart3 size={20} aria-hidden /> {level === "governorate" ? content.byGovernorate : content.byDistrict}</h3>
            <div className={g.pills}>
              <label className={g.pill}>
                <MapPin size={15} aria-hidden />
                <select value={governorate ?? ""} aria-label={content.governorate}
                  onChange={(event) => { setData(null); setGovernorate(event.target.value ? Number(event.target.value) : null); }}>
                  <option value="">{content.allIraq}</option>
                  {governorates.map((row) => <option key={row.id} value={row.id}>{name(row)}</option>)}
                </select>
                <ChevronDown size={15} aria-hidden />
              </label>
              {governorate !== null ? (
                <>
                  <label className={g.pill}>
                    <select value={district ?? ""} aria-label={content.district} onChange={(event) => pickDistrict(event.target.value ? Number(event.target.value) : null)}>
                      <option value="">{content.allDistricts}</option>
                      {data.regions.map((row) => <option key={row.id} value={row.id}>{name(row)}</option>)}
                    </select>
                    <ChevronDown size={15} aria-hidden />
                  </label>
                  <button type="button" className={g.pillReset} onClick={reset} aria-label={content.allIraq} title={content.allIraq}>
                    <RotateCcw size={14} aria-hidden />
                  </button>
                </>
              ) : null}
            </div>
          </header>
          <p className={g.placed}>{content.placed.replace("{count}", String(placed)).replace("{all}", String(data.regions.length))}</p>
          <ol className={g.rankList}>
            {ranked.map((row, index) => (
              <li key={row.id}>
                <button type="button" data-picked={row.id === district || undefined} data-top={(index === 0 && row[metric] > 0) || undefined}
                  data-zero={row[metric] === 0 || undefined} onClick={() => choose(row.code)}>
                  <span className={g.rankName}>{name(row)}{homeIds.has(row.id) ? <MapPin size={13} className={d.homeMark} aria-label={home?.label} /> : null}</span>
                  <span className={g.rankBar}><i style={{ inlineSize: `${(row[metric] / peak) * 100}%` }} /></span>
                  <span className={g.rankValue}>{row[metric]}</span>
                </button>
              </li>
            ))}
          </ol>
          {unplacedText ? <p className={g.unplaced}><Info size={16} aria-hidden /> {unplacedText}</p> : null}
          {data.totals.no_record ? <p className={g.unplaced}><Info size={16} aria-hidden /> {content.noRecord.replace("{count}", String(data.totals.no_record))}</p> : null}
          <Leaves className={g.leaves} />
          <span className={g.wave} aria-hidden />
        </div>
      </div>

      <Insights data={data} content={content} />
    </section>
  );
}

// --- مؤشرات المنطقة المختارة: الاكتمال، الأعمار، أعلى شهادة، الوثائق ---

function Bars({ rows, total }: { rows: [string, number][]; total: number }) {
  return (
    <ul className={geo.bars}>
      {rows.map(([label, value]) => (
        <li key={label}>
          <span>{label}</span>
          <span className={geo.rankBar}><i style={{ width: `${total ? (value / total) * 100 : 0}%` }} /></span>
          <strong>{value}</strong>
        </li>
      ))}
    </ul>
  );
}

function Insights({ data, content }: { data: Distribution; content: Content }) {
  const { insights } = data;
  const total = insights.people;
  const rate = insights.completion_rate;
  const [open, setOpen] = useState<"ages" | "degrees" | "docs" | null>(null);
  const panels = [
    { key: "ages", icon: Cake, title: content.agesTitle, rows: (Object.keys(insights.ages) as (keyof typeof insights.ages)[]).map((key) => [content.ages[key], insights.ages[key]] as [string, number]) },
    { key: "degrees", icon: GraduationCap, title: content.degreesTitle, rows: (Object.keys(insights.degrees) as (keyof typeof insights.degrees)[]).map((key) => [content.degrees[key], insights.degrees[key]] as [string, number]) },
    { key: "docs", icon: FileStack, title: content.docsTitle, rows: (Object.keys(insights.documents) as (keyof typeof insights.documents)[]).map((key) => [content.docs[key], insights.documents[key]] as [string, number]) },
  ] as const;
  const shown = panels.find((row) => row.key === open);
  return (
    <div className={d.insights}>
      <div className={d.insightRow}>
        <div className={d.rate}>
          <svg viewBox="0 0 42 42" aria-hidden>
            <circle cx="21" cy="21" r="16" className={geo.rateTrack} />
            <circle cx="21" cy="21" r="16" className={geo.rateValue} strokeDasharray={`${(rate / 100) * 100.5} 100.5`} />
          </svg>
          <div>
            <strong>{rate}%</strong>
            <span>{content.completionRate}</span>
            <small>{content.ofPeople.replace("{count}", String(total))}</small>
          </div>
        </div>
        {total ? panels.map(({ key, icon: Icon, title }) => (
          <button key={key} type="button" className={d.dropPill} data-active={open === key || undefined} aria-expanded={open === key}
            onClick={() => setOpen(open === key ? null : key)}>
            <Icon size={16} aria-hidden /> {title} <ChevronDown size={15} aria-hidden />
          </button>
        )) : <p className={geo.empty}>{content.noPeopleHere}</p>}
      </div>
      {shown ? (
        <section className={d.insightPanel}>
          <h4><shown.icon size={15} aria-hidden /> {shown.title}</h4>
          <Bars total={total} rows={[...shown.rows]} />
        </section>
      ) : null}
    </div>
  );
}
