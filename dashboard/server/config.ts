import { isIP } from "node:net"

export function parseCheckerUrl(value: string | undefined): URL {
  if (!value) {
    throw new Error("CHECKER_URL is not set")
  }
  return parseAddress("CHECKER_URL", value, "checker", 9091)
}

export function parseGateUrl(value: string | undefined): URL | undefined {
  return value ? parseAddress("GATE_URL", value, "gate", 9092) : undefined
}

export function parseTailerUrl(value: string | undefined): URL | undefined {
  return value ? parseAddress("TAILER_URL", value, "tailer", 9093) : undefined
}

function parseAddress(
  variable: string,
  value: string,
  program: string,
  examplePort: number
) {
  const url = URL.parse(value)
  const isAddress =
    url !== null &&
    (url.protocol === "http:" || url.protocol === "https:") &&
    url.href === `${url.origin}/`
  if (!isAddress) {
    throw new Error(
      `${variable} must be the ${program}'s address without a path, such as http://localhost:${examplePort}`
    )
  }
  return url
}

export function parseHost(value: string | undefined): string {
  const host = value || "127.0.0.1"
  if (!isIP(host)) {
    throw new Error("HOST must be an IP address, such as 127.0.0.1")
  }
  return host
}
