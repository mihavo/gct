import { cleanup } from "@testing-library/react"
import { afterEach, vi } from "vitest"

Element.prototype.scrollIntoView = () => {}

afterEach(() => {
  cleanup()
  vi.useRealTimers()
  vi.unstubAllGlobals()
  document.head.querySelectorAll("meta").forEach((meta) => meta.remove())
  window.history.replaceState(null, "", "/")
  Reflect.deleteProperty(document, "visibilityState")
  Reflect.deleteProperty(document, "hidden")
})
