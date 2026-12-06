import { Link } from 'react-router-dom'

export default function NotFound() {
  return (
    // data-testid: فحص الأدوار (scripts/e2e/role-sweep.cjs) يلگاها بيه — مراجعة الهجوم L23
    <div className="card empty" data-testid="not-found">
      <h2>الصفحة غير موجودة</h2>
      <p className="muted">يا الرابط غلط، يا الصفحة مو ضمن صلاحياتك.</p>
      <Link to="/" className="btn">الرئيسية</Link>
    </div>
  )
}
