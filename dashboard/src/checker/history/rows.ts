import {
  daysOf,
  daysRunIn,
  uptimeOf,
  type Day,
  type Range,
} from "@/checker/history/days"
import { describeRange } from "@/checker/history/words"
import type { History, TargetHistory } from "@/history"
import { byName } from "@/names"
import type { Target } from "@/targets"

export type TargetRow = {
  history: TargetHistory
  days: Day[]
  uptime?: number
  summary: string
}

export type TargetRows = Map<string, TargetRow>

export function rowsOf(history: History, range: Range): TargetRows {
  const daysRun = daysRunIn(history)
  return new Map(
    history.targets.map((target) => {
      const days = daysOf(history, target, range, daysRun)
      return [
        target.name,
        {
          history: target,
          days,
          uptime: uptimeOf(days),
          summary: describeRange(days, range),
        },
      ]
    })
  )
}

export function inOrder(targets: Target[], rows: TargetRows) {
  const rank = ({ name }: Target) => {
    const row = rows.get(name)
    return row ? (row.uptime ?? 10_001) : 10_002
  }
  return targets.toSorted((a, b) => rank(a) - rank(b) || byName(a, b))
}
