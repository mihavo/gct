import { screen, within } from "@testing-library/react"
import { expect, test, vi } from "vitest"
import { holdStreams, openDashboard, openDashboardAt, openPage } from "./dashboard"
import { reply } from "./reading"

test("the Tailer page opens from the navigation", async () => {
  const tailer = holdStreams()
  await openDashboardAt("/", { checker: () => reply(), tailer: tailer.program })
  expect(tailer.streams).toHaveLength(0)

  await openPage("Tailer")

  within(screen.getByRole("main")).getByRole("heading", {
    level: 1,
    name: "Tailer",
  })
  expect(tailer.openStreams()).toHaveLength(1)
})

test("the Tailer page no longer says that it comes soon", async () => {
  const checker = vi.fn(() => reply())
  await openDashboard(checker)

  const navigation = screen.getByRole("navigation", { name: "Pages" })
  const button = within(navigation).getByRole("button", { name: /^Tailer/ })
  expect(button.textContent).toMatch(/Not set up$/)
})
