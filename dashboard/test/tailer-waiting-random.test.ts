import { describe, expect, test } from "vitest"
import {
  countWaiting,
  createFilter,
  levelChoices,
  type Filters,
} from "@/tailer/filters"
import {
  afterEvents,
  afterScroll,
  isGap,
  isRound,
  joinWaiting,
  nothingKnown,
  type Known,
  type Row,
} from "@/tailer/pageState"
import { takeApart } from "@/tailer/parts"
import type { TailerEvent } from "@/tailer/stream"
import {
  createModel,
  createStream,
  kept,
  sendTable,
  tableWith,
  type ModelRow,
  type Sent,
} from "./rounds-model"
import { findShown } from "./shown-lines"
import { strangeTables } from "./strange-tables"
import { createDice } from "./tailer"

type SentLine = Extract<Sent, { kind: "line" }>

type Written = { run: number; number: number; line: SentLine }

type Arrived = Written | "gap" | "restart"

const allSources = ["checker", "second", "gate"]

const texts = [
  "",
  "ok",
  "UNREACHABLE",
  "16:02:06",
  "not ok",
  "target-000",
  "a",
  "3ms",
  "worker",
  "zzz",
]

const leveled = [
  "2026/12/29 16:02:06 WARN route is unhealthy route=orders",
  "2026/12/29 16:02:06 ERROR worker stopped",
]

function createPage() {
  const model = createModel()
  const inPage = new Map<ModelRow, number>()
  let known: Known = nothingKnown
  let run = 1
  let newest = 0
  let lastSent = 0
  let sources = allSources
  let last: Written | undefined
  let arrived: Arrived[] = []

  function gapBefore(next: Written): Sent {
    return last!.run === next.run
      ? { kind: "missing", lines: next.number - last!.number - 1 }
      : { kind: "restart" }
  }

  function settle() {
    const lines = arrived.filter((item) => typeof item === "object")
    const firstKept = lines.at(-kept) ?? lines[0]
    let isFirst = lines.length > kept
    const left = isFirst ? arrived.slice(arrived.indexOf(firstKept)) : arrived
    left.forEach((item, index) => {
      if (item === "restart") {
        model.add({ kind: "restart" })
      } else if (item === "gap") {
        const next = left.slice(index).find((later) => typeof later === "object")
        const missing = next
          ? gapBefore(next)
          : { kind: "missing" as const, lines: newest - last!.number }
        model.add(missing)
      } else {
        if (isFirst) {
          model.add(gapBefore(item))
          isFirst = false
        }
        model.add(item.line)
        last = item
      }
    })
    arrived = []
  }

  function learn(events: TailerEvent[]) {
    const before = known
    known = afterEvents(known, events.map((event) => ({ event, at: 0 })))
    if (known.isFollowing) {
      expect(known.waiting).toEqual([])
      settle()
    } else {
      expect(known.rows).toBe(before.rows)
      expect(known.rowSources).toBe(before.rowSources)
      const held = known.waiting.filter((item) => !isGap(item))
      const count = arrived.filter((item) => typeof item === "object").length
      expect(held).toHaveLength(Math.min(count, kept))
    }
  }

  function hello(): TailerEvent {
    return { name: "hello", run: `run${run}`, now: 0, sources }
  }

  function send(batch: Sent[]) {
    const events: TailerEvent[] = []
    for (const sent of batch) {
      if (sent.kind === "line") {
        newest++
        lastSent = newest
        arrived.push({ run, number: newest, line: sent })
        events.push({
          name: "line",
          line: {
            id: `run${run}-${newest}`,
            source: sent.source,
            readAt: 0,
            text: sent.text,
            parts: takeApart(sent.text),
            cut: false,
          },
        })
      } else if (sent.kind === "missing") {
        if (lastSent > 0) {
          newest += sent.lines
          arrived.push("gap")
          events.push({ name: "missing", lines: newest - lastSent })
        }
      } else {
        if (sent.kind === "restart") {
          run++
          newest = 0
          lastSent = 0
          sources = allSources.filter((_, index) => index !== run % 4)
          arrived.push("restart")
        }
        events.push(hello())
      }
    }
    learn(events)
  }

  return {
    model,
    send,
    known: () => known,
    scrollUp() {
      known = afterScroll(known, false)
      inPage.clear()
      model.rows.forEach((row) => {
        inPage.set(row, row.kind === "gap" ? 0 : row.texts.length)
      })
    },
    jump() {
      known = afterScroll(known, true)
      settle()
    },
    start: () => learn([hello()]),
    countNew: (filters: Filters) =>
      model.rows.reduce(
        (count, row) =>
          count +
          findShown(row, filters, sources).filter(
            (index) => index >= (inPage.get(row) ?? 0)
          ).length,
        0
      ),
  }
}

function countOnButton(known: Known, filters: Filters) {
  const filter = createFilter(filters, known.sources)
  return countWaiting(filter(joinWaiting(known)), known.waiting)
}

function describeRow(row: Row): ModelRow {
  if (isGap(row)) {
    return { kind: "gap", missing: row.missing }
  }
  if (!isRound(row)) {
    return { kind: "line", source: row.source, texts: [row.text] }
  }
  const round = {
    kind: "round" as const,
    source: row.source,
    texts: row.lines.map(({ text }) => text),
  }
  return row.result ? { ...round, result: row.result } : round
}

function expectSame(known: Known, model: ModelRow[]) {
  expect(known.rows.map(describeRow)).toEqual(model)
  const ids = known.rows.flatMap((row) =>
    isGap(row) ? [] : isRound(row) ? row.lines.map(({ id }) => id) : [row.id]
  )
  expect(new Set(ids).size).toBe(ids.length)
  expect(ids.length).toBeLessThanOrEqual(kept)
}

test.each(Array.from({ length: 30 }, (_, index) => index + 1))(
  "after each jump, every line is there once or counted, sequence %i",
  (seed) => {
    const roll = createDice(seed)
    const next = createStream(roll, Object.values(strangeTables))
    const page = createPage()
    const isLong = seed % 3 === 0

    function batch() {
      const sent = next(1 + roll(30)).map((item) =>
        item.kind === "line" && item.role === "other" && roll(3) === 0
          ? { ...item, text: leveled[roll(2)] }
          : item
      )
      return isLong && roll(2)
        ? [...sent, ...sendTable(allSources[roll(2)], tableWith(200 + roll(700)))]
        : sent
    }

    function rollFilters(): Filters {
      return {
        text: texts[roll(texts.length)],
        hiddenSources: new Set(allSources.filter(() => roll(4) === 0)),
        hiddenLevels: new Set(levelChoices.filter(() => roll(4) === 0)),
      }
    }

    page.start()
    page.send(sendTable("checker", tableWith(3)))
    for (let round = 0; round < 15; round++) {
      for (let count = roll(3); count > 0; count--) {
        page.send(batch())
      }
      expectSame(page.known(), page.model.rows)
      page.scrollUp()
      for (let count = roll(isLong ? 8 : 5); count > 0; count--) {
        page.send(batch())
      }
      const filters = Array.from({ length: 6 }, rollFilters)
      const counted = filters.map((filter) => countOnButton(page.known(), filter))
      page.jump()
      expectSame(page.known(), page.model.rows)
      expect(page.known().waiting).toEqual([])
      expect(page.known().rowSources).toBe(page.known().sources)
      expect(counted).toEqual(filters.map(page.countNew))
    }
  }
)

describe("the numbers around the limit", () => {
  const plain = (count: number): Sent[] =>
    Array.from({ length: count }, () => ({
      kind: "line",
      source: "gate",
      text: "plain",
      role: "other",
    }))
  const gap = (lines: number): Sent => ({ kind: "missing", lines })

  function firstRowAfter(before: Sent[], ...batches: Sent[][]) {
    const page = createPage()
    page.start()
    page.send([...plain(10), ...before])
    page.scrollUp()
    batches.forEach(page.send)
    page.jump()
    const [first, ...rest] = page.known().rows.map(describeRow)
    expect(rest.length).toBeGreaterThan(0)
    return first.kind === "gap" ? first.missing : first.kind
  }

  test.each<[string, Sent[], Sent[][], number | "unknown" | "line"]>([
    ["exactly 2,000", [], [plain(kept)], "line"],
    ["2,001", [], [plain(kept + 1)], 1],
    ["2,001, one at a time at the end", [], [plain(kept), plain(1)], 1],
    ["2,000 below a gap", [], [[gap(4)], plain(kept)], 4],
    ["2,001 below a gap", [], [[gap(4)], plain(kept + 1)], 5],
    ["2,001 with a gap behind the first", [], [plain(1), [gap(4)], plain(kept)], 5],
    ["2,001 with a gap behind the second", [], [plain(2), [gap(4)], plain(kept - 1)], 1],
    ["three times too many", [], [plain(kept + 1), plain(2), plain(3)], 6],
    ["2,001 below a gap on the page", [gap(7)], [plain(kept + 1)], 8],
    ["three times too many below a gap on the page", [gap(7)], [plain(kept + 1), plain(2), plain(3)], 13],
    ["a gap that grows and 2,001", [gap(7)], [[gap(2)], plain(kept + 1)], 10],
    ["2,001 below a restart on the page", [{ kind: "restart" }], [plain(kept + 1)], "unknown"],
    ["2,001 and a restart among the first", [gap(7)], [plain(1), [{ kind: "restart" }], plain(kept), plain(5)], "unknown"],
  ])("%s", (_, before, batches, first) => {
    expect(firstRowAfter(before, ...batches)).toBe(first)
  })
})
