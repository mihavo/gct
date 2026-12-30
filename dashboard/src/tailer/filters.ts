import { useState } from "react"
import {
  isGap,
  isRound,
  type Gap,
  type Row,
  type Waiting,
} from "@/tailer/pageState"
import type { Level } from "@/tailer/parts"
import { targetLines, type Round } from "@/tailer/rounds"
import type { Line } from "@/tailer/stream"

export const levelChoices = ["INFO", "WARN", "ERROR", "none"] as const

export type LevelChoice = Level | "none"

export type Filters = {
  text: string
  hiddenSources: ReadonlySet<string>
  hiddenLevels: ReadonlySet<LevelChoice>
}

export type ShownRound = Round & { matches?: Line[] }

export type ShownRow = Line | ShownRound | Gap

export const noFilters: Filters = {
  text: "",
  hiddenSources: new Set(),
  hiddenLevels: new Set(),
}

export function useFilters(opened: URLSearchParams) {
  const [state, setState] = useState(() => openWith(opened, noFilters))
  const current =
    state.opened === opened ? state : openWith(opened, state.filters)
  if (current !== state) {
    setState(current)
  }

  function change(changes: Partial<Filters>) {
    setState(({ opened, filters }) => ({
      opened,
      filters: { ...filters, ...changes },
    }))
  }

  return [current.filters, change] as const
}

function openWith(opened: URLSearchParams, filters: Filters) {
  const text = opened.get("text")
  return { opened, filters: text?.trim() ? { ...filters, text } : filters }
}

export function toggle<Value>(hidden: ReadonlySet<Value>, value: Value) {
  const toggled = new Set(hidden)
  if (!toggled.delete(value)) {
    toggled.add(value)
  }
  return toggled
}

export function hidesSomething(
  { text, hiddenSources, hiddenLevels }: Filters,
  sources: string[]
) {
  return (
    text.trim() !== "" ||
    hiddenLevels.size > 0 ||
    sources.some((source) => hiddenSources.has(source))
  )
}

export function createFilter(filters: Filters, sources: string[]) {
  const { text, hiddenSources, hiddenLevels } = filters
  const searched = fold(text.trim())
  const hidden = new Set(sources.filter((name) => hiddenSources.has(name)))
  const results = new WeakMap<Row, { shown?: ShownRow }>()

  const hasText = (line: Line) => fold(line.text).includes(searched)

  function searchRound(round: Round): ShownRound | undefined {
    if (hasText(round.lines[0])) {
      return round
    }
    const matches = targetLines(round).filter(hasText)
    if (matches.length > 0) {
      return { ...round, matches }
    }
    return round.result && hasText(round.lines.at(-1)!) ? round : undefined
  }

  function show(row: Row): ShownRow | undefined {
    if (isGap(row)) {
      return row
    }
    const level = isRound(row) ? "none" : (row.parts.level ?? "none")
    if (hidden.has(row.source) || hiddenLevels.has(level)) {
      return undefined
    }
    if (searched === "") {
      return row
    }
    if (isRound(row)) {
      return searchRound(row)
    }
    return hasText(row) ? row : undefined
  }

  return function filter(rows: Row[]): ShownRow[] {
    if (!hidesSomething(filters, sources)) {
      return rows
    }
    return rows.flatMap((row) => {
      let result = results.get(row)
      if (!result) {
        result = { shown: show(row) }
        results.set(row, result)
      }
      return result.shown ?? []
    })
  }
}

export function countLines(rows: ShownRow[]) {
  let count = 0
  for (const row of rows) {
    if (isRound(row)) {
      const { matches, lines }: ShownRound = row
      count += (matches ?? lines).length
    } else if (!isGap(row)) {
      count++
    }
  }
  return count
}

export function countWaiting(rows: ShownRow[], waiting: Waiting[]) {
  const held = new Set<Waiting>(waiting)
  let count = 0
  for (const row of rows) {
    if (isRound(row)) {
      const { matches, lines }: ShownRound = row
      count += (matches ?? lines).filter((line) => held.has(line)).length
    } else if (!isGap(row) && held.has(row)) {
      count++
    }
  }
  return count
}

function fold(text: string) {
  return text.toLowerCase().toUpperCase()
}
