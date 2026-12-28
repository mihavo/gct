export function parseCheckerUrl(value: string | undefined): URL {
  if (!value) {
    throw new Error("CHECKER_URL is not set")
  }
  const url = URL.parse(value)
  const isAddress =
    url !== null &&
    (url.protocol === "http:" || url.protocol === "https:") &&
    url.href === `${url.origin}/`
  if (!isAddress) {
    throw new Error(
      "CHECKER_URL must be the checker's address without a path, such as http://localhost:9091"
    )
  }
  return url
}
