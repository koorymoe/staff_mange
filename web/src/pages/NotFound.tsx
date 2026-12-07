import { Link } from 'react-router-dom'
import { Empty } from '../ui/kit'

export default function NotFound() {
  return (
    // data-testid: فحص الأدوار (scripts/e2e/role-sweep.cjs) يلگاها بيه — مراجعة الهجوم L23
    <div data-testid="not-found">
      <Empty icon="🧭" title="الصفحة غير موجودة" reason="يا الرابط غلط، يا الصفحة مو ضمن صلاحياتك." action={<Link to="/" className="btn">الرئيسية</Link>} />
    </div>
  )
}
