import { expect, test } from "vitest"
import { advance, hideTab, openPage, showTab } from "./dashboard"
import { openWithTailer } from "./fake-tailer"
import { expectLive, list, restarted, rows } from "./tailer"

const kept = 6
const steps = 80

function createDice(seed: number) {
  let state = seed
  return (sides: number) => {
    state = (Math.imul(state ^ (state >>> 15), 0x2c1b3c6d) + 0x9e3779b9) | 0
    const mixed = Math.imul(state ^ (state >>> 13), 0x297a2d39)
    return ((mixed ^ (mixed >>> 16)) >>> 0) % sides
  }
}

function readRow(text: string) {
  if (text === restarted) {
    return "restart"
  }
  const [, count] = text.match(/^([\d,]+) lines? (?:is|are) missing$/) ?? []
  if (count) {
    return Number(count.replaceAll(",", ""))
  }
  const [, run, number] = text.match(/^gate (\w+) (\d+)$/)!
  return { run, number: Number(number) }
}

function findMistakes(texts: string[]) {
  const mistakes: string[] = []
  let last: { run: string; number: number } | undefined
  let between: (number | "restart")[] = []
  for (const text of texts) {
    const row = readRow(text)
    if (typeof row !== "object") {
      between.push(row)
      continue
    }
    const isSameRun = last?.run === row.run
    const skipped = row.number - (isSameRun ? last!.number : 0) - 1
    const isRight =
      last && !isSameRun
        ? between.join() === "restart"
        : last
          ? between.join() === (skipped === 0 ? "" : String(skipped))
          : ["", "restart", String(skipped)].includes(between.join())
    const isInOrder = !last || row.run > last.run || (isSameRun && skipped >= 0)
    if (!isRight || !isInOrder) {
      mistakes.push(`[${between.join()}] before ${text}`)
    }
    last = row
    between = []
  }
  if (between.length > 1) {
    mistakes.push(`[${between.join()}] at the end`)
  }
  return mistakes
}

test.each(Array.from({ length: 24 }, (_, index) => index + 1))(
  "each line is on the page once or counted, sequence %i",
  async (seed) => {
    const roll = createDice(seed)
    const { tailer } = await openWithTailer({ kept, lines: roll(10) })
    const breaks = ["end", "breakOff", "inside"] as const
    let isHidden = false
    let isElsewhere = false
    const done: string[] = []
    let shown: string[] = []

    function check() {
      const lines = rows().filter((text) => typeof readRow(text) === "object")
      expect(findMistakes(rows()), done.join()).toEqual([])
      expect(lines.slice(0, shown.length), done.join()).toEqual(shown)
      shown = lines
    }

    const actions: Record<string, () => unknown> = {
      write: () => tailer.write(1 + roll(4)),
      writeMore: () => tailer.write(1 + roll(3 * kept)),
      writeTooFast: () => tailer.writeTooFast(1 + roll(3 * kept)),
      breakNow: () => tailer.endStreams(roll(2) ? "end" : "breakOff"),
      breakLater: () => tailer.breakLater(roll(5), breaks[roll(3)]),
      freeze: () => tailer.freeze(),
      goOn: () => tailer.goOn(),
      stop: () => tailer.stop(),
      start: () => tailer.start(),
      restart: () => roll(3) === 0 && tailer.restart(),
      switchTab: async () => {
        isHidden = !isHidden
        await (isHidden ? hideTab() : showTab())
      },
      switchPage: async () => {
        isElsewhere = !isElsewhere
        await openPage(isElsewhere ? "Checker" : "Tailer")
      },
      waitShort: () => advance(roll(150)),
      waitLong: () => advance(roll(7000)),
    }
    const names = Object.keys(actions).concat(
      ["write", "writeMore", "writeTooFast", "breakNow", "breakLater"],
      ["writeMore", "writeTooFast", "breakLater", "waitLong", "waitLong"],
      ["goOn", "goOn", "start", "start"]
    )

    for (let step = 0; step < steps; step++) {
      const name = names[roll(names.length)]
      done.push(name)
      await actions[name]()
      await advance(roll(3) * 60)
      if (!isElsewhere) {
        check()
      }
      expect(tailer.openStreams().length).toBeLessThanOrEqual(1)
    }

    tailer.goOn()
    tailer.start()
    if (isHidden) {
      await showTab()
    }
    if (isElsewhere) {
      await openPage("Tailer")
    }
    await advance(15_000)
    tailer.write(1)
    await advance(5000)
    expect(tailer.breaksLater()).toBe(false)
    await advance(5000)

    check()
    expect(list()).not.toBeNull()
    expect(rows().at(-1)).toBe(`gate ${tailer.run()} ${tailer.newest()}`)
    expectLive()
    expect(tailer.openStreams()).toHaveLength(1)
  }
)
