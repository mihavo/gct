import { describe, expect, test } from "vitest"
import { decideFollowing } from "@/tailer/following"

const list = { height: 200, length: 1000 }
const end = 800

describe("the page follows the newest line", () => {
  test.each([
    ["scrolling up", true, end, 700, false],
    ["scrolling up by a few pixels", true, end, end - 4, true],
    ["scrolling up by a bit more", true, end, end - 5, false],
    ["scrolling sideways at the end", true, end, end, true],
    ["scrolling sideways further up", false, 300, 300, false],
    ["scrolling down, but not to the end", false, 300, 500, false],
    ["scrolling down to the end", false, 300, end, true],
    ["scrolling down to just above the end", false, 300, end - 4, true],
  ])("after %s: %s", (_, was, before, top, is) => {
    expect(decideFollowing(was, before, { ...list, top })).toBe(is)
  })

  test("while the list grows below, also when it is scrolled down a bit", () => {
    const grown = { height: 200, length: 1400 }
    expect(decideFollowing(true, end, { ...grown, top: end })).toBe(true)
    expect(decideFollowing(true, end, { ...grown, top: 900 })).toBe(true)
    expect(decideFollowing(true, 900, { ...grown, top: 850 })).toBe(false)
  })

  test("when all lines fit", () => {
    const short = { top: 0, height: 200, length: 200 }
    expect(decideFollowing(false, 0, short)).toBe(true)
    expect(decideFollowing(false, 300, short)).toBe(true)
  })

  test.each([true, false])("as before while it isn't shown: %s", (was) => {
    const hidden = { top: 0, height: 0, length: 0 }
    expect(decideFollowing(was, 300, hidden)).toBe(was)
  })
})
