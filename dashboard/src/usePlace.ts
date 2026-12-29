import { useEffect, useState } from "react"
import { pageAt, type Page } from "@/pages"

type Place = {
  page: Page
  search: string
  openings: Partial<Record<Page["id"], URLSearchParams>>
}

export function usePlace() {
  const [place, setPlace] = useState(() => arriveFrom(undefined))
  useEffect(() => {
    const follow = () => setPlace(arriveFrom)
    window.addEventListener("popstate", follow)
    return () => window.removeEventListener("popstate", follow)
  }, [])
  return place
}

export function goTo(address: string) {
  const { pathname, search } = new URL(address, window.location.href)
  if (pageAt(pathname) === pageAt(window.location.pathname)) {
    window.history.replaceState(null, "", pathname + search)
  } else {
    window.history.pushState(null, "", pathname + search)
  }
  window.dispatchEvent(new PopStateEvent("popstate"))
}

function arriveFrom(before: Place | undefined): Place {
  const { pathname, search } = window.location
  const page = pageAt(pathname)
  if (before?.page === page && before.search === search) {
    return before
  }
  return {
    page,
    search,
    openings: { ...before?.openings, [page.id]: new URLSearchParams(search) },
  }
}
