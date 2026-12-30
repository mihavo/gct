export const kept = 2000

export type Table = { result: string; lines: string[] }

type Role = "first" | "middle" | "last" | "other"

export type Sent =
  | { kind: "line"; source: string; text: string; role: Role; result?: string }
  | { kind: "missing"; lines: number }
  | { kind: "restart" }
  | { kind: "reconnect" }

export type ModelRow =
  | { kind: "line"; source: string; texts: string[] }
  | { kind: "round"; source: string; texts: string[]; result?: string }
  | { kind: "gap"; missing: number | "unknown" }

export function tableWith(targets: number): Table {
  const row = (name: string, rest: string) => name.padEnd(13) + rest
  return {
    result: `all ${targets} ok`,
    lines: [
      "round at 2026-12-29 16:02:06",
      row("TARGET", "STATUS  EXPECTED  RESULT  DURATION  ERROR"),
      ...Array.from({ length: targets }, (_, index) =>
        row(
          `target-${String(index).padStart(4, "0")}`,
          "200     200       OK      3ms       "
        )
      ),
      `${targets} targets, ${targets} ok, 0 not ok`,
    ],
  }
}

export function sendTable(source: string, { lines, result }: Table): Sent[] {
  return lines.map((text, index) => {
    const isLast = index === lines.length - 1
    return {
      kind: "line",
      source,
      text,
      role: index === 0 ? "first" : isLast ? "last" : "middle",
      ...(isLast && { result }),
    }
  })
}

export function createModel() {
  const rows: ModelRow[] = []
  const open = new Map<string, ModelRow & { kind: "round" }>()

  const countLines = () =>
    rows.reduce(
      (count, row) => count + (row.kind === "gap" ? 0 : row.texts.length),
      0
    )

  function makeRoom() {
    while (countLines() >= kept) {
      const oldest = rows.findIndex(({ kind }) => kind !== "gap")
      const [gone] = rows.splice(0, oldest + 1).slice(-1)
      for (const [source, round] of open) {
        if (round === gone) {
          open.delete(source)
        }
      }
    }
  }

  function addGap(missing: number | "unknown") {
    open.clear()
    const last = rows.at(-1)
    if (last?.kind !== "gap") {
      rows.push({ kind: "gap", missing })
    } else if (last.missing !== "unknown") {
      last.missing = missing
    }
  }

  function add(sent: Sent) {
    if (sent.kind === "missing") {
      addGap(sent.lines)
    } else if (sent.kind === "restart") {
      addGap("unknown")
    } else if (sent.kind === "reconnect") {
      const [only] = rows
      if (rows.length === 1 && only.kind === "gap" && only.missing !== "unknown") {
        rows.pop()
      }
    } else if (sent.kind === "line") {
      makeRoom()
      const { source, text, role, result } = sent
      const round = open.get(source)
      if (role === "first") {
        const row = { kind: "round" as const, source, texts: [text] }
        rows.push(row)
        open.set(source, row)
      } else if (role !== "other" && round) {
        round.texts.push(text)
        if (role === "last") {
          round.result = result
          open.delete(source)
        }
      } else {
        rows.push({ kind: "line", source, texts: [text] })
      }
    }
  }

  return { rows, add, countLines }
}

type Roll = (sides: number) => number

const looseLines = [
  "",
  "2026/12/29 16:02:06 INFO Shutting down worker...",
  "the round at 2026-12-29 16:02:06",
  "round at 2026-12-29 16:02:06 ",
  "round at noon",
]

const looseGateLines = [
  ...looseLines,
  "no results",
  "2 targets, 2 ok, 0 not ok",
  "a       200     200       OK      1ms       ",
]

export function createStream(roll: Roll, tables: Table[]) {
  const sources = ["checker", "second", "gate"]
  const queues = new Map<string, Sent[]>()
  const pick = <Item>(items: Item[]) => items[roll(items.length)]

  function nextLine(): Sent {
    const source = pick(sources)
    const queue = queues.get(source) ?? []
    if (source === "gate") {
      return { kind: "line", source, text: pick(looseGateLines), role: "other" }
    }
    if (roll(6) === 0) {
      return { kind: "line", source, text: pick(looseLines), role: "other" }
    }
    const isFree = queue.length === 0
    if (isFree || roll(25) === 0) {
      queue.splice(0, queue.length, ...sendTable(source, pick(tables)))
      if (isFree && roll(12) === 0) {
        queue.shift()
        queues.set(source, queue)
        return { kind: "line", source, text: "round at noon", role: "other" }
      }
    }
    queues.set(source, queue)
    return queue.shift()!
  }

  return (count: number) =>
    Array.from({ length: count }, (): Sent => {
      switch (roll(60)) {
        case 0:
          return { kind: "missing", lines: 1 + roll(3000) }
        case 1:
          return { kind: "restart" }
        case 2:
        case 3:
          return { kind: "reconnect" }
        default:
          return nextLine()
      }
    })
}
