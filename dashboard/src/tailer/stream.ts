import { createMessageReader, type Message } from "@/tailer/messages"
import { takeApart, type Parts } from "@/tailer/parts"

const utcTime = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?Z$/

export type Line = {
  id: string
  source: string
  readAt: number
  text: string
  parts: Parts
  cut: boolean
}

export type TailerEvent =
  | { name: "hello"; run: string; now: number; sources: string[] }
  | { name: "alive"; now: number }
  | { name: "line"; line: Line }
  | { name: "missing"; lines: number }

export async function readStream(
  after: string | undefined,
  signal: AbortSignal,
  receive: (messages: Message[]) => void
) {
  const query = after === undefined ? "" : `?after=${encodeURIComponent(after)}`
  const response = await fetch(`/api/lines${query}`, {
    signal,
    cache: "no-store",
  })
  if (!response.ok || !response.body) {
    throw new Error(`the dashboard server answered ${response.status}`)
  }
  const pieces = response.body.getReader()
  const decoder = new TextDecoder()
  const read = createMessageReader()
  for (;;) {
    const { done, value } = await pieces.read()
    if (done) {
      return
    }
    const messages = read(decoder.decode(value, { stream: true }))
    if (messages.length > 0) {
      receive(messages)
    }
  }
}

export function readEvent(message: Message): TailerEvent | undefined {
  switch (message.event) {
    case "hello": {
      const { run, now, sources } = readData(message)
      if (typeof run !== "string" || !isTime(now) || !isTexts(sources)) {
        throw invalid(message)
      }
      return { name: "hello", run, now: Date.parse(now), sources }
    }
    case "alive": {
      const { now } = readData(message)
      if (!isTime(now)) {
        throw invalid(message)
      }
      return { name: "alive", now: Date.parse(now) }
    }
    case "line": {
      const { source, read_at, text, cut } = readData(message)
      if (
        message.id === "" ||
        typeof source !== "string" ||
        !isTime(read_at) ||
        typeof text !== "string"
      ) {
        throw invalid(message)
      }
      return {
        name: "line",
        line: {
          id: message.id,
          source,
          readAt: Date.parse(read_at),
          text,
          parts: takeApart(text),
          cut: cut === true,
        },
      }
    }
    case "missing": {
      const { lines } = readData(message)
      if (!isCount(lines)) {
        throw invalid(message)
      }
      return { name: "missing", lines }
    }
    default:
      return undefined
  }
}

function readData(message: Message) {
  const data: unknown = JSON.parse(message.data)
  if (typeof data !== "object" || data === null) {
    throw invalid(message)
  }
  return data as Record<string, unknown>
}

function invalid({ event }: Message) {
  return new Error(`the ${event} event isn't valid`)
}

function isTexts(value: unknown): value is string[] {
  return (
    Array.isArray(value) && value.every((item) => typeof item === "string")
  )
}

function isCount(value: unknown): value is number {
  return Number.isSafeInteger(value) && (value as number) > 0
}

function isTime(value: unknown): value is string {
  return (
    typeof value === "string" &&
    utcTime.test(value) &&
    !Number.isNaN(Date.parse(value))
  )
}
