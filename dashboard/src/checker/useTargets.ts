import { useEffect, useState } from "react"
import { fetchTargets, type Target } from "@/targets"

export function useTargets() {
  const [targets, setTargets] = useState<Target[]>()
  const [unreachable, setUnreachable] = useState(false)

  useEffect(() => {
    const controller = new AbortController()
    fetchTargets(controller.signal).then(setTargets, () => {
      if (!controller.signal.aborted) {
        setUnreachable(true)
      }
    })
    return () => controller.abort()
  }, [])

  return { targets, unreachable }
}
