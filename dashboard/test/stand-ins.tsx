import { useEffect, useState } from "react"
import { NothingToShow, PagePanel } from "@/components/PagePanel"
import { GateIcon, TailerIcon } from "@/components/icons"
import type { Page, PageProps } from "@/pages"

function GateStandIn({ opened }: PageProps) {
  const [state, setState] = useState("waiting")
  useEffect(() => {
    const leaving = new AbortController()
    async function ask() {
      const response = await fetch("/api/routes", { signal: leaving.signal })
      setState(response.ok ? await response.text() : "Can't reach the gate")
    }
    const askAgain = () => void ask().catch(() => {})
    askAgain()
    const timer = setInterval(askAgain, 2000)
    return () => {
      clearInterval(timer)
      leaving.abort()
    }
  }, [])
  return (
    <PagePanel name="Gate" header={opened.get("route")}>
      <NothingToShow>{state}</NothingToShow>
    </PagePanel>
  )
}

function TailerStandIn({ opened }: PageProps) {
  const [text, setText] = useState("")
  useEffect(() => {
    const leaving = new AbortController()
    const decoder = new TextDecoder()
    async function read() {
      const response = await fetch("/api/lines", { signal: leaving.signal })
      const reader = response.body!.getReader()
      for (;;) {
        const { done, value } = await reader.read()
        if (done) {
          setText((before) => `${before}(end)`)
          return
        }
        const piece = decoder.decode(value, { stream: true })
        setText((before) => before + piece)
      }
    }
    read().catch(() => {})
    return () => leaving.abort()
  }, [])
  return (
    <PagePanel name="Tailer" header={opened.get("text")}>
      <NothingToShow>{text}</NothingToShow>
    </PagePanel>
  )
}

export const gatePage: Page = {
  id: "gate",
  name: "Gate",
  Icon: GateIcon,
  Content: GateStandIn,
}

export const tailerPage: Page = {
  id: "tailer",
  name: "Tailer",
  Icon: TailerIcon,
  Content: TailerStandIn,
}
