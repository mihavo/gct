import { fireEvent, screen } from "@testing-library/react"
import {
  beforeEach,
  describe,
  expect,
  onTestFinished,
  test,
  vi,
} from "vitest"
import {
  advance,
  goBack,
  hideTab,
  openDashboardAt,
  openPage,
  showTab,
} from "./dashboard"
import {
  card,
  dayAgo,
  goodDays,
  historyOf,
  historyWith,
  minute,
  rowNames,
  strip,
  unhealthyOn,
  uptime,
  valueText,
  wholeDay,
} from "./history"
import {
  answerWith,
  billing,
  filterButtons,
  orders,
  readPage,
  search,
  setTimeZone,
} from "./reading"

const address = "/checker?view=history"

beforeEach(() => setTimeZone("America/Los_Angeles"))

type Answers = {
  targets: () => Response | Promise<Response>
  history: () => Response | Promise<Response>
}

async function open(history: object = historyWith(), at = address) {
  const answers: Answers = {
    targets: () => Response.json(answerWith()),
    history: () => Response.json(history),
  }
  const asked = { targets: 0, history: 0 }
  const page = await openDashboardAt(at, {
    checker: (request) => {
      const { pathname, search } = new URL(request.url)
      expect(search).toBe("")
      expect(["/targets", "/history"]).toContain(pathname)
      const kind = pathname === "/history" ? "history" : "targets"
      asked[kind]++
      return answers[kind]()
    },
    gate: () => new Response(null, { status: 500 }),
  })
  return { ...page, answers, asked }
}

function press(name: string, key: string) {
  fireEvent.keyDown(strip(name), { key })
}

function point(name: string, index: number, count = 90) {
  const element = strip(name)
  element.getBoundingClientRect = () => new DOMRect(0, 0, count * 10, 28)
  fireEvent.pointerMove(element, {
    clientX: index * 10 + 5,
    pointerType: "mouse",
  })
}

function click(name: string) {
  fireEvent.click(screen.getByRole("button", { name }))
}

function mainText() {
  return screen.getByRole("main").textContent
}

function withOrders(changes: object) {
  return historyWith({
    targets: [
      historyOf("orders", changes),
      historyOf("billing"),
      historyOf("search"),
    ],
  })
}

describe("the switch between List and History", () => {
  test("changes the address without a step for the back button", async () => {
    const { asked } = await open(historyWith(), "/gate")
    await openPage("Checker")
    expect(asked.history).toBe(0)
    const steps = window.history.length

    click("History")
    await advance(0)
    expect(window.location.href).toContain("/checker?view=history")
    expect(rowNames()).toEqual(["billing", "orders", "search"])

    click("List")
    await advance(0)
    expect(window.location.search).toBe("")
    expect(rowNames()).toEqual([])
    expect(readPage().rows).toHaveLength(3)

    click("History")
    expect(window.history.length).toBe(steps)
    await goBack()
    expect(window.location.pathname).toBe("/gate")
  })

  test("is set by the address alone", async () => {
    await open(historyWith(), "/checker?target=orders")
    expect(rowNames()).toEqual([])
    expect(readPage().selected).toBe("orders")

    click("History")
    await openPage("Gate")
    await openPage("Checker")
    expect(rowNames()).toEqual([])

    await goBack()
    await goBack()
    expect(rowNames()).toHaveLength(3)
  })
})

describe("uptime", () => {
  test.each([
    [0, "100%"],
    [1, "99.99%"],
    [0.00004 * wholeDay, "99.99%"],
    [0.0123 * wholeDay, "98.77%"],
    [wholeDay, "0.00%"],
  ])("with %d ms unhealthy is %s", async (unhealthy_ms, shown) => {
    const days = [
      { day: dayAgo(3), healthy_ms: wholeDay - unhealthy_ms, unhealthy_ms },
    ]
    await open(withOrders({ days }))
    expect(uptime("orders")).toBe(shown)
  })

  test("is that of the chosen days, from the lowest to those without data", async () => {
    await open(
      historyWith({
        targets: [
          historyOf("orders", { days: [] }),
          historyOf("billing", { days: unhealthyOn({ 60: wholeDay }) }),
          historyOf("search", { days: unhealthyOn({ 5: 3 * 60 * minute }) }),
        ],
      })
    )
    expect(rowNames()).toEqual(["billing", "search", "orders"])
    expect(uptime("orders")).toBe("No data")

    click("30 days")
    expect(rowNames()).toEqual(["search", "billing", "orders"])
    expect(uptime("billing")).toBe("100%")
  })
})

describe("the days", () => {
  test("say what each of them was like", async () => {
    const days = unhealthyOn({
      1: 29 * minute,
      2: 30 * minute,
      3: 120 * minute,
    }).filter(({ day }) => ![dayAgo(4), dayAgo(5), dayAgo(89)].includes(day))
    await open({
      ...withOrders({ days }),
      kept_from: "2026-10-01T00:00:00Z",
      running: [
        { from: "2026-10-01T00:00:00Z", to: `${dayAgo(5)}T01:00:00Z` },
        { from: `${dayAgo(3)}T00:00:00Z`, to: "2026-12-28T14:02:09Z" },
      ],
    })
    expect(valueText("orders")).toBe(
      "Last 90 days, 99.85% uptime, unhealthy on 3 days, checker not running on 1 day, no data on 2 days"
    )

    const said: (string | null)[] = []
    press("orders", "End")
    for (let index = 0; index < 6; index++) {
      said.push(valueText("orders"))
      press("orders", "ArrowLeft")
    }
    press("orders", "Home")
    said.push(valueText("orders"))
    expect(said).toEqual([
      "Today, 100% uptime",
      "Sun, Dec 27, 97.98% uptime, unhealthy for 29m",
      "Sat, Dec 26, 97.91% uptime, unhealthy for 30m",
      "Fri, Dec 25, 91.66% uptime, unhealthy for 2h",
      "Thu, Dec 24, Checker not running",
      "Wed, Dec 23, No data",
      "Wed, Sep 30, No data",
    ])
  })

  test.each(["America/Los_Angeles", "Pacific/Kiritimati"])(
    "are UTC days of the checker's clock in %s",
    async (zone) => {
      setTimeZone(zone)
      vi.useFakeTimers({ now: Date.parse("2027-03-03T03:03:03Z") })
      await open(
        withOrders({
          days: unhealthyOn({ 1: 20 * minute }),
          outages: [
            {
              from: "2026-12-27T00:10:00Z",
              to: "2026-12-27T00:30:00Z",
              result: "FAIL",
            },
          ],
        })
      )
      press("orders", "ArrowLeft")
      expect(valueText("orders")).toBe("Today, 100% uptime")
      press("orders", "ArrowLeft")
      expect(valueText("orders")).toBe(
        "Sun, Dec 27, 98.61% uptime, unhealthy for 20m. 00:10 to 00:30, FAIL, 20m"
      )
      expect(mainText()).toContain("Days and times are in UTC")
    }
  )
})

describe("the card for a day", () => {
  const outages = [
    ["2026-12-26T23:50:00Z", "2026-12-27T00:10:00Z"],
    ["2026-12-27T02:00:00Z", "2026-12-27T02:00:20Z"],
    ["2026-12-27T03:00:00Z", "2026-12-27T04:05:00Z"],
    ["2026-12-27T05:00:00Z", "2026-12-27T05:01:00Z"],
    ["2026-12-27T23:00:00Z", "2026-12-28T00:00:00Z"],
  ].map(([from, to]) => ({ from, to, result: "TIMEOUT" }))

  test("has the newest four outages and says that there are more", async () => {
    await open(
      withOrders({ days: unhealthyOn({ 1: 136 * minute }), outages })
    )
    point("orders", 88)
    expect(card()!.textContent).toBe(
      "Sun, Dec 2790.55% uptime" +
        "23:00 to 24:00TIMEOUT1h" +
        "05:00 to 05:01TIMEOUT1m" +
        "03:00 to 04:05TIMEOUT1h 5m" +
        "02:00 to 02:00TIMEOUT20s" +
        "1 more outage"
    )
    fireEvent.pointerLeave(strip("orders"))
    expect(card()).toBeNull()
  })

  test("gives the date of a time on another day", async () => {
    await open(
      withOrders({
        days: unhealthyOn({ 1: 10 * minute, 2: 10 * minute }),
        outages: outages.slice(0, 1),
      })
    )
    point("orders", 88)
    expect(card()!.textContent).toContain("Dec 26, 23:50 to 00:10")
    point("orders", 87)
    expect(card()!.textContent).toContain("23:50 to Dec 27, 00:10")
  })

  test("says when outages may be missing", async () => {
    await open(
      withOrders({
        days: unhealthyOn({ 1: 136 * minute, 2: 10 * minute }),
        complete_from: "2026-12-27T02:30:00Z",
        outages: outages.slice(2),
      })
    )
    const note = "Outages before Dec 27, 02:30:00 may be missing"
    point("orders", 88)
    expect(card()!.textContent).toContain(note)
    point("orders", 87)
    expect(card()!.textContent).toContain(note)
    point("orders", 80)
    expect(card()!.textContent).not.toContain("missing")
  })

  test("doesn't open on touch, and closes with Escape and on blur", async () => {
    await open()
    strip("orders").getBoundingClientRect = () => new DOMRect(0, 0, 900, 28)
    fireEvent.pointerMove(strip("orders"), { clientX: 5, pointerType: "touch" })
    expect(card()).toBeNull()

    press("orders", "ArrowLeft")
    expect(card()).not.toBeNull()
    press("orders", "Escape")
    expect(card()).toBeNull()
    press("orders", "Home")
    fireEvent.blur(strip("orders"))
    expect(card()).toBeNull()
  })

  test("closes with Escape wherever the focus is", async () => {
    await open()
    const field = screen.getByRole("searchbox")
    field.focus()
    point("billing", 40)
    fireEvent.keyDown(field, { key: "Escape", shiftKey: true })
    expect(card()).not.toBeNull()
    expect(fireEvent.keyDown(field, { key: "Escape" })).toBe(true)
    expect(card()).toBeNull()
    point("billing", 40)
    expect(card()).toBeNull()
    point("billing", 41)
    expect(card()).not.toBeNull()

    field.blur()
    press("orders", "End")
    point("billing", 40)
    fireEvent.keyDown(document.body, { key: "Escape" })
    expect(card()).toBeNull()
    expect(valueText("orders")).toMatch(/^Last 90 days/)
  })

  test("moves with its bar when the window changes its size", async () => {
    const parent = vi
      .spyOn(HTMLElement.prototype, "offsetParent", "get")
      .mockImplementation(function (this: HTMLElement) {
        return this.parentElement
      })
    onTestFinished(() => parent.mockRestore())
    await open()
    point("billing", 40)
    const shown = card() as HTMLElement
    shown.parentElement!.getBoundingClientRect = () =>
      new DOMRect(0, 0, 1800, 900)
    const resize = (left: number) => {
      strip("billing").getBoundingClientRect = () =>
        new DOMRect(left, 0, 900, 28)
      fireEvent(window, new Event("resize"))
      return shown.style.left
    }
    expect(resize(0)).toBe("405px")
    expect(resize(900)).toBe("1305px")

    press("billing", "Escape")
    expect(resize(0)).toBe("1305px")
  })

  test("follows the keys or the mouse, whichever moved last", async () => {
    await open()
    point("billing", 40)
    press("orders", "End")
    expect(valueText("orders")).toMatch(/^Today/)
    expect(valueText("billing")).toMatch(/^Last 90 days/)
    press("orders", "ArrowLeft")
    expect(card()!.textContent).toContain("Sun, Dec 27")

    point("billing", 40)
    expect(valueText("orders")).toMatch(/^Sun, Dec 27/)
    point("billing", 41)
    expect(valueText("billing")).toMatch(/^Tue, Nov 10/)
    press("orders", "ArrowLeft")
    expect(valueText("orders")).toMatch(/^Sat, Dec 26/)

    point("orders", 50)
    press("orders", "ArrowLeft")
    press("orders", "ArrowLeft")
    expect(valueText("orders")).toMatch(/^Tue, Nov 17/)
    point("orders", 60)
    press("orders", "Escape")
    expect(card()).toBeNull()
  })

  test("keeps the order until it closes", async () => {
    const { answers } = await open()
    point("billing", 10)
    answers.history = () =>
      Response.json(withOrders({ days: unhealthyOn({ 1: wholeDay }) }))
    await advance(60_000)
    expect(uptime("orders")).toBe("98.88%")
    expect(rowNames()).toEqual(["billing", "orders", "search"])

    fireEvent.pointerLeave(strip("billing"))
    expect(rowNames()).toEqual(["orders", "billing", "search"])
  })
})

describe("the history is asked for", () => {
  test("on opening, on a change of health, and once a minute", async () => {
    const { answers, asked } = await open()
    expect(asked.history).toBe(1)
    await advance(59_999)
    expect(asked.history).toBe(1)
    await advance(1)
    expect(asked.history).toBe(2)

    answers.targets = () =>
      Response.json(
        answerWith({
          targets: [orders, { ...billing, health: "unhealthy" }, search],
        })
      )
    await advance(2000)
    expect(asked.history).toBe(3)
    expect(mainText()).not.toContain("Until")
    await advance(58_000)
    expect(asked.history).toBe(3)
    await advance(2000)
    expect(asked.history).toBe(4)
  })

  test("not by the list and not in a hidden tab", async () => {
    const { asked } = await open()
    await hideTab()
    await advance(180_000)
    expect(asked.history).toBe(1)
    await showTab()
    await advance(0)
    expect(asked.history).toBe(2)

    click("List")
    await advance(180_000)
    expect(asked.history).toBe(2)
  })

  test("once when the targets arrive again after a failure", async () => {
    const { answers, asked } = await open()
    const failure = () => new Response(null, { status: 500 })
    const targets = answers.targets
    const history = answers.history
    await advance(50_000)
    answers.targets = failure
    answers.history = failure
    await advance(12_000)
    expect(asked.history).toBe(2)
    expect(mainText()).toContain("Until")

    answers.targets = targets
    answers.history = history
    await advance(2000)
    expect(asked.history).toBe(3)
    expect(mainText()).not.toContain("Until")
    await advance(10_000)
    expect(asked.history).toBe(3)

    answers.targets = failure
    await advance(2000)
    await hideTab()
    answers.targets = targets
    await showTab()
    await advance(10_000)
    expect(asked.history).toBe(4)
  })

  test("when the first targets arrive after a failure", async () => {
    const { answers, asked } = await open(historyWith(), "/gate")
    const { targets, history } = answers
    answers.targets = () => new Response(null, { status: 500 })
    answers.history = answers.targets
    await openPage("Checker")
    click("History")
    await advance(4000)
    expect(mainText()).toContain("No results to show")
    expect(asked.history).toBe(1)

    answers.targets = targets
    answers.history = history
    await advance(2000)
    expect(asked.history).toBe(2)
    expect(rowNames()).toHaveLength(3)
  })

  test("and an older answer never replaces a newer one", async () => {
    const { answers } = await open()
    answers.history = async () => {
      await new Promise((resolve) => setTimeout(resolve, 4000))
      return Response.json(withOrders({ days: [] }))
    }
    await advance(60_000)
    answers.history = () =>
      Response.json(withOrders({ days: unhealthyOn({ 1: wholeDay }) }))
    answers.targets = () =>
      Response.json(answerWith({ targets: [orders, billing] }))
    await advance(2000)
    expect(uptime("orders")).toBe("98.88%")
    await advance(4000)
    expect(uptime("orders")).toBe("98.88%")
  })
})

describe("history that isn't there", () => {
  test("or not yet has its own words for each case", async () => {
    const { answers } = await open({
      now: "2026-12-28T14:02:09Z",
      available: false,
    })
    expect(screen.getByRole("status").textContent).toContain(
      "The history isn't available"
    )
    expect(mainText()).not.toContain("No data")
    click("List")
    expect(readPage().rows).toHaveLength(3)

    answers.history = () => new Response(null, { status: 500 })
    click("History")
    await advance(0)
    expect(screen.getByRole("status").textContent).toContain(
      "Can't read the history"
    )

    answers.history = () => Response.json(historyWith({ targets: [] }))
    await advance(60_000)
    expect(rowNames()).toEqual([])
    expect(screen.getAllByText("History not loaded yet")).toHaveLength(3)
  })

  test("is loading until the first answer, for five seconds at most", async () => {
    const { answers } = await open(historyWith(), "/checker")
    answers.history = () => new Promise(() => {})
    click("History")
    await advance(4999)
    expect(screen.getByRole("status").textContent).toBe("Loading the history")
    await advance(1)
    expect(screen.getByRole("status").textContent).toContain(
      "Can't read the history"
    )
  })

  test("is unreachable like the list when nothing answers", async () => {
    await openDashboardAt(address, {
      checker: () => new Response(null, { status: 500 }),
    })
    expect(screen.getByRole("alert").textContent).toBe(
      "Can't reach the checker"
    )
    expect(mainText()).toContain("No results to show")
  })
})

describe("old history", () => {
  const ongoing = withOrders({
    days: unhealthyOn({ 0: 15 * minute }),
    outages: [{ from: "2026-12-28T13:47:08Z", result: "UNREACHABLE" }],
  })

  test("is marked in UTC and in words about the past", async () => {
    const { answers } = await open(ongoing)
    press("orders", "End")
    expect(card()!.textContent).toBe(
      "Today98.21% uptimesince 13:47UNREACHABLE15m"
    )

    answers.targets = () => new Response(null, { status: 500 })
    await advance(2000)
    expect(screen.getByRole("alert").textContent).toBe(
      "Can't reach the checker Last results from Dec 28, 14:02:07 UTC"
    )
    expect(card()!.textContent).toBe(
      "Mon, Dec 2898.21% uptimefrom 13:47UNREACHABLEat least 15m"
    )
    expect(mainText()).toContain("Until Dec 28, 14:02:09 UTC")
    expect(mainText()).toContain("Latest result at 14:02:07 UTC")
    expect(mainText()).not.toContain("Today")
    expect(valueText("billing")).toMatch(/until Dec 28, 14:02:09 UTC$/)
  })

  test("is marked when only the history can't be read", async () => {
    const { answers } = await open(ongoing)
    answers.history = () => new Response(null, { status: 500 })
    await advance(60_000)
    expect(screen.getByRole("alert").textContent).toBe(
      "Can't read the historyLast history from Dec 28, 14:02:09 UTC"
    )
    expect(mainText()).toContain("Until Dec 28, 14:02:09 UTC")
    expect(mainText()).toContain("1 of 3 targets unhealthy")
    expect(rowNames()).toHaveLength(3)
  })

  test("is marked after a hidden tab until its own answer arrives", async () => {
    const { answers } = await open(ongoing)
    answers.history = async () => {
      await new Promise((resolve) => setTimeout(resolve, 3000))
      return Response.json(ongoing)
    }
    await hideTab()
    await advance(3_600_000)
    await showTab()
    await advance(2999)
    expect(mainText()).toContain("Until Dec 28, 14:02:09 UTC")
    await advance(1)
    expect(mainText()).not.toContain("Until")
  })
})

test("the filter and the search are those of the list", async () => {
  await open(historyWith(), "/checker")
  fireEvent.change(screen.getByRole("searchbox"), { target: { value: "R" } })
  click("History")
  await advance(0)
  expect(rowNames()).toEqual(["orders", "search"])

  fireEvent.click(filterButtons()[3])
  expect(mainText()).toContain('No healthy targets match "R"')

  screen.getByRole("button", { name: "Show all targets" }).focus()
  click("Show all targets")
  expect(rowNames()).toEqual(["billing", "orders", "search"])
  expect(document.activeElement).toBe(strip("billing"))
})

test("a day that began just now has no data", async () => {
  await open({
    ...withOrders({ days: goodDays().slice(0, -1) }),
    now: "2026-12-28T00:00:00Z",
    running: [{ from: "2026-09-30T00:00:00Z", to: "2026-12-28T00:00:00Z" }],
  })
  press("orders", "End")
  expect(valueText("orders")).toBe("Today, No data")
})
