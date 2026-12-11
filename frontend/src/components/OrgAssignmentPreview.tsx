import {
  orgAssignmentPermissions,
  orgPositions,
  type OrgDivision,
  type OrgPosition,
} from '../org'
import type { AccessGroup } from '../permissionAccess'

export default function OrgAssignmentPreview({
  division,
  unitId,
  position,
  catalog,
}: {
  division?: OrgDivision
  unitId: string
  position: OrgPosition
  catalog: AccessGroup[] | null
}) {
  const names = orgAssignmentPermissions(division, unitId, position)
  const unit = division?.units?.find((u) => u.id === unitId)
  const labels = new Map(
    (catalog ?? []).flatMap((g) =>
      g.perms.map((p) => [p.name, p.label] as const),
    ),
  )
  return (
    <section
      className="org-wide org-grant-preview"
      aria-label="الصلاحيات التي سيأخذها"
    >
      <header>
        <h3>🔑 الصلاحيات التي سيأخذها</h3>
        <p role="status" aria-live="polite">
          {names !== null
            ? `${names.length.toLocaleString('ar-IQ')} صلاحية من هذا المنصب`
            : 'المعاينة غير متوفرة بعد'}
        </p>
      </header>
      {!division ? (
        <p>اختر الإدارة والوحدة والمنصب لترى صلاحيات التعيين قبل الحفظ.</p>
      ) : (
        <>
          <p className="org-grant-place">
            {division.name}
            {unit && ` / ${unit.name}`} · {orgPositions[position]}
          </p>
          <p>
            {position === 'MEMBER'
              ? 'يأخذ العضو صلاحيات العمل اليومية، دون الصلاحيات المخصصة للرئيس والنائب.'
              : unit
                ? 'يأخذ رئيس الوحدة ونائبه حزمة الوحدة كاملة.'
                : 'يأخذ مدير الإدارة ونائبه حزمة الإدارة وحزم كل وحداتها، بما فيها صلاحيات الرؤساء.'}
          </p>
          {names === null ? (
            <p role="alert" className="org-warning">
              بيانات الحزمة غير مكتملة؛ ولا يمكننا عرض معاينة مؤكدة. أعد تحميل
              الهيكل.
            </p>
          ) : names.length === 0 ? (
            <p className="org-grant-empty">
              هذا المنصب في هذا المكان لا يضيف أي صلاحية.
            </p>
          ) : (
            <>
              {catalog === null && (
                <p role="alert">
                  أسماء الصلاحيات العربية غير متوفرة؛ فنعرض الرموز الأصلية بدلاً من
                  التخمين.
                </p>
              )}
              <ul
                className="org-permissions org-grant-list"
                aria-label="قائمة صلاحيات المنصب"
              >
                {names.map((name) => (
                  <li key={name}>
                    {labels.get(name) || (
                      <>
                        <span>صلاحية غير معرّفة في القاموس: </span>
                        <bdi>{name}</bdi>
                      </>
                    )}
                  </li>
                ))}
              </ul>
            </>
          )}
        </>
      )}
      <p className="org-grant-note">
        هذه صلاحيات هذا التعيين فقط، وليست كل صلاحيات الموظف. وأي صلاحية لديه يدوياً
        تبقى معه، ودوره القديم لا يتغيّر.
      </p>
    </section>
  )
}
