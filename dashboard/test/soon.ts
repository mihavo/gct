import { cleanup, fireEvent, screen, within } from "@testing-library/react"
import { expect, vi } from "vitest"
import { advance, openDashboard, openDashboardAt } from "./dashboard"
import { readable, reply } from "./reading"

function item(name: string) {
  const navigation = screen.getByRole("navigation", { name: "Pages" })
  return within(navigation).getByRole<HTMLButtonElement>("button", {
    name: new RegExp(`^${name}`),
  })
}

function expectClosedItem(name: string) {
  const button = item(name)
  const page = document.body.innerHTML
  const address = window.location.href
  const steps = window.history.length

  expect(readable(button).textContent).toMatch(/Soon$/)
  expect(button.matches(":disabled")).toBe(true)
  button.focus()
  expect(document.activeElement).toBe(document.body)
  button.click()
  for (const element of [
    button,
    within(button).getByText(name),
    within(button).getByText("Soon"),
  ]) {
    fireEvent.click(element)
    fireEvent.keyDown(element, { key: "Enter" })
    fireEvent.keyUp(element, { key: " " })
  }

  expect(document.body.innerHTML).toBe(page)
  expect(window.location.href).toBe(address)
  expect(window.history).toHaveLength(steps)
}

export async function expectSoonInNavigation(name: string) {
  const checker = vi.fn(() => reply())
  await openDashboard(checker)

  expectClosedItem(name)
  expect(checker).toHaveBeenCalledOnce()
}

export async function expectSoonAt(address: string, name: string) {
  const programs = {
    checker: vi.fn(() => reply()),
    gate: vi.fn(() => Response.json({})),
    tailer: vi.fn(() => new Response("")),
  }
  for (const search of ["", "?target=orders"]) {
    await openDashboardAt(address + search, programs)
    await advance(10_000)

    const main = screen.getByRole("main")
    within(main).getByRole("heading", { level: 1, name })
    within(main).getByText("Soon")
    expect(screen.queryByRole("alert")).toBeNull()
    expect(item(name).getAttribute("aria-current")).toBe("page")
    expectClosedItem(name)
    cleanup()
  }
  for (const program of Object.values(programs)) {
    expect(program).not.toHaveBeenCalled()
  }
}
