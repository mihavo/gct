# gct

The language of gct: a gate that routes and protects traffic to upstreams, a checker that watches whether targets are up, and a tailer that shows what both are doing.

## Routing

**Gate**:
The program that stands between **Clients** and **Upstreams**. It forwards each request to the **Upstream** of the matching **Route**, or answers it itself.
_Avoid_: Gateway, proxy

**Route**:
A named path prefix whose requests all go to one **Upstream**.
_Avoid_: Location, path

**Upstream**:
What a **Route** forwards its requests to, made up of one or more **Upstream Instances** that can each answer the same requests.
_Avoid_: Backend, service

**Upstream Instance**:
One running copy of an **Upstream**, reached at its own address.
_Avoid_: Upstream (for a single address), node, replica

**Breaker Probe**:
The single **Client** request a half-open breaker lets through to decide whether it closes or opens again.
_Avoid_: Trial request, probe (unqualified)

**Request Handling**:
What the **Gate** does with the next request for a **Route**: **Forwarded**, **Turned Away**, **Testing** or **Ready to Test**.
_Avoid_: Outcome, route state, status

**Forwarded**:
Said of a **Route** whose requests go to its **Upstream**.
_Avoid_: OK, passing

**Turned Away**:
Said of a **Route** whose requests the **Gate** answers itself, because the route is **Unhealthy** or its breaker is open.
_Avoid_: Blocked, denied, rate limited

**Ready to Test**:
Said of a **Route** whose breaker has been open long enough, so that the next request becomes the **Breaker Probe**.
_Avoid_: Waiting, half-open

**Testing**:
Said of a **Route** whose breaker is half-open.
_Avoid_: Probing, retrying

## Health

**Target**:
A named address the checker watches. It can be an **Upstream Instance**, but it doesn't have to belong to any **Route**.
_Avoid_: Upstream, service, endpoint

**Target Probe**:
One request the checker sends to a **Target** to see whether it is up.
_Avoid_: Check, health check, retry, probe (unqualified)

**Healthy**:
Said of a **Target** that a good **Target Probe** has confirmed is up, and that has not become **Unhealthy** since.
_Avoid_: OK, alive

**Unhealthy**:
Said of a **Target** whose latest **Target Probes** have failed enough times in a row.
_Avoid_: Down, dead, failed

**Unknown**:
Said of a **Target** that is not yet **Healthy** or **Unhealthy**, and of a **Route** that no recent health is available for.
_Avoid_: Pending, missing

**Probe Result**:
How one **Target Probe** ended, such as the expected answer, a wrong status or a timeout. It is not the **Target**'s health, which can take several of them to change.
_Avoid_: Outcome, status, health

**Stale**:
Said of the checker's **Probe Results** as a whole when no new one has arrived for any **Target** for too long, so they no longer count as current.
_Avoid_: Outdated, expired, **Unknown** (which is about one **Target** or **Route**)

**History**:
The record of when each **Target** was **Healthy** or **Unhealthy**, and when that isn't known because of **No Data** or because the checker was **Not Running**.
_Avoid_: Log, past results, status history

**Uptime**:
The share of a period in which a **Target** was **Healthy**, not counting the time with **No Data** or with the checker **Not Running**.
_Avoid_: Availability, success rate

**Outage**:
A stretch of time in which a **Target** was **Unhealthy** without a break.
_Avoid_: **Incident** (which can have several), downtime

**Incident**:
One or more **Outages** that started close together, shown as one.
_Avoid_: **Outage** (which is about one **Target**), alert

**No Data**:
Said of time in the **History** in which the checker was running, but a **Target**'s health wasn't known, or that is no longer kept.
_Avoid_: Gap, **Not Running**, **Unknown** (which is about a **Target**'s health now), **Stale**

**Not Running**:
Said of time in the **History** in which the checker itself was stopped or asleep.
_Avoid_: Offline, down, **No Data**

**Dashboard**:
The read-only web app that shows a person the health and latest **Probe Result** of every **Target**, the **Request Handling** of every **Route**, and the latest **Lines** of every **Source**.
_Avoid_: Web view, frontend, UI

## Logs

**Source**:
A named log file the tailer follows.
_Avoid_: Input, stream, program

**Line**:
One line of text from a **Source**, numbered in the order the tailer read it.
_Avoid_: Entry, event, message

**Round**:
The table of every **Target**'s latest **Probe Result** that the checker writes at each interval. In the log it is several **Lines**.
_Avoid_: Table, cycle, batch

## Clients

**Client**:
The named holder of an API key, which sends requests through the **Gate**.
_Avoid_: Identity, caller, user

**Caller**:
An IP address that requests come from, which the rate limiter counts. One **Client** can be several **Callers**, and several **Clients** can share one.
_Avoid_: Client, IP
