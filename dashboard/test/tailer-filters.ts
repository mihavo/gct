import { act, fireEvent, screen, within } from "@testing-library/react"
import { advance } from "./dashboard"
import { rows } from "./tailer"

export function textFilter() {
  return screen.getByRole<HTMLInputElement>("searchbox", {
    name: "Filter lines",
  })
}

export async function filterBy(text: string) {
  fireEvent.change(textFilter(), { target: { value: text } })
  await advance(0)
}

export function choice(name: string) {
  const pane = screen.getByRole("region", { name: "Filters" })
  return within(pane).getByRole("button", { name })
}

export async function switchChoice(...names: string[]) {
  for (const name of names) {
    act(() => choice(name).click())
    await advance(0)
  }
}

export function choices(title: "Sources" | "Levels") {
  const group = screen.getByRole("group", { name: title })
  return within(group)
    .getAllByRole("listitem")
    .map((item) => {
      const isOn = within(item)
        .getByRole("button")
        .getAttribute("aria-pressed")
      return `${item.textContent} ${isOn === "true" ? "on" : "off"}`
    })
}

export function lineCount() {
  return screen.getByText(/keeps the latest 2,000/).textContent
}

export async function rowsWith(text: string) {
  await filterBy(text)
  return rows()
}
