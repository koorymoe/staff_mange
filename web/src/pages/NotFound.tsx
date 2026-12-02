import { Link } from 'react-router-dom'

export default function NotFound() {
  return (
    <div className="card empty">
      <h2>الصفحة غير موجودة</h2>
      <p className="muted">يا الرابط غلط، يا الصفحة مو ضمن صلاحياتك.</p>
      <Link to="/" className="btn">الرئيسية</Link>
    </div>
  )
}
