import { screen, within } from "@testing-library/react"
import { expect } from "vitest"

export type Row = {
  name: string
  health: string
  result: string
  status?: number
  duration_ms?: number
  failed_in_a_row: number
  probed_at?: string
}

const clockTime = /\b\d\d:\d\d:\d\d$/
const age = /^\d+[smhd] ago$/
const squareTitle = /^(.*), ((?:was )?(?:unhealthy|unknown|healthy))$/s
const filterNames = ["All", "unhealthy", "unknown", "healthy"]
const filterText = /^(\d+) (?:(was|were) )?(All|unhealthy|unknown|healthy)$/

export const orders: Row = {
  name: "orders",
  health: "unhealthy",
  result: "FAIL",
  status: 500,
  duration_ms: 12,
  failed_in_a_row: 3,
  probed_at: "2026-12-28T14:02:07Z",
}

export const billing: Row = {
  name: "billing",
  health: "healthy",
  result: "OK",
  status: 200,
  duration_ms: 3,
  failed_in_a_row: 0,
  probed_at: "2026-12-28T14:02:05Z",
}

export const search: Row = {
  name: "search",
  health: "unknown",
  result: "PENDING",
  failed_in_a_row: 0,
}

export function answerWith(changes: object = {}) {
  return {
    now: "2026-12-28T14:02:09Z",
    stale: false,
    failure_threshold: 2,
    targets: [orders, billing, search],
    ...changes,
  }
}

export function reply(changes: object = {}) {
  return Response.json(answerWith(changes))
}

export function setTimeZone(zone: string) {
  process.env.TZ = zone
}

export function readable(element: Element) {
  const copy = element.cloneNode(true) as Element
  copy.querySelectorAll("[aria-hidden='true']").forEach((part) => part.remove())
  return copy
}

export function rowButtons() {
  return screen
    .queryAllByRole("listitem")
    .map((row) => within(row).getByRole<HTMLButtonElement>("button"))
}

export function readPanel() {
  const panel = screen.queryByRole("region", { name: "Selected target" })
  if (!panel) {
    return undefined
  }
  const details = within(panel)
    .getAllByRole("term")
    .map((label) => [
      label.textContent ?? "",
      Array.from(
        readable(label.nextElementSibling!).childNodes,
        (part) => part.textContent
      ),
    ])
  return {
    name: panel.firstElementChild!.textContent ?? "",
    details: Object.fromEntries(details) as Record<string, string[]>,
  }
}

export function filterButtons() {
  const group = screen.queryByRole("group", { name: "Filter by health" })
  return group ? within(group).getAllByRole<HTMLButtonElement>("button") : []
}

export function searchField() {
  return screen.queryByRole<HTMLInputElement>("searchbox", {
    name: "Search targets",
  })
}

export function squareButtons() {
  return Array.from(
    screen
      .getByRole("main")
      .querySelectorAll<HTMLButtonElement>("[aria-hidden='true'] > button")
  )
}

export function fullSquares() {
  return squareButtons()
    .filter(({ className }) => !/\bopacity-/.test(className))
    .map((button) => readSquare(button).name)
}

function readSquare({ title }: HTMLButtonElement) {
  expect(title).toMatch(squareTitle)
  const [, name, health] = squareTitle.exec(title)!
  return { name, health }
}

function readFilters(old: boolean) {
  const filters = filterButtons().map((button) => {
    const text = button.textContent ?? ""
    expect(text).toMatch(filterText)
    const [, count, past, name] = filterText.exec(text)!
    const pressed = button.getAttribute("aria-pressed")
    return { name, past, count: Number(count), pressed }
  })
  expect(filters.map(({ name }) => name)).toEqual(filterNames)
  expect(filters.map(({ past }) => past)).toEqual(
    filters.map(({ name, count }) =>
      name === "All" || !old ? undefined : count === 1 ? "was" : "were"
    )
  )
  expect(filters.map(({ pressed }) => pressed).toSorted()).toEqual([
    "false",
    "false",
    "false",
    "true",
  ])
  const [all, unhealthy, unknown, healthy] = filters.map(({ count }) => count)
  return {
    filter: filters.find(({ pressed }) => pressed === "true")!.name,
    counts: { all, unhealthy, unknown, healthy },
  }
}

function readToolbar(summary: string, rows: PageRow[]) {
  const squares = squareButtons().map(readSquare)
  if (!screen.queryByRole("region", { name: "Targets" })) {
    expect([squares, rows, filterButtons()]).toEqual([[], [], []])
    expect(searchField()).toBeNull()
    return undefined
  }
  const past = squares.filter(({ health }) => health.startsWith("was "))
  expect([0, squares.length]).toContain(past.length)
  const { filter, counts } = readFilters(past.length > 0)

  const having = (health: string) =>
    squares.filter((square) => square.health.split(" ").at(-1) === health)
  expect(counts).toEqual({
    all: squares.length,
    unhealthy: having("unhealthy").length,
    unknown: having("unknown").length,
    healthy: having("healthy").length,
  })
  expect(counts.unhealthy + counts.unknown + counts.healthy).toBe(counts.all)

  const say = ({ health, name }: { health: string; name: string }) =>
    `${health} ${name}`
  const searched = searchField()!.value.trim()
  const shown = (filter === "All" ? squares : having(filter)).filter(
    ({ name }) => hasText(name, searched)
  )
  expect(rows.map(say).toSorted()).toEqual(shown.map(say).toSorted())
  expect(fullSquares()).toEqual(shown.map(({ name }) => name))
  expectHeaderToFit(summary, counts)
  return { filter, searched, counts, squares }
}

function hasText(name: string, searched: string) {
  const fold = (text: string) => text.toLowerCase().toUpperCase()
  return fold(name).includes(fold(searched))
}

type Toolbar = NonNullable<ReturnType<typeof readToolbar>>

function expectHeaderToFit(
  summary: string,
  { all, unhealthy, unknown }: Toolbar["counts"]
) {
  const targets = all === 1 ? "1 target" : `${all} targets`
  if (all === 0) {
    expect(summary).toBe("No targets")
  } else if (unhealthy > 0) {
    expect(summary).toContain(`${unhealthy} of ${targets} `)
    expect(summary).toMatch(/ unhealthy$/)
  } else if (summary.startsWith("No results")) {
    expect(unknown).toBe(all)
    expect(summary).toContain(`, ${targets} `)
  } else if (unknown > 0) {
    expect(summary).toContain(`${unknown} of ${targets} `)
    expect(summary).toMatch(/ unknown$/)
  } else {
    expect(summary).toContain(`${targets} `)
    expect(summary).toMatch(/ healthy$/)
  }
}

function describeNoMatch(filter: string, searched: string, old: boolean) {
  if (!searched) {
    return old ? `No targets were ${filter}` : `No ${filter} targets`
  }
  if (filter === "All") {
    return `No targets match "${searched}"`
  }
  return old
    ? `No targets matching "${searched}" were ${filter}`
    : `No ${filter} targets match "${searched}"`
}

function readNoMatch(rows: PageRow[], toolbar?: Toolbar) {
  const button = screen.queryByRole("button", { name: "Show all targets" })
  const list = screen.queryByRole("region", { name: "Targets" })
  const texts = Array.from(
    list?.querySelectorAll("p") ?? [],
    (part) => part.textContent
  )
  if (!toolbar || rows.length > 0 || toolbar.counts.all === 0) {
    expect([button, texts]).toEqual([null, []])
    return undefined
  }
  const { filter, searched, squares } = toolbar
  const old = squares[0].health.startsWith("was ")
  expect(list!.contains(button)).toBe(true)
  expect(texts).toEqual([describeNoMatch(filter, searched, old)])
  return button
}

function showsAll({ filter, searched }: { filter?: string; searched?: string }) {
  return filter === "All" && searched === ""
}

function readHiddenSelection({ filter, searched, squares }: Toolbar) {
  const { name, details } = readPanel()!
  const [health] = details.Status
  expect(squares).toContainEqual({ name, health })
  expect(
    [health.split(" ").at(-1), "All"].includes(filter) &&
      hasText(name, searched)
  ).toBe(false)
  expect(Object.keys(details)).toContain(
    health.startsWith("was ") ? "Probed at" : "Age"
  )
  return name
}

function readSelection(rows: PageRow[], toolbar?: Toolbar) {
  const panel = readPanel()
  const buttons = rowButtons()
  const selected = buttons.findIndex((button) =>
    button.hasAttribute("aria-current")
  )
  const noMatch = readNoMatch(rows, toolbar)
  if (!toolbar || toolbar.counts.all === 0) {
    expect(rows).toEqual([])
    expect(panel).toBeUndefined()
    return undefined
  }
  expect(buttons.map((button) => button.getAttribute("aria-current"))).toEqual(
    buttons.map((_, index) => (index === selected ? "true" : null))
  )
  const list = screen.getByRole("region", { name: "Targets" })
  const tabStops = [list, ...list.querySelectorAll<HTMLElement>("*")].filter(
    ({ tabIndex }) => tabIndex >= 0
  )
  if (!showsAll(toolbar) && selected === -1) {
    expect(tabStops).toHaveLength(1)
    expect(noMatch ? [noMatch] : buttons).toContain(tabStops[0])
    return readHiddenSelection(toolbar)
  }
  expect(tabStops).toEqual([buttons[selected]])
  const { name, health, result, duration, time } = rows[selected]
  const status = /\d+$/.exec(result)?.[0]
  expect(panel).toEqual({
    name,
    details: {
      Status: [health, result.replace(/ \d+$/, "")],
      "Failed in a row": [expect.stringMatching(/^\d+( of \d+)?$/)],
      Received: [status ?? "none"],
      Duration: [duration],
      [health.startsWith("was ") ? "Probed at" : "Age"]: [time],
    },
  })
  return name
}

type PageRow = {
  health: string
  name: string
  result: string
  duration: string
  time: string
}

export function readPage() {
  const [, summary, latest] = Array.from(
    document.querySelector("header")!.children,
    (part) => part.textContent ?? ""
  )
  const alerts = screen.queryAllByRole("alert")
  expect(alerts.length).toBeLessThanOrEqual(1)
  const rows = screen.queryAllByRole("listitem").map((row) => {
    const [health, name, result, duration, time] = Array.from(row.children)
      .filter((part) => part.getAttribute("aria-hidden") !== "true")
      .map((part) => part.textContent ?? "")
    return { health, name, result, duration, time }
  })
  const groups = screen
    .queryAllByRole("heading", { level: 2 })
    .map((heading) => heading.textContent ?? "")
  const toolbar = readToolbar(summary, rows)
  return {
    summary,
    latest,
    alert: alerts[0]?.textContent ?? "",
    groups,
    rows,
    ...toolbar,
    selected: readSelection(rows, toolbar),
  }
}

function expectHeaderAndRowsToAgree({ summary, rows }: Page) {
  const bad = rows.filter(({ health }) => health.endsWith("unhealthy"))
  if (bad.length > 0) {
    expect(summary).toContain(`${bad.length} of ${rows.length} `)
    expect(summary).toContain("unhealthy")
  } else {
    expect(summary).not.toContain("unhealthy")
    expect(summary).toContain(`${rows.length} `)
  }
}

type Page = ReturnType<typeof readPage>

export function expectCurrent() {
  const page = readPage()
  const times = page.rows.map(({ time }) => time).filter((time) => time !== "-")
  if (showsAll(page)) {
    expect(page.rows.length).toBeGreaterThan(0)
    expect(times.length).toBeGreaterThan(0)
    expect(times.some((time) => page.latest.endsWith(` ${time}`))).toBe(true)
    expectHeaderAndRowsToAgree(page)
  }
  expect(times.filter((time) => !age.test(time))).toEqual([])
  expect(page.rows.map(({ health }) => health).join()).not.toMatch(/\bwas\b/)
  expect(page.summary).not.toMatch(/\b(was|were)\b/)
  expect(page.latest).toMatch(/ \d+[smhd] ago$/)
  expect(
    page.squares!.filter(({ health }) => health.startsWith("was "))
  ).toEqual([])
  expect(page.alert).toBe("")
  expect(page.groups.join()).not.toMatch(/\b(needed|were)\b/i)
  expect(screen.getByRole("main").textContent).not.toMatch(/\d\d:\d\d/)
  return page
}

export function expectOld() {
  const page = readPage()
  const times = page.rows.map(({ time }) => time).filter((time) => time !== "-")
  if (showsAll(page)) {
    expect(page.rows.length).toBeGreaterThan(0)
    expectHeaderAndRowsToAgree(page)
  }
  expect(page.squares!.length).toBeGreaterThan(0)
  expect(
    page.squares!.filter(({ health }) => !health.startsWith("was "))
  ).toEqual([])
  expect(times.filter((time) => !clockTime.test(time))).toEqual([])
  expect(
    page.rows.filter(({ health }) => !/^was (un)?(healthy|known)$/.test(health))
  ).toEqual([])
  expect(page.summary).toMatch(/\b(was|were)\b/)
  expect(page.groups).not.toContain("Needs attention")
  expect(page.groups).not.toContain("Healthy")
  expect(screen.getByRole("main").textContent).not.toMatch(/\bago\b/)
  expect(page.latest).toMatch(/ \d\d:\d\d:\d\d$|^No results received$/)
  if (showsAll(page) && times.length > 0) {
    const newest = times.toSorted().at(-1)!
    expect(page.latest).toMatch(new RegExp(`${newest}$`))
  }
  return page
}
