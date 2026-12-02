"use client";

import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useCallback } from "react";

// --- حالة التنقل داخل الصفحة تُحفظ في الرابط: زر الرجوع يرجع خطوة واحدة، والتحديث أو المشاركة يفتحان المكان نفسه ---

const NONE: string[] = [];

function useUpdate() {
  const params = useSearchParams();
  const router = useRouter();
  const pathname = usePathname();
  return useCallback((changes: Record<string, string | null>, replace = false) => {
    const next = new URLSearchParams(params.toString());
    for (const [key, value] of Object.entries(changes)) {
      if (value === null || value === "") next.delete(key);
      else next.set(key, value);
    }
    const query = next.toString();
    const url = query ? `${pathname}?${query}` : pathname;
    if (replace) router.replace(url, { scroll: false });
    else router.push(url, { scroll: false });
  }, [params, router, pathname]);
}

/** قيمة من قائمة معروفة (تبويب مثلاً)؛ القيمة الافتراضية لا تُكتب في الرابط. */
export function useUrlChoice<T extends string>(key: string, choices: readonly T[], fallback: T, clears: string[] = NONE) {
  const params = useSearchParams();
  const update = useUpdate();
  const raw = params.get(key);
  const value = (choices as readonly string[]).includes(raw ?? "") ? (raw as T) : fallback;
  const set = useCallback((next: T) => {
    update({ [key]: next === fallback ? null : next, ...Object.fromEntries(clears.map((name) => [name, null])) });
  }, [update, key, fallback, clears]);
  return [value, set] as const;
}

/** معرّف رقمي (موظف، محافظة…)؛ null يحذفه من الرابط. replace للاختيار الأول التلقائي حتى لا يُضاف خطوة رجوع زائدة. */
export function useUrlId(key: string, clears: string[] = NONE) {
  const params = useSearchParams();
  const update = useUpdate();
  const raw = params.get(key);
  const value = raw && /^\d+$/.test(raw) ? Number(raw) : null;
  const set = useCallback((next: number | null, options: { replace?: boolean } = {}) => {
    update({ [key]: next === null ? null : String(next), ...Object.fromEntries(clears.map((name) => [name, null])) }, options.replace);
  }, [update, key, clears]);
  return [value, set] as const;
}
