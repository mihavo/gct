const answerLimitMs = 5000

export async function readAnswer(address: URL) {
  const controller = new AbortController()
  const timer = setTimeout(() => controller.abort(), answerLimitMs)
  try {
    const response = await ask(address, controller.signal)
    return await response.text()
  } finally {
    clearTimeout(timer)
  }
}

export async function openStream(address: URL, reader: AbortSignal) {
  const controller = new AbortController()
  const close = () => controller.abort()
  reader.addEventListener("abort", close)
  if (reader.aborted) {
    close()
  }
  const timer = setTimeout(close, answerLimitMs)
  try {
    const { body } = await ask(address, controller.signal)
    return passOn(body!, close)
  } finally {
    clearTimeout(timer)
  }
}

async function ask(address: URL, signal: AbortSignal) {
  const response = await fetch(address, { redirect: "manual", signal })
  if (response.status !== 200) {
    await response.body?.cancel()
    throw new Error(`the program answered ${response.status}`)
  }
  return response
}

function passOn(body: ReadableStream<Uint8Array>, close: () => void) {
  const pieces = body.getReader()
  return new ReadableStream<Uint8Array>(
    {
      async pull(controller) {
        const { done, value } = await pieces
          .read()
          .catch(() => ({ done: true, value: undefined }))
        if (done || !value) {
          controller.close()
        } else {
          controller.enqueue(value)
        }
      },
      cancel: close,
    },
    { highWaterMark: 0 }
  )
}
