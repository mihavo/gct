import { beforeEach, describe, expect, test } from "vitest"
import { advance, openDashboard } from "./dashboard"
import {
  answerWith,
  billing,
  expectCurrent,
  expectOld,
  orders,
  readPage,
  reply,
  search,
  setTimeZone,
} from "./reading"

beforeEach(() => setTimeZone("UTC"))

describe("an answer that isn't valid", () => {
  function without(value: object, field: string) {
    return Object.fromEntries(
      Object.entries(value).filter(([name]) => name !== field)
    )
  }

  function withTarget(target: unknown) {
    return answerWith({ targets: [orders, target] })
  }

  const wrong: Record<string, unknown> = {
    "is empty": {},
    "is null": null,
    "is a list": [answerWith()],
    "is a text": "targets",
    "has only targets": { targets: [orders] },
    "has a target that is null": { targets: [null] },
    "has a target that is null next to good fields": withTarget(null),
    "has a target that is a text": withTarget("orders"),
    "has a target that is a list": withTarget([]),
    "has a target that is empty": withTarget({}),
    "has a result without a time and duration": withTarget({
      ...search,
      result: "OK",
    }),
    "has a time without a result": withTarget({
      ...search,
      probed_at: orders.probed_at,
    }),
    "has a duration without a result": withTarget({ ...search, duration_ms: 3 }),
    "has a health nobody knows": withTarget({ ...orders, health: "down" }),
    "has a health in capitals": withTarget({ ...orders, health: "HEALTHY" }),
  }
  const topFields = { now: 5, stale: "true", failure_threshold: "2", targets: {} }
  for (const [field, value] of Object.entries(topFields)) {
    wrong[`has no ${field}`] = without(answerWith(), field)
    wrong[`has null as ${field}`] = answerWith({ [field]: null })
    wrong[`has ${JSON.stringify(value)} as ${field}`] = answerWith({
      [field]: value,
    })
  }
  wrong["has a now that is no time"] = answerWith({ now: "soon" })
  wrong["has an empty now"] = answerWith({ now: "" })

  const targetFields = {
    name: 7,
    health: true,
    result: 200,
    duration_ms: "12",
    failed_in_a_row: "3",
    probed_at: 1_798_466_527,
  }
  for (const [field, value] of Object.entries(targetFields)) {
    wrong[`has a target without ${field}`] = withTarget(without(billing, field))
    wrong[`has a target with null as ${field}`] = withTarget({
      ...billing,
      [field]: null,
    })
    wrong[`has a target with ${JSON.stringify(value)} as ${field}`] =
      withTarget({ ...billing, [field]: value })
  }
  wrong["has a target with a text as status"] = withTarget({
    ...billing,
    status: "200",
  })
  wrong["has a target with a probed_at that is no time"] = withTarget({
    ...billing,
    probed_at: "14:02:07",
  })
  for (const time of ["1", "2026-12-28", "2026-12-28T14:02:07"]) {
    wrong[`has a target with ${time} as probed_at`] = withTarget({
      ...billing,
      probed_at: time,
    })
  }
  for (const result of ["OK", "FAIL"]) {
    wrong[`has a target with ${result} but no status`] = withTarget({
      ...without(billing, "status"),
      result,
    })
  }
  wrong["has an unprobed target without failed_in_a_row"] = withTarget(
    without(search, "failed_in_a_row")
  )

  test.each(Object.entries(wrong))(
    "because it %s counts as no checker",
    async (_, body) => {
      let answer = () => Response.json(body)
      await openDashboard(() => answer())
      expect(readPage().alert).toContain("Can't reach the checker")
      expect(readPage().rows).toEqual([])

      answer = () => reply()
      await advance(2000)
      const { rows } = expectCurrent()

      answer = () => Response.json(body)
      await advance(2000)
      const old = expectOld()
      expect(old.alert).toContain("Can't reach the checker")
      expect(old.rows.map(({ name }) => name)).toEqual(
        rows.map(({ name }) => name)
      )

      answer = () => reply()
      await advance(2000)
      expectCurrent()
    }
  )
})

describe("an answer the checker can send", () => {
  const answered = ["OK", "FAIL"]
  const failures = ["TIMEOUT", "UNREACHABLE", "INVALID", "ERROR"]
  const results = [
    { health: "healthy", result: "OK", failed_in_a_row: 0 },
    ...["FAIL", ...failures].flatMap((result) =>
      ["healthy", "unhealthy", "unknown"].map((health) => ({
        health,
        result,
        failed_in_a_row: health === "unhealthy" ? 1_000_000 : 1,
      }))
    ),
  ]

  test.each(results)(
    "with $result for a target that is $health is shown",
    async (changes) => {
      const status = answered.includes(changes.result) ? 503 : undefined
      const target = {
        name: "orders",
        ...changes,
        ...(status && { status }),
        duration_ms: 1,
        probed_at: "2026-12-28T14:02:07.999999999Z",
      }
      await openDashboard(() => reply({ targets: [target] }))
      expect(expectCurrent().rows).toEqual([
        {
          health: changes.health,
          name: "orders",
          result: status ? `${changes.result} ${status}` : changes.result,
          duration: "1ms",
          time: "1s ago",
        },
      ])
    }
  )

  const fractions = Array.from({ length: 10 }, (_, digits) =>
    digits === 0 ? "" : `.${"0123456789".slice(1, digits + 1)}`
  )

  test.each(fractions)("with '%s' after the seconds is shown", async (part) => {
    await openDashboard(() =>
      reply({
        now: `2026-12-28T14:02:09${part}Z`,
        targets: [{ ...orders, probed_at: `2026-12-28T14:02:07${part}Z` }],
      })
    )
    expect(expectCurrent().rows[0].time).toBe("2s ago")
  })

  test("with a target that has an odd name is shown", async () => {
    const names = ["constructor", "__proto__", "null", "0", "ünï-kødé"]
    await openDashboard(() =>
      reply({ targets: names.map((name) => ({ ...orders, name })) })
    )
    expect(
      expectCurrent()
        .rows.map(({ name }) => name)
        .toSorted()
    ).toEqual(names.toSorted())
  })

  test("with fields the page doesn't know is shown", async () => {
    await openDashboard(() =>
      reply({ version: 2, targets: [{ ...orders, retries: null }] })
    )
    expectCurrent()
  })
})
