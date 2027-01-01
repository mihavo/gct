import { act, screen } from "@testing-library/react"
import { expect, test } from "vitest"
import { allOk, mixed } from "./checker-tables"
import { advance, hideTab, openPage, showTab } from "./dashboard"
import { layOutList } from "./list-layout"
import { createModel, sendTable, type ModelRow, type Sent } from "./rounds-model"
import { findShown } from "./shown-lines"
import {
  createDice,
  failure,
  hello,
  lineOf,
  list,
  missingLines,
  openTailer,
  restarted,
  rows,
  say,
} from "./tailer"
import { filterBy, lineCount, switchChoice } from "./tailer-filters"
import { roundButtons, toggleRound } from "./tailer-rounds"

const texts = ["", "", "line", "line 1", "orders", "not ok", "zebra", "zzz"]
const sourceNames = ["gate", "checker", "a-longer-name"]
const steps = 60

function build(sent: Sent[]) {
  const model = createModel()
  sent.forEach(model.add)
  return model.rows
}

function describeRow(row: ModelRow) {
  if (row.kind === "gap") {
    return row.missing === "unknown"
      ? restarted
      : `${row.missing} ${row.missing === 1 ? "line is" : "lines are"} missing`
  }
  return row.kind === "line"
    ? `${row.source} ${row.texts[0]}`
    : `${row.source} round`
}

function shorten(text: string) {
  return text.replace(/^(\S+ round) at .*$/, "$1")
}

test.each(Array.from({ length: 10 }, (_, index) => index + 1))(
  "scrolled up, only the button changes, sequence %i",
  async (seed) => {
    const roll = createDice(seed)
    const page = await openTailer()
    const { streams, answers, hold } = page
    const settled: Sent[] = []
    let waiting: Sent[] = []
    let table: Sent[] = []
    let run = 1
    let newest = 0
    let sources = sourceNames.slice(0, 2)
    let shownSources = sources
    let isFollowing = true
    let contact: "live" | "lost" | "away" = "live"
    const choices = {
      text: "",
      hiddenSources: new Set<string>(),
      hiddenLevels: new Set<string>(),
    }

    const greeting = () => hello({ run: `run${run}`, sources })

    function settle() {
      settled.push(...waiting.splice(0))
      shownSources = sources
    }

    function write(count: number) {
      let events = ""
      for (let written = 0; written < count; written++) {
        let sent: Sent
        if (newest > 0 && roll(15) === 0) {
          sent = { kind: "missing", lines: 1 + roll(5) }
          newest += sent.lines
          events += missingLines(sent.lines)
          waiting.push(sent, plainLine())
          events += eventOf(waiting.at(-1)!)
          continue
        }
        if (table.length === 0 && roll(3) === 0) {
          table = sendTable("checker", {
            lines: roll(2) ? mixed : allOk,
            result: "over",
          })
        }
        sent = table.length > 0 && roll(4) > 0 ? table.shift()! : plainLine()
        waiting.push(sent)
        events += eventOf(sent)
      }
      return events
    }

    function plainLine(): Sent {
      return {
        kind: "line",
        source: "gate",
        text: `line ${newest + 1}`,
        role: "other",
      }
    }

    function eventOf(sent: Sent) {
      if (sent.kind !== "line") {
        throw new Error("only lines have a number")
      }
      newest++
      return lineOf(`run${run}`, newest, sent.text, { source: sent.source })
    }

    async function comeBack() {
      answers.tailer = hold
      if (roll(3) === 0) {
        run++
        newest = 0
        sources = roll(2) ? sourceNames.slice(0, 2) : sourceNames.slice(roll(3))
        waiting.push({ kind: "restart" })
      }
      const before = streams.length
      return async () => {
        await advance(2000)
        expect(streams).toHaveLength(before + 1)
        contact = "live"
        await say(streams.at(-1)!, greeting(), write(roll(4)))
      }
    }

    await say(streams[0], greeting(), write(60))
    settle()
    const layout = layOutList(list()!)
    const { element, end, scrollTo, place } = layout
    const isShown = () =>
      layout.isShown() && !lineCount()!.startsWith("0 of")
    scrollTo(end())

    function button() {
      return screen.queryByRole("button", { name: /new lines?$/ })
    }

    function scrollLikeUser(top: number) {
      const before = element.scrollTop
      scrollTo(top)
      if (end() - top <= 4) {
        isFollowing = true
      } else if (top < before) {
        isFollowing = false
      }
    }

    const viewActions: Record<string, () => unknown> = {
      scrollUp: () => isShown() && scrollLikeUser(40 + roll(Math.max(1, end() - 40))),
      scrollFarUp: () => isShown() && end() > 80 && scrollLikeUser(40),
      scrollToEnd: () => isShown() && scrollLikeUser(end() - roll(5)),
      jump: () => {
        if (!button()) {
          return false
        }
        act(() => button()!.click())
        isFollowing = true
        settle()
        expect(document.activeElement).toBe(element)
      },
      changeText: () => {
        choices.text = texts[roll(texts.length)]
        return filterBy(choices.text)
      },
      changeSource: async () => {
        const source = sources[roll(sources.length)]
        await switchChoice(source)
        if (!choices.hiddenSources.delete(source)) {
          choices.hiddenSources.add(source)
        }
      },
      openRound: () => {
        const count = roundButtons().length
        if (count > 0) {
          const before = element.scrollTop
          toggleRound(roll(count))
          if (element.scrollTop !== before) {
            scrollTo(element.scrollTop)
          }
        }
      },
    }
    const quietActions: Record<string, () => unknown> = {
      write: () => contact === "live" && say(streams.at(-1)!, write(1 + roll(6))),
      writeMore: () =>
        contact === "live" && say(streams.at(-1)!, write(1 + roll(20))),
      lose: async () => {
        if (contact === "lost") {
          return false
        }
        answers.tailer = failure
        streams.at(-1)!.end()
        await advance(0)
        contact = "lost"
      },
      reconnect: async () => contact === "lost" && (await comeBack())(),
      leave: async () => {
        const isTab = roll(2) === 0
        await (isTab ? hideTab() : openPage("Checker"))
        await advance(roll(20_000))
        const goOn = await comeBack()
        await (isTab ? showTab() : openPage("Tailer"))
        await goOn()
      },
    }

    const done: string[] = []
    for (let step = 0; step < steps; step++) {
      const actions = roll(3) === 0 ? viewActions : quietActions
      const names = Object.keys(actions)
      const name = names[roll(names.length)]
      const wasHeld = !isFollowing
      const wasShown = isShown()
      const placeBefore = place()
      const htmlBefore = element.innerHTML
      const topBefore = element.scrollTop
      done.push(name)
      const wasSkipped = (await actions[name]()) === false
      const isDrawn =
        !wasSkipped && (actions === quietActions || name === "jump")
      const context = `${done.join()} ${JSON.stringify(choices.text)}`

      if (wasHeld && actions === quietActions) {
        expect(element.innerHTML, context).toBe(htmlBefore)
        if (wasShown && topBefore >= 36) {
          expect(place(), context).toBe(placeBefore)
        }
      }
      const isScrollable = element.scrollHeight > element.clientHeight
      if (!isFollowing && isShown() && end() - element.scrollTop <= 4) {
        if (isScrollable && element.scrollTop === topBefore) {
          scrollTo(element.scrollTop - 10)
          scrollTo(end())
        }
        isFollowing = true
      }
      if (isFollowing) {
        settle()
        if (isShown() && isDrawn) {
          expect(end() - element.scrollTop, context).toBeLessThanOrEqual(4)
        }
      }

      const now = build(settled)
      const shown = now.filter(
        (row) =>
          row.kind === "gap" || findShown(row, choices, shownSources).length > 0
      )
      expect(rows().map(shorten), context).toEqual(shown.map(describeRow))
      const later = build([...settled, ...waiting])
      const count = later.reduce((sum, row, index) => {
        const old = now[index]
        const known = old && old.kind !== "gap" ? old.texts.length : 0
        const found = findShown(row, choices, sources)
        return sum + found.filter((line) => line >= known).length
      }, 0)
      expect(button()?.textContent, context).toBe(
        count === 0
          ? undefined
          : `${count} new ${count === 1 ? "line" : "lines"}`
      )
      const total = now.reduce(
        (sum, row) => sum + (row.kind === "gap" ? 0 : row.texts.length),
        0
      )
      expect(lineCount(), context).toContain(
        `${total} lines, keeps the latest 2,000`
      )
    }
  }
)
