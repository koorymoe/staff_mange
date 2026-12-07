import { useState, type ButtonHTMLAttributes, type ReactNode } from 'react'
import { errMsg } from '../lib/api'
import { askConfirm, askInput } from './dialogs'
import { toast } from './toast'

// ═══ الأزرار حسب دورها — شكل واحد لكل دور بكل النظام (دازاي 12-07، docs/DESIGN-UNIFY.md ٤) ═══
// الصفحة ما تختار لون ولا مقاس: تختار الدور.
//   الدور                         المكوّن             الصنف               الكلمة
//   حفظ                           <SaveButton>        btn primary         «حفظ» / «حفظ الزبون»
//   إضافة (بالترويسة)             <AddButton what>    btn primary         «+ إضافة X»
//   إلغاء = سد النموذج بلا حفظ    <CancelButton>      btn                 «إلغاء» (بعد زر التأكيد)
//   تعديل بالسطر                  <EditButton>        btn soft sm         «✏️ تعديل»
//   تفاصيل بالسطر                 <DetailsButton>     btn soft sm         «👁 تفاصيل»
//   موافقة / اعتماد / قبول        <ApproveButton>     btn success         «✓ موافقة»
//   رفض، وإلغاء سجل               <RejectButton>      btn danger-soft     «✕ رفض» / «✕ إلغاء الحجز»
//   مشكلة / تنبيه / إرجاع         <WarnButton>        btn warn-soft       «⚠️ بيه مشكلة»
//   حذف / إزالة (يسأل دائماً)     <DeleteButton>      btn del             «🗑️ حذف» / «🗑️ شيل» / «⏹ إيقاف»
// والأزرار الثانوية العادية (تصدير، طباعة): className="btn".

type BtnProps = ButtonHTMLAttributes<HTMLButtonElement> & { sm?: boolean }

const cls = (base: string, p: BtnProps) => 'btn ' + base + (p.sm ? ' sm' : '') + (p.className ? ' ' + p.className : '')

function make(base: string, label: ReactNode, type: 'button' | 'submit' = 'button') {
  return function RoleButton({ sm, className, children, ...rest }: BtnProps) {
    return <button type={type} {...rest} className={cls(base, { sm, className })}>{children ?? label}</button>
  }
}

// حفظ — type=submit (جوّا النموذج). busy يبدّل الكلمة «جاري الحفظ…» ويقفله.
export function SaveButton({ busy, sm, className, children, disabled, ...rest }: BtnProps & { busy?: boolean }) {
  return <button type="submit" {...rest} disabled={disabled || busy} className={cls('primary', { sm, className })}>{busy ? 'جاري الحفظ…' : children ?? 'حفظ'}</button>
}
// إضافة — «+ إضافة X» بالترويسة (الجهة الثانية من العنوان).
export function AddButton({ what, sm, className, children, ...rest }: BtnProps & { what?: string }) {
  return <button type="button" {...rest} aria-label={rest['aria-label'] ?? (what ? 'إضافة ' + what : undefined)} className={cls('primary', { sm, className })}>{children ?? '+ إضافة' + (what ? ' ' + what : '')}</button>
}
export const CancelButton = make('', 'إلغاء')
export const EditButton = make('soft sm', '✏️ تعديل')
export const ApproveButton = make('success', '✓ موافقة')
export const RejectButton = make('danger-soft', '✕ رفض')
export const WarnButton = make('warn-soft', '⚠️ بيه مشكلة')

// تفاصيل — open = المفتوح حالياً (يصير كحلي).
export function DetailsButton({ open, sm: _sm, className, children, ...rest }: BtnProps & { open?: boolean }) {
  void _sm
  return <button type="button" aria-pressed={open ?? undefined} {...rest} className={cls('soft sm', { className })}>{children ?? '👁 تفاصيل'}</button>
}

// ═══ حذف / إزالة — نفس الشكل بكل مكان، ويسأل دائماً ═══
//   <DeleteButton confirm="تحذف البند؟" onConfirm={() => del('/x/' + id)} />
//   <DeleteButton label="⏹ إيقاف" ok="إيقاف" confirm="توقف العقد؟" reason="سبب الإيقاف" onConfirm={(why) => post(…, { reason: why })} />
// reason = يسأل سبب (askInput) بدل نعم/لا. وهو يشتغل ينقفل ويگول «جاري…»؛ الغلط يطلع بإشعار.
export function DeleteButton({ confirm, onConfirm, label = '🗑️ حذف', ok = 'حذف', reason, sm: _sm, className, disabled, ...rest }:
  Omit<BtnProps, 'onClick' | 'children'> & { confirm: string; onConfirm: (reason?: string) => unknown; label?: ReactNode; ok?: string; reason?: string }) {
  void _sm
  const [busy, setBusy] = useState(false)
  const click = async () => {
    let why: string | undefined
    if (reason) {
      const r = await askInput(confirm, reason)
      if (r == null) return
      why = r
    } else if (!(await askConfirm(confirm, { danger: true, ok }))) return
    setBusy(true)
    try {
      await onConfirm(why)
    } catch (e) {
      toast(errMsg(e), true)
    } finally {
      setBusy(false)
    }
  }
  return <button type="button" {...rest} disabled={disabled || busy} onClick={click} className={'btn del' + (className ? ' ' + className : '')}>{busy ? 'جاري…' : label}</button>
}
