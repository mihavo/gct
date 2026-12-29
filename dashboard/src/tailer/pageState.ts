import type { Line, TailerEvent } from "@/tailer/stream"

const keptLines = 2000

export type Clock = { now: number; at: number }

export type Received = { event: TailerEvent; at: number }

export type Known = {
  contact: "waiting" | "live" | "lost"
  clock: Clock
  sources: string[]
  lines: Line[]
  replacing: boolean
}

export const nothingKnown: Known = {
  contact: "waiting",
  clock: { now: 0, at: 0 },
  sources: [],
  lines: [],
  replacing: false,
}

export function afterEvents(known: Known, received: Received[]): Known {
  let { contact, clock, sources, lines, replacing } = known
  const added: Line[] = []
  for (const { event, at } of received) {
    if (event.name !== "hello" && replacing) {
      replacing = false
      lines = []
      added.length = 0
    }
    if (event.name === "line") {
      added.push(event.line)
      continue
    }
    clock = { now: event.now, at }
    if (event.name === "hello") {
      contact = "live"
      sources = event.sources
      replacing = true
    }
  }
  if (added.length > 0) {
    lines = lines.concat(added).slice(-keptLines)
  }
  return { contact, clock, sources, lines, replacing }
}

export function afterLoss(known: Known): Known {
  return { ...known, contact: "lost", replacing: false }
}

export function afterHiding(known: Known): Known {
  return { ...known, contact: "waiting", replacing: false }
}
