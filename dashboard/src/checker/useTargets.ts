import { useEffect, useState } from "react"
import {
  afterAnswer,
  afterFailure,
  afterHiding,
  pageState,
  type Known,
} from "@/checker/pageState"
import { fetchTargets } from "@/targets"

const intervalMs = 2000
const answerLimitMs = 5000

type Update = (known: Known) => Known

export function useTargets() {
  const [known, setKnown] = useState<Known>({ contact: "waiting" })
  useEffect(() => watchTargets(setKnown), [])
  return pageState(known)
}

function watchTargets(learn: (update: Update) => void) {
  const requests = new Set<AbortController>()
  let asked = 0
  let settled = 0
  let interval: ReturnType<typeof setInterval> | undefined

  function ask() {
    const turn = ++asked
    const request = new AbortController()
    const limit = setTimeout(() => {
      settle(afterFailure)
      request.abort()
    }, answerLimitMs)
    requests.add(request)

    function settle(update: Update) {
      clearTimeout(limit)
      requests.delete(request)
      if (turn > settled) {
        settled = turn
        learn(update)
      }
    }

    fetchTargets(request.signal).then(
      (answer) => {
        const received = { answer, at: performance.now() }
        settle(() => afterAnswer(received))
      },
      () => settle(afterFailure)
    )
  }

  function start() {
    ask()
    interval = setInterval(ask, intervalMs)
  }

  function stop() {
    clearInterval(interval)
    interval = undefined
    settled = asked
    requests.forEach((request) => request.abort())
  }

  function followTab() {
    if (document.visibilityState === "hidden") {
      stop()
      learn(afterHiding)
    } else if (interval === undefined) {
      start()
    }
  }

  document.addEventListener("visibilitychange", followTab)
  followTab()

  return () => {
    document.removeEventListener("visibilitychange", followTab)
    stop()
    learn(afterHiding)
  }
}
