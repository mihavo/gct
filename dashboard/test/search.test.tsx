import { act, fireEvent, screen } from "@testing-library/react"
import { beforeEach, describe, expect, test } from "vitest"
import { followLink, openDashboardAt, openPage } from "./dashboard"
import {
  expectCurrent,
  expectOld,
  readPage,
  reply,
  searchField,
  setTimeZone,
  squareButtons,
} from "./reading"
import {
  clickWithMouse,
  filterBy,
  focused,
  kinds,
  mixed,
  names,
  openTargets,
  row,
  showAll,
  square,
  target,
} from "./toolbar"

beforeEach(() => setTimeZone("UTC"))

function searchFor(text: string) {
  fireEvent.change(searchField()!, { target: { value: text } })
}

function fullSquares() {
  return squareButtons()
    .filter(({ className }) => !className.includes("opacity"))
    .map(({ title }) => title.split(",")[0])
}

describe("the search", () => {
  test("shows the targets whose name has the text and the filter's health", async () => {
    await openTargets(mixed)
    const before = readPage()
    searchFor("a")
    expect(names()).toEqual(["auth", "carts", "fraud", "search", "email"])
    expect(fullSquares()).toEqual(["auth", "carts", "email", "fraud", "search"])

    filterBy("unhealthy")
    searchFor("ar")
    expect(names()).toEqual(["carts"])
    expect(fullSquares()).toEqual(["carts"])
    const { summary, counts, squares } = readPage()
    expect({ summary, counts, squares }).toEqual({
      summary: before.summary,
      counts: before.counts,
      squares: before.squares,
    })

    filterBy("All")
    expect(names()).toEqual(["carts", "search"])
    searchFor("")
    expect(readPage()).toEqual(before)
  })

  test("takes the text as it is, in any case and without outer spaces", async () => {
    await openTargets([target("a [b] c.d*"), target("a b cxd"), target("Straße")])
    for (const text of ["[b]", "c.d", "*", "  C.D ", "] c"]) {
      searchFor(text)
      expect(names()).toEqual(["a [b] c.d*"])
    }
    searchFor("   ")
    expect(names()).toHaveLength(3)
    searchFor("STRASSE")
    expect(names()).toEqual(["Straße"])
  })

  test("lets targets enter and leave with an answer", async () => {
    const { next } = await openTargets(mixed)
    searchFor("car")
    await next([...mixed, target("cards")])
    expect(names()).toEqual(["carts", "cards"])
    await next(mixed.filter(({ name }) => name !== "carts"))
    expect(names()).toEqual([])
    screen.getByText(/^No targets match/)
  })

  test("works on old rows", async () => {
    const page = await openTargets(mixed)
    for (const how of ["stale", "unreachable", "hidden"]) {
      searchFor("")
      await page.makeOld(how)
      searchFor("st")
      expect(expectOld().rows.map(({ name }) => name)).toEqual(["stock"])
      searchFor("ledger")
      expect(expectOld().rows).toEqual([])
      await page.makeCurrent()
      expect(expectCurrent().rows).toEqual([])
    }
  })

  test("stays while another page is open", async () => {
    await openDashboardAt("/checker", {
      checker: () => reply({ targets: mixed }),
      gate: () => new Response(null, { status: 500 }),
    })
    searchFor(" ar")
    filterBy("unknown")
    await openPage("Gate")
    await openPage("Checker")
    expect(searchField()!.value).toBe(" ar")
    expect(readPage()).toMatchObject({ filter: "unknown", selected: "auth" })
    expect(names()).toEqual(["search"])
  })
})

describe("the selected target", () => {
  test("stays when the search hides it, also one from the address", async () => {
    await openDashboardAt("/checker", {
      checker: () => reply({ targets: mixed }),
    })
    fireEvent.click(row("stock"))
    searchFor("auth")
    expect(readPage().selected).toBe("stock")
    await followLink("/checker?target=email")
    expect(readPage()).toMatchObject({ selected: "email", searched: "auth" })
    expect(names()).toEqual(["auth"])
  })

  test("can be picked from a faded square, and the field keeps the focus", async () => {
    await openTargets(mixed)
    act(() => searchField()!.focus())
    searchFor("auth")
    clickWithMouse(square("stock"))
    expect(readPage().selected).toBe("stock")
    expect(document.activeElement).toBe(searchField())
  })
})

describe("without a match", () => {
  test("the page says so, and 'Show all targets' clears search and filter", async () => {
    await openTargets(mixed)
    filterBy("healthy")
    searchFor(" ledger ")
    expect(readPage()).toMatchObject({ rows: [], selected: "auth" })
    act(() => showAll().focus())
    fireEvent.click(showAll())
    expect(searchField()!.value).toBe("")
    expect(readPage().filter).toBe("All")
    expect(names()).toHaveLength(mixed.length)
    expect(focused()).toBe("auth")
  })

  test("the text names the filter too, and is in the past for old results", async () => {
    const page = await openTargets(mixed)
    const text = () => showAll().previousElementSibling!.textContent
    searchFor("ledger")
    expect(text()).toBe('No targets match "ledger"')
    filterBy("unhealthy")
    searchFor(" stock ")
    expect(text()).toBe('No unhealthy targets match "stock"')
    for (const how of ["stale", "unreachable", "hidden"]) {
      await page.makeOld(how)
      expect(text()).toBe('No targets matching "stock" were unhealthy')
      await page.makeCurrent()
      expect(text()).toBe('No unhealthy targets match "stock"')
    }
    filterBy("All")
    searchFor("ledger")
    await page.makeOld("stale")
    expect(text()).toBe('No targets match "ledger"')
  })

  test("only spaces leave the words of the filter", async () => {
    await openTargets([target("a")])
    filterBy("unhealthy")
    searchFor("  ")
    screen.getByText("No unhealthy targets")
  })
})

test("the focus of a row that leaves goes to another one that is found", async () => {
  const { next } = await openTargets([
    target("api-1"),
    target("api-2"),
    target("web"),
  ])
  searchFor("api")
  fireEvent.click(row("api-1"))
  filterBy("healthy")
  act(() => row("api-1").focus())
  await next([kinds.unhealthy("api-1"), target("api-2"), target("web")])
  expect(focused()).toBe("api-2")
  expect(readPage().selected).toBe("api-1")
  await next([kinds.unhealthy("api-1"), kinds.unhealthy("api-2"), target("web")])
  expect(focused()).toBe(showAll())
})
