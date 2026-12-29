import { advance, holdStreams, openPage, type HeldStream } from "./dashboard"
import { alive, hello, lineOf, missingLines, openTailer } from "./tailer"

const aliveMs = 2000
const firstRun = 0x0198f3c2

type Connection = {
  stream: HeldStream
  last: number
  started: boolean
}

type Break = { afterEvents: number; how: "end" | "breakOff" | "inside" }

export function createTailer({ kept = 2000 } = {}) {
  const held = holdStreams()
  const connections: Connection[] = []
  const askedAfter: (string | null)[] = []
  let runs = 0
  let newest = 0
  let isUp = true
  let isTooFast = false
  let frozen: Promise<void> | undefined
  let unfreeze = () => {}
  let nextBreak: Break | undefined

  const run = () => (firstRun + runs).toString(16).padStart(8, "0")
  const textOf = (number: number) => `${run()} ${number}`

  function startingPoint(after: string | null) {
    const number = Number(after?.split("-")[1])
    const isKnown =
      after === `${run()}-${number}` && number > 0 && number <= newest
    return { last: isKnown ? number : 0, started: isKnown }
  }

  function send({ stream }: Connection, event: string) {
    if (!nextBreak || nextBreak.afterEvents > 0) {
      stream.send(event)
      if (nextBreak) {
        nextBreak.afterEvents--
      }
      return
    }
    const { how } = nextBreak
    nextBreak = undefined
    if (how === "breakOff") {
      stream.breakOff()
      return
    }
    if (how === "inside") {
      stream.send(event.slice(0, event.length - 1))
    }
    stream.end()
  }

  function serve(connection: Connection) {
    while (connection.stream.isOpen() && !frozen && !isTooFast) {
      const oldest = Math.max(1, newest - kept + 1)
      const number = Math.max(connection.last + 1, oldest)
      const isSkipping = connection.started && number > connection.last + 1
      connection.started = true
      if (number > newest) {
        return
      }
      if (isSkipping) {
        send(connection, missingLines(number - connection.last - 1))
      }
      send(connection, lineOf(run(), number, textOf(number)))
      connection.last = number
    }
  }

  async function program(request: Request) {
    const after = new URL(request.url).searchParams.get("after")
    askedAfter.push(after)
    await frozen
    if (!isUp) {
      throw new TypeError("fetch failed")
    }
    const response = held.program(request)
    const stream = held.streams.at(-1)!
    const connection = { stream, ...startingPoint(after) }
    connections.push(connection)
    send(connection, hello({ run: run() }))
    serve(connection)
    const timer = setInterval(() => {
      if (!stream.isOpen()) {
        clearInterval(timer)
      } else if (!frozen) {
        send(connection, alive(0))
      }
    }, aliveMs)
    return response
  }

  const tailer = {
    program,
    askedAfter,
    openStreams: held.openStreams,
    run,
    newest: () => newest,
    write(count: number) {
      for (let written = 0; written < count; written++) {
        newest++
        connections.forEach(serve)
      }
    },
    writeTooFast(count: number) {
      isTooFast = true
      tailer.write(count)
      isTooFast = false
      connections.forEach(serve)
    },
    endStreams(how: "end" | "breakOff" = "end") {
      held.openStreams().forEach((stream) => stream[how]())
    },
    breakLater(afterEvents: number, how: Break["how"]) {
      nextBreak = { afterEvents, how }
    },
    breaksLater: () => nextBreak !== undefined,
    freeze() {
      frozen ??= new Promise((resolve) => {
        unfreeze = resolve
      })
    },
    goOn() {
      frozen = undefined
      unfreeze()
      connections.forEach(serve)
    },
    stop() {
      isUp = false
      tailer.endStreams()
    },
    start() {
      if (!isUp) {
        isUp = true
        runs++
        newest = 0
      }
    },
    restart() {
      tailer.stop()
      tailer.start()
    },
  }
  return tailer
}

export async function openWithTailer(
  settings: { kept?: number; lines?: number } = {}
) {
  const tailer = createTailer(settings)
  tailer.write(settings.lines ?? 0)
  const page = await openTailer("/")
  page.answers.tailer = tailer.program
  await openPage("Tailer")
  await advance(100)
  return { ...page, tailer }
}

export function linesOf(run: string, from: number, to: number) {
  return Array.from(
    { length: Math.max(0, to - from + 1) },
    (_, index) => `gate ${run} ${from + index}`
  )
}
