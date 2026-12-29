import type { ComponentProps, MouseEvent } from "react"
import { goTo } from "@/usePlace"

export function PageLink({
  href,
  ...props
}: ComponentProps<"a"> & { href: string }) {
  function follow(event: MouseEvent) {
    const { button, altKey, ctrlKey, metaKey, shiftKey } = event
    if (button === 0 && !altKey && !ctrlKey && !metaKey && !shiftKey) {
      event.preventDefault()
      goTo(href)
    }
  }

  return <a {...props} href={href} onClick={follow} />
}
