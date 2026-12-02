// كيف يدخل المستخدم بما كتبه: البريد اسم دخول بديل ومعه كلمة السر دائماً (رمز البريد للاسترجاع فقط)،
// ورقم الهاتف وحده يطلب رمزاً يصل إليه (إن كان مفعّلاً).
const PHONE_PATTERN = /^(?:(?:\+|00)\d{8,15}|07\d{9})$/;

export function codeChannel(value: string, options: { phoneLogin: boolean }): "phone" | null {
  return options.phoneLogin && PHONE_PATTERN.test(value.trim().replace(/[\s-]/g, "")) ? "phone" : null;
}
