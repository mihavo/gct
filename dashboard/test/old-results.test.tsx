import { screen } from "@testing-library/react"
import { beforeEach, describe, expect, onTestFinished, test, vi } from "vitest"
import { advance, hideTab, openDashboard, showTab } from "./dashboard"
import {
  billing,
  expectCurrent,
  expectOld,
  orders,
  readPage,
  reply,
  search,
  setTimeZone,
} from "./reading"

const answers = {
  current: () => reply(),
  stale: () => reply({ stale: true }),
  "no results yet": () => reply({ targets: [search] }),
  "no results arriving": () => reply({ targets: [search], stale: true }),
  "no targets": () => reply({ targets: [] }),
  unreachable: () => new Response("broke", { status: 500 }),
}

type State = keyof typeof answers

const states = Object.keys(answers) as State[]

beforeEach(() => setTimeZone("UTC"))

function expectState(state: State, before?: State) {
  const { alert, rows, latest, summary } = readPage()
  const text = document.body.textContent
  if (state !== "no results arriving") {
    expect(text).not.toMatch(/arriving/)
  }
  if (state !== "unreachable") {
    expect(text).not.toContain("Can't reach")
    expect(text).not.toContain("No results to show")
  }
  switch (state) {
    case "current":
      expectCurrent()
      expect(rows).toHaveLength(3)
      return
    case "stale":
      expectOld()
      expect(rows).toHaveLength(3)
      expect(alert).toContain("No new results")
      expect(alert).toContain("Dec 28, 14:02:07")
      return
    case "no results yet":
    case "no results arriving":
      expect(rows).toEqual([
        {
          health: "unknown",
          name: "search",
          result: "PENDING",
          duration: "-",
          time: "-",
        },
      ])
      expect(summary).toContain("No results yet")
      expect(latest).not.toMatch(/\d/)
      if (state === "no results yet") {
        expect(alert).toBe("")
      } else {
        expect(alert).toContain("No results are arriving")
        expect(alert).not.toMatch(/\d/)
      }
      return
    case "no targets":
      expect(rows).toEqual([])
      expect(alert).toBe("")
      expect(summary).toContain("No targets")
      return
    case "unreachable":
      expect(alert).toContain("Can't reach the checker")
      if (before === "current" || before === "stale") {
        expectOld()
        expect(rows).toHaveLength(3)
        expect(alert).toContain("Dec 28, 14:02:07")
      } else if (before?.startsWith("no results")) {
        expectOld()
        expect(rows).toHaveLength(1)
        expect(alert).not.toMatch(/\d/)
      } else {
        expect(rows).toEqual([])
        expect(text).toContain("No results to show")
        expect(text).not.toContain("No targets")
      }
  }
}

describe("the page", () => {
  const steps = states.flatMap((from) => states.map((to) => ({ from, to })))

  test.each(steps)("goes from $from to $to", async ({ from, to }) => {
    let state = from
    await openDashboard(() => answers[state]())
    expectState(from)
    await advance(4000)
    expectState(from)

    state = to
    await advance(2000)
    expectState(to, from)
    await advance(4000)
    expectState(to, from)
  })

  test.each(steps)(
    "goes from $from to $to while its tab is hidden",
    async ({ from, to }) => {
      let state = from
      await openDashboard(() => answers[state]())
      await hideTab()
      state = to
      await advance(3_600_000)
      await showTab()
      await advance(0)
      expectState(to, from)
    }
  )

  test("goes through every state and back without a reload", async () => {
    let state: State = "unreachable"
    let lastGood: State | undefined
    const page = await openDashboard(() => answers[state]())
    expectState("unreachable")
    for (const next of [...states, ...states.toReversed()]) {
      state = next
      await advance(2000)
      expectState(next, lastGood)
      lastGood = next === "unreachable" ? lastGood : next

      page.stopServer()
      await advance(2000)
      expectState("unreachable", lastGood)
      page.startServer()
    }
    state = "current"
    await advance(2000)
    expectState("current")
  })
})

describe("old rows", () => {
  const more = { ...orders, name: "auth", health: "unknown", result: "TIMEOUT" }

  test.each(["stale", "unreachable", "hidden"])(
    "keep all they said when they are %s, but in the past",
    async (how) => {
      const targets = [orders, billing, search, more]
      let answer = () => reply({ targets })
      await openDashboard(() => answer())
      const current = expectCurrent()

      if (how === "hidden") {
        await hideTab()
      } else {
        answer =
          how === "stale"
            ? () => reply({ targets, stale: true })
            : answers.unreachable
        await advance(2000)
      }

      const old = expectOld()
      const withoutTime = ({ health, name, result, duration }: Row) => ({
        health,
        name,
        result,
        duration,
      })
      expect(old.rows.map(withoutTime)).toEqual(
        current.rows.map((row) => ({
          ...withoutTime(row),
          health: `was ${row.health}`,
        }))
      )
      expect(old.rows.map(({ time }) => time)).toEqual([
        "14:02:07",
        "14:02:07",
        "-",
        "14:02:05",
      ])
    }
  )

  type Row = ReturnType<typeof readPage>["rows"][number]

  test.each([
    ["1 of 1", [orders]],
    ["1 of 2", [orders, billing]],
    ["2 of 2", [orders, { ...orders, name: "auth" }]],
    ["1 target", [billing]],
    ["2 targets", [billing, { ...billing, name: "users" }]],
    ["1 of 2", [billing, more]],
    ["1 target", [search]],
  ])("have a header in the past for %s", async (count, targets) => {
    let answer = () => reply({ targets })
    await openDashboard(() => answer())
    expect(readPage().summary).toContain(count)
    answer = answers.unreachable
    await advance(2000)
    const { summary } = expectOld()
    expect(summary).toContain(count)
    expect(summary).toMatch(count.startsWith("1 ") ? /\bwas\b/ : /\bwere\b/)
  })

  test("are the ones of the last good answer, not of the first", async () => {
    let answer = () => reply()
    await openDashboard(() => answer())
    answer = () =>
      reply({
        now: "2026-12-28T14:02:11Z",
        targets: [{ ...billing, probed_at: "2026-12-28T14:02:10Z" }],
      })
    await advance(2000)
    answer = answers.unreachable
    await advance(2000)
    const { rows, alert } = expectOld()
    expect(rows.map(({ name, time }) => [name, time])).toEqual([
      ["billing", "14:02:10"],
    ])
    expect(alert).toContain("14:02:10")
  })
})

describe("targets that come and go", () => {
  test("change nothing for the others", async () => {
    let targets = [orders, billing, search]
    let stale = false
    await openDashboard(() => reply({ targets, stale }))
    const row = (name: string) =>
      screen.getByTitle(name).closest<HTMLElement>("li")!
    const before = readPage().rows
    const elements = [row("orders"), row("billing")]
    const others = () =>
      readPage().rows.filter(({ name }) => /^(orders|billing)$/.test(name))

    targets = [{ ...orders, name: "auth" }, orders, billing]
    await advance(2000)
    expect(expectCurrent().rows).toHaveLength(3)
    expect(others()).toEqual(before.filter(({ name }) => name !== "search"))
    expect([row("orders"), row("billing")]).toEqual(elements)
    expect(row("orders")).toBe(elements[0])
    expect(row("billing")).toBe(elements[1])

    targets = [billing, search, orders]
    stale = true
    await advance(2000)
    expect(expectOld().rows.map(({ name }) => name)).toEqual([
      "orders",
      "search",
      "billing",
    ])
    expect(row("orders")).toBe(elements[0])
    expect(row("billing")).toBe(elements[1])
  })
})

describe("the time results stopped", () => {
  async function openStale(probed_at: string) {
    let answer = () => reply({ stale: true, targets: [{ ...orders, probed_at }] })
    await openDashboard(() => answer())
    const stale = expectOld()
    answer = answers.unreachable
    await advance(2000)
    const unreachable = expectOld()
    expect(unreachable.rows).toEqual(stale.rows)
    return { stale, unreachable }
  }

  const times = [
    ["UTC", "2026-12-28T14:02:07.999Z", "Dec 28, 14:02:07"],
    ["Asia/Tokyo", "2026-12-28T14:59:59Z", "Dec 28, 23:59:59"],
    ["Asia/Tokyo", "2026-12-28T15:00:00Z", "Dec 29, 00:00:00"],
    ["America/New_York", "2026-12-29T04:59:59Z", "Dec 28, 23:59:59"],
    ["America/New_York", "2026-12-29T05:00:00Z", "Dec 29, 00:00:00"],
    ["Australia/Adelaide", "2026-12-28T13:29:59Z", "Dec 28, 23:59:59"],
    ["Australia/Adelaide", "2026-12-28T13:30:00Z", "Dec 29, 00:00:00"],
    ["UTC", "2026-12-31T23:59:59.999999Z", "Dec 31, 23:59:59"],
    ["UTC", "2027-01-01T00:00:00Z", "Jan 1, 00:00:00"],
    ["Pacific/Kiritimati", "2026-12-31T10:00:00Z", "Jan 1, 00:00:00"],
    ["Pacific/Pago_Pago", "2027-01-01T10:59:59Z", "Dec 31, 23:59:59"],
    ["Europe/Athens", "2026-03-29T00:59:59Z", "Mar 29, 02:59:59"],
    ["Europe/Athens", "2026-03-29T01:00:00Z", "Mar 29, 04:00:00"],
    ["Europe/Athens", "2026-10-25T00:59:59Z", "Oct 25, 03:59:59"],
    ["Europe/Athens", "2026-10-25T01:00:00Z", "Oct 25, 03:00:00"],
    ["America/New_York", "2026-03-08T07:00:00Z", "Mar 8, 03:00:00"],
    ["America/New_York", "2026-11-01T06:00:00Z", "Nov 1, 01:00:00"],
    ["UTC", "2028-02-29T09:05:03Z", "Feb 29, 09:05:03"],
  ]

  test.each(times)("in %s of %s is %s", async (zone, probed_at, expected) => {
    setTimeZone(zone)
    expect(new Intl.DateTimeFormat().resolvedOptions().timeZone).toBe(zone)
    const { stale, unreachable } = await openStale(probed_at)
    expect(stale.alert).toMatch(new RegExp(`${expected}$`))
    expect(unreachable.alert).toMatch(new RegExp(`${expected}$`))

    const [date, time] = expected.split(", ")
    for (const { latest, rows } of [stale, unreachable]) {
      expect(latest).toMatch(new RegExp(`${time}$`))
      expect(rows[0].time).toBe(time)
      expect(latest).not.toContain(date)
    }
  })

  test.each(["de-DE", "ar-EG", "fa-IR", "th-TH"])(
    "reads the same in a browser set to %s",
    async (language) => {
      const { toLocaleDateString, toLocaleTimeString, toLocaleString } =
        Date.prototype
      const methods = { toLocaleDateString, toLocaleTimeString, toLocaleString }
      const spies = Object.entries(methods).map(([name, original]) =>
        vi
          .spyOn(Date.prototype, name as keyof typeof methods)
          .mockImplementation(function (this: Date, locales, options) {
            return original.call(this, locales ?? language, options)
          })
      )
      onTestFinished(() => spies.forEach((spy) => spy.mockRestore()))
      expect(new Date(0).toLocaleDateString()).not.toBe("1/1/1970")

      const { stale } = await openStale("2026-12-28T14:02:07Z")
      expect(stale.alert).toMatch(/Dec 28, 14:02:07$/)
    }
  )

  test("still has its date after a night and with another browser clock", async () => {
    let now = "2026-12-28T14:02:30Z"
    await openDashboard(() => reply({ now, stale: true }))
    const { alert } = expectOld()
    now = "2026-12-29T14:05:00Z"
    vi.setSystemTime("2031-05-05T01:01:01Z")
    await advance(2000)
    expect(expectOld().alert).toBe(alert)
    expect(alert).toMatch(/Dec 28, 14:02:07$/)
  })
})

describe("a screen reader", () => {
  function watch(element: Node) {
    let changes = 0
    const observer = new MutationObserver((records) => {
      changes += records.length
    })
    observer.observe(element, {
      attributes: true,
      characterData: true,
      childList: true,
      subtree: true,
    })
    onTestFinished(() => observer.disconnect())
    return () => changes
  }

  test.each(["stale", "unreachable", "no results arriving"] as const)(
    "hears once that the page is %s",
    async (state) => {
      let next: State = "current"
      await openDashboard(() => answers[next]())
      expect(screen.queryByRole("alert")).toBeNull()

      next = state
      await advance(2000)
      const alert = screen.getByRole("alert")
      expect(alert.textContent).not.toBe("")
      const changes = watch(document.body)
      await advance(60_000)
      expect(changes()).toBe(0)
      expect(screen.getByRole("alert")).toBe(alert)
    }
  )

  test("hears once that the checker was never reached", async () => {
    await openDashboard(answers.unreachable)
    const changes = watch(document.body)
    expect(screen.getByRole("alert").textContent).toContain("Can't reach")
    await advance(60_000)
    expect(changes()).toBe(0)
  })

  test("hears when stale results become unreachable and back", async () => {
    let state: State = "stale"
    await openDashboard(() => answers[state]())
    const texts = [screen.getByRole("alert").textContent]
    for (state of ["unreachable", "stale"] as const) {
      await advance(2000)
      texts.push(screen.getByRole("alert").textContent)
    }
    expect(texts[1]).toContain("Can't reach the checker")
    expect(texts[1]).not.toContain("No new results")
    expect(texts[2]).toBe(texts[0])
  })

  test("isn't told the ages as they grow", async () => {
    await openDashboard(answers.current)
    await advance(1000)
    const live = document.querySelectorAll(
      "[aria-live], [role=alert], [role=status], [role=log], [role=timer], output"
    )
    expect(live).toHaveLength(0)
  })
})
