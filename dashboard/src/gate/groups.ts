import type { Route } from "@/gate/routes"
import { byName } from "@/names"

export function groupRoutes(routes: Route[]) {
  const sorted = routes.toSorted(byName)
  return [
    {
      title: "Needs attention",
      oldTitle: "Needed attention",
      routes: sorted.filter((route) => !isForwarded(route)),
    },
    {
      title: "Forwarding",
      oldTitle: "Were forwarding",
      routes: sorted.filter(isForwarded),
    },
  ].filter((group) => group.routes.length > 0)
}

export function isForwarded({ handling }: Route) {
  return handling === "forwarded"
}
