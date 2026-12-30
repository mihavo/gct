import type { Line } from "@/tailer/stream"

const opening = /^round at \d{4}-\d{2}-\d{2} (\d{2}:\d{2}:\d{2})$/

const header =
  /^(TARGET {2,})(STATUS {2,})(EXPECTED {2,})(RESULT {2,})(DURATION {2,})ERROR$/

const summary = /^(\d+) targets, \d+ ok, (\d+) not ok$/

const empty = "no results"

const targetsStart = 2

export const resultCell = 3

export type Round = {
  id: string
  source: string
  time: string
  lines: Line[]
  columns?: number[]
  result?: string
  isOver: boolean
}

export function startRound(line: Line): Round | undefined {
  const found = opening.exec(line.text)
  return found
    ? {
        id: line.id,
        source: line.source,
        time: found[1],
        lines: [line],
        isOver: false,
      }
    : undefined
}

export function addToRound(round: Round, line: Line): Round | undefined {
  const grown = { ...round, lines: [...round.lines, line] }
  if (!round.columns) {
    if (line.text === empty) {
      return { ...grown, result: empty, isOver: true }
    }
    const columns = findColumns(line.text)
    return columns && { ...grown, columns }
  }
  const end = summary.exec(line.text)
  if (end) {
    return { ...grown, result: describeResult(end[1], end[2]), isOver: true }
  }
  return splitTarget(line.text, round.columns) && grown
}

export function targetLines({ lines, columns, result }: Round) {
  return columns ? lines.slice(targetsStart, result ? -1 : undefined) : []
}

export function splitTarget(text: string, columns: number[]) {
  const start = Array.from(text.slice(0, 2 * columns.at(-1)!))
  const isAligned = columns.every(
    (column) =>
      column <= start.length &&
      start[column - 1] === " " &&
      start[column - 2] === " "
  )
  if (!isAligned) {
    return undefined
  }
  const cells = columns.map((column, index) =>
    start.slice(columns[index - 1] ?? 0, column).join("")
  )
  return [...cells, text.slice(cells.join("").length)]
}

function findColumns(text: string) {
  const found = header.exec(text)
  let end = 0
  return found?.slice(1).map(({ length }) => (end += length))
}

function describeResult(total: string, notOk: string) {
  if (notOk !== "0") {
    return `${notOk} of ${total} not ok`
  }
  return total === "1" ? "1 of 1 ok" : `all ${total} ok`
}
