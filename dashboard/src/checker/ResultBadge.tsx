import { Badge } from "@/components/ui/badge"

type ResultBadgeProps = {
  id?: string
  result: string
  status?: number
  old: boolean
}

export function ResultBadge({ id, result, status, old }: ResultBadgeProps) {
  return (
    <Badge id={id} variant={variantOf(result, old)}>
      {status === undefined ? result : `${result} ${status}`}
    </Badge>
  )
}

function variantOf(result: string, old: boolean) {
  if (result === "OK") {
    return "ghost"
  }
  if (result === "PENDING") {
    return "outline"
  }
  return old ? "old" : "secondary"
}
