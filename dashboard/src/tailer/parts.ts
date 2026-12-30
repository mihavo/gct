const maxFields = 50

const start = /^(\d{4}\/\d{2}\/\d{2} \d{2}:\d{2}:\d{2}) (?:(INFO|WARN|ERROR) )?/

const field =
  /("[^"\\]*(?:\\[^][^"\\]*)*"|[^\s"=]+)=("[^"\\]*(?:\\[^][^"\\]*)*"|[^\s"=]+)(?= |$)/y

const unclosedField =
  /(?:"[^"\\]*(?:\\[^][^"\\]*)*"|[^\s"=]+)="[^"\\]*(?:\\[^][^"\\]*)*\\?$/y

const escapedInFields = /(?!\x7f)[\p{Cc}\p{Zl}\p{Zp}\p{Bidi_Control}]/u

export type Level = "INFO" | "WARN" | "ERROR"

export type Field = { key: string; value: string }

export type Parts = {
  time?: string
  level?: Level
  message: string
  fields: Field[]
}

export function takeApart(text: string): Parts {
  const found = start.exec(text)
  if (!found) {
    return { message: text, fields: [] }
  }
  const [opening, time, level] = found
  return {
    time,
    level: level as Level | undefined,
    ...splitFields(text.slice(opening.length)),
  }
}

function splitFields(text: string): Pick<Parts, "message" | "fields"> {
  const unsplit = { message: text, fields: [] }
  let fields: Field[] = []
  let messageEnd = text.length
  let space = text.indexOf(" ")
  while (space !== -1 && space < text.length) {
    field.lastIndex = unclosedField.lastIndex = space + 1
    const found = field.exec(text)
    if (found) {
      if (fields.length === 0) {
        messageEnd = space
      }
      fields.push({ key: found[1], value: found[2] })
      space = field.lastIndex
    } else if (unclosedField.test(text)) {
      return unsplit
    } else {
      fields = []
      messageEnd = text.length
      space = text.indexOf(" ", space + 1)
    }
  }
  return fields.length > maxFields ||
    escapedInFields.test(text.slice(messageEnd))
    ? unsplit
    : { message: text.slice(0, messageEnd), fields }
}
