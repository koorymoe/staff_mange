// --- مسودة محلية للنماذج الطويلة: تُحفظ في المتصفح أثناء الكتابة حتى لا يضيع النص إن أُغلقت الصفحة بالخطأ ---
// المفتاح يحمل رقم المستخدم، وتُمسح كل المسودات عند تسجيل الخروج حتى لا يراها غيره على الجهاز نفسه.

const PREFIX = "asbat-draft:";
const MAX_AGE_MS = 7 * 24 * 60 * 60 * 1000;

type Stored<T> = { at: number; value: T };

export const draftKey = (form: string, user: number | string) => `${PREFIX}${form}:${user}`;

export function readDraft<T>(key: string, now = Date.now()): T | null {
  try {
    const raw = window.localStorage.getItem(key);
    if (!raw) return null;
    const stored = JSON.parse(raw) as Stored<T>;
    if (!stored || typeof stored.at !== "number" || now - stored.at > MAX_AGE_MS) {
      window.localStorage.removeItem(key);
      return null;
    }
    return stored.value;
  } catch {
    return null;
  }
}

export function writeDraft<T>(key: string, value: T, now = Date.now()) {
  try {
    window.localStorage.setItem(key, JSON.stringify({ at: now, value } satisfies Stored<T>));
  } catch {
    // التخزين ممتلئ أو ممنوع (نافذة خاصة): النموذج يعمل بلا مسودة.
  }
}

export function clearDraft(key: string) {
  try {
    window.localStorage.removeItem(key);
  } catch {
    // لا شيء
  }
}

export function clearAllDrafts() {
  try {
    const storage = window.localStorage;
    const keys = Array.from({ length: storage.length }, (_, index) => storage.key(index) ?? "");
    for (const key of keys) if (key.startsWith(PREFIX)) storage.removeItem(key);
  } catch {
    // لا شيء
  }
}
