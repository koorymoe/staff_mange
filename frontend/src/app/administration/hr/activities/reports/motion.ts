import { useEffect, useRef, useState } from "react";

/** رقم يعدّ صعوداً حتى قيمته (حركة قصيرة؛ تُلغى لمن يفضّل تقليل الحركة). */
export function useCountUp(value: number, duration = 900) {
  const [shown, setShown] = useState(0);
  const from = useRef(0);
  useEffect(() => {
    const still = typeof window !== "undefined" && window.matchMedia?.("(prefers-reduced-motion: reduce)").matches;
    const start = performance.now();
    const origin = from.current;
    let frame = 0;
    const tick = (now: number) => {
      const progress = still ? 1 : Math.min((now - start) / duration, 1);
      const eased = 1 - Math.pow(1 - progress, 3);
      const next = origin + (value - origin) * eased;
      setShown(next);
      if (progress < 1) frame = requestAnimationFrame(tick);
      else from.current = value;
    };
    frame = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(frame);
  }, [value, duration]);
  return Number.isInteger(value) ? Math.round(shown) : Math.round(shown * 10) / 10;
}
