// كلمة مرور عشوائية بنفس قاعدة الخادم: 10 أحرف وأرقام بلا ما يلتبس عند الكتابة (O/0، I/l/1).
const CLEAR = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789";

export function randomPassword(length = 10) {
  const bytes = new Uint32Array(length);
  crypto.getRandomValues(bytes);
  return Array.from(bytes, (value) => CLEAR[value % CLEAR.length]).join("");
}
