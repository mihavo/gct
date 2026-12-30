import type { Line, TailerEvent } from "@/tailer/stream"

const keptLines = 2000

export type Clock = { now: number; at: number }

export type Received = { event: TailerEvent; at: number }

export type Gap = { id: string; missing: number | "unknown" }

export type Row = Line | Gap

export type Known = {
  contact: "waiting" | "live" | "lost"
  clock: Clock
  sources: string[]
  run?: string
  rows: Row[]
}

export const nothingKnown: Known = {
  contact: "waiting",
  clock: { now: 0, at: 0 },
  sources: [],
  rows: [],
}

export function isGap(row: Row): row is Gap {
  return "missing" in row
}

export function findLastLine(rows: Row[]) {
  return rows.findLast((row): row is Line => !isGap(row))
}

export function afterEvents(known: Known, received: Received[]): Known {
  let { contact, clock, sources, run, rows } = known
  const added: Line[] = []

  function settle() {
    if (added.length > 0) {
      rows = keepNewest(rows.concat(added))
      added.length = 0
    }
  }

  for (const { event, at } of received) {
    switch (event.name) {
      case "line":
        added.push(event.line)
        break
      case "missing":
        settle()
        rows = withGap(rows, event.lines)
        break
      case "alive":
        clock = { now: event.now, at }
        break
      case "hello":
        settle()
        rows =
          run === undefined || run === event.run
            ? withoutOpeningCount(rows)
            : withGap(rows, "unknown")
        contact = "live"
        clock = { now: event.now, at }
        sources = event.sources
        run = event.run
        break
    }
  }
  settle()
  return { contact, clock, sources, run, rows }
}

export function afterLoss(known: Known): Known {
  return { ...known, contact: "lost" }
}

export function afterHiding(known: Known): Known {
  return { ...known, contact: "waiting" }
}

function withGap(rows: Row[], missing: Gap["missing"]): Row[] {
  const last = rows.at(-1)
  if (!last || !isGap(last)) {
    return [...rows, { id: `after ${last?.id ?? "nothing"}`, missing }]
  }
  if (last.missing === "unknown") {
    return rows
  }
  return [...rows.slice(0, -1), { ...last, missing }]
}

function withoutOpeningCount(rows: Row[]) {
  const [first] = rows
  const onlyCount =
    rows.length === 1 && isGap(first) && first.missing !== "unknown"
  return onlyCount ? [] : rows
}

function keepNewest(rows: Row[]) {
  let lines = 0
  const lastDropped = rows.findLastIndex(
    (row) => !isGap(row) && ++lines > keptLines
  )
  return rows.slice(lastDropped + 1)
}
