import { addToRound, startRound, type Round } from "@/tailer/rounds"
import type { Line, TailerEvent } from "@/tailer/stream"

export const keptLines = 2000

export type Clock = { now: number; at: number }

export type Received = { event: TailerEvent; at: number }

export type Gap = { id: string; missing: number | "unknown" }

export type Row = Line | Round | Gap

export type Known = {
  contact: "waiting" | "live" | "lost"
  clock: Clock
  sources: string[]
  run?: string
  rows: Row[]
  lastReadAt?: number
  lastReadBySource: ReadonlyMap<string, number>
}

export const nothingKnown: Known = {
  contact: "waiting",
  clock: { now: 0, at: 0 },
  sources: [],
  rows: [],
  lastReadBySource: new Map(),
}

export function isGap(row: Row): row is Gap {
  return "missing" in row
}

export function isRound(row: Row): row is Round {
  return "lines" in row
}

export function afterEvents(known: Known, received: Received[]): Known {
  let { contact, clock, sources, run, lastReadAt } = known
  const readNow = new Map<string, number>()
  let changes: Changes | undefined
  const change = () => (changes ??= changeRows(known.rows))

  for (const { event, at } of received) {
    switch (event.name) {
      case "line":
        change().addLine(event.line)
        lastReadAt = event.line.readAt
        readNow.set(event.line.source, lastReadAt)
        break
      case "missing":
        change().addGap(event.lines)
        break
      case "alive":
        clock = { now: event.now, at }
        break
      case "hello":
        if (run === undefined || run === event.run) {
          change().dropOpeningCount()
        } else {
          change().addGap("unknown")
        }
        contact = "live"
        clock = { now: event.now, at }
        sources = event.sources
        run = event.run
        break
    }
  }
  const rows = changes?.finish() ?? known.rows
  const lastReadBySource =
    readNow.size > 0
      ? new Map([...known.lastReadBySource, ...readNow])
      : known.lastReadBySource
  return { contact, clock, sources, run, rows, lastReadAt, lastReadBySource }
}

export function afterLoss(known: Known): Known {
  return { ...known, contact: "lost" }
}

export function afterHiding(known: Known): Known {
  return { ...known, contact: "waiting" }
}

type Changes = ReturnType<typeof changeRows>

function changeRows(before: Row[]) {
  const rows = [...before]
  const openRounds = new Map<string, number>()
  let first = 0
  let lines = 0
  rows.forEach((row, index) => {
    lines += countLines(row)
    if (isRound(row) && !row.isOver) {
      openRounds.set(row.source, index)
    }
  })

  function dropOldest() {
    while (isGap(rows[first])) {
      first++
    }
    const row = rows[first]
    if (isRound(row) && openRounds.get(row.source) === first) {
      openRounds.delete(row.source)
    }
    lines -= countLines(row)
    first++
  }

  function endRound(source: string) {
    const index = openRounds.get(source)
    if (index !== undefined) {
      rows[index] = { ...(rows[index] as Round), isOver: true }
      openRounds.delete(source)
    }
  }

  function growRound(line: Line) {
    const index = openRounds.get(line.source)
    const grown =
      index !== undefined && addToRound(rows[index] as Round, line)
    if (!grown) {
      return false
    }
    rows[index] = grown
    if (grown.isOver) {
      openRounds.delete(line.source)
    }
    return true
  }

  return {
    addLine(line: Line) {
      while (lines >= keptLines) {
        dropOldest()
      }
      lines++
      if (growRound(line)) {
        return
      }
      const round = startRound(line)
      if (round) {
        endRound(line.source)
        openRounds.set(line.source, rows.length)
      }
      rows.push(round ?? line)
    },
    addGap(missing: Gap["missing"]) {
      ;[...openRounds.keys()].forEach(endRound)
      const last = rows.at(-1)
      if (!last || !isGap(last)) {
        rows.push({ id: `after ${last?.id ?? "nothing"}`, missing })
      } else if (last.missing !== "unknown") {
        rows[rows.length - 1] = { ...last, missing }
      }
    },
    dropOpeningCount() {
      const [row] = rows
      if (rows.length === 1 && isGap(row) && row.missing !== "unknown") {
        rows.pop()
      }
    },
    finish() {
      const isSame =
        rows.length === before.length &&
        rows.every((row, index) => row === before[index])
      return isSame ? before : rows.slice(first)
    },
  }
}

function countLines(row: Row) {
  if (isGap(row)) {
    return 0
  }
  return isRound(row) ? row.lines.length : 1
}
