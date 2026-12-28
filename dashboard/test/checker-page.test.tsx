import { cleanup, fireEvent, screen, within } from "@testing-library/react"
import { describe, expect, onTestFinished, test, vi } from "vitest"
import { openDashboard } from "./dashboard"

type Row = {
  name: string
  health: string
  result: string
  status?: number
  duration_ms?: number
  failed_in_a_row: number
  probed_at?: string
}

const statuses: Record<string, number> = { OK: 200, FAIL: 503 }

function target(name: string, health: string, result: string): Row {
  if (result === "PENDING") {
    return { name, health, result, failed_in_a_row: 0 }
  }
  return {
    name,
    health,
    result,
    status: statuses[result],
    duration_ms: 4,
    failed_in_a_row: result === "OK" ? 0 : health === "unhealthy" ? 2 : 1,
    probed_at: "2026-12-28T14:02:08Z",
  }
}

function answer(targets: Row[], failure_threshold = 2) {
  return Response.json({
    now: "2026-12-28T14:02:09.123456Z",
    stale: false,
    failure_threshold,
    targets,
  })
}

function open(targets: Row[], failure_threshold = 2) {
  return openDashboard(() => answer(targets, failure_threshold))
}

function readable(element: Element) {
  const copy = element.cloneNode(true) as Element
  copy
    .querySelectorAll("[aria-hidden='true'], [hidden]")
    .forEach((part) => part.remove())
  return copy
}

function read(row: Element) {
  const [health, name, result, duration] = Array.from(
    readable(row).children,
    (part) => part.textContent
  )
  return { health, name, result, duration }
}

function rows() {
  return screen.queryAllByRole("listitem").map(read)
}

function groups() {
  const titles = screen
    .queryAllByRole("heading", { level: 2 })
    .map((heading) => heading.textContent ?? "")
  expect(screen.queryAllByRole("list")).toHaveLength(titles.length)
  return titles.map((title) => [
    title,
    within(screen.getByRole("list", { name: title }))
      .getAllByRole("listitem")
      .map((row) => read(row).name),
  ])
}

function shapeOf(name: string) {
  const row = screen
    .getAllByRole("listitem")
    .find((item) => read(item).name === name)
  const shape = row?.querySelector("svg")?.cloneNode(true) as Element
  shape
    .querySelectorAll("[class]")
    .forEach((part) => part.removeAttribute("class"))
  return shape.innerHTML
}

const failures = ["FAIL", "TIMEOUT", "UNREACHABLE", "INVALID", "ERROR"]

describe("a target's row", () => {
  const everything = [
    ...["OK", ...failures].map((result) => ({
      health: "healthy",
      result,
      group: "Healthy",
      header: "1 target healthy",
    })),
    ...failures.map((result) => ({
      health: "unhealthy",
      result,
      group: "Needs attention",
      header: "1 of 1 target unhealthy",
    })),
    ...failures.map((result) => ({
      health: "unknown",
      result,
      group: "Needs attention",
      header: "1 of 1 target unknown",
    })),
    {
      health: "unknown",
      result: "PENDING",
      group: "Not probed yet",
      header: "No results yet, 1 target waiting",
    },
  ]

  test.each(everything)(
    "is right for a target that is $health after $result",
    async ({ health, result, group, header }) => {
      await open([target("orders", health, result)])

      const status = statuses[result]
      expect(rows()).toEqual([
        {
          health,
          name: "orders",
          result: status ? `${result} ${status}` : result,
          duration: result === "PENDING" ? "-" : "4ms",
        },
      ])
      expect(groups()).toEqual([[group, ["orders"]]])
      screen.getByText(header)
    }
  )

  test("shows the status code that came, whether it was expected or not", async () => {
    await open([
      { ...target("login", "healthy", "OK"), status: 401 },
      { ...target("maintenance", "unhealthy", "FAIL"), status: 200 },
    ])

    expect(rows().map(({ name, result }) => [name, result])).toEqual([
      ["maintenance", "FAIL 200"],
      ["login", "OK 401"],
    ])
  })

  test.each([
    [1, "1ms"],
    [999, "999ms"],
    [1000, "1.0s"],
    [1001, "1.0s"],
    [1999, "2.0s"],
    [9949, "9.9s"],
    [9951, "10.0s"],
    [10_000, "10.0s"],
    [120_000, "120.0s"],
  ])("shows a duration of %i ms as %s", async (duration_ms, text) => {
    await open([{ ...target("orders", "healthy", "OK"), duration_ms }])

    expect(rows()[0].duration).toBe(text)
  })

  test("has a different shape for each health, whatever the result is", async () => {
    await open([
      target("a", "unhealthy", "FAIL"),
      target("b", "unhealthy", "TIMEOUT"),
      target("c", "unknown", "FAIL"),
      target("d", "unknown", "PENDING"),
      target("e", "healthy", "FAIL"),
      target("f", "healthy", "OK"),
    ])

    const [a, b, c, d, e, f] = ["a", "b", "c", "d", "e", "f"].map(shapeOf)
    expect([b, d, f]).toEqual([a, c, e])
    expect(new Set([a, c, e]).size).toBe(3)
    expect(a).not.toBe("")
    expect(c).not.toBe("")
    expect(e).not.toBe("")
  })
})

describe("the checker's health", () => {
  test("is kept when many target probes failed but the threshold is higher", async () => {
    await open(
      [
        { ...target("orders", "healthy", "FAIL"), failed_in_a_row: 4 },
        target("search", "healthy", "OK"),
      ],
      5
    )

    screen.getByText("All 2 targets healthy")
    expect(groups()).toEqual([["Healthy", ["orders", "search"]]])
    expect(rows().map(({ health }) => health)).toEqual(["healthy", "healthy"])
  })

  test("is kept when one failed target probe is enough", async () => {
    await open(
      [
        { ...target("orders", "unhealthy", "FAIL"), failed_in_a_row: 1 },
        target("search", "healthy", "OK"),
      ],
      1
    )

    screen.getByText("1 of 2 targets unhealthy")
    expect(groups()).toEqual([
      ["Needs attention", ["orders"]],
      ["Healthy", ["search"]],
    ])
    expect(rows()[0].health).toBe("unhealthy")
  })
})

describe("the header", () => {
  const failing = target("audit", "unhealthy", "TIMEOUT")
  const doubtful = target("billing", "unknown", "UNREACHABLE")
  const waiting = target("coupons", "unknown", "PENDING")
  const shaky = target("email", "healthy", "FAIL")
  const good = target("stock", "healthy", "OK")

  const summaries: [string, Row[]][] = [
    ["No targets", []],
    ["All 2 targets healthy", [good, shaky]],
    ["1 of 5 targets unhealthy", [good, shaky, waiting, doubtful, failing]],
    ["1 of 2 targets unhealthy", [failing, waiting]],
    ["2 of 4 targets unknown", [good, shaky, waiting, doubtful]],
    ["1 of 2 targets unknown", [good, waiting]],
    ["1 of 2 targets unknown", [shaky, waiting]],
    ["2 of 2 targets unknown", [waiting, doubtful]],
    [
      "2 of 2 targets unhealthy",
      [failing, target("search", "unhealthy", "FAIL")],
    ],
    [
      "No results yet, 2 targets waiting",
      [waiting, target("search", "unknown", "PENDING")],
    ],
  ]

  test.each(summaries)("says %s", async (summary, targets) => {
    await open(targets)

    screen.getByText(summary)
    expect(rows()).toHaveLength(targets.length)
    expect(screen.queryByRole("alert")).toBeNull()
  })

  test("doesn't take an unreachable checker for one without targets", async () => {
    await openDashboard(() => new Response(null, { status: 503 }))

    expect(screen.queryByText(/\btargets?\b/i)).toBeNull()
    expect(groups()).toEqual([])
  })
})

describe("the list", () => {
  const mixed = [
    target("web", "healthy", "OK"),
    target("cart", "healthy", "OK"),
    target("tax", "healthy", "TIMEOUT"),
    target("mail", "healthy", "FAIL"),
    target("users", "unknown", "PENDING"),
    target("banner", "unknown", "PENDING"),
    target("photos", "unknown", "UNREACHABLE"),
    target("audit", "unknown", "FAIL"),
    target("stock", "unhealthy", "ERROR"),
    target("orders", "unhealthy", "UNREACHABLE"),
    target("quotes", "unhealthy", "FAIL"),
  ]
  const urgentFirst = [
    ["Needs attention", ["orders", "quotes", "stock", "audit", "photos"]],
    ["Not probed yet", ["banner", "users"]],
    ["Healthy", ["mail", "tax", "cart", "web"]],
  ]

  test.each([
    ["the checker's order", mixed],
    ["the opposite order", mixed.toReversed()],
    ["the order of the names", mixed.toSorted((a, b) => (a.name < b.name ? -1 : 1))],
  ])("has the most urgent targets first, given %s", async (_, targets) => {
    await open(targets)

    expect(groups()).toEqual(urgentFirst)
  })

  test("is empty without targets", async () => {
    await open([])

    expect(groups()).toEqual([])
    expect(rows()).toEqual([])
  })

  test("has each of 60 targets once, with its own health and result", async () => {
    const kinds = [
      ["healthy", "OK"],
      ["healthy", "FAIL"],
      ["unknown", "PENDING"],
      ["unknown", "TIMEOUT"],
      ["unhealthy", "UNREACHABLE"],
      ["unhealthy", "FAIL"],
    ]
    const targets = Array.from({ length: 60 }, (_, index) => {
      const [health, result] = kinds[index % kinds.length]
      return {
        ...target(`target-${(index * 7) % 60}`, health, result),
        ...(result !== "PENDING" && { duration_ms: index + 1 }),
      }
    })
    await open(targets)

    const byName = (a: { name: string }, b: { name: string }) =>
      a.name < b.name ? -1 : 1
    expect(rows().toSorted(byName)).toEqual(
      targets.toSorted(byName).map((sent) => ({
        health: sent.health,
        name: sent.name,
        result: sent.status ? `${sent.result} ${sent.status}` : sent.result,
        duration: sent.duration_ms ? `${sent.duration_ms}ms` : "-",
      }))
    )
    expect(groups().map(([title, names]) => [title, names?.length])).toEqual([
      ["Needs attention", 30],
      ["Not probed yet", 10],
      ["Healthy", 20],
    ])
    screen.getByText("20 of 60 targets unhealthy")
  })

  test("keeps names that are nearly the same apart and in one order", async () => {
    const names = [
      "orders",
      "Orders",
      "ORDERS",
      "órders",
      "orders-2",
      "orders-10",
      "orders 2",
      "orders_2",
    ]
    const targets = names.map((name) => target(name, "healthy", "OK"))
    await open(targets)
    const first = rows().map(({ name }) => name)
    expect(first.toSorted()).toEqual(names.toSorted())

    cleanup()
    await open(targets.toReversed())
    expect(rows().map(({ name }) => name)).toEqual(first)
  })

  test("doesn't lose a target whose name looks empty", async () => {
    const names = ["", " ", "\u200b"]
    await open([
      ...names.map((name) => target(name, "unhealthy", "FAIL")),
      target("orders", "healthy", "OK"),
    ])

    screen.getByText("3 of 4 targets unhealthy")
    const unhealthy = rows().filter(({ health }) => health === "unhealthy")
    expect(unhealthy.map(({ name }) => name).toSorted()).toEqual(names)
    expect(unhealthy.map(({ result }) => result)).toEqual([
      "FAIL 503",
      "FAIL 503",
      "FAIL 503",
    ])
  })

  test("has long names in full, as text and as a tooltip", async () => {
    const name = `<b>payments</b> & "${"internal-worker-".repeat(20)}"`
    await open([target(name, "healthy", "OK")])

    expect(rows()[0].name).toBe(name)
    expect(screen.getByTitle(name).textContent).toBe(name)
  })
})

describe("the order by name", () => {
  function healthy(names: string[]) {
    return names.map((name) => target(name, "healthy", "OK"))
  }

  function names() {
    return rows().map(({ name }) => name)
  }

  function useBrowserIn(language: string) {
    const { Collator } = Intl
    const collator = (locales: Intl.LocalesArgument, options?: object) =>
      new Collator(locales ?? language, options)
    vi.stubGlobal(
      "Intl",
      Object.create(Intl, {
        Collator: {
          value: new Proxy(Collator, {
            construct: (_, [locales, options]) => collator(locales, options),
            apply: (_, __, [locales, options]) => collator(locales, options),
          }),
        },
      })
    )
    const spies = [
      vi
        .spyOn(String.prototype, "localeCompare")
        .mockImplementation(function (this: string, other, locales, options) {
          return collator(locales, options).compare(String(this), other)
        }),
      vi.spyOn(navigator, "language", "get").mockReturnValue(language),
      vi.spyOn(navigator, "languages", "get").mockReturnValue([language]),
    ]
    vi.resetModules()
    onTestFinished(() => {
      spies.forEach((spy) => spy.mockRestore())
      vi.resetModules()
    })
  }

  test("counts numbers in a name as numbers", async () => {
    const inOrder = [
      "api",
      "api-1",
      "api-2",
      "api-10",
      "api-100",
      "node2-eu10",
      "node10-eu2",
      "node10-eu10",
      "v1.9",
      "v1.10",
    ]
    await open(healthy(inOrder.toSorted()))
    expect(names()).toEqual(inOrder)

    cleanup()
    await open(healthy(inOrder.toReversed()))
    expect(names()).toEqual(inOrder)
  })

  test.each(["sv", "da", "cs"])(
    "follows English rules in a browser set to %s",
    async (language) => {
      const inOrder = [
        "aa",
        "ähre",
        "b",
        "chat",
        "cz",
        "orders",
        "Orders",
        "zebra",
      ]
      useBrowserIn(language)
      expect(
        inOrder.toSorted((a, b) => a.localeCompare(b))
      ).not.toEqual(inOrder)
      expect(inOrder.toSorted(new Intl.Collator().compare)).not.toEqual(inOrder)

      const page = await import("./dashboard")
      await page.openDashboard(() =>
        answer(healthy(inOrder.toReversed()))
      )

      expect(names()).toEqual(inOrder)
    }
  )

  test("comes after the urgency", async () => {
    await open([
      target("api-1", "healthy", "OK"),
      target("api-2", "healthy", "FAIL"),
      target("api-3", "unknown", "PENDING"),
      target("api-4", "unknown", "FAIL"),
      target("api-20", "unhealthy", "FAIL"),
      target("api-5", "unhealthy", "TIMEOUT"),
    ])

    expect(groups()).toEqual([
      ["Needs attention", ["api-5", "api-20", "api-4"]],
      ["Not probed yet", ["api-3"]],
      ["Healthy", ["api-2", "api-1"]],
    ])
  })

  test.each([
    [["api-2", "api-02", "api-002"]],
    [["api-002", "api-02", "api-2"]],
    [["api-02", "api-002", "api-2"]],
    [["caf\u00e9", "cafe\u0301"]],
    [["cafe\u0301", "caf\u00e9"]],
  ])("keeps the checker's order for the equal names %j", async (equal) => {
    const targets = equal.flatMap((name, index) => [
      target(`zebra-${index}`, "healthy", "OK"),
      { ...target(name, "healthy", "OK"), duration_ms: 10 + index },
      target(`aa-${index}`, "healthy", "OK"),
    ])
    await open(targets)

    expect(rows().map(({ name, duration }) => [name, duration])).toEqual([
      ...equal.map((_, index) => [`aa-${index}`, "4ms"]),
      ...equal.map((name, index) => [name, `${10 + index}ms`]),
      ...equal.map((_, index) => [`zebra-${index}`, "4ms"]),
    ])
    screen.getByText(`All ${equal.length * 3} targets healthy`)
  })
})

describe("the navigation", () => {
  function pages() {
    return within(screen.getByRole("navigation", { name: "Pages" }))
  }

  test("has Checker as the current page", async () => {
    await open([target("orders", "healthy", "OK")])

    expect(
      pages()
        .getAllByRole("link")
        .map((link) => [link.textContent, link.getAttribute("aria-current")])
    ).toEqual([["Checker", "page"]])
    screen.getByRole("heading", { level: 1, name: "Checker" })
  })

  test.each(["Gate", "Tailer"])(
    "has %s, says it comes soon and can't open it",
    async (name) => {
      const checker = vi.fn(() =>
        answer([target("orders", "healthy", "OK")])
      )
      await openDashboard(checker)
      const item = pages().getByRole<HTMLButtonElement>("button", {
        name: new RegExp(`^${name}`),
      })
      const page = document.body.innerHTML
      const address = window.location.href
      const steps = window.history.length

      expect(readable(item).textContent).toMatch(/Soon$/)
      expect(item.matches(":disabled")).toBe(true)
      item.focus()
      expect(document.activeElement).toBe(document.body)
      item.click()
      fireEvent.click(within(item).getByText(name))

      expect(document.body.innerHTML).toBe(page)
      expect(window.location.href).toBe(address)
      expect(window.history).toHaveLength(steps)
      expect(checker).toHaveBeenCalledOnce()
    }
  )

  test("stays the same when the checker can't be reached", async () => {
    await openDashboard(() => new Response(null, { status: 503 }))

    expect(pages().getAllByRole("link")).toHaveLength(1)
    expect(
      pages()
        .getAllByRole("button")
        .map((item) => item.matches(":disabled"))
    ).toEqual([true, true])
  })
})
