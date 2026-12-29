import { Activity, useState } from "react"
import { NothingToShow, PagePanel } from "@/components/PagePanel"
import { Rail } from "@/components/Rail"
import { pages, readSetUpPages, whyClosed } from "@/pages"
import { usePlace } from "@/usePlace"

export function App() {
  const [setUp] = useState(readSetUpPages)
  const { page, openings } = usePlace()
  const closed = whyClosed(page, setUp)
  return (
    <div className="flex h-full min-w-[1080px]">
      <Rail current={page} setUp={setUp} />
      {pages.map(({ id, Content }) => {
        const opened = openings[id]
        return (
          Content &&
          opened &&
          setUp.includes(id) && (
            <Activity key={id} mode={id === page.id ? "visible" : "hidden"}>
              <Content opened={opened} />
            </Activity>
          )
        )
      })}
      {closed && (
        <PagePanel name={page.name} header={null}>
          <NothingToShow>{closed}</NothingToShow>
        </PagePanel>
      )}
    </div>
  )
}
