import { expect, test } from "vitest"
import { advance } from "./dashboard"
import {
  createModel,
  createStream,
  kept,
  sendTable,
  tableWith,
  type ModelRow,
  type Sent,
} from "./rounds-model"
import { strangeTables } from "./strange-tables"
import {
  createDice,
  hello,
  lineOf,
  missingLines,
  openTailer,
  restarted,
  rowElements,
  rows,
  say,
} from "./tailer"
import { openedLines, roundButtons, toggleRound } from "./tailer-rounds"

const tables = Object.values(strangeTables)

function describeRow(row: ModelRow, isOpen: boolean) {
  if (row.kind === "gap") {
    const { missing } = row
    return missing === "unknown"
      ? restarted
      : missing === 1
        ? "1 line is missing"
        : `${missing.toLocaleString("en-US")} lines are missing`
  }
  const [first] = row.texts
  if (row.kind === "line") {
    return `${row.source} ${first}`
  }
  const result = row.result ? `, ${row.result}` : ""
  const opened = isOpen ? row.texts.join("") : ""
  return `${row.source} round at ${first.slice(-8)}${result}${opened}`
}

async function openPageWithModel() {
  const { streams } = await openTailer()
  const model = createModel()
  let runs = 1
  let newest = 0
  const run = () => `run${runs}`
  await say(streams[0], hello({ run: run() }))

  async function send(batch: Sent[]) {
    let events = ""
    const flush = async () => {
      streams.at(-1)!.send(events)
      events = ""
      await advance(100)
    }
    for (const sent of batch) {
      model.add(sent)
      if (sent.kind === "line") {
        const { text, source } = sent
        events += lineOf(run(), ++newest, text, { source })
      } else if (sent.kind === "missing") {
        newest += sent.lines
        events += missingLines(sent.lines)
      } else {
        await flush()
        streams.at(-1)!.end()
        await advance(2000)
        if (sent.kind === "restart") {
          runs++
          newest = 0
        }
        events = hello({ run: run() })
      }
    }
    await flush()
  }

  return { model, send }
}

test.each(Array.from({ length: 16 }, (_, index) => index + 1))(
  "every line is in one place, in rounds that stay whole, sequence %i",
  { timeout: 30_000 },
  async (seed) => {
    const roll = createDice(seed)
    const next = createStream(roll, tables)
    const { model, send } = await openPageWithModel()
    const opened = new Set<ModelRow>()
    const roundRows = () => model.rows.filter(({ kind }) => kind === "round")

    function check() {
      expect(model.countLines()).toBeLessThanOrEqual(kept)
      expect(rows()).toEqual(
        model.rows.map((row) => describeRow(row, opened.has(row)))
      )
      expect(
        roundButtons().map((button) => button.getAttribute("aria-expanded"))
      ).toEqual(roundRows().map((row) => String(opened.has(row))))
    }

    if (seed % 2 === 0) {
      const sources = ["checker", "second"]
      for (let count = 0; count < 5; count++) {
        const table = tableWith(300 + roll(200))
        await send([...sendTable(sources[roll(2)], table), ...next(roll(10))])
      }
      check()
    }
    for (let step = 0; step < 12; step++) {
      await send(next(1 + roll(40)))
      check()
      const all = roundRows()
      if (all.length > 0) {
        const index = roll(all.length)
        toggleRound(index)
        if (!opened.delete(all[index])) {
          opened.add(all[index])
        }
      }
    }

    roundRows().forEach((row, index) => {
      if (!opened.has(row)) {
        toggleRound(index)
        opened.add(row)
      }
    })
    check()
    const elements = rowElements()
    model.rows.forEach((row, index) => {
      if (row.kind === "round") {
        expect(openedLines(elements[index])).toEqual(row.texts)
      }
    })
  }
)
