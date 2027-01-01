# gct

gct is a set of small Go programs that protect, watch and log the HTTP services you run.

[Website](https://gct.mihavo.dev) | [Docs](https://gct.mintlify.site)

| Program | What it does |
| --- | --- |
| [Gate](https://gct.mintlify.site/gate) | Checks and limits requests, then forwards them to your services |
| [Issuer](https://gct.mintlify.site/issuer) | Exchanges a client's API key for a short-lived token |
| [Checker](https://gct.mintlify.site/checker) | Watches whether your services are up |
| [Tailer](https://gct.mintlify.site/tailer) | Shows several log files as one live stream |

The [dashboard](https://gct.mintlify.site/dashboard) is a read-only web app that shows the health of your services, what the gate does with their requests, and the latest log lines.

```mermaid
flowchart LR
    client[Client] -->|API key| issuer[Issuer]
    issuer -->|token| client
    client -->|request and token| gate[Gate]
    gate -->|public keys| issuer
    gate --> upstreams[Your services]
    checker[Checker] -->|target probes| upstreams
    gate -.->|health, optional| checker
    gate -.->|log file| tailer[Tailer]
    checker -.->|log file| tailer
    issuer -.->|log file| tailer
```

The gate and the issuer work together and share a Redis server. The checker and the tailer also work on their own.

To set up gct for your own services, look up a setting or fix a problem, see the [Docs](https://gct.mintlify.site).

## Quick start

The demo runs every program in front of six small test services. You need Docker with Compose, `curl` and `jq`, and free ports 3000, 8080, 9090 and 6379.

1. Start the demo:

   ```bash
   git clone https://github.com/mihavo/gct.git
   cd gct/examples/compose
   docker compose up --build -d
   ```

2. Create an API key for a client called `billing-service`:

   ```bash
   docker compose --profile tools build apikey
   API_KEY=$(docker compose run --rm -T apikey billing-service)
   ```

3. Exchange the key for a token, which lasts 10 minutes:

   ```bash
   TOKEN=$(curl -s -X POST -H "X-API-Key: $API_KEY" localhost:9090/token | jq -r .token)
   ```

4. Send a request through the gate:

   ```bash
   curl -H "Authorization: Bearer $TOKEN" localhost:8080/users/
   ```

The `users` service answers with the request it received. It includes `X-Client-Id: billing-service`, which the gate added.

Open `http://127.0.0.1:3000` to see the dashboard: the health of the six services, the gate's routes and the logs. It has no login, so whoever can open it can read the logs. In the demo only your own machine can.

Run `docker compose down` to stop the demo. The [full quick start](https://gct.mintlify.site/quickstart) has more to try, such as hitting the rate limit and stopping a service.

## Development

You need the Go version in [`go.mod`](go.mod). Run the tests from the root of the repository:

```bash
go test -race ./...
```

Each program has a small `main.go` in its own folder in `cmd/`, and a default config file in `configs/`. The rest of the Go code is in `internal/`. The dashboard is a web app of its own in `dashboard/`.
