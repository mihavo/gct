import { cleanup } from "@testing-library/react"
import { afterEach, vi } from "vitest"

Element.prototype.scrollIntoView = () => {}

afterEach(() => {
  cleanup()
  vi.useRealTimers()
  vi.unstubAllGlobals()
  Reflect.deleteProperty(document, "visibilityState")
  Reflect.deleteProperty(document, "hidden")
})
