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
import { filterBy, lineCount, switchChoice } from "./tailer-filters"
import { openedLines, roundButtons, toggleRound } from "./tailer-rounds"

const tables = Object.values(strangeTables)
const allSources = ["checker", "second", "gate"]
const levels = ["INFO", "WARN", "ERROR", "No level"]

const gateLines = [
  "2026/12/29 16:02:06 INFO Request Details RequestID=7 path=/orders",
  "2026/12/29 16:02:06 WARN route is unhealthy route=orders",
  "2026/12/29 16:02:06 ERROR 1.207ms [a.b] plain",
  "2026/12/29 16:02:06 DEBUG 3ms EOF",
]

const texts = [
  "",
  "  ",
  "uNREACHABLE",
  " 1.207MS ",
  "3ms",
  "eof",
  "200       ok",
  "16:02:06",
  "12/29 16:02:06 w",
  "ROUND AT",
  "requestid=7 path",
  "[a.b]",
  "plain",
  "target-0007",
  "é",
  "zzz",
]

type Choices = {
  text: string
  sources: string[]
  hiddenSources: Set<string>
  hiddenLevels: Set<string>
}

type Shown = { row: ModelRow; says: string; lines: string[] }

function has(line: string, text: string) {
  return line.toLowerCase().includes(text.trim().toLowerCase())
}

function readTarget(heading: string, line: string) {
  const cells = Array.from(line)
  const cut = (from: string, to: string) =>
    cells.slice(heading.indexOf(from), heading.indexOf(to)).join("").trimEnd()
  return `${cut("TARGET", "STATUS")} ${cut("RESULT", "DURATION")}`
}

function show(row: ModelRow, choices: Choices): Shown | undefined {
  if (row.kind === "gap") {
    const count = row.missing.toLocaleString("en-US")
    const says =
      row.missing === "unknown"
        ? restarted
        : row.missing === 1
          ? "1 line is missing"
          : `${count} lines are missing`
    return { row, says, lines: [] }
  }
  const { source, texts: lines } = row
  const { text, sources, hiddenSources, hiddenLevels } = choices
  const [, found] = lines[0].match(/^[\d/]+ [\d:]+ (INFO|WARN|ERROR) /) ?? []
  const level = (row.kind === "line" && found) || "No level"
  const isHidden = sources.includes(source) && hiddenSources.has(source)
  if (isHidden || hiddenLevels.has(level)) {
    return undefined
  }
  if (row.kind === "line") {
    return has(lines[0], text)
      ? { row, says: `${source} ${lines[0]}`, lines }
      : undefined
  }
  const says = `${source} round at ${lines[0].slice(-8)}`
  if (has(lines[0], text)) {
    return { row, says: says + (row.result ? `, ${row.result}` : ""), lines }
  }
  const matches = lines
    .slice(2, row.result ? -1 : undefined)
    .filter((line) => has(line, text))
  if (matches.length === 0) {
    return undefined
  }
  const result =
    matches.length === 1
      ? readTarget(lines[1], matches[0])
      : `${matches.length} targets match`
  return { row, says: `${says}, ${result}`, lines: matches }
}

function countOf(shown: Shown[], total: number, choices: Choices) {
  const { text, sources, hiddenSources, hiddenLevels } = choices
  const isFiltered =
    text.trim() !== "" ||
    hiddenLevels.size > 0 ||
    sources.some((source) => hiddenSources.has(source))
  const count = shown.reduce((sum, { lines }) => sum + lines.length, 0)
  const start = isFiltered ? `${count.toLocaleString("en-US")} of ` : ""
  const lines = `${total.toLocaleString("en-US")} ${total === 1 ? "line" : "lines"}`
  return `${start}${lines}, keeps the latest 2,000`
}

test.each([1, 2, 3, 4, 5, 6, 7, 8])(
  "the filters show what matches while lines and filters change, sequence %i",
  { timeout: 30_000 },
  async (seed) => {
    const roll = createDice(seed)
    const next = createStream(roll, tables)
    const model = createModel()
    const opened = new Set<ModelRow>()
    const choices: Choices = {
      text: "",
      sources: allSources,
      hiddenSources: new Set(),
      hiddenLevels: new Set(),
    }
    const { streams } = await openTailer()
    let run = 1
    let newest = 0
    await say(streams[0], hello({ run: "run1", sources: allSources }))

    async function changeFilter() {
      const flip = async (hidden: Set<string>, name: string) => {
        await switchChoice(name)
        if (!hidden.delete(name)) {
          hidden.add(name)
        }
      }
      switch (roll(5)) {
        case 0:
          return flip(
            choices.hiddenSources,
            choices.sources[roll(choices.sources.length)]
          )
        case 1:
          return flip(choices.hiddenLevels, levels[roll(levels.length)])
        default:
          choices.text = texts[roll(texts.length)]
          return filterBy(choices.text)
      }
    }

    async function send(batch: Sent[]) {
      let events = ""
      for (const given of batch) {
        const isGate = given.kind === "line" && given.source === "gate"
        const sent: Sent =
          isGate && roll(2) ? { ...given, text: gateLines[roll(4)] } : given
        model.add(sent)
        if (sent.kind === "line") {
          const { text, source } = sent
          events += lineOf(`run${run}`, ++newest, text, { source })
        } else if (sent.kind === "missing") {
          newest += sent.lines
          events += missingLines(sent.lines)
        } else {
          await say(streams.at(-1)!, events)
          streams.at(-1)!.end()
          await advance(2000)
          if (sent.kind === "restart") {
            run++
            newest = 0
            choices.sources = allSources.filter(() => roll(3) > 0)
            if (choices.sources.length === 0) {
              choices.sources = ["gate"]
            }
          }
          events = ""
          await say(
            streams.at(-1)!,
            hello({ run: `run${run}`, sources: choices.sources })
          )
        }
      }
      streams.at(-1)!.send(events)
      if (roll(2)) {
        await changeFilter()
      }
      await advance(100)
    }

    function check() {
      const shown = model.rows.flatMap((row) => show(row, choices) ?? [])
      const isOpen = ({ row }: Shown) => opened.has(row)
      const context = JSON.stringify([choices.text, choices.sources])
      expect(rows(), context).toEqual(
        shown.map((item) => item.says + (isOpen(item) ? item.lines.join("") : ""))
      )
      expect(lineCount(), context).toBe(
        countOf(shown, model.countLines(), choices)
      )
      const elements = rowElements()
      shown.forEach((item, index) => {
        if (isOpen(item)) {
          expect(openedLines(elements[index])).toEqual(item.lines)
        }
      })
      return shown.filter(({ row }) => row.kind === "round")
    }

    await send(next(20))
    if (seed % 2 === 0) {
      while (model.countLines() < kept - 100) {
        const source = allSources[roll(2)]
        await send([...sendTable(source, tableWith(20 + roll(40))), ...next(9)])
      }
    }
    for (let step = 0; step < 30; step++) {
      await send(next(1 + roll(step % 10 === 9 ? 900 : 25)))
      if (roll(3) === 0) {
        await changeFilter()
      }
      const rounds = check()
      expect(roundButtons()).toHaveLength(rounds.length)
      if (rounds.length > 0) {
        const index = roll(rounds.length)
        const { row } = rounds[index]
        toggleRound(index)
        if (!opened.delete(row)) {
          opened.add(row)
        }
        check()
      }
    }
  }
)
