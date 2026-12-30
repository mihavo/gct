import { addToRound, startRound, type Round } from "@/tailer/rounds"
import type { Line, TailerEvent } from "@/tailer/stream"

export const keptLines = 2000

export type Clock = { now: number; at: number }

export type Received = { event: TailerEvent; at: number }

export type Gap = { id: string; missing: number | "unknown" }

export type Row = Line | Round | Gap

export type Waiting = Line | Pick<Gap, "missing">

export type Known = {
  contact: "waiting" | "live" | "lost"
  clock: Clock
  sources: string[]
  run?: string
  isFollowing: boolean
  rows: Row[]
  rowSources: string[]
  waiting: Waiting[]
  lastReadAt?: number
  lastReadBySource: ReadonlyMap<string, number>
}

export const nothingKnown: Known = {
  contact: "waiting",
  clock: { now: 0, at: 0 },
  sources: [],
  isFollowing: true,
  rows: [],
  rowSources: [],
  waiting: [],
  lastReadBySource: new Map(),
}

export function isGap<Item extends Row | Waiting>(
  row: Item
): row is Extract<Item, { missing: unknown }> {
  return "missing" in row
}

export function isRound(row: Row): row is Round {
  return "lines" in row
}

export function afterEvents(known: Known, received: Received[]): Known {
  const { isFollowing } = known
  let { contact, clock, sources, run, lastReadAt } = known
  const readNow = new Map<string, number>()
  let changes: Changes | undefined
  const change = () =>
    (changes ??= isFollowing ? changeRows(known.rows) : holdBack(known))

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
  const lastReadBySource =
    readNow.size > 0
      ? new Map([...known.lastReadBySource, ...readNow])
      : known.lastReadBySource
  return {
    ...known,
    contact,
    clock,
    sources,
    run,
    rowSources: isFollowing ? sources : known.rowSources,
    lastReadAt,
    lastReadBySource,
    ...changes?.finish(),
  }
}

export function afterScroll(known: Known, isFollowing: boolean): Known {
  if (isFollowing === known.isFollowing) {
    return known
  }
  if (!isFollowing) {
    return { ...known, isFollowing }
  }
  return {
    ...known,
    isFollowing,
    rows: joinWaiting(known),
    rowSources: known.sources,
    waiting: [],
  }
}

export function afterFilterChange(known: Known): Known {
  const rowSources = [...new Set([...known.rowSources, ...known.sources])]
  return { ...known, rowSources }
}

export function joinWaiting({ rows, waiting }: Pick<Known, "rows" | "waiting">) {
  const changes = changeRows(rows)
  for (const item of waiting) {
    if (isGap(item)) {
      changes.addGap(item.missing)
    } else {
      changes.addLine(item)
    }
  }
  return changes.finish().rows
}

export function afterLoss(known: Known): Known {
  return { ...known, contact: "lost" }
}

export function afterHiding(known: Known): Known {
  return { ...known, contact: "waiting" }
}

type Changes = {
  addLine: (line: Line) => void
  addGap: (missing: Gap["missing"]) => void
  dropOpeningCount: () => void
  finish: () => Partial<Known>
}

function holdBack({ rows, waiting: before }: Known): Changes {
  const waiting = [...before]
  return {
    addLine(line) {
      waiting.push(line)
    },
    addGap(missing) {
      const last = waiting.at(-1)
      if (!last || !isGap(last)) {
        waiting.push({ missing })
      } else if (last.missing !== "unknown") {
        waiting[waiting.length - 1] = { missing }
      }
    },
    dropOpeningCount() {},
    finish: () => ({ waiting: keepNewest(waiting, rows.at(-1)) }),
  }
}

function keepNewest(waiting: Waiting[], above?: Row): Waiting[] {
  let excess = waiting.filter((item) => !isGap(item)).length - keptLines
  if (excess <= 0) {
    return waiting
  }
  let missing = above && isGap(above) ? above.missing : 0
  let first = 0
  const [opening] = waiting
  if (isGap(opening)) {
    missing = missing === "unknown" ? missing : opening.missing
    first++
  }
  while (excess > 0 || isGap(waiting[first])) {
    const item = waiting[first]
    if (isGap(item)) {
      missing = addMissing(missing, item.missing)
    } else {
      missing = addMissing(missing, 1)
      excess--
    }
    first++
  }
  return [{ missing }, ...waiting.slice(first)]
}

function addMissing(one: Gap["missing"], other: Gap["missing"]) {
  return one === "unknown" || other === "unknown" ? "unknown" : one + other
}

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
      return { rows: isSame ? before : rows.slice(first) }
    },
  }
}

function countLines(row: Row) {
  if (isGap(row)) {
    return 0
  }
  return isRound(row) ? row.lines.length : 1
}
