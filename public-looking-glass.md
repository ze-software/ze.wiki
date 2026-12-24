> **Pre-Alpha.** This page describes behavior that may change. Not for production use.

Stand up a public Looking Glass for your AS. The goal is that your peers, your customers, and the general public can query your route table, see your peer state, and read your AS path topology graph, without logging in and without being able to mutate anything.

The Looking Glass is a separate HTTP server inside Ze. Enabling it requires an explicit `auth-mode` (`open`, `secret`, or `user`; there is no default). This blueprint configures `auth-mode open` to expose both an htmx web UI and a Birdwatcher-compatible JSON API that Alice-LG can consume.

## Configuration

```text
system {
    host    lg-01;
    domain  as30740.net;
}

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
    }
}
```

`lg-cert` must exist under `pki { certificate lg-cert { ... } }`, or Ze refuses the configuration. Leave the `certificate` line out to start with a self-signed certificate.

That is the whole Looking Glass block. The Looking Glass reads from the same BGP state as the rest of the daemon, so it shows whatever your peers have told you, exactly as your BGP RIB sees it.

`tls true` inside `server main` is the default, so the line above is written for clarity rather than for effect. Set `tls false` inside a `server` block when a reverse proxy terminates TLS for you.

Set `certificate <name>` to serve a `pki { certificate <name> }` entry (leaf and intermediates) directly from Ze, with live rotation on reload and fail-closed behavior if the named entry is unusable. Without a `certificate` leaf, Ze generates an ECDSA P-384 self-signed certificate in its live store (`ze init`). Without a `certificate` leaf or a live store, a `server` block with explicit `tls true` stays down (`doctor-lg-tls-unservable`), while one with `tls` unset in `auth-mode open` serves plain HTTP and warns (`doctor-lg-plain-http`). For a public deployment, configure a real certificate in `pki` or terminate TLS in front of Ze with a reverse proxy (nginx, Caddy, haproxy) that proxies `/lg/` and `/api/looking-glass/`.

If you want the Looking Glass gated instead of public, choose `auth-mode secret` with `secret <secret>` (`Authorization: Bearer <secret>`), or `auth-mode user` for per-user AAA login (`/lg/login` session cookie or HTTP Basic Auth with per-command RBAC). Non-loopback endpoints in `secret` or `user` mode require TLS. Leave `auth-mode open` for a genuinely public deployment, which is what this page describes.

## Exposing it

The Looking Glass listens on the IP and port you configure. To expose it publicly, either:

1. Bind directly to a public interface (`ip 0.0.0.0` plus a firewall rule opening the port).
2. Bind to `127.0.0.1` and put a reverse proxy in front.

Option 2 is what most deployments pick because it lets you terminate TLS, add rate limiting, and put the Looking Glass on port 443 alongside other web services.

## Reverse proxy example (nginx)

The `proxy_pass` lines below speak `http://`, so set `tls false` inside `server main` for this shape. Leave the default `tls true` and the upstream is HTTPS, which needs `proxy_pass https://127.0.0.1:8443` instead.

```nginx
server {
    listen 443 ssl http2;
    server_name lg.as30740.net;

    ssl_certificate     /etc/letsencrypt/live/lg.as30740.net/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/lg.as30740.net/privkey.pem;

    location /lg/ {
        proxy_pass       http://127.0.0.1:8443;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header X-Forwarded-Proto https;
    }

    location /api/looking-glass/ {
        proxy_pass       http://127.0.0.1:8443;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header X-Forwarded-Proto https;
    }

    location = / {
        return 302 /lg/peers;
    }
}
```

## Verifying

The web UI lives at `/lg/`. Two tabs plus Help:

- `/lg/peers`: every peer with state, Last Change, Drops, Description (with group in the tooltip and detail header), remote AS (with Team Cymru AS name on hover), and route counts. Clicking a peer opens per-peer routes with `Last error` in the header.
- `/lg/search`: unified search by exact prefix (such as `10.0.0.0/8`), covering bare IP address (such as `8.8.8.8`), AS path pattern (`^` start and `$` origin anchors), or community, with route Age and inline topology graphs. Three graph modes are available: **AS path**, **Next hop**, and **Trace** (which walks iBGP routers through BGP next hops to the exit AS path).

`/lg/lookup` is a legacy redirect to `/lg/search`.

The Birdwatcher API lives at `/api/looking-glass/`. Test it with curl:

```bash
curl -s https://lg.as30740.net/api/looking-glass/status
curl -s https://lg.as30740.net/api/looking-glass/protocols/bgp
curl -s 'https://lg.as30740.net/api/looking-glass/routes/search?prefix=8.8.8.8'
```

The API returns `snake_case` field names (Birdwatcher convention), not Ze's usual `kebab-case`.

## Alice-LG integration

Point Alice-LG at the Birdwatcher API and you get a turn-key multi-router Looking Glass.

```yaml
sources:
  - name: "AS30740 Edge"
    type: birdwatcher
    birdwatcher:
      api: "https://lg.as30740.net/api/looking-glass"
```

Alice-LG handles the user-facing UI; Ze handles the data.

## What to expose, what not to

A few things are worth not publishing.

**Do not expose the SSH CLI publicly.** That is the read-write, authenticated control plane. Put it behind a jump host or a VPN. The Looking Glass exists precisely so you do not need to.

**Do not expose the authenticated web UI on the same port.** The authenticated web UI is a different HTTP server inside Ze, on a different port. Make sure the reverse proxy only exposes `/lg/` and `/api/looking-glass/`, not `/config/` or `/admin/`.

**Be careful about what your communities reveal.** The Looking Glass shows the communities on every route. If you use communities for internal signalling (geographic tagging, customer identity, traffic engineering), that information is visible to anyone who looks. Most operators accept this because the communities are usually public anyway.

## What could go wrong

**Certificate mismatch.** Using the self-signed cert in production breaks browser trust. Use a real certificate from the start.

**SSE flood.** Every open `/lg/peers` tab opens an SSE connection for live updates. The server caps at 100 concurrent SSE clients. If you expect more, either scale out behind a load balancer or disable the SSE feature in the reverse proxy.

**ASN name decorator.** The Team Cymru decorator queries DNS on every peer. If your DNS resolver is slow or the cache is cold, page loads are slow. Tune `environment { dns { cache-size cache-ttl } }` if this hurts.

**Rate limiting.** The RFC 8522 endpoint rate-limits at 60 requests per minute per client IP (and refused logins in `secret`/`user` modes are rate-limited at 10 per minute), while `/lg/` and `/api/looking-glass/` in `open` mode do not rate-limit general queries. A reverse proxy with `limit_req` or similar is the right place to protect those routes against abuse. Prefix lookups are relatively cheap; AS path graph rendering is more expensive.

## See also

- [Looking Glass reference](looking-glass) for the full interface reference.
- [System configuration](system) for the `looking-glass` block.

> Adapted from [main/docs/guide/looking-glass.md](https://github.com/ze-software/ze/blob/main/docs/guide/looking-glass.md).
