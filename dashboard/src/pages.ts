import type { ComponentType } from "react"
import { checkerPage } from "@/checker/page"
import { gatePage } from "@/gate/page"
import { tailerPage } from "@/tailer/page"

export type PageProps = { opened: URLSearchParams }

export type Page = {
  id: "checker" | "gate" | "tailer"
  name: string
  Icon: ComponentType
  Content?: ComponentType<PageProps>
}

export const pages: Page[] = [checkerPage, gatePage, tailerPage]

export function pageAt(pathname: string) {
  return pages.find(({ id }) => pathname === `/${id}`) ?? checkerPage
}

export function readSetUpPages() {
  const meta = document.querySelector<HTMLMetaElement>(
    "meta[name='set-up-pages']"
  )
  return ["checker", ...(meta?.content.split(" ") ?? [])]
}

export function whyClosed({ id, Content }: Page, setUp: string[]) {
  if (!Content) {
    return "Soon"
  }
  return setUp.includes(id) ? undefined : "Not set up"
}
