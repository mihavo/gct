import { useEffect, useState } from "react"
import { fetchTargets, type Target } from "@/targets"

export function App() {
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

  return (
    <main className="p-6">
      <h1 className="text-lg font-semibold">Targets</h1>
      {unreachable && <p role="alert">Can't reach the checker</p>}
      {!unreachable && !targets && <p>Loading targets</p>}
      {targets && (
        <ul>
          {targets.map((target) => (
            <li key={target.name}>
              {target.name}: {target.health}
            </li>
          ))}
        </ul>
      )}
    </main>
  )
}
