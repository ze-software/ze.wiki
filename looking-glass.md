> **Pre-Alpha.** This page describes behavior that may change.

The Looking Glass is the public, read-only side of Ze. It runs as a separate HTTP server on its own port, open by default, designed for IXPs and operators who want to expose their peer state and route table to the world without giving anyone access to the rest of the daemon. It serves HTTPS unless you turn TLS off, and an optional bearer token gates every route when you set one.

![Looking Glass peers](images/looking-glass-peers.png)

It serves both an HTMX web UI under `/lg/` and a Birdwatcher-compatible JSON API under `/api/looking-glass/`, so you can either point a browser at it or feed it to [Alice-LG](https://github.com/alice-lg/alice-lg).

## Configuration

```text
environment {
    looking-glass {
        enabled true;
        server main {
            ip   0.0.0.0;
            port 8443;
        }
    }
}
```

| Setting | Default | Description |
|---|---|---|
| `enabled` | `false` | Enable the looking glass server. |
| `server <name> { ip }` | `0.0.0.0` | Listen address. Set to `127.0.0.1` for local-only. |
| `server <name> { port }` | `8443` | Listen port. Must differ from the web UI port. |
| `tls` | `true` | Serve HTTPS. Certificates come from blob storage (`ze init`). Set `false` to serve plaintext, for example behind a proxy that terminates TLS. |
| `token` | (empty) | Bearer token. When set, every `/api/` and `/lg/` route needs `Authorization: Bearer <token>`. Empty leaves the Looking Glass open. |

When the `looking-glass` block is absent, the server does not start and no resources are consumed. Environment overrides exist for ad-hoc starts: `ze.looking-glass.listen=ip:port`, `ze.looking-glass.enabled=true`, `ze.looking-glass.tls=false`, `ze.looking-glass.token=<token>`.

### TLS is on by default

The Looking Glass binds `0.0.0.0` and publishes route data and session state, so it serves HTTPS unless you turn TLS off. Without blob storage there is no certificate. If you wrote `tls true`, Ze reports the error and does not start the Looking Glass. If you wrote nothing and took the default, Ze serves plaintext and prints a warning naming `ze init` as the remedy.

### The optional bearer token

A Looking Glass is normally public and read-only, so `token` is off by default. Set it and the check wraps the whole mux, so it gates every route. Ze compares the token constant-time over SHA-256 digests. A request with no token, a wrong token, or an `Authorization` header that is not `Bearer <token>` gets `401` and a `WWW-Authenticate: Bearer` header. The scheme match is case-insensitive per RFC 7235; the token itself stays case-sensitive.

## The web UI

The htmx UI lives at `https://<host>:<port>/lg/` (`http://` when you set `tls false`). It is a single-page tab layout with htmx fragment swaps. Two navigation tabs plus Help cover the operator's needs.

| Tab | URL | What it shows |
|---|---|---|
| Peers | `/lg/peers` | All peers with state, ASN names from Team Cymru, and route counts. Live SSE updates. |
| Search | `/lg/search` | Unified search by prefix, AS path pattern, or community. |

`/lg/lookup` is a legacy redirect to `/lg/search`.

Per-peer routes are reachable at `/lg/peer/{address}`, route detail at `/lg/route/detail`.

| Page | URL | What it does |
|---|---|---|
| Peer download | `/lg/peer/{address}/download` | Route download for a specific peer. |
| Events | `/lg/events` | SSE event stream for live updates. |
| Help | `/lg/help` | Help page. |

### How the pages are built

Every page and fragment is written in a `.templ` source and compiled to Go, and each view takes a typed struct rather than a `map[string]any`. A renamed field is a compile error, where the old engine rendered a blank panel and answered 200. The two SVG graph builders keep their markup in Go, because every attribute they write is a coordinate the layout pass computed.

htmx 4.0.0 is embedded, and the peers page also loads `hx-sse.min.js`, htmx 4's SSE extension. The peers stream sends unnamed messages: htmx 4 swaps an unnamed message and dispatches a named one as a DOM event that swaps nothing. An engine that cannot answer therefore reports in the table body, as its only row, because one stream carries one kind of message.

### When the engine cannot answer

A page says so rather than showing an empty result. The peers and search pages show a banner. The per-peer page, its download, the route detail and the graph answer 502 (the command failed) or 503 (the engine answered nothing usable) instead of a "not found" or an empty table. The message names the command and the kind of failure; the full reason is in the daemon log.

## The AS path topology graph

The graph at `/lg/graph?prefix=X` is rendered server-side as SVG, in pure Go, with no external dependencies. No GraphViz, no WASM, no JavaScript graph library. The layout is Sugiyama-inspired, left to right, with source ASes on the left and the origin on the right.

![Looking Glass route search](images/looking-glass-route-search.png)

A few details worth knowing.

| Feature | What it does |
|---|---|
| Server-side SVG | One round trip, no client-side rendering. |
| AS prepending | Consecutive duplicate ASNs collapse to one node. |
| Multi-path | Multiple AS paths to the same prefix render as a branching DAG. |
| Node cap | Graphs are limited to 100 nodes. |
| ASN labels | Each node shows the AS number and the organization name when the decorator is available. |

## Birdwatcher REST API

The looking glass exposes a Birdwatcher-compatible JSON API at `/api/looking-glass/`. Field names are `snake_case`, not Ze's standard `kebab-case`, because the Birdwatcher convention is snake.

The surface has a written specification: [Birdwatcher compatibility](https://github.com/ze-software/ze/blob/main/docs/architecture/api/birdwatcher-compat.md) states the endpoints, the envelope, the protocol object, the route object and every divergence in RFC 2119 terms. Upstream birdwatcher publishes no schema of its own, so every claim there about upstream behavior was established by reading `alice-lg/birdwatcher`'s source and names the function it came from.

| Endpoint | Description |
|---|---|
| `GET /api/looking-glass/status` | Router ID, version, uptime. |
| `GET /api/looking-glass/protocols/bgp` | Peer list with state and route counts. |
| `GET /api/looking-glass/protocols/bmp` | BMP-monitored peers (when BMP receiver enabled). |
| `GET /api/looking-glass/protocols/short` | Short protocol summary. |
| `GET /api/looking-glass/routes/protocol/{name}` | Routes from a named peer. |
| `GET /api/looking-glass/routes/bmp/{name}` | Routes from a specific BMP-monitored peer. |
| `GET /api/looking-glass/routes/peer/{peer}` | Routes by peer address. |
| `GET /api/looking-glass/routes/table/{family}` | Best routes by address family. URL-encode the `/` in the family. |
| `GET /api/looking-glass/routes/filtered/{name}` | Filtered routes per peer. |
| `GET /api/looking-glass/routes/export/{name}` | Exported routes per peer. |
| `GET /api/looking-glass/routes/noexport/{name}` | Non-exported routes per peer. |
| `GET /api/looking-glass/routes/count/protocol/{name}` | Route count per protocol. |
| `GET /api/looking-glass/routes/prefix` | Prefix lookup (via `?prefix=` query param). |
| `GET /api/looking-glass/routes/search?prefix=X` | Prefix lookup across all peers. |

### Per-peer fields

`/protocols/bgp` reports each peer's `state_changed` (the time of the last FSM transition) and `last_error`, alongside the per-peer route counts. The counts come from the `bgp-rib` plugin's Adj-RIB-In and Adj-RIB-Out sizes, merged into `show bgp summary`:

| Field | Meaning |
|---|---|
| `routes_received` | Adj-RIB-In size. Ze retains only accepted routes, so there is no distinct pre-policy received count. |
| `routes_imported` | Same as `routes_received` (the Adj-RIB-In size). |
| `routes_exported` | Adj-RIB-Out size (routes sent to the peer). |
| `routes_filtered` | Always `0`: Ze does not retain import-filtered routes (unlike BIRD's "import keep filtered"), so `/routes/filtered/{name}` also returns an empty list. |

Route counts are present only when the `bgp-rib` plugin is loaded.

### Protocol ids

Each protocol's id is the session's configured name, or its address when it has none. The per-protocol routes and count endpoints accept that id or the session's address, and query the RIB by address. An id that matches no session answers 404, `no BGP session is named "<id>"`, pointing at `GET /api/looking-glass/protocols/bgp` for the names. A session the engine lists with no address answers 502.

### Errors

An endpoint whose command fails answers 502, or 503 when the engine answered nothing usable, with a JSON `error` naming the command, for example `{"error":"show bmp peers: engine error"}` from `/protocols/bmp` on a daemon that runs no BMP. It never answers 200 with an empty result. The full reason is in the daemon log.

Point Alice-LG at this API and you have a turn-key looking glass with no extra software in the path.

```yaml
sources:
  - name: "Ze Router"
    type: birdwatcher
    birdwatcher:
      api: "https://ze-host:8443/api/looking-glass"
```

## BMP monitoring routes

When the [BMP receiver](bmp) is enabled, monitored routes from external routers appear in the looking glass under a separate "bmp" protocol namespace. These routes are visible through the `/api/looking-glass/protocols/bmp` and `/api/looking-glass/routes/bmp/{name}` endpoints but never enter best-path selection or the FIB.

BMP routes are kept separate from real BGP routes. `ze show bgp rib` excludes BMP-monitored routes; `ze show bmp rib` shows only BMP routes, and `ze show bgp rib protocol bmp peer <key>` shows one monitored peer's routes. The `{name}` parameter is the composite peer key in `<router>:<peer-address>` format.

The route lifecycle follows BMP protocol events: routes are injected from Route Monitoring messages, withdrawn on Peer Down, and fully cleared when a BMP session disconnects.

## Security

The looking glass is intended to be public. It is read-only, and open unless you set `token`, and the implementation acts like it.

Input validation uses character allowlists and length limits on every query parameter. The server emits the usual restrictive headers (`Content-Security-Policy: default-src 'self'`, `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`). HTML is rendered through templ, which escapes every interpolated value; the two SVG graph builders escape their labels themselves. The SSE connection limit is 100 concurrent clients. There are no direct RIB or plugin imports: all data is fetched through the command dispatcher, the same one the CLI uses.

`default-src 'self'` is what a browser applies to script here, because no `script-src` sits beside it. No page carries an inline handler or an inline script block, and a test refuses one in any `.templ` source of the package. That check was added after a shipped failure: the route table's graph-mode buttons carried an `onclick`, so the pressed button never gained its active class in any browser.

TLS uses TLS 1.2 minimum with the same certificate infrastructure as the web UI.

## See also

- [BMP](bmp) for BMP receiver and sender configuration.
- [Web UI](web-ui) for the authenticated, read-write surface.
- [REST API](rest-api) for the programmatic access path.
- [Public Looking Glass blueprint](public-looking-glass) for a complete deployment example.

> Adapted from [main/docs/guide/looking-glass.md](https://github.com/ze-software/ze/blob/main/docs/guide/looking-glass.md).
