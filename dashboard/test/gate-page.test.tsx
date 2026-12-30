import { screen, within } from "@testing-library/react"
import { describe, expect, test, vi } from "vitest"
import { openDashboardAt, openPage } from "./dashboard"
import { reply } from "./reading"

const gate = () =>
  Response.json({
    now: "2026-12-29T14:02:19Z",
    checker: "fresh",
    rate_limit: { bucket_size: 10, refill_tokens: 1, refill_per_ms: 1000 },
    routes: [
      {
        name: "payments",
        prefix: "/payments",
        handling: "turned_away",
        reason: "breaker_open",
        health: "healthy",
        breaker: { state: "open", opened_at: "2026-12-29T14:02:07Z" },
        settings: {
          upstream_timeout_ms: 10000,
          retries: 2,
          retry_delay_ms: 100,
          breaker_failure_threshold: 5,
          breaker_open_ms: 30000,
        },
      },
    ],
  })

function expectOpen() {
  const main = within(screen.getByRole("main"))
  main.getByRole("heading", { level: 1, name: "Gate" })
  for (const name of ["Routes", "Selected route"]) {
    within(main.getByRole("region", { name })).getByText("payments")
  }
  expect(document.body.textContent).not.toMatch(/Gate\s*Soon/)
}

describe("the Gate page", () => {
  test("is in the navigation and can be opened", async () => {
    await openDashboardAt("/", { checker: () => reply(), gate })
    await openPage("Gate")
    expectOpen()
  })

  test("opens at its own address and asks only the gate", async () => {
    const checker = vi.fn(() => reply())
    await openDashboardAt("/gate", { checker, gate })
    expectOpen()
    expect(checker).not.toHaveBeenCalled()
  })
})
