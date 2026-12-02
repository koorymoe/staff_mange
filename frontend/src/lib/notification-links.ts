// رابط الإشعار يأتي من الخادم؛ نفتحه فقط إن كان صفحة داخل النظام (يبدأ بـ / وليس // ولا /\).
export function safeLink(link: string | null | undefined): string | null {
  if (!link || !link.startsWith("/") || link.startsWith("//") || link.startsWith("/\\")) return null;
  return link;
}
