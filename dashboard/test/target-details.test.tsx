import { fireEvent, screen, within } from "@testing-library/react"
import { beforeEach, describe, expect, onTestFinished, test, vi } from "vitest"
import { advance, hideTab, openDashboard, showTab } from "./dashboard"
import {
  billing,
  expectCurrent,
  expectOld,
  orders,
  readPage,
  readPanel,
  readable,
  reply,
  rowButtons,
  search,
  setTimeZone,
  type Row,
} from "./reading"

const failure = () => new Response("broke", { status: 500 })

beforeEach(() => setTimeZone("UTC"))

async function openWith(checker: () => Response) {
  let answer = checker
  await openDashboard(() => answer())
  return async (following: () => Response) => {
    answer = following
    await advance(2000)
  }
}

function only(changes: Partial<Row>, answer = {}) {
  return () => reply({ targets: [{ ...orders, ...changes }], ...answer })
}

function panel() {
  return screen.getByRole("region", { name: "Selected target" })
}

function details() {
  readPage()
  return readPanel()!.details
}

function part(label: string) {
  return within(panel()).getByText(label, { selector: "dt" })
    .nextElementSibling!
}

function bars() {
  const [, group] = part("Failed in a row").children
  expect(group.getAttribute("aria-hidden")).toBe("true")
  return Array.from(group.children)
}

function looks(elements: Element[]) {
  return elements.map((element) => element.getAttribute("class"))
}

describe("the details", () => {
  test.each([
    ["healthy", "OK", 200, ["healthy", "OK"], "200"],
    ["healthy", "FAIL", 503, ["healthy", "FAIL"], "503"],
    ["healthy", "TIMEOUT", undefined, ["healthy", "TIMEOUT"], "none"],
    ["unhealthy", "FAIL", 401, ["unhealthy", "FAIL"], "401"],
    ["unhealthy", "FAIL", 200, ["unhealthy", "FAIL"], "200"],
    ["unhealthy", "UNREACHABLE", undefined, ["unhealthy", "UNREACHABLE"], "none"],
    ["unhealthy", "INVALID", undefined, ["unhealthy", "INVALID"], "none"],
    ["unknown", "ERROR", undefined, ["unknown", "ERROR"], "none"],
    ["unknown", "FAIL", 500, ["unknown", "FAIL"], "500"],
  ])(
    "of a target that is %s after %s with status %s",
    async (health, result, status, expected, received) => {
      const next = await openWith(only({ health, result, status }))
      expect(readPanel()).toEqual({
        name: "orders",
        details: {
          Status: expected,
          "Failed in a row": ["3"],
          Received: [received],
          Duration: ["12ms"],
          Age: ["2s ago"],
        },
      })

      await next(only({ health, result, status }, { stale: true }))
      expect(readPanel()).toEqual({
        name: "orders",
        details: {
          Status: [`was ${health}`, result],
          "Failed in a row": ["3"],
          Received: [received],
          Duration: ["12ms"],
          "Probed at": ["14:02:07"],
        },
      })
    }
  )

  test("of a target that was never probed have no numbers but the count", async () => {
    const next = await openWith(() => reply({ targets: [search] }))
    const never = {
      Status: ["unknown", "PENDING"],
      "Failed in a row": ["0 of 2"],
      Received: ["none"],
      Duration: ["-"],
      Age: ["-"],
    }
    expect(details()).toEqual(never)
    await next(() => reply({ targets: [search], stale: true }))
    expect(details()).toEqual(never)

    await next(failure)
    const { Age, ...rest } = never
    expect(details()).toEqual({
      ...rest,
      Status: ["was unknown", "PENDING"],
      "Probed at": Age,
    })
  })

  test("have nothing left of the target selected before", async () => {
    await openDashboard(() => reply())
    const shown = ["orders", "search", "billing", "search", "orders"].map(
      (name) => {
        fireEvent.click(screen.getByTitle(name))
        expect(readPage().selected).toBe(name)
        return readPanel()!.details
      }
    )
    expect(shown.map(({ Duration }) => Duration)).toEqual([
      ["12ms"],
      ["-"],
      ["3ms"],
      ["-"],
      ["12ms"],
    ])
    expect(shown.map(({ Received }) => Received)).toEqual([
      ["500"],
      ["none"],
      ["200"],
      ["none"],
      ["500"],
    ])
    expect(shown.map((one) => one["Failed in a row"])).toEqual([
      ["3"],
      ["0 of 2"],
      ["0 of 2"],
      ["0 of 2"],
      ["3"],
    ])
  })

  test("change with every answer", async () => {
    const next = await openWith(only({}))
    for (let count = 1; count <= 5; count++) {
      await next(
        only(
          {
            health: count < 3 ? "healthy" : "unhealthy",
            status: 500 + count,
            duration_ms: count,
            failed_in_a_row: count,
          },
          { failure_threshold: 3 }
        )
      )
      expect(details()).toMatchObject({
        Status: [count < 3 ? "healthy" : "unhealthy", "FAIL"],
        "Failed in a row": [count < 3 ? `${count} of 3` : `${count}`],
        Received: [`${500 + count}`],
        Duration: [`${count}ms`],
      })
    }
  })

  test.each([
    [0, "0ms"],
    [999, "999ms"],
    [1000, "1.0s"],
    [120_000, "120.0s"],
    [86_400_000, "86400.0s"],
  ])("show a duration of %i ms as %s", async (duration_ms, text) => {
    await openDashboard(only({ duration_ms }))
    expect(details().Duration).toEqual([text])
  })

  test("have the whole name as text", async () => {
    const name = `<img src=x onerror=alert(1)> ${"payments-".repeat(50)}`
    await openDashboard(only({ name }))
    expect(readPage().selected).toBe(name)
    expect(panel().querySelector("img")).toBeNull()
  })

  test("have no age below zero when the probe is ahead of the clock", async () => {
    const next = await openWith(only({ probed_at: "2026-12-28T14:02:10.5Z" }))
    expect(details().Age).toEqual(["0s ago"])
    await advance(1000)
    expect(details().Age).toEqual(["0s ago"])
    await next(only({ probed_at: "2026-12-28T14:02:10.5Z" }, { stale: true }))
    expect(details()["Probed at"]).toEqual(["14:02:10"])
  })

  test("give the time in the browser's time zone", async () => {
    setTimeZone("Asia/Tokyo")
    const next = await openWith(only({}))
    await next(failure)
    expect(details()["Probed at"]).toEqual(["23:02:07"])
  })
})

describe("the age in the details", () => {
  test("grows with the one in the row between two answers", async () => {
    let asked = false
    await openDashboard(() => {
      if (asked) {
        return new Promise<Response>(() => {})
      }
      asked = true
      return reply()
    })
    for (let tick = 0; tick < 27; tick++) {
      expect(expectCurrent().selected).toBe("orders")
      expect(details().Age).toEqual([`${2 + Math.floor(tick / 4)}s ago`])
      await advance(250)
    }
    await advance(249)
    expectCurrent()
    await advance(1)
    expectOld()
    expect(details()["Probed at"]).toEqual(["14:02:07"])
  })

  test("is of the selected target, not of the latest result", async () => {
    await openDashboard(() => reply())
    fireEvent.click(screen.getByTitle("billing"))
    expect(readPage().latest).toBe("Latest result 2s ago")
    expect(details().Age).toEqual(["4s ago"])
  })
})

describe("'Failed in a row'", () => {
  test.each([
    [0, 1, "0 of 1"],
    [1, 1, "1"],
    [2, 1, "2"],
    [0, 2, "0 of 2"],
    [1, 2, "1 of 2"],
    [2, 2, "2"],
    [3, 2, "3"],
    [30, 2, "30"],
    [7, 8, "7 of 8"],
    [8, 8, "8"],
    [8, 9, "8 of 9"],
    [9, 9, "9"],
    [10, 9, "10"],
    [999_999, 1_000_000, "999999 of 1000000"],
    [1_000_000, 1_000_000, "1000000"],
    [123_456_789, 2, "123456789"],
  ])(
    "is for %i failed with a threshold of %i '%s'",
    async (failed_in_a_row, failure_threshold, text) => {
      const next = await openWith(only({ failed_in_a_row }, { failure_threshold }))
      expect(details()["Failed in a row"]).toEqual([text])
      await next(only({ failed_in_a_row }, { failure_threshold, stale: true }))
      expect(details()["Failed in a row"]).toEqual([text])
    }
  )

  test("follows a threshold that changes", async () => {
    const next = await openWith(
      only({ failed_in_a_row: 3 }, { failure_threshold: 3 })
    )
    expect(details()["Failed in a row"]).toEqual(["3"])
    await next(only({ failed_in_a_row: 3 }, { failure_threshold: 4 }))
    expect(details()["Failed in a row"]).toEqual(["3 of 4"])
  })

  test.each([1, 2, 3, 8])(
    "has a bar for each target probe up to a threshold of %i",
    async (failure_threshold) => {
      const failed = (failed_in_a_row: number) =>
        only({ failed_in_a_row }, { failure_threshold })
      const next = await openWith(failed(0))
      const [empty] = looks(bars())
      await next(failed(failure_threshold))
      const [full] = looks(bars())
      expect(full).not.toBe(empty)

      for (const count of [0, 1, failure_threshold - 1, failure_threshold, 500]) {
        await next(failed(count))
        expect(looks(bars())).toEqual(
          Array.from({ length: failure_threshold }, (_, index) =>
            index < count ? full : empty
          )
        )
      }
    }
  )

  test.each([9, 100, 1_000_000])(
    "has one bar that fills up to a threshold of %i",
    async (failure_threshold) => {
      const next = await openWith(only({}, { failure_threshold }))
      const filled = async (failed_in_a_row: number) => {
        await next(only({ failed_in_a_row }, { failure_threshold }))
        const [bar, ...others] = bars()
        expect(others).toEqual([])
        return (bar.firstElementChild as HTMLElement).style.width
      }
      const share = async (failed_in_a_row: number) => {
        const width = await filled(failed_in_a_row)
        return width === "100%" ? "full" : Number(/([\d.]+)%/.exec(width)?.[1])
      }
      expect(await filled(0)).toBe("0px")
      expect(await share(1)).toBeCloseTo(100 / failure_threshold, 2)
      expect(await share(Math.floor(failure_threshold / 3))).toBeCloseTo(33, 0)
      expect(await share(failure_threshold - 1)).toBeLessThan(100)
      expect(await share(failure_threshold)).toBe("full")
      expect(await share(failure_threshold * 50)).toBe("full")
    }
  )

  test("is never called a retry", async () => {
    const next = await openWith(() => reply())
    const answers = [
      () => reply(),
      () => reply({ stale: true }),
      failure,
      () => reply({ targets: [search] }),
      () => reply({ targets: [search], stale: true }),
    ]
    for (const answer of answers) {
      await next(answer)
      for (const button of rowButtons()) {
        fireEvent.click(button)
        expect(document.documentElement.outerHTML).not.toMatch(/\bretr(y|ies)/i)
      }
    }
  })
})

describe("old details", () => {
  const ways: Record<string, (next: Next) => Promise<void>> = {
    stale: (next) => next(only({}, { stale: true })),
    unreachable: (next) => next(failure),
    hidden: () => hideTab(),
  }

  type Next = Awaited<ReturnType<typeof openWith>>

  function marks() {
    const [health, result] = part("Status").children
    const [count] = part("Failed in a row").children
    return [health, health.querySelector("svg")!.firstElementChild!, result, count, ...bars()]
  }

  test.each(Object.entries(ways))(
    "have no mark that looks current when %s",
    async (_, makeOld) => {
      const next = await openWith(only({}))
      const current = looks(marks())
      await makeOld(next)
      expectOld()
      const old = looks(marks())
      expect(old).toHaveLength(current.length)
      expect(old.filter((look, index) => look === current[index])).toEqual([])

      await showTab()
      await next(only({}))
      expectCurrent()
      expect(looks(marks())).toEqual(current)
    }
  )

  test("look the same however they got old", async () => {
    const next = await openWith(only({}))
    await next(only({}, { stale: true }))
    const old = panel().outerHTML
    await next(failure)
    expect(panel().outerHTML).toBe(old)
    await hideTab()
    expect(panel().outerHTML).toBe(old)
  })

  test.each([orders, billing, search, { ...billing, result: "FAIL" }])(
    "have the same shape and result as the row of $name",
    async (target) => {
      const next = await openWith(() => reply({ targets: [target] }))
      for (const answer of [
        () => reply({ targets: [target] }),
        () => reply({ targets: [target], stale: true }),
        failure,
      ]) {
        await next(answer)
        const row = screen.getByRole("listitem")
        expect(part("Status").querySelector("svg")!.outerHTML).toBe(
          row.querySelector("svg")!.outerHTML
        )
        expect(part("Status").lastElementChild!.className).toBe(
          within(row).getByText(new RegExp(`^${target.result}`)).className
        )
      }
    }
  )

  test("have a shape of their own for each health, without colors", async () => {
    const next = await openWith(() => reply())
    for (const answer of [() => reply(), () => reply({ stale: true })]) {
      await next(answer)
      const shapes = rowButtons().map((button) => {
        fireEvent.click(button)
        const shape = part("Status").querySelector("svg")!.cloneNode(true)
        const elements = (shape as Element).querySelectorAll("*")
        elements.forEach((element) => element.removeAttribute("class"))
        return (shape as Element).innerHTML
      })
      expect(new Set(shapes).size).toBe(3)
    }
  })
})

test("each health, and good, failed and missing results, look different", async () => {
  const next = await openWith(() => reply())
  const look = async (health: string, result: string) => {
    const target = result === "PENDING" ? search : { ...orders, health, result }
    await next(() => reply({ targets: [target] }))
    return looks(Array.from(part("Status").children))
  }
  const [unhealthy, failed] = await look("unhealthy", "FAIL")
  const [healthy, good] = await look("healthy", "OK")
  const [unknown, missing] = await look("unknown", "PENDING")
  expect(new Set([unhealthy, healthy, unknown]).size).toBe(3)
  expect(new Set([failed, good, missing]).size).toBe(3)
  expect(await look("healthy", "TIMEOUT")).toEqual([healthy, failed])
})

describe("'Show in Tailer'", () => {
  function button() {
    return within(panel()).getByRole<HTMLButtonElement>("button", {
      name: /^Show in Tailer/,
    })
  }

  const states: Record<string, () => Response> = {
    current: () => reply(),
    stale: () => reply({ stale: true }),
    unreachable: failure,
    "no results yet": () => reply({ targets: [search] }),
    "no results arriving": () => reply({ targets: [search], stale: true }),
  }

  test.each(Object.entries(states))(
    "can't be used without a tailer and says so when the page is %s",
    async (_, answer) => {
      const checker = vi.fn(answer)
      const next = await openWith(() => reply({ targets: [search] }))
      await next(checker)
      expect(button().matches(":disabled")).toBe(true)
      expect(readable(button()).textContent).toMatch(/^Show in Tailer\s*Not set up$/)

      const page = document.body.innerHTML
      const address = window.location.href
      const steps = window.history.length
      button().focus()
      expect(document.activeElement).toBe(document.body)
      button().click()
      for (const element of [button(), ...button().children]) {
        fireEvent.click(element)
        fireEvent.keyDown(element, { key: "Enter" })
        fireEvent.keyUp(element, { key: " " })
      }
      expect(document.body.innerHTML).toBe(page)
      expect(window.location.href).toBe(address)
      expect(window.history).toHaveLength(steps)
      expect(checker).toHaveBeenCalledOnce()
    }
  )

  test("is the only control in the panel", async () => {
    await openDashboard(() => reply())
    const controls = panel().querySelectorAll(
      "a, button, input, select, textarea, summary, [tabindex], [contenteditable]"
    )
    expect(Array.from(controls)).toEqual([button()])
  })
})

describe("a screen reader", () => {
  test("gets each row's name, health and result, and which one is current", async () => {
    const next = await openWith(() => reply())
    const names = [
      "orders unhealthy FAIL 500",
      "search unknown PENDING",
      "billing healthy OK 200",
    ]
    const find = (name: string) => screen.getByRole("button", { name })
    expect(names.map(find)).toEqual(rowButtons())
    fireEvent.click(find(names[2]))
    expect(
      screen.getByRole("button", { current: true }).textContent
    ).toBe("billing")

    await next(failure)
    const old = [
      "orders was unhealthy FAIL 500",
      "search was unknown PENDING",
      "billing was healthy OK 200",
    ]
    expect(old.map(find)).toEqual(rowButtons())
  })

  test("gets duration and age only as a description", async () => {
    await openDashboard(() => reply())
    expect(
      ["12ms 2s ago", "- -", "3ms 4s ago"].map((description) =>
        screen.getByRole("button", { description })
      )
    ).toEqual(rowButtons())
  })

  test("hears nothing new as ages grow, and no element is replaced", async () => {
    let asked = false
    await openDashboard(() => {
      if (asked) {
        return new Promise<Response>(() => {})
      }
      asked = true
      return reply()
    })
    const changed: MutationRecord[] = []
    const observer = new MutationObserver((records) => {
      changed.push(...records)
    })
    observer.observe(document.body, {
      attributes: true,
      characterData: true,
      childList: true,
      subtree: true,
    })
    onTestFinished(() => observer.disconnect())
    await advance(3000)
    expect(details().Age).toEqual(["5s ago"])
    expect(changed.length).toBeGreaterThan(0)
    expect(changed.map(({ type }) => type)).toEqual(
      changed.map(() => "characterData")
    )
    expect(
      changed
        .map(({ target }) => target.textContent)
        .filter((text) => !/^\d+s ago$/.test(text ?? ""))
    ).toEqual([])
    const live = "[aria-live], [role=alert], [role=status], [role=timer], output"
    expect(document.querySelectorAll(live)).toHaveLength(0)
  })
})
