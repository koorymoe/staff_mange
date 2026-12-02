// صلاحيات تعمل «ضمن وحدة الشيء» (مثل القاعة): النطاق الذاتي لا يغطي أي شيء منها، فننبّه عند الإسناد.
const UNIT_ONLY_PREFIXES = ["halls."];

export function selfScopeMisses(codes: readonly string[], scopeType: string): boolean {
  return scopeType === "SELF" && codes.some((code) => UNIT_ONLY_PREFIXES.some((prefix) => code.startsWith(prefix)));
}
