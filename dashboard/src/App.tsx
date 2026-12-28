import { CheckerPage } from "@/checker/CheckerPage"
import { Rail } from "@/components/Rail"

export function App() {
  return (
    <div className="flex h-full min-w-[1080px]">
      <Rail />
      <CheckerPage />
    </div>
  )
}
