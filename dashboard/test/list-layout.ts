import { act } from "@testing-library/react"

const bannerHeight = 36

function heightOf(row: Element) {
  if (row.textContent.match(/missing$/)) {
    return 36
  }
  const opened = row.querySelectorAll(":scope > div").length
  return 22 + (opened > 0 ? 22 * opened + 8 : 0)
}

export function layOutList(element: HTMLElement, box = { height: 300 }) {
  let position = 0
  const isHidden = () =>
    element.closest("[hidden], [style*='display: none']") !== null
  const banner = () =>
    document.querySelector("[role=alert]") ? bannerHeight : 0
  const height = () => box.height - banner()
  const length = () =>
    [...element.querySelectorAll("li")].reduce(
      (sum, row) => sum + heightOf(row),
      16
    )
  const end = () => (isHidden() ? 0 : Math.max(0, length() - height()))
  element.getBoundingClientRect = () =>
    new DOMRect(0, isHidden() ? 0 : 100 + banner())
  Object.defineProperties(element, {
    clientHeight: { get: () => (isHidden() ? 0 : height()) },
    scrollHeight: {
      get: () => (isHidden() ? 0 : Math.max(height(), length())),
    },
    scrollTop: {
      get: () => {
        if (isHidden()) {
          return 0
        }
        position = Math.min(position, end())
        return position
      },
      set: (value: number) => {
        if (!isHidden()) {
          position = Math.max(0, Math.min(value, end()))
        }
      },
    },
  })
  function scrollTo(top: number) {
    act(() => {
      element.scrollTop = top
      element.dispatchEvent(new Event("scroll"))
    })
  }
  return {
    element,
    box,
    end,
    scrollTo,
    isShown: () => !isHidden(),
    place: () => element.getBoundingClientRect().top - element.scrollTop,
  }
}
