import { act, cleanup, fireEvent, screen, within } from "@testing-library/react"
import { beforeEach, describe, expect, onTestFinished, test, vi } from "vitest"
import { advance, followLink, openDashboardAt, openPage } from "./dashboard"
import {
  expectCurrent,
  expectOld,
  filterButtons,
  readPage,
  reply,
  searchField,
  setTimeZone,
  type Row,
} from "./reading"
import {
  clickWithMouse,
  failure,
  filterBy,
  filterButton,
  focused,
  kinds,
  mixed,
  names,
  openTargets,
  press,
  row,
  showAll,
  tabStop,
  target,
} from "./toolbar"

beforeEach(() => setTimeZone("UTC"))

const oldStates = ["stale", "unreachable", "hidden"]

function searchFor(text: string) {
  fireEvent.change(searchField()!, { target: { value: text } })
}

function list() {
  return screen.getByRole("region", { name: "Targets" })
}

function typeAt(start: number, end: number, text: string) {
  const field = searchField()!
  field.setRangeText(text, start, end, "end")
  fireEvent.input(field)
}

function caret() {
  const { value, selectionStart, selectionEnd } = searchField()!
  return [value, selectionStart, selectionEnd]
}

async function openAt(address: string, targets: Row[] = mixed) {
  let answer = () => reply({ targets })
  await openDashboardAt(address, {
    checker: () => answer(),
    gate: failure,
    tailer: failure,
  })
  return async (following: Row[]) => {
    answer = () => reply({ targets: following })
    await advance(2000)
  }
}

describe("the names", () => {
  const finds: [string, string, string[], string[]][] = [
    ["expression characters", "a\\d+ ^$", ["\\d", "+ ^", "$"], [".", "d+$", "a|b", "^a"]],
    ["quotes", `"it's" \`x\``, [`"it's"`, "`X`", `"`], ["“it", "its"]],
    ["HTML", "<b>bold</b> &amp;", ["<B>", "</b> &", "&amp;"], ["b bold", "& a"]],
    ["Hebrew letters", "שלום עולם", ["שלום", "ם ע"], ["םולש"]],
    ["two spaces", "two  words", ["o  w"], ["o w", "twowords"]],
    ["longer capitals", "ﬁle straße", ["FILE", "STRASSE", "Straße"], ["strase"]],
    ["a final sigma", "ΟΔΟΣ", ["οδος", "οδοσ"], ["odos"]],
    ["2,000 letters", `${"long-".repeat(400)}END`, ["g-end", "LONG-".repeat(400)], ["--"]],
    ["a word of JavaScript", "__proto__", ["__PROTO"], ["constructor", "undefined"]],
  ]

  test.each(finds)("with %s are searched as they are", async (_, name, hits, misses) => {
    await openTargets([target("zzz"), target(name)])
    for (const text of hits) {
      searchFor(text)
      expect(names()).toEqual([name])
    }
    for (const text of misses) {
      searchFor(text)
      expect(names()).toEqual([])
    }
  })

  test("aren't found by what else a row says", async () => {
    await openTargets(mixed)
    for (const text of ["healthy", "fail", "500", "7ms", "ago", "stock,"]) {
      searchFor(text)
      expect(names()).toEqual([])
    }
  })
})

describe("the text for no match", () => {
  test.each([
    ["a quote", `"`],
    ["HTML", "<i>x</i>"],
    ["an entity", "&lt;"],
    ["Hebrew", "שלום"],
    ["placeholders", "%s $& {x}"],
    ["3,000 letters", "x".repeat(3000)],
  ])(
    "has %s as it was typed, in its own direction",
    async (_, text) => {
      await openTargets(mixed)
      searchFor(`  ${text} `)
      const words = within(list()).getByText(
        (_, element) =>
          element!.tagName === "P" &&
          element!.textContent === `No targets match "${text}"`
      )
      const quoted = words.querySelectorAll("bdi")
      expect(Array.from(quoted, (part) => part.textContent)).toEqual([text])
      expect(words.querySelector("i")).toBeNull()
      expect(words.closest("[aria-hidden], [hidden], .sr-only")).toBeNull()
    }
  )

  test("isn't there when there are no targets at all", async () => {
    const { next } = await openTargets(mixed)
    searchFor("ledger")
    await next([])
    expect(readPage()).toMatchObject({ rows: [], summary: "No targets" })
    expect(list().textContent).toBe("")
    await next([target("ledger")])
    expect(names()).toEqual(["ledger"])
  })

  test.each(["", "unhealthy"] as const)(
    "isn't changed by answers that change nothing, filter %j",
    async (filter) => {
      const { next } = await openTargets(mixed)
      if (filter) {
        filterBy(filter)
      }
      searchFor("ledger")
      await next(mixed, { stale: true })
      const changes: MutationRecord[] = []
      const observer = new MutationObserver((records) => {
        changes.push(...records)
      })
      observer.observe(document.body, {
        attributes: true,
        characterData: true,
        childList: true,
        subtree: true,
      })
      onTestFinished(() => observer.disconnect())
      await advance(10_000)
      expect(changes).toEqual([])
    }
  )
})

describe("the field", () => {
  test("is a Tab stop between the filters and the list, also for old rows", async () => {
    const page = await openTargets(mixed)
    for (const how of ["current", ...oldStates]) {
      if (how !== "current") {
        await page.makeOld(how)
      }
      const stops = Array.from(
        screen
          .getByRole("main")
          .querySelectorAll<HTMLElement>("button, input, a, [tabindex]")
      ).filter(({ tabIndex }) => tabIndex >= 0)
      const at = stops.indexOf(searchField()!)
      expect(stops[at - 1]).toBe(filterButtons().at(-1))
      expect(stops[at + 1]).toBe(row("auth"))
      expect(searchField()!.disabled).toBe(false)
      expect(searchField()!.readOnly).toBe(false)
    }
  })

  test("keeps the focus and the cursor while typing and through answers", async () => {
    const page = await openTargets(mixed)
    const field = searchField()!
    act(() => field.focus())
    typeAt(0, 0, "ts")
    typeAt(0, 0, "r")
    expect(caret()).toEqual(["rts", 1, 1])
    expect(names()).toEqual(["carts"])
    typeAt(0, 0, "z")
    expect(names()).toEqual([])
    typeAt(0, 1, "a")
    expect(caret()).toEqual(["arts", 1, 1])
    expect(names()).toEqual(["carts"])

    field.setSelectionRange(1, 3)
    await page.next([target("auth")])
    await page.next([])
    await page.next(mixed.toReversed())
    for (const how of oldStates) {
      await page.makeOld(how)
      await page.makeCurrent()
    }
    expect(searchField()).toBe(field)
    expect(document.activeElement).toBe(field)
    expect(caret()).toEqual(["arts", 1, 3])
  })

  test("has the arrow keys, Home and End for itself", async () => {
    await openTargets(mixed)
    searchFor("a")
    act(() => searchField()!.focus())
    for (const key of ["ArrowDown", "ArrowUp", "Home", "End", "Enter", "a"]) {
      expect(fireEvent.keyDown(searchField()!, { key })).toBe(true)
      expect(document.activeElement).toBe(searchField())
      expect(readPage().selected).toBe("auth")
    }
  })

  test("takes a text and a filter, or a text and an answer, at once", async () => {
    const page = await openTargets(mixed)
    act(() => {
      fireEvent.click(filterButton("unhealthy"))
      searchFor("ar")
    })
    expect(readPage()).toMatchObject({ filter: "unhealthy", searched: "ar" })
    expect(names()).toEqual(["carts"])
    act(() => {
      searchFor("a")
      fireEvent.click(filterButton("unknown"))
    })
    expect(readPage()).toMatchObject({ filter: "unknown", searched: "a" })
    expect(names()).toEqual(["fraud", "search"])

    page.prepare([kinds.unknown("new"), target("old")])
    await act(async () => {
      searchFor("n")
      await vi.advanceTimersByTimeAsync(2000)
    })
    expect(names()).toEqual(["new"])
  })

  test("scrolls the list to its top, and an answer doesn't", async () => {
    const { next } = await openTargets(mixed)
    for (const text of ["a", "ar", "", "  ", "zz"]) {
      list().scrollTop = 70
      await next(mixed.toReversed())
      await next([...mixed, target("another")])
      expect(list().scrollTop).toBe(70)
      searchFor(text)
      expect(list().scrollTop).toBe(0)
    }
  })

  test("is empty after a reload, and nothing is written to the address", async () => {
    await openAt("/checker?target=email")
    searchFor("stock")
    filterBy("healthy")
    expect(window.location.href).toMatch(/\/checker\?target=email$/)
    expect([localStorage.length, sessionStorage.length]).toEqual([0, 0])
    cleanup()
    await openAt("/checker?target=email")
    expect(readPage()).toMatchObject({
      filter: "All",
      searched: "",
      selected: "email",
    })
    expect(names()).toHaveLength(mixed.length)
  })

  test("keeps its text when the list goes away and comes back", async () => {
    const { next } = await openTargets(mixed)
    searchFor("ar ")
    filterBy("unhealthy")
    await next([])
    await next(failure)
    expect(searchField()).toBeNull()
    screen.getByText("No results to show")
    await next(mixed)
    expect(searchField()!.value).toBe("ar ")
    expect(readPage().filter).toBe("unhealthy")
    expect(names()).toEqual(["carts"])
  })

  test("is apart from the other pages", async () => {
    await openAt("/checker")
    searchFor("stock")
    await openPage("Gate")
    expect(screen.queryByRole("searchbox")).toBeNull()
    await followLink("/tailer?text=carts")
    expect(screen.queryByRole("searchbox", { name: "Search targets" })).toBeNull()
    await openPage("Checker")
    expect(screen.queryByRole("searchbox", { name: "Filter lines" })).toBeNull()
    expect(searchField()!.value).toBe("stock")
    expect(names()).toEqual(["stock"])
  })
})

describe("the header", () => {
  test("is about all targets, also about hidden ones", async () => {
    const page = await openTargets([
      { ...target("new"), probed_at: "2026-12-28T14:02:08Z" },
      { ...target("slow", "unhealthy"), probed_at: "2026-12-28T14:01:09Z" },
      target("other"),
    ])
    const header = { summary: "1 of 3 targets unhealthy" }
    for (const text of ["slow", "other", "ledger"]) {
      searchFor(text)
      expect(expectCurrent()).toMatchObject({
        ...header,
        latest: "Latest result 1s ago",
      })
    }
    await page.makeOld("stale")
    searchFor("slow")
    expect(expectOld().latest).toBe("Latest result at 14:02:08")
  })
})

describe("the selection", () => {
  test("goes to the first of all targets when its hidden target is removed", async () => {
    const { next } = await openTargets(mixed)
    fireEvent.click(row("fraud"))
    searchFor("stock")
    await next(mixed.filter(({ name }) => name !== "fraud"))
    expect(readPage().selected).toBe("auth")
    expect(names()).toEqual(["stock"])
    await next(mixed)
    searchFor("")
    expect(readPage().selected).toBe("auth")
  })

  test("is the same row again when the search shows it", async () => {
    await openTargets(mixed)
    fireEvent.click(row("stock"))
    for (const text of ["auth", "sto", "ledger", ""]) {
      searchFor(text)
      expect(readPage().selected).toBe("stock")
    }
    expect(tabStop()).toBe("stock")
  })

  test("is a name in the address that only a new answer has and the search hides", async () => {
    const next = await openAt("/checker")
    searchFor("auth")
    await openPage("Gate")
    await next([...mixed, target("late")])
    await followLink("/checker?target=late")
    expect(readPage()).toMatchObject({ selected: "late", searched: "auth" })
    expect(names()).toEqual(["auth"])
    await next(mixed.toReversed())
    expect(readPage().selected).toBe("auth")
  })
})

describe("the focus in the list", () => {
  const found = [target("api-1"), target("api-2"), target("api-3")]
  const other = kinds.unhealthy("web")

  test("moves only among the found rows with the keys", async () => {
    await openTargets([other, ...found, target("zoo")])
    searchFor("API")
    expect(tabStop()).toBe("api-1")
    act(() => row("api-1").focus())
    expect(readPage().selected).toBe("web")
    for (const [key, name] of [
      ["ArrowDown", "api-2"],
      ["End", "api-3"],
      ["ArrowDown", "api-3"],
      ["Home", "api-1"],
      ["ArrowUp", "api-1"],
    ]) {
      press(key)
      expect([focused(), readPage().selected]).toEqual([name, name])
    }
  })

  test("goes to a found row when its target is removed", async () => {
    const { next } = await openTargets([other, ...found])
    searchFor("api")
    act(() => row("api-2").focus())
    await next([other, found[0], found[2]])
    expect(focused()).toBe("api-3")
    expect(readPage().selected).toBe("web")
    await next([other])
    expect(focused()).toBe(showAll())
    await next([other, ...found])
    expect(focused()).toBe("api-3")
  })

  test("stays in the field when the typed text hides the last focused row", async () => {
    await openTargets([other, ...found])
    act(() => row("api-2").focus())
    act(() => searchField()!.focus())
    searchFor("web")
    expect(document.activeElement).toBe(searchField())
    searchFor("nothing")
    expect(document.activeElement).toBe(searchField())
    searchFor("api")
    expect(document.activeElement).toBe(searchField())
    expect(tabStop()).toBe("api-2")
  })

  test.each(["with the mouse", "with the keyboard"])(
    "goes to the hidden selected row after 'Show all targets' %s",
    async (how) => {
      const page = await openTargets([other, ...found])
      fireEvent.click(row("api-3"))
      searchFor("ledger")
      await page.makeOld("unreachable")
      if (how === "with the mouse") {
        clickWithMouse(showAll())
      } else {
        act(() => showAll().focus())
        fireEvent.click(showAll())
      }
      expect(expectOld()).toMatchObject({ filter: "All", searched: "" })
      expect([focused(), readPage().selected]).toEqual(["api-3", "api-3"])
    }
  )
})
