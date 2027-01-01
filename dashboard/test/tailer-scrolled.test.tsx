import { act, screen } from "@testing-library/react"
import { beforeEach, describe, expect, test } from "vitest"
import { decideFollowing } from "@/tailer/following"
import { mixed } from "./checker-tables"
import { advance } from "./dashboard"
import { layOutList } from "./list-layout"
import { setTimeZone } from "./reading"
import {
  hello,
  line,
  lineOf,
  list,
  manyLines,
  openTailer,
  restarted,
  rows,
  say,
} from "./tailer"
import { choices, filterBy, lineCount, switchChoice } from "./tailer-filters"

beforeEach(() => setTimeZone("UTC"))

async function openAtEnd(...events: string[]) {
  const page = await openTailer()
  await say(page.streams[0], hello(), ...events)
  const layout = layOutList(list()!)
  layout.scrollTo(layout.end())
  return { ...page, ...layout }
}

async function openScrolledUp(...events: string[]) {
  const page = await openAtEnd(...events)
  page.scrollTo(page.end() - 100)
  return page
}

function button() {
  return screen.queryByRole("button", { name: /new lines?$/ })
}

function resize(box: { height: number }, height: number) {
  box.height = height
  act(() => void window.dispatchEvent(new Event("resize")))
}

function table(from: number, texts: string[]) {
  return texts
    .map((text, index) => line(from + index, text, { source: "checker" }))
    .join("")
}

describe("a window that changes its height", () => {
  test("keeps the newest line in view while following", async () => {
    const { streams, element, box, end } = await openAtEnd(manyLines(1, 50))
    for (const height of [200, 420, 150]) {
      resize(box, height)
      expect(element.scrollTop).toBe(end())
    }
    await say(streams[0], manyLines(51, 51))
    expect(button()).toBeNull()
    expect(element.scrollTop).toBe(end())
  })

  test("keeps the place while scrolled up, until the end is in view", async () => {
    const { streams, element, box, end } = await openScrolledUp(
      manyLines(1, 50)
    )
    const place = element.scrollTop
    await say(streams[0], manyLines(51, 52))
    resize(box, 200)
    resize(box, 360)
    expect(element.scrollTop).toBe(place)
    expect(button()?.textContent).toBe("2 new lines")
    resize(box, 500)
    expect(button()).toBeNull()
    expect(rows()).toHaveLength(52)
    expect(element.scrollTop).toBe(end())
  })
})

describe("positions between two pixels", () => {
  test.each([
    ["rounded down at the end", true, 800, 799.5, true],
    ["just inside the tolerance", false, 300, 796.1, true],
    ["just outside the tolerance", false, 300, 795.9, false],
    ["scrolled up by a part of a pixel, far from the end", false, 300, 299.5, false],
    ["the browser's bounce below the end", true, 800, 830, true],
  ])("%s", (_, was, before, top, is) => {
    const place = { top, height: 200, length: 1000 }
    expect(decideFollowing(was, before, place)).toBe(is)
  })
})

describe("a restart with other sources while scrolled up", () => {
  async function restartWith(sources: string[], events: string) {
    const page = await openScrolledUp(
      manyLines(1, 40),
      line(41, "old", { source: "checker" })
    )
    await switchChoice("checker")
    page.scrollTo(page.end() - 100)
    page.streams[0].end()
    await advance(2000)
    await say(page.streams[1], hello({ run: "b", sources }), events)
    return page
  }

  test("counts, and hides, the lines of a source that is new", async () => {
    await restartWith(
      ["gate", "issuer"],
      lineOf("b", 1, "one", { source: "issuer" }) +
        lineOf("b", 2, "two") +
        lineOf("b", 3, "three", { source: "issuer" })
    )
    expect(button()?.textContent).toBe("3 new lines")
    await switchChoice("issuer")
    expect(button()?.textContent).toBe("1 new line")
    expect(rows()).toHaveLength(40)
    act(() => button()!.click())
    expect(rows().slice(-3)).toEqual(["checker old", restarted, "gate two"])
    expect(choices("Sources")).toEqual(["gatenow on", "issuernow off"])
    expect(lineCount()).toBe("42 of 44 lines, keeps the latest 2,000")
  })

  test("doesn't count a hidden source that is still there", async () => {
    await restartWith(
      ["checker"],
      lineOf("b", 1, "one", { source: "checker" })
    )
    expect(button()).toBeNull()
    expect(rows()).toHaveLength(40)
    await switchChoice("checker")
    expect(button()?.textContent).toBe("1 new line")
    expect(rows()).toHaveLength(41)
  })
})

describe("a round whose targets partly wait", () => {
  const above = manyLines(1, 40)

  test("is counted by the targets that match", async () => {
    const { streams } = await openScrolledUp(
      above + table(41, mixed.slice(0, 4))
    )
    await say(streams[0], table(45, mixed.slice(4, 6)), manyLines(47, 47))
    await say(streams[0], table(48, mixed.slice(6, 8)))
    expect(button()?.textContent).toBe("5 new lines")
    await filterBy("unreachable")
    expect(rows()).toEqual([])
    expect(button()?.textContent).toBe("1 new line")
    await filterBy("http")
    expect(button()?.textContent).toBe("3 new lines")
    act(() => button()!.click())
    expect(rows()).toEqual([
      "checker round at 16:02:06, 3 targets match",
    ])
    await say(streams[0], table(50, mixed.slice(8)))
    await filterBy("")
    expect(rows().slice(-2)).toEqual([
      "checker round at 16:02:06, 6 of 7 not ok",
      "gate line 47",
    ])
  })
})

test("the focus moves to the list when the button goes away without a click", async () => {
  const { streams, element, end, scrollTo } = await openScrolledUp(
    manyLines(1, 50)
  )
  await say(streams[0], manyLines(51, 55))
  act(() => button()!.focus())
  scrollTo(end())
  expect(button()).toBeNull()
  expect(document.activeElement).toBe(element)
})
