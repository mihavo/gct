import { TailerIcon } from "@/components/icons"
import type { Page } from "@/pages"
import { TailerPage } from "@/tailer/TailerPage"

export const tailerPage: Page = {
  id: "tailer",
  name: "Tailer",
  Icon: TailerIcon,
  Content: TailerPage,
}
