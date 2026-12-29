export type Message = { event: string; id: string; data: string }

const lineBreak = /\r\n|\n|\r/

export function createMessageReader() {
  let rest = ""
  let endedInReturn = false
  let event = ""
  let id = ""
  let data: string[] = []

  function take(line: string) {
    const colon = line.indexOf(":")
    const name = colon === -1 ? line : line.slice(0, colon)
    const value = colon === -1 ? "" : line.slice(colon + 1).replace(/^ /, "")
    if (name === "event") {
      event = value
    } else if (name === "id") {
      id = value
    } else if (name === "data") {
      data.push(value)
    }
  }

  function finish() {
    const message =
      data.length > 0 ? { event, id, data: data.join("\n") } : undefined
    event = ""
    id = ""
    data = []
    return message
  }

  return function read(piece: string) {
    if (piece === "") {
      return []
    }
    const text = endedInReturn && piece.startsWith("\n") ? piece.slice(1) : piece
    endedInReturn = piece.endsWith("\r")
    const lines = (rest + text).split(lineBreak)
    rest = lines.pop()!

    const messages: Message[] = []
    for (const line of lines) {
      if (line !== "") {
        take(line)
        continue
      }
      const message = finish()
      if (message) {
        messages.push(message)
      }
    }
    return messages
  }
}
