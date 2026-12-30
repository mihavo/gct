import { useEffect, useLayoutEffect, useRef, useState } from "react"
import { ThemeIcon } from "@/components/icons"

const storageKey = "gct-theme"

const themeNames = { system: "System", light: "Light", dark: "Dark" }

type Theme = keyof typeof themeNames

const themes = Object.keys(themeNames) as Theme[]

export function ThemeSwitch() {
  const [theme, choose] = useTheme()
  return (
    <label className="relative mt-auto flex h-[58px] w-full shrink-0 flex-col items-center justify-center gap-[3px] rounded-lg text-[0.6875rem]/[0.875rem] text-muted-foreground outline-ring hover:text-foreground has-focus-visible:outline-2 has-focus-visible:-outline-offset-2">
      <ThemeIcon />
      Theme
      <span
        aria-hidden="true"
        className="flex items-center gap-0.5 text-[0.625rem]/[0.75rem] tracking-tight"
      >
        {themeNames[theme]}
        <svg
          viewBox="0 0 8 8"
          className="size-2 fill-none stroke-current stroke-[1.2]"
          strokeLinecap="round"
          strokeLinejoin="round"
        >
          <path d="M1.5 3L4 5.5 6.5 3" />
        </svg>
      </span>
      <select
        value={theme}
        onChange={(event) => choose(event.target.value as Theme)}
        className="absolute inset-0 size-full cursor-pointer opacity-0"
      >
        {themes.map((name) => (
          <option key={name} value={name}>
            {themeNames[name]}
          </option>
        ))}
      </select>
    </label>
  )
}

function useTheme() {
  const [theme, setTheme] = useState(readTheme)
  const isStored = useRef(true)

  useLayoutEffect(() => {
    const { dataset } = document.documentElement
    if (theme === "system") {
      delete dataset.theme
    } else {
      dataset.theme = theme
    }
  }, [theme])

  useEffect(() => {
    const follow = ({ key }: StorageEvent) => {
      if (key === storageKey || key === null) {
        isStored.current = true
        setTheme(readTheme())
      }
    }
    const comeBack = ({ persisted }: PageTransitionEvent) => {
      if (persisted && isStored.current) {
        setTheme(readTheme())
      }
    }
    window.addEventListener("storage", follow)
    window.addEventListener("pageshow", comeBack)
    return () => {
      window.removeEventListener("storage", follow)
      window.removeEventListener("pageshow", comeBack)
    }
  }, [])

  return [theme, choose] as const

  function choose(next: Theme) {
    setTheme(next)
    isStored.current = storeTheme(next)
  }
}

function readTheme(): Theme {
  try {
    const stored = localStorage.getItem(storageKey)
    return themes.find((theme) => theme === stored) ?? "system"
  } catch {
    return "system"
  }
}

function storeTheme(theme: Theme) {
  try {
    localStorage.setItem(storageKey, theme)
    return true
  } catch {
    return false
  }
}
