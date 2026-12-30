import { StrictMode } from "react"
import { cleanup, render, screen, within } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest"
import { ThemeSwitch } from "@/components/ThemeSwitch"
import { goBack, openDashboardAt, openPage } from "./dashboard"
import { reply, setTimeZone } from "./reading"
import {
  attributeOf,
  brokenStorageNames,
  brokenStorages,
  choices,
  choose,
  forgetTheme,
  inlineScripts,
  runInlineScripts,
  showAgain,
  shownTheme,
  sourcePage,
  storageKey,
  tellOtherTab,
  themeSelect,
  type Choice,
} from "./theme"

vi.mock("@/gate/page", () => import("./stand-ins"))
vi.mock("@/tailer/page", () => import("./stand-ins"))

beforeEach(() => {
  setTimeZone("UTC")
  forgetTheme()
})

afterEach(() => {
  cleanup()
  forgetTheme()
})

function openAt(address: string) {
  return openDashboardAt(address, {
    checker: () => reply(),
    gate: () => new Response("3 routes"),
    tailer: () => new Response("a line"),
  })
}

function expectTheme(choice: Choice) {
  expect(themeSelect().value).toBe(choice)
  expect(shownTheme()).toBe(attributeOf(choice))
}

const storedValues: [string | null, Choice][] = [
  [null, "system"],
  ["system", "system"],
  ["light", "light"],
  ["dark", "dark"],
  ["", "system"],
  ["Dark", "system"],
  ["LIGHT", "system"],
  ["System", "system"],
  [" dark", "system"],
  ["dark\n", "system"],
  ['"dark"', "system"],
  ["dark light", "system"],
  ["auto", "system"],
  ["null", "system"],
  ["undefined", "system"],
  ["0", "system"],
  ["toString", "system"],
  ["__proto__", "system"],
  ["constructor", "system"],
]

describe("the script in the page and the switch agree", () => {
  test("on one script, which the browser runs before it draws", () => {
    const scripts = inlineScripts(sourcePage)
    expect(scripts).toHaveLength(1)
    expect(scripts[0].closest("head")).not.toBeNull()
    expect(scripts[0].getAttributeNames()).toEqual([])
  })

  test.each(storedValues)("on the stored value %j", (stored, choice) => {
    if (stored !== null) {
      localStorage.setItem(storageKey, stored)
    }
    runInlineScripts()
    expect(shownTheme()).toBe(attributeOf(choice))

    document.documentElement.removeAttribute("data-theme")
    render(<ThemeSwitch />)
    expectTheme(choice)
    expect(localStorage.getItem(storageKey)).toBe(stored)
  })

  test.each(brokenStorageNames)("on System when storage %s", (name) => {
    brokenStorages[name]()
    runInlineScripts()
    expect(shownTheme()).toBeNull()

    render(<ThemeSwitch />)
    expectTheme("system")
  })

  test.each(choices)("after %s is chosen and the page reloads", (choice) => {
    const other = choice === "dark" ? "light" : "dark"
    localStorage.setItem(storageKey, other)
    render(<ThemeSwitch />)
    choose(choice)
    cleanup()
    document.documentElement.removeAttribute("data-theme")

    runInlineScripts()
    expect(shownTheme()).toBe(attributeOf(choice))
    render(<ThemeSwitch />)
    expectTheme(choice)
  })
})

describe("a choice", () => {
  test("is one of System, Light and Dark, in this order", () => {
    render(<ThemeSwitch />)
    const options = within(themeSelect()).getAllByRole<HTMLOptionElement>(
      "option"
    )
    expect(options.map(({ textContent }) => textContent)).toEqual([
      "System",
      "Light",
      "Dark",
    ])
    expect(options.map(({ value }) => value)).toEqual([...choices])
  })

  test.each(choices.flatMap((from) => choices.map((to) => [from, to] as const)))(
    "goes from %s to %s",
    (from, to) => {
      localStorage.setItem(storageKey, from)
      render(<ThemeSwitch />)
      choose(to)
      expectTheme(to)
      expect(localStorage.getItem(storageKey)).toBe(to)
    }
  )

  test("is the last one after several quick ones", () => {
    render(<ThemeSwitch />)
    const order: Choice[] = ["dark", "light", "system", "light", "dark"]
    for (const choice of order) {
      choose(choice)
    }
    expectTheme("dark")
    expect(localStorage.getItem(storageKey)).toBe("dark")
  })

  test("leaves other stored values alone", () => {
    localStorage.setItem("theme", "light")
    render(<ThemeSwitch />)
    choose("dark")
    choose("system")
    expect(localStorage.getItem("theme")).toBe("light")
    expect(Object.keys(localStorage).sort()).toEqual([storageKey, "theme"])
  })

  test("holds in strict mode, where effects run twice", () => {
    localStorage.setItem(storageKey, "dark")
    render(<ThemeSwitch />, { wrapper: StrictMode })
    expectTheme("dark")
    choose("light")
    expectTheme("light")
    localStorage.setItem(storageKey, "system")
    tellOtherTab()
    expectTheme("system")
  })

  test.each(brokenStorageNames)("works when storage %s", (name) => {
    brokenStorages[name]()
    render(<ThemeSwitch />)
    for (const choice of ["dark", "light", "system", "dark"] as const) {
      choose(choice)
      expectTheme(choice)
    }
  })
})

describe("the switch", () => {
  test.each(choices)("has its name and the choice %s for a reader", (choice) => {
    localStorage.setItem(storageKey, choice)
    render(<ThemeSwitch />)
    const select = themeSelect()
    expect(screen.getAllByRole("combobox")).toEqual([select])
    expect(select.selectedOptions[0].textContent?.toLowerCase()).toBe(choice)
    expect(
      within(select).getByRole<HTMLOptionElement>("option", { selected: true })
        .value
    ).toBe(choice)
  })

  test.each(["/", "/checker", "/gate", "/tailer"])(
    "comes last in the rail at %s and takes the focus",
    async (address) => {
      await openAt(address)
      const select = themeSelect()
      const navigation = screen.getByRole("navigation", { name: "Pages" })
      expect(
        navigation.compareDocumentPosition(select) &
          Node.DOCUMENT_POSITION_FOLLOWING
      ).toBeTruthy()
      expect(navigation.contains(select)).toBe(false)
      expect(screen.getByRole("main").contains(select)).toBe(false)
      expect(select.tabIndex).toBe(0)
      select.focus()
      expect(document.activeElement).toBe(select)
      choose("dark")
      expect(document.activeElement).toBe(select)
    }
  )

  test("is there when a page is not set up", async () => {
    await openDashboardAt("/gate", {})
    choose("dark")
    expectTheme("dark")
  })
})

describe("all three pages keep the choice", () => {
  async function visitAll(choice: Choice) {
    for (const name of ["Gate", "Tailer", "Checker"]) {
      await openPage(name)
      expectTheme(choice)
    }
    await goBack()
    expectTheme(choice)
  }

  test.each(choices)("%s", async (choice) => {
    localStorage.setItem(storageKey, "dark")
    await openAt("/")
    choose(choice)
    await visitAll(choice)
  })

  test.each(brokenStorageNames)("when storage %s", async (name) => {
    brokenStorages[name]()
    await openAt("/")
    choose("dark")
    await visitAll("dark")
  })
})

describe("another tab", () => {
  test.each(storedValues)("stores %j", (stored, choice) => {
    const before = choice === "dark" ? "light" : "dark"
    localStorage.setItem(storageKey, before)
    render(<ThemeSwitch />)
    expectTheme(before)
    if (stored === null) {
      localStorage.removeItem(storageKey)
    } else {
      localStorage.setItem(storageKey, stored)
    }
    tellOtherTab(storageKey, stored)
    expectTheme(choice)
    expect(localStorage.getItem(storageKey)).toBe(stored)
  })

  test("clears the storage", () => {
    localStorage.setItem(storageKey, "dark")
    render(<ThemeSwitch />)
    localStorage.clear()
    tellOtherTab(null)
    expectTheme("system")
  })

  test.each(["theme", "", "GCT-THEME", "gct-theme-2", "other"])(
    "changes the key %j, which is not the switch's",
    (key) => {
      vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
        throw new DOMException("full", "QuotaExceededError")
      })
      render(<ThemeSwitch />)
      choose("dark")
      tellOtherTab(key, "light")
      expectTheme("dark")
    }
  )

  test("sent an older value than the stored one", () => {
    render(<ThemeSwitch />)
    choose("light")
    choose("dark")
    tellOtherTab(storageKey, "light")
    expectTheme("dark")
  })

  test("is followed by the choice made here", () => {
    render(<ThemeSwitch />)
    localStorage.setItem(storageKey, "light")
    tellOtherTab(storageKey, "light")
    choose("dark")
    expectTheme("dark")
    expect(localStorage.getItem(storageKey)).toBe("dark")
  })

  test("changes nothing once the switch is gone", () => {
    render(<ThemeSwitch />).unmount()
    localStorage.setItem(storageKey, "dark")
    const read = vi.spyOn(Storage.prototype, "getItem")
    tellOtherTab(storageKey, "dark")
    showAgain(true)
    expect(read).not.toHaveBeenCalled()
    expect(shownTheme()).toBeNull()
  })

  test.each(brokenStorageNames)(
    "doesn't change a choice on a kept page when storage %s",
    (name) => {
      localStorage.setItem(storageKey, "light")
      brokenStorages[name]()
      render(<ThemeSwitch />)
      choose("dark")
      showAgain(true)
      expectTheme("dark")
    }
  )
})

test("a page the browser kept reads the choice again", () => {
  localStorage.setItem(storageKey, "light")
  render(<ThemeSwitch />)
  localStorage.setItem(storageKey, "dark")
  showAgain(true)
  expectTheme("dark")
})
