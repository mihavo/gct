import { useEffect, useRef, useState } from "react"

export type Received<Answer> = { answer: Answer; at: number }

export type Known<Answer> = {
  contact: "waiting" | "answered" | "failed"
  received?: Received<Answer>
}

const answerLimitMs = 5000

type Update<Answer> = (known: Known<Answer>) => Known<Answer>

type Fetch<Answer> = (signal: AbortSignal) => Promise<Answer>

type Asking = { intervalMs?: number; open?: boolean; askOnChangeOf?: string }

export function useAnswers<Answer>(
  fetchAnswer: Fetch<Answer>,
  afterHiding: Update<Answer>,
  { intervalMs = 2000, open = true, askOnChangeOf }: Asking = {}
) {
  const [known, setKnown] = useState<Known<Answer>>({ contact: "waiting" })
  const watch = useRef<ReturnType<typeof watchAnswers>>(undefined)
  const seen = useRef(askOnChangeOf)

  useEffect(() => {
    if (!open) {
      return
    }
    const started = watchAnswers(fetchAnswer, afterHiding, intervalMs, setKnown)
    watch.current = started
    return () => {
      watch.current = undefined
      started.end()
    }
  }, [fetchAnswer, afterHiding, intervalMs, open])

  useEffect(() => {
    const before = seen.current
    seen.current = askOnChangeOf
    if (before !== undefined && before !== askOnChangeOf) {
      watch.current?.askAgain()
    }
  }, [askOnChangeOf])

  return known
}

function afterFailure<Answer>({ received }: Known<Answer>): Known<Answer> {
  return { contact: "failed", received }
}

function watchAnswers<Answer>(
  fetchAnswer: Fetch<Answer>,
  afterHiding: Update<Answer>,
  intervalMs: number,
  learn: (update: Update<Answer>) => void
) {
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

    function settle(update: Update<Answer>) {
      clearTimeout(limit)
      requests.delete(request)
      if (turn > settled) {
        settled = turn
        learn(update)
      }
    }

    fetchAnswer(request.signal).then(
      (answer) => {
        const received = { answer, at: performance.now() }
        settle(() => ({ contact: "answered", received }))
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

  function askAgain() {
    if (interval !== undefined) {
      clearInterval(interval)
      start()
    }
  }

  function end() {
    document.removeEventListener("visibilitychange", followTab)
    stop()
    learn(afterHiding)
  }

  document.addEventListener("visibilitychange", followTab)
  followTab()

  return { askAgain, end }
}
