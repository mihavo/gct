import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type RefObject,
} from "react"
import type { Message } from "@/tailer/messages"
import {
  afterEvents,
  afterFilterChange,
  afterHiding,
  afterLoss,
  afterScroll,
  nothingKnown,
  type Known,
  type Received,
} from "@/tailer/pageState"
import { readEvent, readStream } from "@/tailer/stream"

const silenceLimitMs = 5000
const retryMs = 2000
const drawMs = 100

type Learn = (update: (known: Known) => Known) => void

type LastId = RefObject<string | undefined>

export function useLines(beforeDraw: () => void) {
  const [known, setKnown] = useState(nothingKnown)
  const lastId = useRef<string>(undefined)
  useEffect(() => {
    const learn: Learn = (update) => {
      beforeDraw()
      setKnown(update)
    }
    return watchLines(learn, lastId)
  }, [beforeDraw])
  const follow = useCallback(
    (isFollowing: boolean) =>
      setKnown((known) => afterScroll(known, isFollowing)),
    []
  )
  const updateSources = useCallback(() => setKnown(afterFilterChange), [])
  return [known, follow, updateSources] as const
}

function watchLines(learn: Learn, lastId: LastId) {
  let watching = false
  let disconnect = () => {}
  let retry: ReturnType<typeof setTimeout> | undefined

  function start() {
    disconnect = connect(learn, lastId, () => {
      learn(afterLoss)
      retry = setTimeout(start, retryMs)
    })
  }

  function stop() {
    watching = false
    clearTimeout(retry)
    disconnect()
    learn(afterHiding)
  }

  function followTab() {
    if (document.visibilityState === "hidden") {
      stop()
    } else if (!watching) {
      watching = true
      start()
    }
  }

  document.addEventListener("visibilitychange", followTab)
  followTab()

  return () => {
    document.removeEventListener("visibilitychange", followTab)
    stop()
  }
}

function connect(learn: Learn, lastId: LastId, onLost: () => void) {
  const request = new AbortController()
  let over = false
  let greeted = false
  let undrawn: Received[] = []
  let drawing: ReturnType<typeof setTimeout> | undefined
  let silence = setTimeout(lose, silenceLimitMs)

  function receive(messages: Message[]) {
    if (over) {
      return
    }
    clearTimeout(silence)
    silence = setTimeout(lose, silenceLimitMs)
    const at = performance.now()
    for (const message of messages) {
      const event = readEvent(message)
      if (!event) {
        continue
      }
      greeted ||= event.name === "hello"
      if (!greeted) {
        throw new Error("the stream doesn't start with hello")
      }
      undrawn.push({ event, at })
      if (event.name === "line") {
        lastId.current = event.line.id
      }
      drawing ??= setTimeout(draw, drawMs)
    }
  }

  function draw() {
    clearTimeout(drawing)
    drawing = undefined
    if (undrawn.length > 0) {
      const received = undrawn
      undrawn = []
      learn((known) => afterEvents(known, received))
    }
  }

  function end() {
    over = true
    clearTimeout(silence)
    draw()
    request.abort()
  }

  function lose() {
    if (!over) {
      end()
      onLost()
    }
  }

  readStream(lastId.current, request.signal, receive).then(lose, lose)

  return () => {
    if (!over) {
      end()
    }
  }
}
