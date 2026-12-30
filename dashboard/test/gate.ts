import { screen, within } from "@testing-library/react"
import { expect } from "vitest"
import { advance, openDashboardAt, type FakeProgram } from "./dashboard"
import { readable, reply } from "./reading"
import { clickWithMouse } from "./toolbar"

const settings = {
  upstream_timeout_ms: 10000,
  retries: 2,
  retry_delay_ms: 100,
  breaker_failure_threshold: 5,
  breaker_open_ms: 30000,
}

export type FakeRoute = {
  name: string
  prefix: string
  handling: string
  reason?: string
  health: string
  breaker: { state: string; failed_in_a_row?: number; opened_at?: string }
  settings: typeof settings
}

const closed = (failed_in_a_row = 0) => ({ state: "closed", failed_in_a_row })
const open = (opened_at = "2026-12-29T14:02:07Z") => ({
  state: "open",
  opened_at,
})
const halfOpen = { state: "half-open" }

export function route(name: string, changes: Partial<FakeRoute> = {}): FakeRoute {
  return {
    name,
    prefix: `/${name}`,
    handling: "forwarded",
    health: "healthy",
    breaker: closed(),
    settings,
    ...changes,
  }
}

const unhealthy = {
  handling: "turned_away",
  reason: "unhealthy",
  health: "unhealthy",
}

export const kinds = {
  forwarded: (name: string) => route(name),
  "forwarded after failures": (name: string) =>
    route(name, { breaker: closed(3) }),
  "forwarded with unknown health": (name: string) =>
    route(name, { health: "unknown" }),
  "forwarded without a target": (name: string) =>
    route(name, { health: "no_target" }),
  unhealthy: (name: string) =>
    route(name, { ...unhealthy, breaker: closed(2) }),
  "unhealthy with an open breaker": (name: string) =>
    route(name, { ...unhealthy, breaker: open() }),
  "unhealthy with a half-open breaker": (name: string) =>
    route(name, { ...unhealthy, breaker: halfOpen }),
  "breaker open": (name: string) =>
    route(name, {
      handling: "turned_away",
      reason: "breaker_open",
      breaker: open(),
    }),
  testing: (name: string) =>
    route(name, { handling: "testing", breaker: halfOpen }),
  "ready to test": (name: string) =>
    route(name, {
      handling: "ready_to_test",
      breaker: open("2026-12-29T14:00:07Z"),
    }),
}

export type Kind = keyof typeof kinds

export const kindNames = Object.keys(kinds) as Kind[]

export const mixed = [
  kinds.forwarded("stock"),
  kinds["breaker open"]("payments"),
  kinds.testing("search"),
  kinds["forwarded after failures"]("billing"),
  kinds.unhealthy("orders"),
  kinds["ready to test"]("auth"),
]

export const mixedInOrder = [
  "auth",
  "orders",
  "payments",
  "search",
  "billing",
  "stock",
]

export const adrExample = `{
  "now": "2026-12-29T14:02:19Z",
  "checker": "fresh",
  "rate_limit": { "bucket_size": 10, "refill_tokens": 1, "refill_per_ms": 1000 },
  "routes": [
    {
      "name": "payments",
      "prefix": "/payments",
      "handling": "turned_away",
      "reason": "breaker_open",
      "health": "healthy",
      "breaker": { "state": "open", "opened_at": "2026-12-29T14:02:07Z" },
      "settings": {
        "upstream_timeout_ms": 10000,
        "retries": 2,
        "retry_delay_ms": 100,
        "breaker_failure_threshold": 5,
        "breaker_open_ms": 30000
      }
    }
  ]
}`

export function gateAnswer(routes: unknown = mixed, changes: object = {}) {
  return {
    now: "2026-12-29T14:02:19Z",
    checker: "fresh",
    rate_limit: { bucket_size: 10, refill_tokens: 1, refill_per_ms: 1000 },
    routes,
    ...changes,
  }
}

export function gateReply(routes: unknown = mixed, changes: object = {}) {
  return Response.json(gateAnswer(routes, changes))
}

export const failure = () => new Response("broke", { status: 500 })

export const never = () => new Promise<Response>(() => {})

export const words = {
  loading: "Loading routes",
  noRoutes: "No routes",
  nothingToShow: "No routes to show",
  unreachable: "Can't reach the gate",
  noAnswer: "No answer received",
  lastAnswerAt: "Last answer at ",
  oneTurnedAway: (old: boolean) =>
    `1 of 1 route ${old ? "was" : "is"} turning requests away`,
  oneForwarding: (old: boolean) =>
    `1 route ${old ? "was" : "is"} forwarding requests`,
  oldHealth: {
    healthy: "was healthy",
    unhealthy: "was unhealthy",
    unknown: "was unknown",
    "no target": "had no target",
    "not used": "was not used",
  } as Record<string, string>,
  banner: "Can't reach the gate Last answer from ",
  strip: "No recent health from the checker. Requests are forwarded",
}

const breakerNow = /^(closed, \d+ of \d+|half-open|open)$/
const breakerWithTimeLeft = /^(open), (.+ left)$/
const breakerBefore = /^was (closed, \d+ of \d+|half-open)$/
const openBefore = /^was (open), opened at (\d\d:\d\d:\d\d)$/
const below60 = "(?:[1-9]|[1-5]\\d)"
const timeLeft = new RegExp(
  `^(?:less than 1s|[1-9]\\d*h(?: ${below60}m)?(?: ${below60}s)?|${below60}m(?: ${below60}s)?|${below60}s) left$`
)

const handlings = [
  "Forwarded",
  "Turned away: unhealthy",
  "Turned away: breaker open",
  "Testing",
  "Ready to test",
]

function inThePast(handling: string) {
  return `Was ${handling[0].toLowerCase()}${handling.slice(1)}`
}

function presentOf(text: string, all: string[], past: (text: string) => string) {
  const present = all.find((word) => word === text)
  if (present) {
    return { text, old: false }
  }
  const before = all.find((word) => past(word) === text)
  expect(before, `"${text}" is no text of the page`).toBeDefined()
  return { text: before!, old: true }
}

function readBreaker(text: string) {
  const now = breakerNow.exec(text) ?? breakerWithTimeLeft.exec(text)
  const before = breakerBefore.exec(text) ?? openBefore.exec(text)
  expect(now ?? before, `"${text}" is no breaker`).not.toBeNull()
  const [, breaker, time] = (now ?? before)!
  if (now && time) {
    expect(time).toMatch(timeLeft)
  }
  return {
    breaker,
    old: !now,
    left: now ? time : undefined,
    openedAt: now ? undefined : time,
  }
}

function main() {
  return screen.getByRole("main")
}

function list() {
  return within(main()).queryByRole("region", { name: "Routes" })
}

export function details() {
  return within(main()).queryByRole("region", { name: "Selected route" })
}

export function rowButtons() {
  return within(main())
    .queryAllByRole("listitem")
    .map((row) => within(row).getByRole<HTMLButtonElement>("button"))
}

export function row(name: string) {
  return rowButtons().find((button) => button.textContent === name)!
}

export function names() {
  return rowButtons().map((button) => button.textContent)
}

export type Filter = "All" | "turned away" | "testing" | "forwarded"

export const filters: Filter[] = ["All", "turned away", "testing", "forwarded"]

export function filterButtons() {
  const group = within(main()).queryByRole("group", {
    name: "Filter by request handling",
  })
  return group ? within(group).getAllByRole<HTMLButtonElement>("button") : []
}

export function filterButton(filter: Filter) {
  return filterButtons()[filters.indexOf(filter)]
}

export function filterBy(filter: Filter) {
  clickWithMouse(filterButton(filter))
  expect(readGate().filter).toBe(filter)
}

export function showAll() {
  return within(main()).getByRole("button", { name: "Show all routes" })
}

export function squareButtons() {
  return Array.from(
    main().querySelectorAll<HTMLButtonElement>("[aria-hidden='true'] > button")
  )
}

export function square(name: string) {
  return squareButtons().find((button) => readSquare(button).name === name)!
}

export function focused() {
  const element = document.activeElement
  return rowButtons().some((button) => button === element)
    ? element!.textContent
    : element
}

function textsOf(button: HTMLElement, attribute: string) {
  return button
    .getAttribute(attribute)!
    .split(" ")
    .map((id) => {
      const found = document.querySelectorAll(`[id="${id}"]`)
      expect(found).toHaveLength(1)
      return found[0].textContent ?? ""
    })
}

function readRow(button: HTMLButtonElement) {
  const [name, handling, ...none] = textsOf(button, "aria-labelledby")
  expect(none).toEqual([])
  expect(name).toBe(button.textContent)
  expect(button.title).toBe(name)
  const [prefix, health, healthText, breaker, breakerText, ...rest] = textsOf(
    button,
    "aria-describedby"
  )
  expect([health, breaker, ...rest]).toEqual(["Health", "Breaker"])
  const said = presentOf(handling, handlings, inThePast)
  const healthSaid = presentOf(
    healthText,
    Object.keys(words.oldHealth),
    (word) => words.oldHealth[word]
  )
  const breakerSaid = readBreaker(breakerText)
  expect([healthSaid.old, breakerSaid.old]).toEqual([said.old, said.old])
  return {
    name,
    prefix,
    handling: said.text,
    health: healthSaid.text,
    breaker: breakerSaid.breaker,
    left: breakerSaid.left,
    openedAt: breakerSaid.openedAt,
    old: said.old,
  }
}

function readGroups(region: HTMLElement | null) {
  if (!region) {
    return []
  }
  return within(region)
    .queryAllByRole("list")
    .map((group) => {
      const [title] = textsOf(group, "aria-labelledby")
      const buttons = within(group).getAllByRole<HTMLButtonElement>("button")
      return { title, rows: buttons.map(readRow) }
    })
}

function expectedSummary(shown: { handling: string }[], old: boolean) {
  const having = (start: string) =>
    shown.filter(({ handling }) => handling.startsWith(start)).length
  const turnedAway = having("Turned away")
  const total = shown.length
  const are = old ? "were" : "are"
  if (total === 0) {
    return words.noRoutes
  }
  if (turnedAway > 0) {
    if (total === 1) {
      return words.oneTurnedAway(old)
    }
    const be = turnedAway === 1 ? (old ? "was" : "is") : are
    return `${turnedAway} of ${total} routes ${be} turning requests away`
  }
  if (having("Forwarded") < total) {
    return `No routes ${are} turning requests away`
  }
  return total === 1
    ? words.oneForwarding(old)
    : `All ${total} routes ${are} forwarding requests`
}

const collator = new Intl.Collator("en", { numeric: true })
const loudColor = /destructive|unknown|healthy/

export function classesIn(element: Element) {
  return [element, ...element.querySelectorAll("*")]
    .map((part) => part.getAttribute("class") ?? "")
    .join(" ")
}

function readHeader() {
  const [heading, ...parts] = main().querySelector("header")!.children
  expect(heading.textContent).toBe("Gate")
  const texts = parts.map((part) => part.textContent ?? "")
  const alerts = screen
    .queryAllByRole("alert")
    .map((alert) => alert.textContent ?? "")
  expect(alerts.length).toBeLessThanOrEqual(1)
  const inHeader = texts.includes(words.unreachable)
  const banner = inHeader ? undefined : alerts[0]
  if (inHeader) {
    expect(alerts).toEqual([words.unreachable])
  }
  if (banner !== undefined) {
    expect(banner).toMatch(
      /^Can't reach the gate Last answer from [A-Z][a-z]{2} \d{1,2}, \d\d:\d\d:\d\d$/
    )
  }
  const strips = screen
    .queryAllByRole("status")
    .map((status) => status.textContent ?? "")
    .filter((text) => text !== "")
  expect([[], [words.strip]]).toContainEqual(strips)
  const summary = parts.find(
    ({ textContent }) =>
      textContent === words.noRoutes ||
      /\b(turning|forwarding) requests\b/.test(textContent ?? "")
  )
  return {
    unreachable: alerts.length > 0,
    banner: banner?.slice(words.banner.length),
    strip: strips.length > 0,
    loading: texts.includes(words.loading),
    summary,
    updated: texts.find((text) => text.startsWith("Updated "))?.slice(8),
    lastAnswerAt: texts
      .find((text) => text.startsWith(words.lastAnswerAt))
      ?.slice(words.lastAnswerAt.length),
    noAnswer: texts.includes(words.noAnswer),
  }
}

const settingLabels = [
  "Upstream timeout",
  "Retries",
  "Retry delay",
  "Breaker opens after",
  "Stays open for",
]
const lengthPart = "(?:[1-9]\\d*h|[1-9]\\d*m|\\d+(?:\\.\\d{1,3})?s)"
const lengthText = new RegExp(`^(?:\\d+ms|${lengthPart}(?: ${lengthPart}){0,2})$`)
const rateLimitText = new RegExp(
  `^Burst of [1-9]\\d*, then [1-9]\\d* per (?:second|minute|hour|\\d+ms|${lengthPart}(?: ${lengthPart}){0,2})$`
)

export type Mark = "empty" | "check" | "handling" | "dashed"

export type StepRead = [name: string, mark: Mark, shown: string, spoken: string]

export function partOf(title: string, region = details()!) {
  const headings = Array.from(region.querySelectorAll("h3")).filter(
    ({ textContent }) => textContent === title
  )
  expect(headings).toHaveLength(1)
  const [heading] = headings
  const [first, content, ...none] = heading.parentElement!.children
  expect([first, none]).toEqual([heading, []])
  return content as HTMLElement
}

export function stepElements(region = details()!) {
  const path = partOf("Request path", region)
  expect(path.tagName).toBe("DL")
  return Array.from(path.children, (step) => {
    const said = Array.from(readable(step).children, ({ tagName }) => tagName)
    expect(said).toEqual(["DT", "DD"])
    const mark = step.querySelector("dt")!.previousElementSibling!
    expect(mark.getAttribute("aria-hidden")).toBe("true")
    const line = step.firstElementChild === mark ? null : step.firstElementChild
    return {
      step,
      mark,
      line,
      name: step.querySelector("dt")!,
      state: step.querySelector("dd")!,
    }
  })
}

function readMark(mark: Element, handlingIcon: string): Mark {
  const dashed = /\bborder-dashed\b/.test(mark.className)
  const icon = mark.querySelector("svg")
  expect(dashed && icon !== null).toBe(false)
  if (!icon) {
    return dashed ? "dashed" : "empty"
  }
  return icon.innerHTML === handlingIcon ? "handling" : "check"
}

function readBreakerBox(region: HTMLElement) {
  const box = partOf("Breaker", region)
  const [icon, state, value, ...none] = box.children
  expect([icon.tagName, none]).toEqual(["svg", []])
  const parts = Array.from(value.children)
  const bars = parts.filter((part) => part.hasAttribute("aria-hidden"))
  expect(bars.length).toBeLessThanOrEqual(1)
  return {
    state: state.textContent ?? "",
    value: parts
      .filter((part) => !bars.includes(part))
      .map((part) => part.textContent ?? ""),
    bars: bars.flatMap((bar) =>
      Array.from(bar.children, (segment) => {
        const [fill, ...others] = segment.children
        expect(others).toEqual([])
        return parseFloat((fill as HTMLElement).style.width)
      })
    ),
  }
}

function readButton(button: Element) {
  const text = button.textContent ?? ""
  if (button.tagName === "A") {
    return `${text} -> ${button.getAttribute("href")}`
  }
  expect(button.matches("button:disabled")).toBe(true)
  return text
}

function buttonsOf({ name, health, old }: RowRead) {
  const isTailerSetUp =
    screen.queryByRole("link", { name: "Tailer" }) !== null
  const linkTo = (address: string) =>
    `${address}=${new URLSearchParams([["", name]]).toString().slice(1)}`
  return [
    health === "no target"
      ? `Show in Checker ${old ? "Had no target" : "No target"}`
      : `Show in Checker -> ${linkTo("/checker?target")}`,
    isTailerSetUp
      ? `Show in Tailer -> ${linkTo("/tailer?text")}`
      : "Show in Tailer Not set up",
  ]
}

export function readDetails(region = details()) {
  if (!region) {
    return undefined
  }
  const [head] = region.children
  const [title, badges, ...none] = head.children
  const [names, { children: buttons }, ...others] = title.children
  const [name, prefix, ...rest] = names.children
  const [badge, code, ...more] = badges.children
  expect([none, others, rest, more]).toEqual([[], [], [], []])
  expect(Array.from(region.querySelectorAll("h2"))).toEqual([name])
  const handlingIcon = badge.querySelector("svg")!.innerHTML
  const elements = stepElements(region)
  const steps = elements.map(({ name, mark, state }): StepRead => {
    const hidden = state.querySelector(".sr-only")?.textContent ?? ""
    const shown = readable(state)
    shown.querySelectorAll(".sr-only").forEach((part) => part.remove())
    const text = shown.textContent ?? ""
    expect(state.textContent).not.toBe("")
    expect(state.getAttribute("title") ?? "").toBe(text)
    const spoken = hidden.replace(/^, /, "")
    expect(hidden).toBe(text && spoken ? `, ${spoken}` : spoken)
    return [
      name.textContent ?? "",
      readMark(mark, handlingIcon),
      text,
      spoken,
    ]
  })
  const box = readBreakerBox(region)
  const rateLimit = partOf("Rate limit", region).textContent ?? ""
  expect(rateLimit).toMatch(rateLimitText)
  const list = region.lastElementChild!
  const settings = Array.from(list.children, (setting) => {
    const [label, value, ...others] = setting.children
    expect([label.tagName, value.tagName, others]).toEqual(["DT", "DD", []])
    return [label.textContent ?? "", value.textContent ?? ""]
  })
  expect(settings.map(([label]) => label)).toEqual(settingLabels)
  const [timeout, retries, delay, threshold, openFor] = settings.map(
    ([, value]) => value
  )
  expect([timeout, delay, openFor]).toEqual(
    [timeout, delay, openFor].map(() => expect.stringMatching(lengthText))
  )
  expect(retries).toMatch(/^\d+$/)
  expect(threshold).toMatch(/^(1 failure|\d+ failures in a row)$/)
  const read = {
    name: name.textContent ?? "",
    prefix: prefix.textContent ?? "",
    handling: badge.textContent ?? "",
    handlingIcon,
    buttons: Array.from(buttons, readButton),
    code: code?.textContent ?? undefined,
    steps,
    box,
    rateLimit,
    settings: [timeout, retries, delay, threshold, openFor],
  }
  expect(region.textContent).toBe(
    [
      read.name,
      read.prefix,
      ...Array.from(buttons, ({ textContent }) => textContent),
      read.handling,
      read.code,
      "Request path",
      ...elements.map(({ step }) => step.textContent),
      "Breaker",
      box.state,
      ...box.value,
      "Rate limit",
      rateLimit,
      ...settings.flat(),
    ].join("")
  )
  return read
}

type RowRead = ReturnType<typeof readRow>

const squareTitle = new RegExp(
  `^(.*), ((?:was )?(?:${handlings.map((text) => text.toLowerCase()).join("|")}))$`,
  "s"
)
const squareColors = {
  "turned away": /destructive/,
  testing: /unknown/,
  forwarded: /bg-square/,
}
const filterText = /^(\d+) (?:(was|were) )?(All|turned away|testing|forwarded)$/

export function filterOf(handling: string) {
  return handling.startsWith("Turned away")
    ? "turned away"
    : handling === "Forwarded"
      ? "forwarded"
      : "testing"
}

function readSquare(button: HTMLButtonElement) {
  expect(button.title).toMatch(squareTitle)
  const [, name, text] = squareTitle.exec(button.title)!
  const said = presentOf(
    text[0].toUpperCase() + text.slice(1),
    handlings,
    inThePast
  )
  const { classList } = button
  return {
    name,
    handling: said.text,
    old: said.old,
    faded: /\bopacity-/.test(button.className),
    ringed: classList.contains("outline-foreground"),
  }
}

function readToolbar() {
  const buttons = squareButtons()
  const squares = buttons.map(readSquare)
  const old = squares.some((square) => square.old)
  const names = squares.map(({ name }) => name)
  expect(names).toEqual(names.toSorted(collator.compare))
  expect(new Set(names).size).toBe(names.length)
  expect(squares.filter((square) => square.old !== old)).toEqual([])
  expect(buttons.filter(({ tabIndex }) => tabIndex !== -1)).toEqual([])
  buttons.forEach((button, index) => {
    const filter = filterOf(squares[index].handling)
    const colors = Object.entries(squareColors)
      .filter(([, color]) => color.test(classesIn(button)))
      .map(([name]) => name)
    expect(colors).toEqual(old ? [] : [filter])
  })

  const read = filterButtons().map((button) => {
    const text = button.textContent ?? ""
    expect(text).toMatch(filterText)
    const [, count, past, name] = filterText.exec(text)!
    const pressed = button.getAttribute("aria-pressed")
    if (old) {
      expect(classesIn(button)).not.toMatch(loudColor)
    }
    return { name: name as Filter, past, count: Number(count), pressed }
  })
  expect(read.map(({ name }) => name)).toEqual(filters)
  expect(read.map(({ past }) => past)).toEqual(
    read.map(({ name, count }) =>
      name === "All" || !old ? undefined : count === 1 ? "was" : "were"
    )
  )
  expect(read.map(({ pressed }) => pressed).toSorted()).toEqual([
    "false",
    "false",
    "false",
    "true",
  ])
  const { name: filter } = read.find(({ pressed }) => pressed === "true")!
  const having = (some: Filter) =>
    squares.filter(({ handling }) => some === "All" || filterOf(handling) === some)
  const [all, turnedAway, testing, forwarded] = read.map(({ count }) => count)
  expect([all, turnedAway, testing, forwarded]).toEqual(
    filters.map((name) => having(name).length)
  )
  expect(turnedAway + testing + forwarded).toBe(all)
  expect(squares.filter(({ faded }) => !faded)).toEqual(having(filter))
  return {
    filter,
    counts: { all, turnedAway, testing, forwarded },
    squares,
    shown: having(filter),
    old,
  }
}

const noMatchTexts: Record<string, string> = {
  "turned away": "turning requests away",
  testing: "testing",
  forwarded: "forwarding requests",
}

function readNoMatch(region: HTMLElement, filter: Filter, old: boolean) {
  const texts = Array.from(region.children, ({ textContent }) => textContent)
  const are = old ? "were" : "are"
  expect(texts).toEqual([`No routes ${are} ${noMatchTexts[filter]}Show all routes`])
  const button = showAll()
  expect(region.contains(button)).toBe(true)
  return button
}

function expectHiddenDetails(
  { name, handling, old }: { name: string; handling: string; old: boolean },
  region: HTMLElement
) {
  const read = readDetails(region)!
  expect(read).toMatchObject({
    name,
    handling: old ? inThePast(handling) : handling,
  })
  expect(read.code).toBe(handling.startsWith("Turned away") ? "503" : undefined)
  if (old) {
    expect(classesIn(region)).not.toMatch(loudColor)
  } else {
    const { name: _, prefix: __, buttons: ___, ...said } = read
    expect(JSON.stringify(said)).not.toMatch(/\b(was|were)\b/i)
  }
}

function stepsOf({ prefix, handling, health, breaker, old }: RowRead) {
  const before = (text: string) => (old ? `was ${text}` : text)
  const passed = before("passed")
  const stop = old ? "requests stopped here" : "requests stop here"
  const healthText = old ? words.oldHealth[health] : health
  const state = before(breaker.split(",")[0])
  const missed = ["dashed", "", before("not reached")]
  const [healthStep, breakerStep, upstreamStep] = {
    Forwarded: [
      ["check", healthText, passed],
      ["check", state, passed],
      ["check", "", before("reached")],
    ],
    "Turned away: unhealthy": [["handling", healthText, stop], missed, missed],
    "Turned away: breaker open": [
      ["check", healthText, passed],
      ["handling", state, stop],
      missed,
    ],
    Testing: [
      ["check", healthText, passed],
      ["handling", state, ""],
      ["handling", "one request", ""],
    ],
    "Ready to test": [
      ["check", healthText, passed],
      ["handling", before("ready to test"), ""],
      ["handling", "next request", ""],
    ],
  }[handling]!
  return [
    [
      "Rate limit",
      "empty",
      "",
      old ? "depended on the caller" : "depends on the caller",
    ],
    ["Route", "check", prefix, passed],
    ["Health", ...(health === "not used" ? ["empty", healthText, ""] : healthStep)],
    ["Breaker", ...breakerStep],
    ["Upstream", ...upstreamStep],
  ]
}

function boxOf({ handling, breaker, left, openedAt, old }: RowRead) {
  const [state, count] = breaker.split(", ")
  const notInUse = handling === "Turned away: unhealthy" ? ", not in use" : ""
  const said = old ? inThePast(state) : state[0].toUpperCase() + state.slice(1)
  const opening = openedAt === undefined ? [] : [`Opened at ${openedAt}`]
  const saidHandling = old ? inThePast(handling) : handling
  const value =
    handling === "Testing"
      ? [saidHandling, "One client request"]
      : handling === "Ready to test"
        ? [saidHandling, ...opening]
        : count
          ? [count, "failures in a row"]
          : left
            ? [left]
            : opening
  return { state: said + notInUse, value }
}

function expectDetailsOf(
  row: RowRead,
  button: HTMLElement,
  region: HTMLElement
) {
  const read = readDetails(region)!
  const { handling, old } = row
  expect(read).toMatchObject({
    name: row.name,
    prefix: row.prefix,
    handling: old ? inThePast(handling) : handling,
    steps: stepsOf(row),
    box: boxOf(row),
    buttons: buttonsOf(row),
  })
  expect(read.code).toBe(handling.startsWith("Turned away") ? "503" : undefined)
  const [icon, , breakerIcon] = button.closest("li")!.querySelectorAll("svg")
  expect(read.handlingIcon).toBe(icon.innerHTML)
  expect(partOf("Breaker", region).querySelector("svg")!.innerHTML).toBe(
    breakerIcon.innerHTML
  )
  const hasBar = / of /.test(row.breaker) || row.left !== undefined
  expect(read.box.bars.length > 0).toBe(hasBar)
  const text = region.textContent ?? ""
  expect(text.match(timesLeft) ?? []).toHaveLength(row.left ? 1 : 0)
  if (old) {
    expect(classesIn(region)).not.toMatch(loudColor)
  }
  const stops = [region, ...region.querySelectorAll<HTMLElement>("*")].filter(
    ({ tabIndex }) => tabIndex >= 0
  )
  const controls = region.querySelectorAll("a, button, input, select")
  expect(controls).toHaveLength(2)
  expect(stops.filter((stop) => !stop.matches(":disabled"))).toEqual(
    Array.from(controls).filter((control) => !control.matches(":disabled"))
  )
}

const timesLeft = /\d[hms] left/g

export function readGate() {
  const panel = details()
  const region = list()
  const { summary, ...header } = readHeader()
  const groups = readGroups(region)
  const rows = groups.flatMap((group) => group.rows)
  const nothing = within(main()).queryByText(words.nothingToShow) !== null
  const buttons = rowButtons()
  const selected = buttons.filter((button) =>
    button.hasAttribute("aria-current")
  )
  const state = {
    ...header,
    summary: summary?.textContent ?? undefined,
    groups: groups.map(({ title, rows }) => ({
      title,
      names: rows.map(({ name }) => name),
    })),
    rows,
    selected: selected[0]?.textContent ?? undefined,
    old: rows.some(({ old }) => old),
    filter: undefined as Filter | undefined,
    counts: undefined as ReturnType<typeof readToolbar>["counts"] | undefined,
    squares: [] as ReturnType<typeof readSquare>[],
  }
  const text = main().textContent ?? ""
  const counting = rows.filter(({ left }) => left !== undefined)
  const countingIn = (text: string) => text.match(timesLeft)?.length ?? 0
  const listed = countingIn(region?.textContent ?? "")
  const detailed = countingIn(panel?.textContent ?? "")
  expect(listed).toBe(counting.length)
  expect(countingIn(text)).toBe(listed + detailed)
  expect(counting.map(({ handling }) => handling)).not.toContain("Ready to test")

  const hasRoutes = region !== null && summary?.textContent !== words.noRoutes
  if (!hasRoutes) {
    expect([squareButtons(), filterButtons(), rows]).toEqual([[], [], []])
    expect(
      within(main()).queryByRole("button", { name: "Show all routes" })
    ).toBeNull()
  }

  if (!region) {
    expect([rows, summary, panel]).toEqual([[], undefined, null])
    expect(header.updated).toBeUndefined()
    expect([header.loading, header.unreachable].toSorted()).toEqual([
      false,
      true,
    ])
    expect(nothing).toBe(header.unreachable)
    expect([header.banner, header.strip]).toEqual([undefined, false])
    expect(
      [header.noAnswer, header.lastAnswerAt !== undefined].filter(Boolean)
    ).toHaveLength(header.unreachable ? 1 : 0)
    return state
  }

  const toolbar = hasRoutes ? readToolbar() : undefined
  const all = toolbar?.squares ?? []
  if (toolbar) {
    const { filter, counts, squares, shown } = toolbar
    Object.assign(state, { filter, counts, squares, old: toolbar.old })
    const say = (some: { name: string; handling: string }[]) =>
      some.map(({ name, handling }) => `${name}, ${handling}`).toSorted()
    expect(say(rows)).toEqual(say(shown))
  }
  const { old } = state
  expect(header.loading || header.noAnswer || nothing).toBe(false)
  expect(rows.filter((row) => row.old !== old)).toEqual([])
  expect(state.summary).toBe(expectedSummary(all, old))
  if (old) {
    expect([counting, header.strip]).toEqual([[], false])
    expect(header.banner !== undefined).toBe(header.unreachable)
    expect(header.banner?.slice(-8) ?? header.lastAnswerAt).toBe(
      header.lastAnswerAt
    )
    expect(header.updated).toBeUndefined()
    expect(header.lastAnswerAt).toMatch(/^\d\d:\d\d:\d\d$/)
    expect(classesIn(region)).not.toMatch(loudColor)
    expect(classesIn(summary!)).not.toMatch(loudColor)
  } else {
    expect(header.unreachable).toBe(false)
    expect(text).not.toMatch(/\d\d:\d\d/)
    expect(header.lastAnswerAt).toBeUndefined()
    expect(header.updated).toMatch(/^(now|\d+[smhd] ago)$/)
    expect(/destructive/.test(classesIn(summary!))).toBe(
      all.some(({ handling }) => handling.startsWith("Turned away"))
    )
  }

  const forwarded = rows.filter(({ handling }) => handling === "Forwarded")
  const others = rows.filter(({ handling }) => handling !== "Forwarded")
  const sorted = (some: typeof rows) =>
    some.map(({ name }) => name).toSorted(collator.compare)
  expect(state.groups).toEqual(
    [
      {
        title: old ? "Needed attention" : "Needs attention",
        names: sorted(others),
      },
      {
        title: old ? "Were forwarding" : "Forwarding",
        names: sorted(forwarded),
      },
    ].filter(({ names }) => names.length > 0)
  )

  const stops = [region, ...region.querySelectorAll<HTMLElement>("*")].filter(
    ({ tabIndex }) => tabIndex >= 0
  )
  if (!toolbar) {
    expect([panel, selected, stops, region.textContent]).toEqual([
      null,
      [],
      [],
      "",
    ])
    return state
  }
  const ringed = toolbar.squares.filter(({ ringed }) => ringed)
  expect(ringed).toHaveLength(1)
  const isShown = toolbar.shown.includes(ringed[0])
  expect(selected).toHaveLength(isShown ? 1 : 0)
  if (isShown) {
    expect(selected[0].textContent).toBe(ringed[0].name)
    expectDetailsOf(rows[buttons.indexOf(selected[0])], selected[0], panel!)
    expect(stops).toEqual(selected)
  } else {
    state.selected = ringed[0].name
    expectHiddenDetails(ringed[0], panel!)
    expect(stops).toHaveLength(1)
    expect(
      rows.length > 0 ? buttons : [readNoMatch(region, toolbar.filter, old)]
    ).toContain(stops[0])
  }
  if (rows.length > 0) {
    expect(
      within(region).queryByRole("button", { name: "Show all routes" })
    ).toBeNull()
  }
  return state
}

export function expectCurrent() {
  const page = readGate()
  expect(page.updated).toBeDefined()
  return page
}

export function expectOld() {
  const page = readGate()
  expect(page.old).toBe(true)
  return page
}

export function expectUnreachableWithRows() {
  const page = expectOld()
  expect(page.unreachable).toBe(true)
  return page
}

export function expectNoRows(lastAnswerAt?: string) {
  const page = readGate()
  expect(page).toMatchObject({
    unreachable: true,
    loading: false,
    noAnswer: lastAnswerAt === undefined,
    rows: [],
  })
  expect(page.lastAnswerAt).toBe(lastAnswerAt)
}

export function expectLoading() {
  expect(readGate().loading).toBe(true)
}

type Answering = ReturnType<FakeProgram>

export async function openGate(
  first: FakeRoute[] | (() => Answering) = mixed,
  { address = "/gate", serverDelay = 0 } = {}
) {
  const asked: Request[] = []
  let answer: () => Answering

  function prepare(following: FakeRoute[] | (() => Answering)) {
    answer =
      typeof following === "function" ? following : () => gateReply(following)
  }

  prepare(first)
  const page = await openDashboardAt(address, {
    serverDelay,
    checker: () => reply(),
    gate: (request) => {
      asked.push(request)
      return answer()
    },
  })
  return {
    ...page,
    asked,
    prepare,
    next: async (following: FakeRoute[] | (() => Answering)) => {
      prepare(following)
      await advance(2000)
    },
  }
}
