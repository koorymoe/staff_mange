"use client";

// تقارير القاعات (halls.view_reports): الخادم يحسب كل شيء ضمن نطاق صلاحية المستخدم؛ هنا العرض والتصدير.
import { BarChart3, Building2, CalendarRange, Download, Landmark } from "lucide-react";
import { useCallback, useState, type FormEvent } from "react";
import { saveBlob } from "@/lib/activity";
import { hallsApi, type HallReport } from "@/lib/halls";
import { userMessage } from "@/lib/users";
import shell from "../home.module.css";
import styles from "./halls.module.css";
import { collegeNow, useLoad, Waiting, type Content } from "./parts";

/** الشهر بصيغة YYYY-MM بعد إزاحة عدد من الأشهر. */
function shiftMonth(month: string, delta: number) {
  const index = Number(month.slice(0, 4)) * 12 + Number(month.slice(5, 7)) - 1 + delta;
  return `${Math.floor(index / 12)}-${String((index % 12) + 1).padStart(2, "0")}`;
}

export default function Reports({ content }: { content: Content }) {
  const text = content.live;
  const [{ today }] = useState(collegeNow);
  const current = today.slice(0, 7);
  const [draft, setDraft] = useState({ from: shiftMonth(current, -5), to: current });
  const [range, setRange] = useState(draft);
  const [problem, setProblem] = useState<string | null>(null);
  const [exporting, setExporting] = useState(false);
  const load = useCallback(() => hallsApi.reports(range.from, range.to), [range]);
  const { data, failure, reload } = useLoad<HallReport>(load, content);

  async function exportFile() {
    setExporting(true);
    setProblem(null);
    const result = await hallsApi.exportReports(range.from, range.to);
    setExporting(false);
    if (result.ok) saveBlob(result.data.blob, result.data.filename ?? `hall-reports-${range.from}-${range.to}.xlsx`);
    else setProblem(userMessage(result.error, content));
  }

  const percent = (value: number) => `${Math.round(value * 100)}%`;
  const statusCells = (row: { approved: number; pending: number; rejected: number; cancelled: number }) => (
    <>
      <td>{row.approved}</td><td>{row.pending}</td><td>{row.rejected}</td><td>{row.cancelled}</td>
    </>
  );
  const statusHeads = (
    <>
      <th scope="col">{content.status.APPROVED}</th><th scope="col">{content.status.PENDING}</th>
      <th scope="col">{content.status.REJECTED}</th><th scope="col">{content.status.CANCELLED}</th>
    </>
  );
  const top = data ? Math.max(1, ...data.months.map((row) => row.bookings)) : 1;

  return (
    <section className={`${shell.panel} ${styles.manage}`} aria-labelledby="reports-title">
      <header className={styles.manageHead}>
        <div>
          <h2 id="reports-title" className={styles.mineTitle}><BarChart3 size={24} aria-hidden /> {text.reportsTitle}</h2>
          <p className={styles.hint}>{text.reportsNote}{data ? ` · ${text.workday.replace("{h}", String(data.workday.hours))}` : ""}</p>
        </div>
        <form className={styles.toolbar} onSubmit={(event: FormEvent) => { event.preventDefault(); setRange(draft); }}>
          <label className={styles.monthField}>
            <span>{text.fromMonth}</span>
            <input type="month" value={draft.from} max={draft.to} onChange={(event) => setDraft({ ...draft, from: event.target.value })} />
          </label>
          <label className={styles.monthField}>
            <span>{text.toMonth}</span>
            <input type="month" value={draft.to} min={draft.from} onChange={(event) => setDraft({ ...draft, to: event.target.value })} />
          </label>
          <button type="submit" className={styles.toolbarFind}>{text.show}</button>
          <button type="button" className={styles.toolbarReset} disabled={exporting || !data} onClick={() => void exportFile()}>
            <Download size={16} aria-hidden /> {text.export}
          </button>
        </form>
      </header>
      {problem ? <p className={styles.problem} role="alert">{problem}</p> : null}

      {!data ? <Waiting content={content} failure={failure} retry={() => void reload()} /> : (
        <>
          <div className={styles.manageStats}>
            {[
              { label: text.totalBookings, value: data.totals.bookings, tone: "gold" },
              { label: content.status.APPROVED, value: data.totals.approved, tone: "green" },
              { label: content.status.PENDING, value: data.totals.pending, tone: "gold" },
              { label: content.status.REJECTED, value: data.totals.rejected + data.totals.cancelled, tone: "red", note: content.status.CANCELLED },
            ].map((card) => (
              <article key={card.label} className={styles.manageStat} data-tone={card.tone}>
                <span><strong>{card.value}</strong><small>{card.note ? `${card.label} / ${card.note}` : card.label}</small></span>
              </article>
            ))}
          </div>

          {data.totals.bookings === 0 ? <p className={styles.empty}>{text.noData}</p> : null}

          <section aria-labelledby="by-month">
            <h3 id="by-month" className={styles.title}><CalendarRange size={20} aria-hidden /> {text.byMonth}</h3>
            <div className={styles.mineTable}>
              <table>
                <thead><tr><th scope="col">{text.month}</th><th scope="col">{text.bookings}</th>{statusHeads}</tr></thead>
                <tbody>
                  {data.months.map((row) => (
                    <tr key={row.month}>
                      <td><bdi dir="ltr">{row.month}</bdi></td>
                      <td>
                        <span className={styles.barCell}>
                          <i style={{ inlineSize: `${(row.bookings / top) * 100}%` }} aria-hidden /> <strong>{row.bookings}</strong>
                        </span>
                      </td>
                      {statusCells(row)}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </section>

          <section aria-labelledby="by-hall">
            <h3 id="by-hall" className={styles.title}><Landmark size={20} aria-hidden /> {text.byHall}</h3>
            <div className={styles.mineTable}>
              <table>
                <thead>
                  <tr>
                    <th scope="col">{text.hall}</th><th scope="col">{text.bookings}</th><th scope="col">{text.bookedHours}</th>
                    <th scope="col">{text.availableHours}</th><th scope="col">{text.occupancy}</th>
                  </tr>
                </thead>
                <tbody>
                  {data.halls.map((row) => (
                    <tr key={row.id}>
                      <td>{row.name_ar}{row.number ? <> (<bdi>{row.number}</bdi>)</> : null}</td>
                      <td>{row.bookings}</td>
                      <td>{row.booked_hours}</td>
                      <td>{row.available_hours}</td>
                      <td>
                        <span className={styles.barCell}>
                          <i style={{ inlineSize: percent(Math.min(1, row.occupancy)) }} aria-hidden /> <bdi>{percent(row.occupancy)}</bdi>
                        </span>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </section>

          <section aria-labelledby="by-unit">
            <h3 id="by-unit" className={styles.title}><Building2 size={20} aria-hidden /> {text.byUnit}</h3>
            <div className={styles.mineTable}>
              <table>
                <thead><tr><th scope="col">{text.unit}</th><th scope="col">{text.bookings}</th></tr></thead>
                <tbody>
                  {data.units.length === 0 ? <tr><td colSpan={2} className={styles.empty}>{text.noData}</td></tr> : data.units.map((row) => (
                    <tr key={row.id}><td>{row.name_ar}</td><td>{row.bookings}</td></tr>
                  ))}
                </tbody>
              </table>
            </div>
          </section>
        </>
      )}
    </section>
  );
}
