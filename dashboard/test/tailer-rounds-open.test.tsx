import { act, fireEvent, screen } from "@testing-library/react"
import { expect, test } from "vitest"
import { advance, hideTab, openPage, showTab } from "./dashboard"
import { tableWith } from "./rounds-model"
import {
  hello,
  line,
  list,
  manyLines,
  missing,
  openTailer,
  restarted,
  rowElements,
  rows,
  say,
} from "./tailer"
import { openedLines, roundButtons, toggleRound } from "./tailer-rounds"

const { lines } = tableWith(3)
const round = "round at 16:02:06"

function send(from: number, texts = lines, source = "checker") {
  return texts.map((text, index) => line(from + index, text, { source })).join("")
}

async function show(...events: string[]) {
  const page = await openTailer()
  await say(page.streams[0], hello(), ...events)
  return page
}

function expectOpen(button: HTMLElement, texts: string[]) {
  expect(button.isConnected).toBe(true)
  expect(button.getAttribute("aria-expanded")).toBe("true")
  expect(openedLines(button.closest("li")!)).toEqual(texts)
}

test("a round is a button that the keyboard reaches", async () => {
  await show(send(1), send(10, lines.slice(0, 2), "second"))
  const buttons = roundButtons() as HTMLButtonElement[]
  expect(buttons.map(({ textContent }) => textContent)).toEqual([
    `checker ${round}, all 3 ok`,
    `second ${round}`,
  ])
  for (const button of buttons) {
    expect(button.tagName).toBe("BUTTON")
    expect(button.type).toBe("button")
    expect(button.disabled).toBe(false)
    expect(button.tabIndex).toBe(0)
    expect(button.getAttribute("aria-expanded")).toBe("false")
  }
})

test("an open round opens alone, and closes again", async () => {
  await show(send(1), send(10), send(20))
  const middle = toggleRound(1)
  expectOpen(middle, lines)
  expect(
    screen.getAllByRole("button", { name: /round at/, expanded: false })
  ).toHaveLength(2)
  toggleRound(1)
  expect(rowElements().map(openedLines)).toEqual([[], [], []])
})

test("an open round keeps its place, its lines and the focus", async () => {
  const { streams } = await show(line(1, "old"), send(2, lines.slice(0, 1)))
  const button = toggleRound()
  act(() => button.focus())
  let number = 3
  const check = (count: number) => {
    expectOpen(button, lines.slice(0, count))
    expect(document.activeElement).toBe(button)
  }
  check(1)

  await say(streams[0], send(number++, [lines[1]]), line(number++, "between"))
  check(2)

  streams[0].end()
  await advance(2000)
  check(2)
  await say(streams[1], hello(), send(number++, [lines[2]]))
  check(3)

  await say(streams[1], send(number, lines, "second"))
  number += lines.length
  check(3)

  await say(streams[1], send(number, lines.slice(3)))
  number += lines.length - 3
  check(lines.length)
  expect(button.textContent).toBe(`checker ${round}, all 3 ok`)

  await say(streams[1], send(number))
  number += lines.length
  check(lines.length)

  const isFull = 2000 - (number - 1)
  await say(streams[1], manyLines(number, number + isFull - 1))
  number += isFull
  expect(rows()[0]).toBe("gate old")
  await say(streams[1], line(number++, "pushes out the old line"))
  expect(rows()[0]).toMatch(`checker ${round}, all 3 ok`)
  check(lines.length)

  await say(streams[1], line(number++, "pushes out the round"))
  expect(button.isConnected).toBe(false)
  expect(rows()[0]).toBe("gate between")
  expect(rowElements().flatMap(openedLines)).toEqual([])
})

test.each([
  ["a gap", missing, "120 lines are missing"],
  ["a restart", hello({ run: "b" }), restarted],
])("an open round stays open after %s", async (_, event, gap) => {
  const { streams } = await show(send(1, lines.slice(0, 3)))
  const button = toggleRound()
  streams[0].end()
  await advance(2000)
  await say(streams[1], event === missing ? hello() : event)
  await say(streams[1], ...(event === missing ? [missing] : []))
  expect(rows().at(-1)).toBe(gap)
  expectOpen(button, lines.slice(0, 3))
  expect(button.textContent).toBe(`checker ${round}`)
})

test("an open round stays open while the tab is hidden", async () => {
  const { streams } = await show(send(1, lines.slice(0, 3)))
  const button = toggleRound()
  await hideTab()
  await advance(60_000)
  await showTab()
  await say(streams[1], hello(), send(4, lines.slice(3)))
  expectOpen(button, lines)
  expect(button.textContent).toBe(`checker ${round}, all 3 ok`)
})

test("a round goes on after another page was shown", async () => {
  const { streams } = await show(send(1, lines.slice(0, 3)))
  toggleRound()
  await openPage("Checker")
  await openPage("Tailer")
  await say(streams[1], hello(), send(4, lines.slice(3)))
  expect(roundButtons()).toHaveLength(1)
  expectOpen(roundButtons()[0], lines)
})

test("opening a round doesn't scroll, and the list still follows", async () => {
  const { streams } = await show(send(1, lines.slice(0, 2)))
  const element = list()!
  const height = (value: number) =>
    Object.defineProperty(element, "scrollHeight", {
      value,
      configurable: true,
    })
  Object.defineProperty(element, "clientHeight", { value: 100 })
  height(500)
  element.scrollTop = 400
  fireEvent.scroll(element)
  height(900)
  toggleRound()
  expect(element.scrollTop).toBe(400)
  await say(streams[0], send(3, [lines[2]]))
  expect(element.scrollTop).toBe(900)
})
