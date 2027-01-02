import { useEffect, useState } from "react"

const tickMs = 250

export function useNow(ticking: boolean) {
  const [now, setNow] = useState(() => performance.now())
  useEffect(() => {
    if (!ticking) {
      return
    }
    const timer = setInterval(() => setNow(performance.now()), tickMs)
    return () => clearInterval(timer)
  }, [ticking])
  return now
}

export function formatAge(milliseconds: number) {
  const seconds = Math.max(0, Math.floor(milliseconds / 1000))
  if (seconds < 60) {
    return `${seconds}s ago`
  }
  const minutes = Math.floor(seconds / 60)
  if (minutes < 60) {
    return `${minutes}m ago`
  }
  const hours = Math.floor(minutes / 60)
  return hours < 24 ? `${hours}h ago` : `${Math.floor(hours / 24)}d ago`
}

export function formatDuration(milliseconds?: number) {
  if (milliseconds === undefined) {
    return "-"
  }
  return milliseconds < 1000
    ? `${milliseconds}ms`
    : `${(milliseconds / 1000).toFixed(1)}s`
}

export function formatTime(time: number) {
  return new Date(time).toTimeString().slice(0, 8)
}

export function formatDateAndTime(time: number) {
  const date = new Date(time).toLocaleDateString("en-US", {
    month: "short",
    day: "numeric",
  })
  return `${date}, ${formatTime(time)}`
}

export function formatUtcDate(time: number) {
  return new Date(time).toLocaleDateString("en-US", {
    month: "short",
    day: "numeric",
    timeZone: "UTC",
  })
}

export function formatUtcWeekday(time: number) {
  return new Date(time).toLocaleDateString("en-US", {
    weekday: "short",
    month: "short",
    day: "numeric",
    timeZone: "UTC",
  })
}

export function formatUtcTime(time: number) {
  return `${new Date(time).toISOString().slice(11, 19)} UTC`
}

export function formatUtcDateAndTime(time: number) {
  return `${formatUtcDate(time)}, ${formatUtcTime(time)}`
}
