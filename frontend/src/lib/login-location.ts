// الموقع اختياري: يُطلب عند فتح الصفحة ويُعرض حاله، لكنه لا يمنع الدخول.
// المتصفح لا يعطي الموقع إلا على https أو localhost، والسيرفر الداخلي يعمل على http، فلو كان شرطاً لما دخل أحد.

export type LocationStatus = "idle" | "asking" | "ready" | "denied" | "unavailable" | "unsupported";

export type LoginLocation =
  | { status: "ready"; latitude: number; longitude: number; accuracy: number }
  | { status: Exclude<LocationStatus, "ready"> };

type Position = { coords: { latitude: number; longitude: number; accuracy: number } };

const round = (value: number) => Math.round(value * 1e5) / 1e5;

export function locationFromPosition(position: Position): LoginLocation {
  const { latitude, longitude, accuracy } = position.coords;
  return { status: "ready", latitude: round(latitude), longitude: round(longitude), accuracy: Math.round(accuracy) };
}

/** 1 = رفض المستخدم الإذن؛ غير ذلك (2 تعذّر التحديد، 3 انتهت المهلة) جهاز لم يحدد موقعه. */
export function locationStatusFromError(error: { code: number }): LocationStatus {
  return error.code === 1 ? "denied" : "unavailable";
}
