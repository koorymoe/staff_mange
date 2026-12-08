// «إجازاتي» بـ«دوامي» (ATTENDANCE ٦.١ «يطلبها ويتابعها»): الطلبات اللي تنتظر تبين دايماً وبالأول
// (حتى لو عنده إجازات معتمدة أبعد)، وبعدها الأحدث لحد limit، والباقي ورا «المزيد».
export function myLeavesShown<T extends { status: string }>(list: T[], limit: number, all: boolean): { shown: T[]; more: number } {
  const pending = list.filter((l) => l.status === 'pending')
  const rest = list.filter((l) => l.status !== 'pending')
  const ordered = [...pending, ...rest]
  if (all) return { shown: ordered, more: 0 }
  const shown = [...pending, ...rest.slice(0, Math.max(0, limit - pending.length))]
  return { shown, more: ordered.length - shown.length }
}
