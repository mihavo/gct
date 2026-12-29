import { cleanup, fireEvent, screen, within } from "@testing-library/react"
import { describe, expect, test, vi } from "vitest"
import {
  advance,
  followLink,
  goBack,
  holdStreams,
  openDashboardAt,
  openPage,
} from "./dashboard"
import { expectCurrent, readable, reply } from "./reading"

vi.mock("@/gate/page", () => import("./stand-ins"))
vi.mock("@/tailer/page", () => import("./stand-ins"))

const gate = () => new Response("3 routes")

function navigation() {
  return within(screen.getByRole("navigation", { name: "Pages" }))
}

function item(name: string) {
  return navigation().getByRole<HTMLButtonElement>("button", {
    name: new RegExp(`^${name}`),
  })
}

function expectNotSetUp(name: string) {
  const button = item(name)
  const page = document.body.innerHTML
  const address = window.location.href
  const steps = window.history.length

  expect(readable(button).textContent).toMatch(/Not set up$/)
  expect(button.matches(":disabled")).toBe(true)
  button.focus()
  expect(document.activeElement).toBe(document.body)
  button.click()
  for (const element of [button, ...button.querySelectorAll("span")]) {
    fireEvent.click(element)
    fireEvent.keyDown(element, { key: "Enter" })
    fireEvent.keyUp(element, { key: " " })
  }

  expect(document.body.innerHTML).toBe(page)
  expect(window.location.href).toBe(address)
  expect(window.history).toHaveLength(steps)
}

function linkNames() {
  return navigation()
    .getAllByRole("link")
    .map(({ textContent }) => textContent)
}

describe("with only the checker set up", () => {
  test("the Checker page works and the others can't be opened", async () => {
    const checker = vi.fn(() => reply())
    await openDashboardAt("/", { checker })

    expect(linkNames()).toEqual(["Checker"])
    expectNotSetUp("Gate")
    expectNotSetUp("Tailer")
    expect(checker).toHaveBeenCalledOnce()
    await advance(2000)
    expect(checker).toHaveBeenCalledTimes(2)
    expectCurrent()
  })

  test.each([
    ["/gate", "Gate"],
    ["/tailer", "Tailer"],
    ["/gate?route=orders", "Gate"],
  ])("%s says so and asks no program", async (address, name) => {
    const checker = vi.fn(() => reply())
    const page = await openDashboardAt(address, { checker })
    await advance(60_000)

    const main = within(screen.getByRole("main"))
    main.getByRole("heading", { level: 1, name })
    main.getByText("Not set up")
    expect(screen.queryByRole("alert")).toBeNull()
    expect(item(name).getAttribute("aria-current")).toBe("page")
    expectNotSetUp(name)
    expect(checker).not.toHaveBeenCalled()
    expect(page.openRequests()).toBe(0)

    await openPage("Checker")
    expectCurrent()
    await goBack()
    within(screen.getByRole("main")).getByText("Not set up")
    await advance(10_000)
    expect(checker).toHaveBeenCalledOnce()
  })
})

test("each page is set up on its own", async () => {
  const checker = () => reply()
  await openDashboardAt("/", { checker, gate })
  expect(linkNames()).toEqual(["Checker", "Gate"])
  expectNotSetUp("Tailer")
  await openPage("Gate")
  screen.getByText("3 routes")
  await followLink("/tailer")
  within(screen.getByRole("main")).getByText("Not set up")

  cleanup()
  await openDashboardAt("/", { checker, tailer: holdStreams().program })
  expect(linkNames()).toEqual(["Checker", "Tailer"])
  expectNotSetUp("Gate")

  cleanup()
  await openDashboardAt("/", { checker, gate, tailer: holdStreams().program })
  expect(linkNames()).toEqual(["Checker", "Gate", "Tailer"])
  expect(navigation().queryAllByRole("button")).toEqual([])
  expect(document.body.textContent).not.toContain("Not set up")
})
