"use client";

import { BarChart3, ChevronDown, CircleCheck, EyeOff, Info, Layers, MailOpen, MailX, MapPin, MapPinned, RotateCcw, Send, UsersRound, type LucideIcon } from "lucide-react";
import Image from "next/image";
import { useEffect, useMemo, useRef, useState } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { loadShapes, MAP_HEIGHT, MAP_WIDTH, project, type Shape } from "@/lib/geo-shapes";
import { geoStatsApi, type GeoSource, type GeoStats } from "@/lib/geo-stats";
import { useUrlId } from "@/lib/use-url-state";
import college from "../../public/home/college.jpg";
import geo from "../app/administration/hr/personal/geo.module.css";
import g from "./GeoStatsMap.module.css";

type Content = Dictionary["geoMap"];
const STEPS = 5;
const CARD_ICONS: LucideIcon[] = [Send, CircleCheck, MailX, MailOpen, UsersRound, Layers];
const TAB_ICONS: LucideIcon[] = [MapPin, CircleCheck, EyeOff, MailOpen, UsersRound, Layers];

type Box = { x: number; y: number; width: number; height: number };

// --- خريطة إحصائية عامة: كل تطبيق يمرّر مصدره، والمؤشرات والنطاق يحددها الخادم حسب صلاحية المستخدم ---

export default function GeoStatsMap({ source, content, locale, hideDenied = false, onDenied, initialMetric = null, hideBanner = false }: {
  source: GeoSource; content: Content; locale: Locale; hideDenied?: boolean; onDenied?: () => void; initialMetric?: string | null;
  /** hideBanner: الصفحة تعرض العنوان في لافتتها العلوية فلا يتكرر. */
  hideBanner?: boolean;
}) {
  const [governorate, setGovernorate] = useUrlId("gov", ["district"]);
  const [district, setDistrict] = useUrlId("district");
  const [data, setData] = useState<GeoStats | "error" | "denied" | null>(null);
  const [metric, setMetric] = useState<string | null>(initialMetric);
  const [shapes, setShapes] = useState<Shape[] | "missing" | null>(null);
  const [hover, setHover] = useState<string | null>(null);
  const [boxes, setBoxes] = useState<Record<string, Box>>({});
  const [governorates, setGovernorates] = useState<GeoStats["regions"]>([]);
  const texts = content.sources[source];
  const deniedRef = useRef(onDenied);
  const pathRefs = useRef<Record<string, SVGPathElement | null>>({});
  useEffect(() => { deniedRef.current = onDenied; }, [onDenied]);

  useEffect(() => {
    let live = true;
    void geoStatsApi.get(source, governorate, district).then((result) => {
      if (!live) return;
      if (!result.ok) {
        if (result.error.kind === "forbidden") deniedRef.current?.();
        return setData(result.error.kind === "forbidden" ? "denied" : "error");
      }
      setData(result.data);
      if (result.data.level === "governorate") setGovernorates(result.data.regions);
    });
    return () => {
      live = false;
    };
  }, [source, governorate, district]);

  const level = governorate === null ? "governorate" : "district";
  const scopeCode = data && typeof data === "object" ? data.scope?.code : undefined;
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
  const ready = data !== null && typeof data === "object";

  // حدود كل منطقة على الخريطة لوضع بطاقة الاسم فوقها.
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

  if (data === null) return <p className={geo.hintLine}>{content.loading}</p>;
  if (data === "denied") return hideDenied ? null : <p className={geo.empty}>{content.denied}</p>;
  if (data === "error") return <p className={geo.empty} role="alert">{content.failed}</p>;

  const active = metric && data.metrics.includes(metric) ? metric : data.metrics[0];
  const label = (key: string) => (texts.metrics as Record<string, string>)[key] ?? key;
  const byCode = new Map(data.regions.map((row) => [row.code, row]));
  const peak = Math.max(1, ...data.regions.map((row) => row[active] ?? 0));
  const step = (value: number) => (value === 0 ? 0 : Math.min(STEPS, Math.ceil((value / peak) * STEPS)));
  const picked = district !== null ? data.regions.find((row) => row.id === district) : undefined;
  const shown = governorate !== null ? data.area : data.totals;
  const ranked = [...data.regions].sort((a, b) => (b[active] ?? 0) - (a[active] ?? 0) || a.name_ar.localeCompare(b.name_ar, "ar"));
  const placed = data.regions.filter((row) => (row[active] ?? 0) > 0).length;
  const unplaced = (level === "governorate" ? data.unplaced_all : data.unplaced)[data.metrics[0]];

  // البطاقة على الخريطة: المنطقة تحت المؤشر، وإلا المختارة، وإلا الأعلى قيمة.
  const top = ranked[0] && (ranked[0][active] ?? 0) > 0 ? ranked[0] : undefined;
  const labelRow = (hover ? byCode.get(hover) : undefined) ?? picked ?? top;
  const labelBox = labelRow ? boxes[labelRow.code] : undefined;

  function choose(code: string) {
    const row = byCode.get(code);
    if (!row) return;
    if (level === "governorate") setGovernorate(row.id);
    else setDistrict(district === row.id ? null : row.id);
  }

  const scopeName = picked ? name(picked) : data.scope ? name(data.scope) : content.allIraq;

  return (
    <section className={g.wrap} aria-labelledby={`geo-${source}`}>
      {/* البانر: العنوان وأساس الإحصاء، وصورة الكلية تتلاشى */}
      {hideBanner ? <h2 id={`geo-${source}`} hidden>{texts.title}</h2> : (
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
          <h2 id={`geo-${source}`}>{texts.title}</h2>
          <p>{texts.basis}</p>
        </div>
      </header>
      )}

      {/* بطاقات المؤشرات بنفس المستوى، وآخرها النطاق المعروض */}
      <dl className={g.cards}>
        {data.metrics.map((key, index) => {
          const Icon = CARD_ICONS[index % CARD_ICONS.length];
          return (
            <div key={key} className={g.card} data-tone={index % 2 ? "gold" : "green"}>
              <span className={g.cardIcon} aria-hidden><Icon size={22} strokeWidth={1.7} /></span>
              <dt>{label(key)}</dt>
              <dd>{shown[key] ?? 0}</dd>
            </div>
          );
        })}
        <div className={g.card} data-tone={data.metrics.length % 2 ? "gold" : "green"}>
          <span className={g.cardIcon} aria-hidden><UsersRound size={22} strokeWidth={1.7} /></span>
          <dt>{scopeName}</dt>
          <dd>{shown[data.metrics[0]] ?? 0}</dd>
        </div>
      </dl>

      <div className={g.body}>
        {/* الخريطة */}
        <div className={g.mapPanel}>
          <div className={g.metrics} role="radiogroup" aria-label={content.colorBy}>
            {data.metrics.map((key, index) => {
              const Icon = TAB_ICONS[index % TAB_ICONS.length];
              return (
                <button key={key} type="button" role="radio" aria-checked={active === key} onClick={() => setMetric(key)}>
                  <Icon size={15} aria-hidden /> {label(key)}
                </button>
              );
            })}
          </div>
          {shapes === null ? <p className={geo.hintLine}>{content.loadingMap}</p> : shapes === "missing" || !paths.length ? (
            <div className={geo.noMap}><MapPinned size={28} aria-hidden /><strong>{content.noMap}</strong></div>
          ) : (
            <svg className={g.map} viewBox={`0 0 ${MAP_WIDTH} ${MAP_HEIGHT}`} role="img" aria-label={texts.title}>
              <desc>{content.source}</desc>
              {paths.map(({ code, d }) => {
                const row = byCode.get(code);
                return (
                  <path key={code} ref={(node) => { pathRefs.current[code] = node; }} d={d} className={g.region}
                    data-step={row ? step(row[active] ?? 0) : "none"}
                    data-picked={(row && row.id === district) || undefined} tabIndex={row ? 0 : -1}
                    onMouseEnter={() => setHover(code)} onMouseLeave={() => setHover(null)} onFocus={() => setHover(code)} onBlur={() => setHover(null)}
                    onClick={() => choose(code)} onKeyDown={(event) => { if (event.key === "Enter" || event.key === " ") { event.preventDefault(); choose(code); } }}>
                    <title>{row ? `${name(row)}: ${row[active] ?? 0}` : code}</title>
                  </path>
                );
              })}
              {labelRow && labelBox ? (
                <MapLabel box={labelBox} title={name(labelRow)} value={`${labelRow[active] ?? 0} ${label(active)}`} />
              ) : null}
            </svg>
          )}
          <Palms className={g.palmsMap} />
          <span className={g.wave} aria-hidden />
        </div>

        {/* ترتيب المحافظات، مع كبسولة النطاق */}
        <div className={g.rankPanel}>
          <header className={g.rankHead}>
            <h3><BarChart3 size={20} aria-hidden /> {level === "governorate" ? content.byGovernorate : content.byDistrict}</h3>
            <div className={g.pills}>
              <label className={g.pill}>
                <MapPin size={15} aria-hidden />
                <select value={governorate ?? ""} aria-label={content.governorate}
                  onChange={(event) => setGovernorate(event.target.value ? Number(event.target.value) : null)}>
                  <option value="">{content.allIraq}</option>
                  {governorates.map((row) => <option key={row.id} value={row.id}>{name(row)}</option>)}
                </select>
                <ChevronDown size={15} aria-hidden />
              </label>
              {governorate !== null ? (
                <>
                  <label className={g.pill}>
                    <select value={district ?? ""} aria-label={content.district}
                      onChange={(event) => setDistrict(event.target.value ? Number(event.target.value) : null)}>
                      <option value="">{content.allDistricts}</option>
                      {data.regions.map((row) => <option key={row.id} value={row.id}>{name(row)}</option>)}
                    </select>
                    <ChevronDown size={15} aria-hidden />
                  </label>
                  <button type="button" className={g.pillReset} onClick={() => setGovernorate(null)} aria-label={content.allIraq} title={content.allIraq}>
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
                <button type="button" data-picked={row.id === district || undefined} data-top={(index === 0 && (row[active] ?? 0) > 0) || undefined}
                  data-zero={(row[active] ?? 0) === 0 || undefined} onClick={() => choose(row.code)}>
                  <span className={g.rankName}>{name(row)}</span>
                  <span className={g.rankBar}><i style={{ inlineSize: `${((row[active] ?? 0) / peak) * 100}%` }} /></span>
                  <span className={g.rankValue}>{row[active] ?? 0}</span>
                </button>
              </li>
            ))}
          </ol>
          {unplaced ? (
            <p className={g.unplaced}><Info size={16} aria-hidden /> {texts.unplaced.replace("{count}", String(unplaced))}</p>
          ) : null}
          <Leaves className={g.leaves} />
          <span className={g.wave} aria-hidden />
        </div>
      </div>
    </section>
  );
}

/** بطاقة اسم المنطقة على الخريطة، بخط يصلها بمركزها. */
export function MapLabel({ box, title, value }: { box: Box; title: string; value: string }) {
  const cx = box.x + box.width / 2;
  const cy = box.y + box.height / 2;
  const width = Math.max(130, Math.max(title.length, value.length) * 12 + 30);
  const left = cx - width - 40 > 10;
  const x = left ? cx - width - 40 : cx + 40;
  const y = Math.max(10, cy - 70);
  return (
    <g className={g.mapLabel} pointerEvents="none">
      <line x1={left ? x + width : x} y1={y + 32} x2={cx} y2={cy} />
      <circle cx={cx} cy={cy} r="5" />
      <rect x={x} y={y} width={width} height="64" rx="14" />
      <text x={x + width / 2} y={y + 27} className={g.mapLabelTitle}>{title}</text>
      <text x={x + width / 2} y={y + 50} className={g.mapLabelValue}>{value}</text>
    </g>
  );
}

export function GoldPin() {
  return (
    <svg className={g.goldPin} viewBox="0 0 100 100" aria-hidden>
      <defs>
        <linearGradient id="pin-gold" x1="0" y1="0" x2="1" y2="1">
          <stop offset="0%" stopColor="#fbe7a6" />
          <stop offset="50%" stopColor="#dcb45a" />
          <stop offset="100%" stopColor="#9c7424" />
        </linearGradient>
      </defs>
      <circle cx="50" cy="50" r="46" fill="none" stroke="#dcbf75" strokeOpacity="0.45" strokeWidth="1.5" />
      <path d="M22 74l14-6 14 6 14-6 14 6-6-16-8 3-14-6-14 6-8-3Z" fill="none" stroke="url(#pin-gold)" strokeWidth="3" strokeLinejoin="round" />
      <path d="M50 18c-10 0-18 8-18 18 0 13 18 30 18 30s18-17 18-30c0-10-8-18-18-18Z" fill="url(#pin-gold)" />
      <circle cx="50" cy="36" r="7" fill="#0b4a37" />
    </svg>
  );
}

export function Palms({ className }: { className: string }) {
  return (
    <svg className={className} viewBox="0 0 120 120" fill="none" aria-hidden>
      <path d="M60 118C62 90 60 70 56 52" stroke="currentColor" strokeWidth="4" strokeLinecap="round" />
      <path d="M56 52c-12-10-28-10-40-2 12-2 26 0 40 2Zm0 0c-4-14-16-24-30-26 10 6 20 14 30 26Zm0 0c4-14 16-22 30-22-12 4-22 12-30 22Zm0 0c12-6 28-4 40 6-14-4-28-6-40-6Z" fill="currentColor" />
      <path d="M96 118c1-18 0-30-3-42" stroke="currentColor" strokeWidth="3" strokeLinecap="round" />
      <path d="M93 76c-8-7-19-7-27-1 8-1 18 0 27 1Zm0 0c3-9 11-15 21-15-8 3-15 8-21 15Zm0 0c8-4 18-3 26 4-9-3-18-4-26-4Z" fill="currentColor" />
    </svg>
  );
}

export function Leaves({ className }: { className: string }) {
  return (
    <svg className={className} viewBox="0 0 120 120" fill="none" aria-hidden>
      <path d="M8 116C30 90 52 70 84 56" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" />
      <path d="M30 92c-10-14-8-30 4-40 2 16 0 28-4 40Zm18-16c-4-16 2-30 16-36-2 14-8 26-16 36Zm20-12c2-14 12-24 26-26-6 12-14 20-26 26ZM28 96c-16-4-26 0-32 10 12 0 22-4 32-10Zm18-14c-14-6-26-4-34 4 12 2 22 0 34-4Z" fill="currentColor" />
    </svg>
  );
}
