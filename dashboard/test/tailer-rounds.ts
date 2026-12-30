import { act, screen } from "@testing-library/react"

export function roundButtons() {
  return screen.queryAllByRole("button", { name: /round at/ })
}

export function toggleRound(index = 0) {
  const button = roundButtons()[index]
  act(() => button.click())
  return button
}

export function openedLines(row: Element) {
  return [...row.querySelectorAll(":scope > div")].map(
    ({ textContent }) => textContent
  )
}
