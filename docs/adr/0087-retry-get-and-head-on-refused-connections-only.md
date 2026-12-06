# ADR-0087: Retry GET and HEAD on refused connections only

- Status: Accepted
- Date: 2026-12-06
- Component: gateway
- Related: [ADR-0084](0084-each-route-has-its-own-transport-with-a-header-timeout.md), [ADR-0086](0086-an-upstream-timeout-answers-504.md)

## Decision

The gateway retries a proxied request only when its method is `GET` or `HEAD`, it has no body, and the attempt failed because the upstream refused the connection. Every other request and every other failure gets a single attempt, as before.

## Rationale

No reason was stated for the method and failure rules. The choice was made when Michael was shown that a refused connection means nothing reached the upstream, while a timeout after sending means the upstream may already have acted on the request.

A request with a body gets one attempt because the first attempt reads the body, and the gateway has no way to produce a second copy. Michael asked to simplify the logic, which was confusing.

## Alternatives rejected

Retrying after a response header timeout. No reason was stated.

Retrying methods other than `GET` and `HEAD`. No reason was stated.

Replaying a request body through `GetBody` before each retry. Michael found the logic confusing. The requests that reach the gateway never have `GetBody` set, so the code would not run in production.

## Notes

A header timeout (504, ADR-0086) is not retried, so the retry rule leaves that answer unchanged.
