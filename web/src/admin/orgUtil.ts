import { api } from '../lib/api'
import type { Position, Unit, Version } from '../lib/types'

export async function activeTree(): Promise<Unit | null> {
  try {
    return (await api<{ root: Unit }>('/org/tree')).root
  } catch {
    return null
  }
}

export function flatUnits(u: Unit | null | undefined, depth = 0, out: { unit: Unit; depth: number }[] = []) {
  if (!u) return out
  out.push({ unit: u, depth })
  u.children.forEach((c) => flatUnits(c, depth + 1, out))
  return out
}

export function flatPositions(u: Unit | null | undefined): (Position & { unitName: string })[] {
  return flatUnits(u).flatMap(({ unit }) => unit.positions.map((p) => ({ ...p, unitName: unit.nameAr })))
}

export const STATUS_LABEL: Record<Version['status'], string> = { draft: 'مسودة', active: 'فعّال', archived: 'مؤرشف', discarded: 'مطروحة' }
