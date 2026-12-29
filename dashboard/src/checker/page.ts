import { CheckerPage } from "@/checker/CheckerPage"
import { CheckerIcon } from "@/components/icons"
import type { Page } from "@/pages"

export const checkerPage: Page = {
  id: "checker",
  name: "Checker",
  Icon: CheckerIcon,
  Content: CheckerPage,
}
