> **Pre-Alpha.** This page describes behavior that may change.

The Looking Glass is the read-only BGP view of Ze. It runs as a separate HTTP server on its own port in one of three explicit authentication modes: `open` (public), `secret` (shared secret), or `user` (per-user AAA with RBAC). It serves HTTPS unless you turn TLS off where permitted, and lets IXPs and operators expose peer state and route tables without giving access to the read-write control plane.

![Looking Glass peers](images/looking-glass-peers.png)

It serves an HTMX web UI under `/lg/`, a Birdwatcher-compatible JSON API under `/api/looking-glass/`, and the RFC 8522 Looking Glass Command Set API under `/.well-known/looking-glass/v1/`, so you can point a browser at it, query it directly, or feed it to [Alice-LG](https://github.com/alice-lg/alice-lg).

## Configuration

Enabling the looking glass requires an explicit `auth-mode` (`open`, `secret`, or `user`; there is no default). This example names a certificate, so `lg-cert` must exist under `pki { certificate lg-cert { ... } }`. Leave the `certificate` line out to serve a self-signed one:

```text
environment {
    looking-glass {
        enabled     true;
        auth-mode   open;
        certificate lg-cert;
        server main {
            ip   0.0.0.0;
            port 8443;
            tls  true;
        }
        next-hop-range 198.51.100.0/24 {
            name ams-ix-lan;
        }
        next-hop-range 2001:db8:100::/64 {
            name ams-ix-lan;
        }
    }
}
```

| Setting | Default | Description |
|---|---|---|
| `enabled` | `false` | Enable the looking glass server. |
| `auth-mode` | *(required when enabled)* | `open` (public read-only), `secret` (`Authorization: Bearer <secret>`), or `user` (AAA login form + `ze-lg-session` cookie or HTTP Basic Auth). Omitting it is refused by `ze config validate`, commit, and reload (`config-lg-invalid`) and leaves the looking glass down at `ze start` (`doctor-service-not-started`). |
| `server <name> { ip }` | `0.0.0.0` | Listen address. Set to `127.0.0.1` for local-only. |
| `server <name> { port }` | `8443` | Listen port. Must differ from the web UI port. |
| `server <name> { tls }` | `true` | Serve HTTPS on this endpoint. Set `false` for plain HTTP where permitted (`open` mode, or loopback endpoints in `secret`/`user` modes). Non-loopback endpoints in `secret` or `user` mode require TLS. |
| `certificate` | (empty) | Name of a `pki { certificate <name> }` entry served on every HTTPS endpoint. Empty selects a self-signed ECDSA P-384 certificate in the live store. |
| `secret` | (empty) | Shared secret checked on `/api/`, `/lg/`, and `/.well-known/looking-glass/` when `auth-mode` is `secret`. Must be non-empty in `secret` mode and unset in `open` or `user` mode. |
| `allow-from`, `deny-from` | (none) | Source access lists: addresses, prefixes, `@<address-group>` references, or `none`. A refused client is closed before any reply and counted in `ze_lg_source_refused_total`. |
| `next-hop-range <range> { name }` | (none) | Operator name for a next-hop address range, shown beside matching next hops in tables and graphs. |

When the `looking-glass` block is absent, the server does not start and no resources are consumed. Environment overrides exist for ad-hoc starts: `ze.looking-glass.listen=ip:port`, `ze.looking-glass.enabled=true`, `ze.looking-glass.auth-mode=open|secret|user`, `ze.looking-glass.secret=<secret>`, and `ze.looking-glass.certificate=<name>`. No environment variable selects HTTP or HTTPS. Write `tls` inside each `server` entry.

### HTTP, HTTPS, and Certificates

Each `server` entry chooses HTTPS (`tls true`, the default) or plain HTTP (`tls false`). In `auth-mode open`, one looking glass can serve HTTP and HTTPS at the same time (including `/.well-known/looking-glass/`). In `auth-mode secret` or `auth-mode user`, every non-loopback endpoint requires TLS: both explicit `tls false` and storeless HTTP fallback are refused off loopback (`config-lg-invalid` on validate/reload; unsafe endpoints stay down at `ze start` while loopback endpoints still serve). Loopback plaintext (`127.0.0.1`, `::1`) remains permitted in all modes.

Changing `tls` on an entry, adding an entry, or removing one applies on reload without restarting Ze while `auth-mode` and `secret` stay unchanged. Changing `auth-mode` or `secret` on a running looking glass is refused pre-apply and requires restarting `ze`.

Set `certificate <name>` to serve a `pki { certificate <name> }` entry (leaf and intermediates) instead of a self-signed certificate. A named certificate comes from the `pki {}` container and needs no `database/` store.

- **Fail closed.** When a configured `certificate` cannot be presented, Ze never falls back to a self-signed certificate. At start, an undefined `environment looking-glass certificate` causes `ze start` to drop the `looking-glass` block in memory without rewriting the stored file, reporting `doctor-service-not-started`. Missing private key material or an unresolved `ze.looking-glass.certificate` leaves HTTPS endpoints down while permitted `tls false` endpoints continue serving, reported under `doctor-lg-tls-unservable` and `doctor-tls-reference`. Reloads with an unusable certificate are refused whole.
- **No store and default TLS.** Without a named `certificate` or a live store, an entry with `tls` unset falls back to plain HTTP in `auth-mode open` and warns (`doctor-lg-plain-http`); off loopback in `secret` or `user` mode, storeless HTTP fallback is refused (`config-lg-invalid`). An entry with explicit `tls true` stays down (`doctor-lg-tls-unservable`). An unparseable `ze.looking-glass.listen` leaves the looking glass off (`doctor-lg-listen-unreadable`).
- **Live rotation.** Renewing material under the same `pki certificate` name and reloading presents the new chain on the next TLS handshake without rebinding the socket.

### Next-hop range names

Define up to 256 `next-hop-range <range> { name <name>; }` entries to label next-hop IP addresses in route tables, route details, and next-hop or trace graphs (including `name=<name>` in text graph output). The range is a prefix (`198.51.100.0/24`), one address (`198.51.100.1`), or `@<name>` for every range of a `policy { address-group <name> }`. The entries may expand to at most 256 ranges.

- **Longest-prefix match.** When multiple nested ranges contain a next hop, the longest prefix wins.
- **Validation and reload.** Duplicate ranges, a prefix with host bits set, and IPv4-mapped IPv6 prefixes are refused at commit. Names allow 1 to 64 characters from `A-Z a-z 0-9 . _ -` starting with a letter or digit. Reload replaces the list live without rebinding the listener. Invalid ranges at startup start the looking glass without range names and report `doctor-service-not-started`.

### Authentication modes

- **`auth-mode open`**: Public read-only access with no login. Requests run under the shared read-only `api` identity.
- **`auth-mode secret`**: Requires `Authorization: Bearer <secret>` matching `environment looking-glass secret` (`ze.looking-glass.secret`), compared in constant time over SHA-256 digests. Missing or invalid credentials return HTTP `401` with `WWW-Authenticate: Bearer realm="looking glass"`.
- **`auth-mode user`**: Authenticates named accounts against Ze's live AAA chain (local users, TACACS+, RADIUS) with `Service: "looking-glass"` and enforces `system authorization login-service` sets:
  - **Browser login (`/lg/*`)**: Unauthenticated visits redirect (`303 See Other`, or `HX-Redirect` for HTMX) to `/lg/login?return_to=<sanitized>`. `POST /lg/login` issues an `HttpOnly`, `SameSite=Strict` `ze-lg-session` cookie (`Secure` on HTTPS); `POST /lg/logout` clears it.
  - **API and Basic Auth**: `/api/looking-glass/*`, `/.well-known/looking-glass/*`, and `/lg/*` accept either a valid `ze-lg-session` cookie or per-request HTTP Basic Auth. Missing or wrong credentials answer HTTP `401` with `WWW-Authenticate: Basic realm="looking glass"`.
  - **Per-command RBAC**: Every dispatched command is checked against the caller's authorization profile; denied commands return HTTP `403`. If `resolve cymru asn-name` is denied, the looking glass degrades cleanly to bare AS numbers.
  - **SSE revocation (`/lg/events`)**: Open streams for local users are re-checked continuously and close promptly when a user is removed, rotated, or excluded from `login-service`.
- **Refused-login rate limiting and audit**: In `secret` and `user` modes, failures write `auth-fail` audit entries under surface `looking-glass` (never logging secrets) and increment `ze_lg_login_refused_total`. After 10 failures per minute from one client, excess attempts return HTTP `429 Too Many Requests` with `Retry-After` and `Cache-Control: no-store`, and Ze reports `doctor-login-limited`. A client is one IPv4 address or one IPv6 `/64`. Logins still in progress count, and loopback is limited too.

## The web UI

The htmx UI lives at `https://<host>:<port>/lg/` (`http://` on an endpoint with `tls false`). It is a single-page tab layout with htmx fragment swaps. Two navigation tabs plus Help cover the operator's needs.

| Tab | URL | What it shows |
|---|---|---|
| Peers | `/lg/peers` | All peers with state, Last Change (`state-changed`), Drops (`connections-dropped`), Description (the peer's own `description` leaf, with group in tooltip and detail header), remote AS (Team Cymru AS name on hover), and route counts. Live SSE updates. |
| Search | `/lg/search` | Unified search by prefix, AS path pattern, or community. |

`/lg/lookup` is a legacy redirect to `/lg/search`.

Per-peer routes are reachable at `/lg/peer/{address}` (whose header adds `Last error` from `last-error`, `Last Change`, `Drops`, and `Group`), and route detail at `/lg/route/detail`.

| Page | URL | What it does |
|---|---|---|
| Peer download | `/lg/peer/{address}/download` | Route download for a specific peer. |
| Events | `/lg/events` | SSE event stream for live updates. |
| Help | `/lg/help` | Help page. |

### Route age and search syntax

Every route table (search results, per-peer routes, and expanded route detail) includes an **Age** column showing how long ago `bgp-rib` last stored a change to that route (with exact seconds in `data-seconds`). Routes with no recorded change time leave the cell empty rather than displaying `0`. Ages reset on daemon restart.

Prefix lookup distinguishes exact prefixes from bare IP addresses:

- **Prefix with length** (such as `10.0.0.0/8`) queries exact routes for that prefix (`show rib | limit protocol bgp | limit exact 10.0.0.0/8 | received`), clearing host bits first.
- **Bare IP address** (such as `10.1.2.3` or `2001:db8::1`) lists every covering route, most specific first per peer (`show rib | limit protocol bgp | limit covering 10.1.2.3 | received`).

AS-path search takes space-separated (or comma-separated) AS numbers in `[^] <asn> [<asn> ...] [$]` form:

- `65001 65002` matches `65001` directly followed by `65002` anywhere in the path.
- `^65001` anchors to the start of the path.
- `65001$` anchors to the origin AS at the end of the path.
- `^65010 65001$` matches the exact path.

### How the pages are built

Every page and fragment is written in a `.templ` source and compiled to Go, and each view takes a typed struct rather than a `map[string]any`. A renamed field is a compile error, where the old engine rendered a blank panel and answered 200. The SVG graph builders keep their markup in Go, because every attribute they write is a coordinate the layout pass computed.

htmx 4.0.0 is embedded, and the peers page also loads `hx-sse.min.js`, htmx 4's SSE extension. The peers stream sends unnamed messages. htmx 4 swaps an unnamed message and dispatches a named one as a DOM event that swaps nothing. An engine that cannot answer therefore reports in the table body, as its only row, because one stream carries one kind of message.

### When the engine cannot answer

A page says so rather than showing an empty result. The peers and search pages show a banner. The per-peer page, its download, the route detail, and the graph answer 502 (the command failed) or 503 (the engine answered nothing usable) instead of a "not found" or an empty table. Errors use a three-line format naming the command and failure kind, the reason, and the fix command:

```text
show bgp: engine error
the engine failed or refused this command, so there is no answer to show
fix: ze show log recent | limit level warn | limit component lg.server
```

## Topology graphs

The graph at `/lg/graph?prefix=X` is rendered server-side as SVG, in pure Go, with no external dependencies. No GraphViz, no WASM, and no JavaScript graph library are used. Three modes are available:

- **AS path** (default): Sugiyama-inspired left-to-right DAG from source ASes to origin AS. Consecutive prepended ASNs collapse to one node. Each AS shows `AS<n>` with its Team Cymru organization name on mouse-over.
- **Next hop** (`mode=nexthop`): Draws internal routers (`peer-type internal`) by session address and `next-hop-range` name (green for egress), and external peers (`peer-type external`) by dashed `AS<n>` boxes only, without exposing external peer addresses.
- **Trace** (`mode=trace`): Follows a prefix from each iBGP router through its BGP next hop until it exits the AS or originates locally, then shows the exit AS path to the origin AS. Internal routers appear by address and `next-hop-range` name, while external peers appear as dashed `AS<n>` boxes. One summary line per router below the graph states how each walk ended (exit, origin, loop, missing route, or ADD-PATH ambiguity), capped at 100 listed traces and 100 nodes. Add `&format=text` for machine-readable text output.

![Looking Glass route search](images/looking-glass-route-search.png)

## Birdwatcher REST API

The looking glass exposes a Birdwatcher-compatible JSON API at `/api/looking-glass/`. Field names are `snake_case`, not Ze's standard `kebab-case`, because the Birdwatcher convention is snake.

The surface has a written specification: [Birdwatcher compatibility](https://github.com/ze-software/ze/blob/main/docs/architecture/api/birdwatcher-compat.md) states the endpoints, the envelope, the protocol object, the route object, and every divergence in RFC 2119 terms. Upstream birdwatcher publishes no schema of its own, so every claim there about upstream behavior was established by reading `alice-lg/birdwatcher`'s source and names the function it came from.

| Endpoint | Description |
|---|---|
| `GET /api/looking-glass/status` | Router ID, version, start time, and last reload time. Answers 502 if any backing command fails. |
| `GET /api/looking-glass/protocols/bgp` | Peer list with state, `description`, and route counts. |
| `GET /api/looking-glass/protocols/bmp` | BMP-monitored peers (when BMP receiver enabled). |
| `GET /api/looking-glass/protocols/short` | Short protocol summary. |
| `GET /api/looking-glass/routes/protocol/{name}` | Routes from a named peer. |
| `GET /api/looking-glass/routes/bmp/{name}` | Routes from a specific BMP-monitored peer. |
| `GET /api/looking-glass/routes/peer/{peer}` | Routes by peer address. |
| `GET /api/looking-glass/routes/table/{family}` | Best routes by address family. URL-encode the `/` in the family. |
| `GET /api/looking-glass/routes/filtered/{name}` | Always an empty list (see `routes_filtered` below). |
| `GET /api/looking-glass/routes/export/{name}` | Exported routes per peer. |
| `GET /api/looking-glass/routes/noexport/{name}` | Non-exported routes per peer. |
| `GET /api/looking-glass/routes/count/protocol/{name}` | Route count per protocol. |
| `GET /api/looking-glass/routes/prefix` | Exact prefix or covering bare-IP lookup (via `?prefix=`). |
| `GET /api/looking-glass/routes/search?prefix=X` | Exact prefix or covering bare-IP lookup across all peers. |

### Per-peer and route fields

`/protocols/bgp` reports each peer's `description` (from the peer's own `description` leaf), `state_changed`, `last_error`, `routes_counts_available`, and per-peer route counts:

| Field | Meaning |
|---|---|
| `routes_received` | Routes the peer sent, counted by the session before import policy. |
| `routes_imported` | Routes accepted after import policy, so it can be lower than `routes_received`. |
| `routes_exported` | Adj-RIB-Out size (routes sent to the peer). |
| `routes_filtered` | Always `0`, and `/routes/filtered/{name}` returns an empty list. The rejected routes Ze retains for route-server clients are not reported here: read them with `show rib bgp \| adj-rib-in`. |
| `routes_counts_available` | `true` when the counts were supplied. `false` when `bgp-rib` is absent, when the peer has no session, or for BMP peers. Clients check this flag before treating `0` as zero routes. |

Every route object includes `age` (whole seconds since last change) and `age_available`. Received routes (`routes/protocol/{name}`, `routes/peer/{peer}`, `routes/prefix`, `routes/search`) return `age_available: true` when a change time exists. Exported routes and best-path table routes return `age: 0` and `age_available: false`.

### Protocol ids

Each protocol's id is the session's configured name, or its address when it has none. The per-protocol routes and count endpoints accept that id or the session's address, and query the RIB by address. An id that matches no session answers 404, `no BGP session is named "<id>"`, pointing at `GET /api/looking-glass/protocols/bgp` for the names. A session the engine lists with no address answers 502.

### Errors

An endpoint whose command fails answers 502, or 503 when the engine answered nothing usable, with a JSON `error` carrying the same three-line format as the web pages (command and failure kind, reason, and `fix:`). It never answers 200 with an empty result.

Point Alice-LG at this API when running in `auth-mode open`:

```yaml
sources:
  - name: "Ze Router"
    type: birdwatcher
    birdwatcher:
      api: "https://ze-host:8443/api/looking-glass"
```

Alice-LG does not send `Authorization: Bearer` headers, so `auth-mode secret` is not supported with Alice-LG; in `auth-mode user`, HTTP Basic credentials must be placed in the `api` URL.

## RFC 8522 Looking Glass Command Set API

The looking glass implements the [RFC 8522](https://www.rfc-editor.org/info/rfc8522) Looking Glass Command Set under `/.well-known/looking-glass/v1/`. Every response uses JSend JSON (`status` of `"success"`, `"fail"`, or `"error"`).

| Endpoint | Requirement | Description |
|---|---|---|
| `GET /.well-known/looking-glass/v1/ping/{host}` | Mandatory | Runs `show ping` from the router and returns RTT statistics and output. |
| `GET /.well-known/looking-glass/v1/traceroute/{host}` | Optional | Runs `show traceroute` from the router. |
| `GET /.well-known/looking-glass/v1/show/route/{addr}` | Mandatory | Queries the routing table for a prefix (`show route \| limit prefix <cidr>`) or for the route an address uses. |
| `GET /.well-known/looking-glass/v1/show/bgp/{addr}` | Optional | Queries received BGP routes for a prefix or covering address. |
| `GET /.well-known/looking-glass/v1/show/bgp/summary` | Optional | Returns BGP peer summary (`show bgp`). |
| `GET /.well-known/looking-glass/v1/show/bgp/neighbors/{addr}` | Optional | Returns BGP peer details (`show bgp peer \| limit ip <addr>`). |
| `GET /.well-known/looking-glass/v1/routers` | Mandatory | Lists the router available on this looking glass. |
| `GET /.well-known/looking-glass/v1/routers/{number}` | Mandatory | Returns router details (`id`, `name`, `format`, `vendor`, `autonomous_system`). |
| `GET /.well-known/looking-glass/v1/cmd` | Mandatory | Lists all supported commands and their URI templates. |

By default every looking-glass entry serves `/.well-known/looking-glass/` over HTTPS (`tls` defaults to `true`). In `auth-mode open`, an entry with `tls false` (or storeless HTTP fallback) also serves `/.well-known/looking-glass/` over plain HTTP; in `secret` and `user` modes, non-loopback endpoints require TLS. Requests are rate-limited per client IP at 60 requests per minute, answering JSend HTTP `400` on rate limits and non-canonical well-known paths. Supported query parameters are `protocol`, `router`, `routerindex`, `random`, `vrf`, `runtime` (seconds, default 30, `0` disables), and `format` (`text/plain` or `application/json`).

## BMP monitoring routes

When the [BMP receiver](bmp) is enabled, monitored routes from external routers appear in the looking glass under a separate "bmp" protocol namespace. These routes are visible through the `/api/looking-glass/protocols/bmp` and `/api/looking-glass/routes/bmp/{name}` endpoints but never enter best-path selection or the FIB.

BMP routes are kept separate from real BGP routes. `ze show rib bgp` excludes BMP-monitored routes; `ze show rib bmp` shows only BMP routes, and `ze cli -c "show rib bmp | limit peer <key>"` shows one monitored peer's routes. The `{name}` parameter is the composite peer key in `<router>:<peer-address>` format.

The route lifecycle follows BMP protocol events: routes are injected from Route Monitoring messages, withdrawn on Peer Down, and fully cleared when a BMP session disconnects.

## Security

The looking glass is always read-only and requires an explicit `auth-mode` (`open`, `secret`, or `user`). Non-loopback endpoints in `secret` and `user` modes require TLS, refused logins are audited and rate-limited (10 failures per minute per client with HTTP `429`, `Retry-After`, and `Cache-Control: no-store`), and `auth-mode user` enforces per-command RBAC and live `/lg/events` SSE revocation. Use `allow-from` and `deny-from` to limit which addresses can connect at all.

Input validation uses character allowlists and length limits on every query parameter. The server emits restrictive headers (`Content-Security-Policy: default-src 'self'`, `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`). HTML is rendered through templ, which escapes every interpolated value; the two SVG graph builders escape their labels themselves. The SSE connection limit is 100 concurrent clients. There are no direct RIB or plugin imports: all data is fetched through the command dispatcher, the same one the CLI uses.

`default-src 'self'` is what a browser applies to script here, because no `script-src` sits beside it. No page carries an inline handler or an inline script block, and a test refuses one in any `.templ` source of the package. That check was added after a shipped failure: the route table's graph-mode buttons carried an `onclick`, so the pressed button never gained its active class in any browser.

An HTTPS endpoint uses TLS 1.2 minimum with `X25519MLKEM768`, P-384, P-521, X25519, and P-256 curve preferences. The looking glass reads its own `certificate` leaf against the same PKI store the web UI uses, and serves a self-signed ECDSA P-384 certificate when that leaf is unset.

## See also

- [BMP](bmp) for BMP receiver and sender configuration.
- [Web UI](web-ui) for the authenticated, read-write surface.
- [REST API](rest-api) for the programmatic access path.
- [Public Looking Glass blueprint](public-looking-glass) for a complete deployment example.

> Adapted from [main/docs/guide/looking-glass.md](https://github.com/ze-software/ze/blob/main/docs/guide/looking-glass.md).
