import { act, fireEvent, screen } from "@testing-library/react"
import { beforeEach, expect, test } from "vitest"
import { advance, openDashboardAt, openPage } from "./dashboard"
import {
  fullSquares,
  readPage,
  reply,
  searchField,
  setTimeZone,
  squareButtons,
  type Row,
} from "./reading"
import {
  clickWithMouse,
  failure,
  filterButton,
  filters,
  kindNames,
  kinds,
  press,
  row,
  showAll,
  square,
  tabStop,
  type Filter,
} from "./toolbar"

beforeEach(() => setTimeZone("UTC"))

const pool = [
  "API-2",
  "api-10",
  "auth (eu)",
  "auth.us",
  "Billing",
  "carts",
  "orders",
  "Orders 2",
]

const texts = ["a", "AR", "api-", " 1", "2 ", "(", ".", "orders", "  ", "", "zz"]

const urgencies = [
  "unhealthy",
  "unknown",
  "not probed yet",
  "healthy after a failure",
  "healthy",
]

const titles = {
  current: ["Needs attention", "Not probed yet", "Healthy"],
  old: ["Needed attention", "Not probed yet", "Were healthy"],
}

type Known = { name: string; kind: (typeof kindNames)[number] }

function randomFrom(seed: number) {
  let state = seed * 7919
  return (below: number) => {
    state = (state * 1103515245 + 12345) % 2147483648
    return Math.floor((state / 2147483648) * below)
  }
}

function isInList(element: Element | null) {
  return screen.getByRole("region", { name: "Targets" }).contains(element)
}

function healthOf({ kind }: Known) {
  return kinds[kind]("").health
}

function inOrder(targets: Known[]) {
  const group = ({ kind }: Known) => urgencies.indexOf(kind) * 100
  return targets.toSorted(
    (a, b) =>
      group(a) + pool.indexOf(a.name) - (group(b) + pool.indexOf(b.name))
  )
}

test.each(Array.from({ length: 12 }, (_, index) => index + 1))(
  "search, filter and selection fit together, seed %i",
  async (seed) => {
    const random = randomFrom(seed)
    const pick = <Value,>(list: readonly Value[]) => list[random(list.length)]

    function someTargets(): Known[] {
      const some = pool
        .filter(() => random(4) > 0)
        .map((name) => ({ name, kind: pick(kindNames) }))
      return some.some(({ kind }) => kind !== "not probed yet")
        ? some
        : [{ name: "carts", kind: "unhealthy" }]
    }

    let targets = someTargets()
    let text = ""
    let filter: Filter = "All"
    let old = false
    let selected = inOrder(targets)[0].name
    const rowsOf = (list: Known[]): Row[] =>
      list.map(({ name, kind }) => kinds[kind](name))
    let answer = () => reply({ targets: rowsOf(targets) })

    await openDashboardAt("/checker", {
      checker: () => answer(),
      gate: () => new Response(null, { status: 500 }),
    })

    const shown = () =>
      inOrder(targets).filter(
        (target) =>
          (filter === "All" || healthOf(target) === filter) &&
          target.name.toLowerCase().includes(text.trim().toLowerCase())
      )

    function check() {
      const page = readPage()
      const names = shown().map(({ name }) => name)
      const count = (health: string) =>
        targets.filter((target) => healthOf(target) === health).length
      expect(page.rows.map(({ name }) => name)).toEqual(names)
      expect(page.squares!.map(({ name }) => name)).toEqual(
        pool.filter((name) => targets.some((target) => target.name === name))
      )
      expect(fullSquares()).toEqual(pool.filter((name) => names.includes(name)))
      expect(searchField()!.value).toBe(text)
      expect(page).toMatchObject({
        filter,
        selected,
        counts: {
          all: targets.length,
          unhealthy: count("unhealthy"),
          unknown: count("unknown"),
          healthy: count("healthy"),
        },
      })
      const groupOf = (target: Known) =>
        target.kind === "not probed yet"
          ? 1
          : healthOf(target) === "healthy"
            ? 2
            : 0
      const groups = new Set<number>(shown().map(groupOf))
      expect(page.groups).toEqual(
        titles[old ? "old" : "current"].filter((_, index) => groups.has(index))
      )
      expect(page.squares![0].health.startsWith("was ")).toBe(old)
    }

    check()
    for (let step = 0; step < 40; step++) {
      const before = document.activeElement
      const wasInList = isInList(before)
      const action = random(10)
      if (action < 3) {
        const field = searchField()!
        act(() => field.focus())
        text = pick(texts)
        fireEvent.change(field, { target: { value: text } })
        expect(document.activeElement).toBe(field)
      } else if (action < 6) {
        const how = pick(["current", "current", "stale", "unreachable"])
        if (how === "unreachable") {
          answer = failure
        } else {
          const next = someTargets()
          targets = next
          answer = () =>
            reply({ targets: rowsOf(next), stale: how === "stale" })
        }
        old = how !== "current"
        await advance(2000)
        if (!targets.some(({ name }) => name === selected)) {
          selected = inOrder(targets)[0].name
        }
        if (wasInList) {
          expect(isInList(document.activeElement)).toBe(true)
        } else {
          expect(document.activeElement).toBe(before)
        }
      } else if (action === 6) {
        const next = pick(filters)
        clickWithMouse(filterButton(next))
        filter = next === filter ? "All" : next
      } else if (action === 7) {
        selected = pick(targets).name
        clickWithMouse(square(selected))
        expect(squareButtons()).not.toContain(document.activeElement)
      } else if (action === 8) {
        await openPage("Gate")
        expect(searchField()).toBeNull()
        await openPage("Checker")
        act(() => (document.activeElement as HTMLElement).blur())
      } else if (shown().length === 0) {
        act(() => showAll().focus())
        fireEvent.click(showAll())
        text = ""
        filter = "All"
        expect(document.activeElement).toBe(row(selected))
      } else {
        const names = shown().map(({ name }) => name)
        const from = tabStop()!
        expect(names).toContain(from)
        act(() => row(from).focus())
        const key = pick(["ArrowDown", "ArrowUp", "Home", "End"])
        press(key)
        const last = names.length - 1
        selected =
          names[
            {
              ArrowDown: Math.min(names.indexOf(from) + 1, last),
              ArrowUp: Math.max(names.indexOf(from) - 1, 0),
              Home: 0,
              End: last,
            }[key]!
          ]
        expect(document.activeElement).toBe(row(selected))
      }
      check()
    }
  }
)
