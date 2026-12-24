> **Pre-Alpha.** This page describes behavior that may change.

Ze includes a native L2TPv2 (RFC 2661) LNS/LAC implementation for use as a BNG (Broadband Network Gateway) component. It terminates L2TP tunnels over UDP, runs PPP negotiation (LCP, authentication, IPCP/IPv6CP), assigns peer IPs, and hands the kernel data plane to the `l2tp_ppp` module via netlink. Subscriber routes are tracked for redistribution into BGP.

The reliable delivery engine supports control message priority: Hello keepalives and StopCCN teardowns are sent ahead of bulk ICRQ/ICRP session-setup traffic, preventing tunnel liveness issues under high session churn.

## Configuration

```text
l2tp {
    enabled true;
    shared-secret <secret>;       # CHAP-MD5 tunnel auth (RFC 2661 S4.2)
    auth-method chap-md5;          # PPP Auth-Protocol first advertised
    allow-no-auth false;           # explicit opt-in required for no-auth
    mru 1500;                     # session limit, 68 to 1500; IPv6 needs 1280
    authentication { allow [ chap-md5 ]; } # explicit CHAP-only policy
    proxy-lcp accept;              # LNS: accept the LAC's proxy LCP, or renegotiate
    hello-interval 60;             # seconds of peer silence before HELLO
    hello-retries 2;               # unanswered HELLO intervals before teardown (0 disables)
    max-retransmit 5;              # retransmissions before an unacknowledged tunnel is cleared
    max-tunnels 1024;              # 0 = unbounded (16-bit ceiling)
    max-sessions 1024;             # per-tunnel, 0 = unbounded
}

environment {
    l2tp {
        server main {
            ip 0.0.0.0;
            port 1701;
        }
    }
}
```

Presence of `l2tp {}` with any content implies the subsystem is enabled. Set `enabled false` to disable explicitly.

`environment l2tp` also takes `allow-from` and `deny-from`, which choose the sources that may open a tunnel. A refused packet is dropped silently and counted in `ze_l2tp_source_refused_total`; tunnels already established are not affected. See the [source access lists guide](source-access-lists).

L2TP programs Linux kernel L2TP/PPP devices only. When an active listener (`environment l2tp server`) is configured and `l2tp enabled` is not `false`, `ze config validate`, commit, reload, and daemon start refuse the configuration under `interface backend vpp` (and `ze doctor` reports `doctor-dataplane-mismatch`) with the fix `set interface backend kernel`. An `l2tp` block that holds shared subscriber authentication or address-pool settings for PPPoE with no L2TP listener stays accepted under `vpp`.

Ended sessions keep their `max-sessions` slot until Ze confirms kernel and PPP cleanup, and tunnels holding such sessions keep their `max-tunnels` slot. If cleanup stalls and fills the limit, new calls receive CDN Result Code 4 and `ze doctor` reports `doctor-ppp-cleanup`.

`shared-secret` also reveals LAC hidden AVPs (RFC 2661 Section 4.3) using the tunnel secret and the preceding Random Vector. If a hidden AVP cannot be revealed, Ze logs `hidden AVP left hidden` with the reason and fix, refuses mandatory hidden AVPs (CDN or StopCCN), ignores optional ones, and reports `doctor-l2tp-hidden-avp-unrevealed` (rate-limited to once per minute per peer).

`max-retransmit` is the number of retransmissions of an unacknowledged control message before the tunnel and all its sessions are cleared (RFC 2661 Section 5.8 recommends 5 and asks for it to be configurable). The first retransmission waits 1 second and each later one doubles the wait up to 16 seconds, so each retransmission above the default adds 16 seconds to the time a silent tunnel takes to clear.

`mru` counts PPP Information-field octets and defaults to 1500. It limits both the receive MRU Ze requests in LCP and the session's transmit MTU. Ze transmits at most the smaller of this admitted limit and the peer's negotiated receive MRU, including omitted-MRU and accepted proxy sessions. An omitted peer option means a peer receive MRU of 1500; it does not raise the local transmit cap. A smaller request does not reduce receive capacity: Ze still accepts a full 1500-octet Information field.

### LCP retransmission limits

```text
l2tp {
    lcp {
        restart-timer 3000;      # milliseconds, 100..60000
        max-terminate 2;         # transmissions, including the first
        max-configure 10;        # transmissions without a valid reply
        max-failure 5;           # Naks before rejecting unacceptable options
    }
}
```

The `lcp` settings control RFC 1661 retransmission on local PPP sessions, and the PPPoE access concentrator shares them and their defaults. Each limit accepts 1 through 255. The Restart timer is restarted by each Configure-Request or Terminate-Request transmission, and by the Zero-Restart-Count action after the peer stops LCP. A silent peer receives exactly `max-configure` requests before negotiation ends; the defaults give a 30-second budget. `max-failure` counts Configure-Naks sent since the last Configure-Ack: after that many, further unacceptable peer options are rejected with their original bytes. An accepted proxy LCP starts already Opened and sends no initial requests, and keeps the configured budget for a later peer-triggered renegotiation.

A responding peer can renew the request budget with valid negotiation replies, so each LCP negotiation also has a convergence deadline of twice the Restart timer times `max-configure`, 60 seconds at the defaults. A new negotiation after Opened gets a new deadline; replies within one negotiation do not extend it.

The supported configuration range is 68..1500. IPv6CP is enabled by default and requires a configured MRU of at least 1280. For an IPv4-only MRU smaller than 1280, explicitly set `l2tp ncp enable-ipv6cp false`. If the peer negotiates a receive MRU below 1280, Ze retains supported IPv4 service but withholds IPv6 negotiation and addresses; an IPv6-only session with an unsupported size fails.

## Originating tunnels (LAC / initiator)

L2TP previously only answered tunnels (the LNS role). It can now also originate them (the LAC / initiator role). It implements the initiator half of the L2TPv2 control channel: it encodes the request messages it previously only parsed (SCCRQ, SCCCN, ICRQ, ICCN, OCRQ) and parses the replies it previously only encoded (SCCRP, ICRP, OCRP). A dial sends SCCRQ, completes the SCCRP handshake with mutual CHAP-MD5, and adopts the tunnel ID the peer assigns in its SCCRP as the tunnel ID of every message it sends afterwards.

A `remote` list under `l2tp {}` declares dial targets. Declaring a remote grants no dial by itself: an operator command (RPC) or a PPPoE relay binding drives the actual dial.

```text
l2tp {
    enabled true;
    remote lns-retail {
        address 203.0.113.10;   # control-plane IP to dial (SCCRQ destination)
        port 1701;              # remote UDP port (default 1701)
        shared-secret <secret>; # per-remote CHAP-MD5 (empty = no Challenge)
        outgoing-calls true;    # permit `request l2tp outgoing-call` to this remote
    }
    relay internet {            # PPPoE Service-Name -> L2TP incoming call (LAC)
        remote lns-retail;      # must reference an l2tp/remote above
    }
}
```

### Outgoing call

Place an LNS-side outgoing call (RFC 2661 S10.4) with:

```text
request l2tp outgoing-call remote lns-retail called <number>
```

A dialed tunnel sends from an L2TP listener socket, so the listener's `ip` is the tunnel's source address (RFC 2661 Section 8.1 keeps addresses and ports static for the life of the tunnel). Each dial, from this command or from a relay, picks a bound `environment l2tp server` listener that reaches the remote's IP family and scope: a loopback remote prefers a same-family loopback listener and falls back to a non-loopback listener of that family, while an off-host remote requires a non-loopback listener of the same family. `ze config validate`, startup, and reload all enforce this reachability check (reload refuses the change and keeps the running configuration). The error names the remote, the listener, and the fix: bind `environment l2tp server <name> ip` to an address that reaches the remote, or to the wildcard of its family (`0.0.0.0` or `::`). A listener is bound only at start, so after a reload that moves it, a dial asks for a restart.

The command dials the remote if no tunnel is up, sends an OCRQ, and blocks until the call establishes (returning the local and remote session IDs) or fails. On failure it reports the cause and, when known, the RFC 2661 Result Code: tunnel auth reject, tie-breaker loss, peer CDN, or timeout. The remote must have `outgoing-calls true`.

### Relay binding

The `relay` binding is the LAC path: a PPPoE subscriber whose Service-Name matches is relayed into an L2TP incoming call (ICRQ) toward the bound remote instead of terminating PPP locally. The binding key is the PPPoE Service-Name (empty string matches a subscriber that requests no specific service), and `remote` must name a declared `l2tp/remote`. See [PPPoE](pppoe) for the subscriber-side view.

The end-to-end proof of the relay data path is the topology scenario `access-up` (`./le test integration interop-topology scenario access-up`): a Ze CPE dials with no Service-Name, a Ze LAC relays it with `relay ""` to a Ze LNS, and the CPE pings the LNS across the session. It goes red when the LAC skips the kernel bridge. `access-pool` proves the LNS pool fallback and `access-accounting` the RADIUS Start, Interim-Update and Stop over the same chain. Initiator tunnel interop is verified against xl2tpd.

### Relay by realm (wholesale LAC)

A `relay-realm` binding selects the LNS from the realm of the PPP username, the way a wholesale access network does:

```text
l2tp {
    relay-realm example.net {   # username realm -> L2TP incoming call
        remote lns-retail;      # must reference an l2tp/remote above
    }
}
```

The realm is the text after the last `@` of the username, compared case-insensitively and exactly: `cpe@Example.NET` matches `example.net`, `cpe@x.example.net` does not. A Service-Name `relay` that matches at PPPoE discovery wins, and a username whose realm names no binding is authenticated locally as for any PPPoE session.

For a matched realm the LAC runs LCP with the subscriber, starts authentication (a CHAP Challenge, or the PAP Authenticate-Request it receives, per the PPPoE `authentication-allow` list), dials the bound remote and places an incoming call whose ICCN carries the proxy AVPs of RFC 2661 Section 4.4.5:

| AVP | Name | Content |
|-----|------|---------|
| 26 | Initial Received LCP CONFREQ | options of the subscriber's first Configure-Request |
| 27 | Last Sent LCP CONFREQ | options of the LAC's Configure-Request the subscriber Acked |
| 28 | Last Received LCP CONFREQ | options of the subscriber's Configure-Request the LAC Acked |
| 29 | Proxy Authen Type | 2 (CHAP) or 3 (PAP) |
| 30 | Proxy Authen Name | the username |
| 31 | Proxy Authen Challenge | CHAP only: the challenge the LAC sent |
| 32 | Proxy Authen ID | the CHAP or PAP Identifier |
| 33 | Proxy Authen Response | the CHAP response, or the PAP password hidden after a Random Vector |

A PAP password travels only hidden, so PAP proxy authentication is sent only when the remote has a `shared-secret`; without one the ICCN carries AVPs 26 to 28 alone and the LNS restarts authentication.

While the call is placed, the LAC keeps the subscriber's link served (LCP Echo answered, retransmitted Responses dropped). Once the L2TP session is ready it bridges the subscriber's PPP channel to the session and the LNS continues PPP. A matched realm whose call fails is refused with a CHAP Failure or PAP Authenticate-Nak naming the realm, then an LCP Terminate-Request; it is never authenticated locally. An MS-CHAPv2 subscriber of a matched realm is refused the same way, because RFC 2661 defines no Proxy Authen Type for MS-CHAPv2. After the bridge, a subscriber PADT ends the L2TP session with CDN Result Code 1, and an L2TP session the LNS ends sends the subscriber a PADT. Subscribers of one remote share one tunnel.

`ze config validate`, commit and startup refuse a binding whose remote is not declared, an empty realm, a realm holding `@` or whitespace, a realm longer than 253 octets, and two bindings differing only in case. `show l2tp session | limit id <id>` on the LAC adds `relay-realm`, `relay-remote`, `proxy-lcp-sent`, `proxy-auth-sent` and, when proxy authentication was not sent, `proxy-auth-reason` (`no-shared-secret`, `no-authentication`, `proxy-data-too-large`).

The topology scenarios `access-wholesale` (Ze LAC to Ze LNS), `l2tp-lac-realm-relay-accel-ppp` (accel-ppp LNS that renegotiates, plus an unbound realm refused locally) and `l2tp-lac-realm-relay-xl2tpd` prove the realm path.

## Rejecting a malformed SCCRQ

RFC 2661 Section 4.4.3 makes the Assigned Tunnel ID "a 2 octet non-zero unsigned integer". An SCCRQ that carries zero is a protocol error, and Ze answers it with a StopCCN carrying Result Code 2 (general error, see the Error Code) and Error Code 3 (a field value out of range). The reply goes out with Tunnel ID 0, because the peer supplied no tunnel id to address it by, and no tunnel entry is created for it.

The reply is rate-bounded: one StopCCN per source-address slot per second, over a fixed 256-slot table. A spoofed SCCRQ flood therefore allocates nothing and draws at most 256 replies per second from the whole reactor. Every other malformed TunnelID=0 datagram keeps its silent drop.

## Refusals Ze answers

Several malformed or unsupported messages are now answered as the RFCs require, rather than dropped or accepted:

| Received | Ze's answer |
|---|---|
| An SCCRQ or SCCRP missing one of the AVPs RFC 2661 Section 6.1 makes mandatory (Protocol Version and Framing Capabilities were not checked before) | Refused as malformed (Section 7.1). Earlier builds established the tunnel with a framing mask of 0 |
| A control message of unknown type with the M bit set | StopCCN with error code 8, which clears the tunnel (RFC 2661 Section 4.4.1). A hidden Message Type AVP is malformed |
| An SCCRQ carrying an unrecognized AVP with the M bit set (vendor-specific, or an IETF type RFC 2661 does not define) | StopCCN with Error Code 8. An AVP with a reserved flag bit set gets Error Code 3 |
| A PPP protocol Ze does not run, while LCP is Opened | LCP Protocol-Reject (RFC 1661 Section 5.7). A dual-stack CPE no longer retransmits IPV6CP into silence |
| An NCP Configure-Nak or Configure-Reject whose option list does not parse | Silently discarded (RFC 1661 Sections 4.3 and 5.4). It no longer tears the session down |
| An LCP Configure-Request carrying Ze's own Magic-Number | Configure-Nak with a different value (RFC 1661 Section 6.4) |

An operator `clear` of a tunnel, and a peer hanging up, now tell every session subscriber, so RADIUS accounting sends its Stop. A cancelled session sends no further Interim-Update.

## Control plane after the first session

When a tunnel's first session reaches the kernel data plane, Ze hands the kernel a second UDP socket, bound to the listener's own address and port with `SO_REUSEPORT` and connected to the peer. Linux ranks a connected socket above an unconnected one when demultiplexing, so from that moment every datagram from that peer arrives on the adopted socket. The kernel consumes only data frames; control frames fall through to that socket's receive queue, and Ze reads them there.

Without that read, Ze went deaf to the peer's control plane once the first session came up: no second ICRQ, no CDN, no HELLO, no StopCCN.

The reorder queue also carries the session id through gap-fill delivery. It previously carried only the sequence number and payload, so a gap-filled frame was delivered with session id 0, which is reserved and never allocated. Every reordered session message (ICCN, ICRP, OCCN, OCRP, CDN, WEN, SLI) was therefore dropped as an unknown session id, and a peer whose ICCN was reordered ahead of its ICRQ left Ze stuck in wait-connect while the peer believed the call was up. When an incoming acknowledgment opens the send window, queued messages released by that acknowledgment are transmitted before any new replies created from the delivered message so outbound `Ns` sequence numbers stay strictly ordered (RFC 2661 Section 5.8).

A session's events reach their readers (accounting, the subscriber registry, route redistribution) in the order its state changed, per tunnel. Before, a teardown from the operator, a timeout or a CoA Disconnect could publish the session's down event ahead of its address or up event, which re-created the subscriber entry, started a RADIUS accounting session nothing stopped, and re-injected the subscriber route. A slow reader delays only the later events of its own tunnel.

## PPP negotiation

When a session is established (ICRQ/ICRP/ICCN exchange), the subsystem creates kernel L2TP tunnel and session resources via Generic Netlink, opens a PPPoL2TP socket, and attaches a `/dev/ppp` channel and unit (retrying pre-bind `/dev/ppp` `EBUSY` contention without replacing the original channel). The kernel creates a `pppN` interface.

PPP negotiation proceeds through these phases:

1. **LCP** (RFC 1661): MRU, authentication method, magic number, echo keepalive. LCP proxy (RFC 2661 Section 4.4.5) is supported. If a peer Code-Rejects `Echo-Request`, Ze stops sending echo probes so the session is not torn down for unanswered probes and relies on tunnel liveness instead.
2. **Authentication**: PAP (RFC 1334), CHAP-MD5 (RFC 1994), or MS-CHAPv2 (RFC 2759). Dispatched to the registered auth handler. An unanswered CHAP or MS-CHAPv2 Challenge is followed by a new one, with a new Identifier and Value, every 3 seconds (RFC 1994 Section 4.1); after 10 unanswered Challenges, or the auth timeout, the session ends. Only the newest Challenge is answerable.
3. **IPCP** (RFC 1332): IPv4 address assignment + DNS options (RFC 1877). A DNS option the pool holds no server for is Configure-Rejected, so IPCP still opens.
4. **IPv6CP** (RFC 5072): interface identifier negotiation. Runs in parallel with IPCP when both NCPs are enabled. `show subscriber | limit id <id> | extensive` prints the negotiated `ipv6-interface-id`.

IPCP and IPv6CP have independent lifetimes (RFC 1661 Section 3.7). A peer `Protocol-Reject`, a per-NCP Terminate-Request, or reaching `max-configure` unanswered ends only that NCP while the other family and the PPP link stay up. When one family closes on a live session, only that family's routes are withdrawn. The session comes up once at least one NCP is open, and a link with no open NCP is held for `l2tp ncp timeout` (default 30 seconds): expiry before session-up ends with NAS Error, and expiry after session-up sends an LCP Terminate-Request and ends with Idle Timeout.

A RADIUS `Framed-MTU` in Access-Accept lowers the installed `pppN` IP MTU (values 64 to 67 are raised to 68, values below 1280 keep IPv6CP from starting, and invalid values are ignored and reported under `doctor-radius-framed-mtu`). RADIUS `Framed-Route` and `Framed-IPv6-Route` entries (up to 64 combined) are installed through `pppN` and redistributed. Exceeding 64 routes ends the session and raises `doctor-l2tp-framed-route-limit`, while an unparseable framed route attribute is skipped and reported under `doctor-radius-framed-route-skipped`.

Router Advertisements sent to the subscriber on `pppN` leave with Hop Limit 255, as RFC 4861 requires. Earlier builds sent a lower value, every conforming subscriber discarded them, and IPv6 autoconfiguration never worked.

LCP authentication fallback stays within `authentication { allow [ ... ]; }`. Without an explicit list, `chap-md5` permits only CHAP-MD5, `ms-chap-v2` only MS-CHAPv2, `pap` permits CHAP-MD5 then PAP, and `none` permits no method. An explicit list must include `auth-method`, cannot contain `none`, and cannot accompany `auth-method none`; malformed policy is refused. `none` still requires `allow-no-auth true`.

CHAP is offered before PAP. A valid Configure-Nak advances through untried allowed methods; a valid Configure-Reject removes Auth-Protocol rather than trying another method. Required authentication closes LCP before Opened on rejection or exhaustion; with `allow-no-auth true`, negotiation can continue without authentication. **Migration:** CHAP configurations no longer silently fall back to PAP. Permit PAP intentionally with `authentication { allow [ chap-md5 pap ]; }`, or configure the peer to accept CHAP.

### Proxy LCP policy

Proxy LCP (RFC 2661 Section 4.4.5) is the LAC's record of the LCP it already negotiated with the subscriber, sent in ICCN as AVPs 26 to 28. The `proxy-lcp` leaf picks the LNS policy:

| `proxy-lcp` | What the LNS does |
|-------------|-------------------|
| `accept` (default) | When all three AVPs parse, the proxied method is in the allow-list and the proxied MRU fits `mru`, LCP opens on the LAC's values. Partial, malformed or out-of-policy proxy data is renegotiated |
| `renegotiate` | The AVPs are ignored. Ze sends its own Configure-Request; the subscriber renegotiates (RFC 1661 Section 4.3) |

Under both values Ze then authenticates the subscriber itself, with a fresh CHAP Challenge or by waiting for a PAP Authenticate-Request; it never authenticates from the Proxy Authen AVPs. A proxied PAP session waits 6 seconds for the peer's Authenticate-Request, then renegotiates LCP if none comes. `show l2tp session | limit id <id>` reports the outcome in `proxy-lcp`: `accepted`, `renegotiated`, `none` (no proxy LCP in the ICCN), or null before LCP first opens. The leaf is global to the LNS.

Proxy LCP admission checks the allowed authentication method and the local receive MRU in the LAC's Last-Sent Configure-Request (absent MRU means 1500). The peer receive MRU from Last-Received is separate. A proxy result outside local policy triggers fresh LCP negotiation instead of bypassing policy. A larger peer receive MRU can remain admitted, while Ze's installed transmit MTU still respects the session cap.

Authentication refusals name only the affected transport's repair. Editor leaf-lists take one member per command: to intentionally permit PAP while retaining CHAP-MD5, run `set l2tp authentication allow chap-md5` followed by `set l2tp authentication allow pap`. The warning does not change policy automatically.

Periodic re-auth is configurable via `reauth-interval` under `l2tp > authentication`. NCP-related env vars (`ze.l2tp.ncp.*`) have also been promoted to YANG config leaves.

## Authentication

Ze separates PPP auth wire format from credential validation. Two auth handlers ship. Handler selection uses priority (`AuthPriorityRemote` outranks `AuthPriorityLocal`): `l2tp-auth-radius` registers at `AuthPriorityRemote` when a RADIUS server is configured and unregisters on removal, while `l2tp-auth-local` stays registered at `AuthPriorityLocal`. Both transports read that one slot, so the same priority governs PPPoE subscribers.

Both handlers, and the `l2tp-pool` and `l2tp-shaper` plugins below, run inside the daemon only. The endpoint to write for one of them is `internal`, for example `bus { endpoint l2tp-auth-local { internal l2tp-auth-local; } }`.

### l2tp-auth-local

Built-in static user list:

```text
l2tp {
    auth {
        local {
            user alice {
                password hunter2;
            }
        }
    }
}
```

### l2tp-auth-radius

RADIUS client plugin providing:

- **Access-Request**: PAP/CHAP-MD5/MS-CHAPv2 credential forwarding with failover and retry.
- **Failover order**: the `server` list is `ordered-by user`, so the first server you write is the first one tried. Write the primary first. Until 2026-08-23 the list was sorted by server name, which made the primary whichever name sorted first and said nothing about it.
- **Accounting**: Start, Stop, and Interim-Update records (RFC 2866).
- **Access-Accept checks**: an Access-Accept whose Framed-Protocol is anything but PPP is treated as an Access-Reject (`unsupported Framed-Protocol`); one with no Framed-Protocol is honored.
- **CoA/DM**: Change of Authorization and Disconnect-Message listener (RFC 5176) for RADIUS-initiated session changes and disconnects. The listener is off until `coa-port` is set (no default, so an upgrade never starts accepting CoA on its own), and requests are accepted only from the configured RADIUS server addresses. `allow-from` and `deny-from` under `l2tp auth radius` narrow that set and never widen it.

The `coa-require-message-authenticator` leaf (formerly `require-message-authenticator`) sets how strict that listener is. RFC 5176 Section 3.4 makes the Message-Authenticator attribute OPTIONAL, and the leaf defaults to `false`, so a request that carries no Message-Authenticator is processed after its Request Authenticator verifies against the shared secret. Set it to `true` to discard a request that carries none.

**BlastRADIUS.** Ze signs every Access-Request with a Message-Authenticator and, by default, discards any answer without one (CVE-2024-3596). A server that predates 2024 and cannot sign fails every subscriber login until it is upgraded or its `server` entry sets `require-message-authenticator false`. Each discard steps `ze_radius_unsigned_response_discards_total{server}` and logs a rate-limited warning with the `set` command that accepts the server; `ze doctor` reports it as `doctor-radius-unsigned-response`, and an invalid value as `doctor-radius-invalid`. The leaf never applies to accounting.

**Ports.** Each server entry has `port` (default 1812) for Access-Requests and `accounting-port` (default 1813, RFC 2866 Section 3) for every Accounting-Request. A server that takes both on one socket needs `accounting-port` set to the same value as `port`.

```text
l2tp {
    auth {
        radius {
            nas-identifier ze-lns;
            nas-port-id-format "{nas-id}:{tunnel-id}.{session-id}";
            timeout 3;
            retries 3;
            acct-interval 300;
            coa-port 3799;             # RFC 5176 CoA/Disconnect listener; unset = off (no default)
            server main {
                address 10.0.0.10;     # mandatory; the list key is the entry name
                port 1812;
                accounting-port 1813;
                key radiussecret;
            }
        }
    }
}
```

The interim-update cadence follows RFC 2869 Section 2.1. A configured `acct-interval` leaf wins. Without it, the server's `Acct-Interim-Interval` attribute from the Access-Accept applies, clamped to 60 to 3600 seconds. Without both, the cadence is 300 seconds. The YANG leaf carries no default, so an unset leaf is distinguishable from a configured 300.

The Acct-Session-Id is `tunnelID-sessionID-boottag-sequence`, the same on a session's Start, Interim-Update and Stop. The boot tag (Unix seconds at the first accounted session, then 64 random bits) keeps ids from repeating across a restart, even on a box with no real-time clock.

A Ze defect (a Go panic) met while handling a login denies that login with `internal error` and serves every other; one met in a session's accounting task ends only that session's Start and Interim-Update records, and its Stop is still sent. Each is logged at ERROR, counted in `ze_task_panics_total{component="radius-auth",task="request"|"accounting"}`, and written as a crash record (`ze show crashes`).

#### CoA and Disconnect matching

| Check | Failure answer |
|-------|----------------|
| Every attribute is one Ze supports | NAK 401 |
| Every supported fixed-length attribute (NAS-Port, Acct-Terminate-Cause, Event-Timestamp) has its length | NAK 407 |
| CoA-Request: every Filter-Id and Vendor-Specific is a rate or CoS profile Ze applies, at most one of each | NAK 407 |
| The identification attributes match exactly one session | NAK 503 for none, NAK 508 for several |
| Every part of the change can be carried out (a CoS profile needs an access interface) | NAK 506 |
| Each owner (shaper, class of service) confirmed it applied the change to its backend | NAK 506 |
| Disconnect-Request: the matched session was torn down | NAK 504 |

Ze supports three identification attributes, in both CoA and Disconnect requests: Acct-Session-Id, User-Name and NAS-Port. Every occurrence narrows the match: User-Name must equal the session's user name and NAS-Port its local session ID. A request carrying none of the three matches no session and gets NAK 503. Every other identification attribute, NAS-Identifier and Framed-IP-Address included, gets NAK 401, so no identification attribute a request carries is ignored. A Disconnect-Request also refuses any Vendor-Specific with NAK 401.

Acct-Session-Id is compared whole. A subscriber registry hit must also match every User-Name and NAS-Port the request carries (NAS-Port is the local L2TP or PPPoE session ID), so a conflicting selector cannot bypass the combination match. On a registry miss an L2TP session is found by the full accounting ID Ze issued, `tunnelID-sessionID-boottag-sequence`: an ID issued to a session that has ended never selects a later session that reuses the same tunnel and session numbers. A matching Disconnect-Request for a PPPoE session is now supported: the PPPoE subsystem stops PPP, sends a PADT, sends Accounting-Stop with Admin Reset (6), and answers Disconnect-ACK once the session is gone. It answers NAK 504 only if the PPPoE subsystem is not running or teardown fails or times out within 2 seconds (raising `doctor-radius-coa-apply`).

A CoA-Request prepares every requested control before changing any, then asks the shaper and class-of-service owners to apply and waits for their backend results before it sends the ACK. A failure rolls the prepared owners back in reverse order: the shaper restores both rates and the queueing discipline it last programmed, and the class-of-service owner the VLAN maps it read. A pending rate change holds a one-minute lease, after which the shaper rolls it back. When restoring itself fails, the listener sends NAK 506. `show doctor` keeps a `doctor-radius-coa-apply` finding after an owner fails to apply or restore a change, with the backend cause and `show l2tp shaper` as the next step; a successful retry for the same session, its teardown or provider shutdown clears it. A retransmission (same source address, source port, Identifier and Request Authenticator) is answered from a five-minute cache. A request whose handling hits a Ze defect is answered with NAK 506 when it had passed authentication, the listener keeps serving, and the panic is counted in `ze_task_panics_total{component="radius-coa",task="request"}`.

#### Accounting attributes

Every Accounting-Request carries User-Name, Acct-Status-Type, Acct-Session-Id, Service-Type (Framed), Framed-Protocol (PPP), NAS-Port-Type (Virtual) and NAS-Port. Ze sends a NAS identity in every request, which RFC 2865 Section 4.1 and RFC 2866 Section 4.1 require. It sends NAS-IP-Address when an IPv4 `source-address` is set. It sends NAS-Identifier when the `nas-identifier` leaf is set. When neither leaf is set, it sends NAS-Identifier carrying the OS hostname, so the identity is never empty. NAS-Port-Id is added when it is configured. Stop and Interim-Update add Acct-Session-Time, the input and output octet and packet counters, and the RFC 2869 gigaword counters when a counter passes 2^32.

**Framed-IP-Address** carries the address the session was actually given, which RFC 2866 Section 4.1 requires of the attribute. The value is the IPCP-negotiated peer address the reactor put on `pppN`, so a RADIUS server can join an accounting record to a subscriber. RFC 2865 Section 5.8 makes the attribute four octets, so a session with no address yet, or one whose only assignment is IPv6, sends no attribute rather than a wrong one.

**NAS-Port-Id** (RFC 2869 Section 5.17) is composed by the operator, because an LNS has no physical port to number. `nas-port-id-format` is a template over `{nas-id}`, `{tunnel-id}` and `{session-id}`; every other character is copied. All three values are known before the session has an interface, so the Access-Request and every accounting record of one session carry the same text and a billing system can join them. The text is resolved once per session, so a config reload does not move it mid-session.

Every Start, Interim-Update and Stop record also carries **Event-Timestamp** (RFC 2869 Section 5.3). **Calling-Station-Id** carries the Calling Number the LAC sent in the ICRQ (RFC 2661 attribute 22), on every accounting record. The Stop record carries **Acct-Terminate-Cause** (RFC 2866 Section 5.10), and only the Stop record, as the RFC says.

Each session's Start, Interim-Update, and Stop records run in order inside a per-session asynchronous task so a silent accounting server does not block other tunnels. When a session ends, Ze captures the end-of-service time, cause, and counters and hands the Stop to that task without blocking teardown (each record waits up to 10 seconds). If traffic counters cannot be read or the final measurement times out, Ze omits them rather than sending zero and reports `doctor-radius-accounting-counters`. If no accounting server acknowledges a record, the session stays up and `ze doctor` reports `doctor-radius-accounting-unacknowledged`.

An operator can hold an attribute back with `attributes { exclude { ... } }` under `l2tp auth radius`. Each of `calling-station-id`, `event-timestamp`, `acct-delay-time`, `acct-terminate-cause`, `nas-port-id` and `framed-ip-address` is its own container. Naming it alone suppresses the attribute everywhere; a `packet-type` list under it (`access-request`, `accounting-start`, `accounting-interim`, `accounting-stop`, as the attribute allows) narrows that.

```text
l2tp { auth { radius {
    server main { address 10.0.0.10; key radiussecret; }
    attributes {
        exclude {
            calling-station-id;
            event-timestamp { packet-type [ accounting-interim ]; }
        }
    }
} } }
```

Three templates are refused when the config is committed: one naming a placeholder that does not exist, one longer than 253 characters (the largest value a RADIUS attribute can carry, RFC 2865 Section 5), and one using `{nas-id}` with no `nas-identifier` set. Unset sends no attribute.

Framed-Interface-Id, Framed-IPv6-Prefix and Delegated-IPv6-Prefix are deliberately absent: no runtime value exists for them.

## IP address pool

Bitmap-backed IPv4 address pools:

```text
l2tp {
    pool {
        ipv4 {
            gateway 10.100.0.1;
            start 10.100.0.2;
            end 10.100.255.254;
            dns-primary 8.8.8.8;
            dns-secondary 8.8.4.4;
        }
    }
}
```

Session-down events release allocated addresses back to the pool. `l2tp-pool` runs inside the daemon only: configuring it as an external process is refused and reported by `ze doctor` under `doctor-plugin-external-unsupported`.

A RADIUS `Framed-IP-Address` of `255.255.255.254` (NAS selects) leaves address selection to the pool, and accounting reports the real assigned address. A value of `255.255.255.255` (user selects) bypasses pool allocation, supplies the selected pool's gateway and DNS, and lets IPCP accept a peer-proposed unicast IPv4 address that is distinct from the local gateway, outside every configured IPv4 pool, and not held by another live session (releasing it on IPCP down, LCP reset, or teardown).

A committed pool edit reloads live pools without disconnecting subscribers. Live IPv4 addresses and delegated IPv6 prefixes stay reserved in any new ranges that contain them, and assignments outside all new ranges stay with their subscribers until teardown. A rollback restores the previous ranges while carrying live assignments held at rollback time. `show l2tp pool` keeps default pool fields at the top level and reports named pools in `named-pools` and `named-ipv6-pools`. Validation at startup and reload enforces disjointness across all default and named IPv4 ranges and IPv6 blocks, bounds each IPv4 range to 1 through 1,048,576 addresses, and rejects `0.0.0.0` and `255.255.255.255`.

The IPCP DNS offered follows the pool's `dns-source` list. With none written, an Access-Accept's MS-Primary-DNS-Server and MS-Secondary-DNS-Server (RFC 2548) come first, then the pool's `dns-primary` and `dns-secondary`, then the resolvers Ze learned on its WAN (`dns-source { source [ radius configured received ]; mode first-usable; }`). Write `dns-source { source [ configured ]; }` to offer only the pool's own servers. Under `first-usable` a RADIUS reply naming only a primary yields that primary alone; under `merge` it is followed by the pool's primary.

### Delegated IPv6 prefixes

An L2TP subscriber gets its delegated prefix from the `ipv6-pd` pool, through DHCPv6-PD on its PPP link. A Release returns the prefix to the pool at once while the session stays up.

When the pool has no prefix to give, Ze answers NoPrefixAvail and `ze show doctor` reports the subscriber under `doctor-l2tp-prefix-not-delegated`. Run `ze show l2tp pool`, then configure a pool with `set l2tp pool ipv6-pd block <prefix>` or widen the block. PPPoE subscribers are not bound to this pool yet.

## Traffic shaping

The `l2tp-shaper` plugin applies TC rules on `pppN` interfaces. RADIUS CoA can update the rate dynamically after the session is up.

`default-rate` shapes the download direction with the egress qdisc. `upload-rate` is enforced by a policer on the `pppN` ingress hook, because ingress has no queue to delay a packet into. Earlier builds stored and reported `upload-rate` and never enforced it. PPPoE subscribers terminate on `pppN` too, so the same policer covers them. A rate RADIUS supplies is bounded before it is scaled, so an out-of-range value can no longer overflow into a rate nobody configured.

```text
l2tp {
    shaper {
        qdisc-type tbf;            # tbf or htb
        default-rate 10mbit;       # download rate for new sessions
        upload-rate 2mbit;         # upload rate (defaults to default-rate)
    }
}
```

TBF programs the download rate as a classless root rate. HTB uses one default class with rate and ceil both set to it. Configured bits per second are converted to Linux's byte rate, so `10mbit` programs 1,250,000 bytes/s. Invalid or unrepresentable rates are refused before the root qdisc is replaced.

If the traffic backend refuses to shape a session, the session stays up and `ze doctor` reports `doctor-l2tp-shaper-not-applied` (with `ze show l2tp shaper` as the inspection step). If restoring the original queueing fails on teardown, `ze doctor` reports `doctor-l2tp-shaper-not-restored`.

RADIUS `Idle-Timeout` polls the `pppN` receive byte counter every second (every half second when `Idle-Timeout` is 1) and tears down the session after that many idle seconds. If the counter cannot be read, the session stays up and Ze reports `doctor-l2tp-idle-counter-unread`.

## CQM (Call Quality Metrics)

Firebrick-style CQM monitoring for L2TP sessions:

- **Per-session event ring**: circular buffer of state transitions (tunnel-up, session-up, session-down, echo-rtt, disconnect-requested). Disconnect events include the actor, reason text, and optional cause code.
- **Per-login CQM sample ring**: 100-second aggregated buckets with echo RTT statistics (min, avg, max), echo count and loss ratio, and session state. 24h retention (864 buckets) by default.

LCP echo probes measure RTT. Each 100s bucket is closed and appended to the sample ring. The web UI streams new buckets via SSE for live chart updates.

CQM is off by default: set `cqm-enabled true` to collect samples. `show l2tp health` then lists one row for each login, highest echo loss first, with `last-state`, `loss-ratio`, `echo-count`, `avg-rtt-ms` and `bucket-count`, and it is refused while CQM is off. The loss counts only echoes that have had time to be answered. The ratio is absent, never zero, while it is not known: early in a session or bucket, when the echo interval is longer than a bucket, and when the subscriber's equipment rejects Echo-Request. Such logins come last.

## Prometheus metrics

### L2TP metrics

| Metric | Type | Description |
|--------|------|-------------|
| `ze_l2tp_sessions_active` | gauge | Sessions in established state |
| `ze_l2tp_sessions_starting` | gauge | Sessions in negotiation |
| `ze_l2tp_sessions_finishing` | gauge | Sessions being torn down |
| `ze_l2tp_tunnels_active` | gauge | Active tunnels |
| `ze_l2tp_session_rx_bytes_total` | counter | RX bytes on pppN interface |
| `ze_l2tp_session_tx_bytes_total` | counter | TX bytes on pppN interface |
| `ze_l2tp_lcp_echo_rtt_seconds` | histogram | LCP echo round-trip time |
| `ze_l2tp_lcp_echo_loss_ratio` | gauge | Current 100s bucket echo loss ratio |
| `ze_ppp_auth_failures_total{reason="auth-method-refused"}` | counter | Shared L2TP/PPPoE authentication-policy refusals |
| `ze_l2tp_relay_total{kind,outcome}` | counter | PPPoE relay decisions on a LAC. `kind` is `service` or `realm`; `outcome` includes `no-match` (terminated locally) and `refused` (a binding matched but the call could not start) |
| `ze_l2tp_session_lcp_opened_total{proxy_lcp}` | counter | Sessions whose LCP first reached Opened, labelled with the `proxy-lcp` outcome (`none`, `accepted`, `renegotiated`) |

### RADIUS metrics

| Metric | Type | Description |
|--------|------|-------------|
| `ze_radius_up` | gauge | Server reachability (1=up, 0=down) |
| `ze_radius_auth_sent_total` | counter | Access-Request packets sent |
| `ze_radius_acct_sent_total` | counter | Accounting-Request packets sent |
| `ze_radius_interim_sent_total` | counter | Interim-Update packets sent |
| `ze_radius_unsigned_response_discards_total{server}` | counter | Answers discarded for lacking a Message-Authenticator (BlastRADIUS) |

## Web UI

The web interface at `/l2tp` provides session management and CQM graphing (requires authentication).

| URL | Purpose |
|-----|---------|
| `/l2tp` | Session list with sortable columns |
| `/l2tp/<sid>` | Session detail: state, PPP options, CQM chart, event timeline, disconnect (accepts `tunnel-id`, `listener`, and `expected-id` query parameters to pin an immutable birth identity) |
| `/l2tp/<login>/samples` | CQM buckets as columnar JSON |
| `/l2tp/<login>/samples.csv` | CQM buckets as CSV download |
| `/l2tp/<login>/samples/stream` | SSE stream pushing new CQM buckets every 100s |
| `/l2tp/<sid>/disconnect` | Disconnect session (requires reason; optional cause code) |

The CQM chart renders 24h of historical data, then appends new 100-second buckets in real time via SSE.

## CLI commands

### Read commands

| Command | Output |
|---------|--------|
| `show l2tp` | Aggregate counters: tunnel count, session count, listener count. |
| `show l2tp tunnel` | Array of tunnel summaries. |
| `show l2tp tunnel \| limit id <id>` | One tunnel's detail (AVPs, capabilities, session list). |
| `show l2tp session` | Array of session summaries (flattened across tunnels). |
| `show l2tp session [tunnel-id <tid>] [listener <name-or-endpoint>] [expected-id <birth>] \| limit id <id>` | One captured session's detail (PPP state, assigned IP, speeds, negotiated MRU, `mtu`, `auth-method`, `birth`, and `listener`). |
| `show l2tp session history [tunnel-id <tid>] [listener <name-or-endpoint>] [expected-id <birth>] \| limit id <id>` | One captured session's state transition history. |
| `show l2tp session traffic [tunnel-id <tid>] [listener <name-or-endpoint>] [expected-id <birth>] \| limit id <id>` | Raw traffic counters for one captured session (omit `\| limit id <id>` for the current session inventory). |
| `show l2tp observer [tunnel-id <tid>] [listener <name-or-endpoint>] [expected-id <birth>] \| limit id <id>` | One captured session's observer event history. |
| `show l2tp \| statistics` | Protocol counters. |
| `show l2tp health` | Logins ranked by echo loss, worst first (needs CQM). |
| `show l2tp listeners` | Bound UDP endpoints. |
| `show l2tp config` | Effective runtime config; `shared-secret` redacted. |

One word typed after a command is a short form of its pipe: `show l2tp session 7` runs as `show l2tp session | limit id 7`, `show l2tp cqm alice` as `show l2tp cqm | limit login alice`, and `show l2tp statistics` as `show l2tp | statistics`. An ID is a number from 1 to 65535.

`show l2tp config` includes configured `mru` and effective `authentication-allow`. Both `show l2tp session` and `show l2tp session | limit id <id>` report actual negotiated `mru` (the peer's receive MRU), installed `mtu`, and `auth-method`, not configured preferences. Both `mru` and `auth-method` are JSON `null` until known, and negotiated no-auth is `"none"`.

Session reads and clears use birth-based immutable session identity. When a bare session ID matches more than one live session across tunnels or listeners, Ze refuses the command and lists the qualified commands using `tunnel-id`, `listener`, and `expected-id <birth>`. Passing `expected-id <birth>` ensures an ended session is never confused with a later session reusing the same numeric ID.

### Destructive commands

| Command | Effect |
|---------|--------|
| `clear l2tp tunnel id <id>` | Sends StopCCN Result Code 6 (administrative). |
| `clear l2tp tunnel all` | Same, for every live tunnel. |
| `clear l2tp session id <id> [expected-id <birth>] [tunnel-id <tid>] [listener <name-or-endpoint>] [reason <text>] [cause <code>]` | Sends CDN Result Code 3 (administrative) to one captured session and confirms cleanup. |
| `clear l2tp session user <name> [actor <label>] [reason <text>] [cause <code>]` | Clears the single live session whose exact username matches `<name>` (refuses if zero or multiple match, listing qualified `id` commands). |
| `clear l2tp session address <ipv4> [actor <label>] [reason <text>] [cause <code>]` | Clears the single live session assigned `<ipv4>` by IPCP. |
| `clear l2tp session all` | Same, for every live session. |

The `clear` verb already means tear down, so no `teardown` token is needed. `reason <text>` records a free-text audit reason in the per-session event ring; `cause <code>` records a RADIUS Disconnect-Cause value (uint32) alongside it.

### Offline dispatcher

`ze l2tp show`, `ze l2tp tunnel {id <id> | all}`, and `ze l2tp session {id <id> | all}` are client commands that forward to the running daemon over SSH and print the same JSON the daemon handler returns. Each accepts `--user <name>` (short alias `-u`) to name the SSH login user; without it the login resolves to the zefs super-admin. A flag left in the positional tail is rejected rather than forwarded, so a misplaced `--user` never silently answers for the default user.

## Route redistribution

When a PPP NCP completes, the subsystem emits a route-change event with the assigned peer IP as a /32 (IPv4) or /128 (IPv6) prefix:

```text
redistribute {
    destination bgp {
        import l2tp {
            filters [ redistribute-bgp-l2tp ];
            final deny;
        }
    }
}

policy {
    statement redistribute-bgp-l2tp {
        rule allow-unicast {
            when { family [ ipv4/unicast ipv6/unicast ]; }
            action accept;
        }
        default deny;
    }
}
```

## Reload semantics

| Field | Reload behaviour |
|-------|------------------|
| `shared-secret` | Hot-apply; takes effect on new SCCRQs. |
| `hello-interval` | Hot-apply; new tunnels use the new interval. |
| `max-retransmit` | Hot-apply; new tunnels use the new count, live tunnels keep theirs. |
| `proxy-lcp` | Hot-apply to new PPP sessions; a started session keeps its policy and outcome. |
| `lcp/restart-timer`, `lcp/max-terminate`, `lcp/max-configure`, `lcp/max-failure` | Hot-apply to new PPP sessions. A running session retains all four admitted values, including across LCP renegotiation. |
| `max-tunnels` | Hot-apply at next admission decision. |
| `max-sessions` | Hot-apply at next admission decision. |
| `auth-method` | Hot-apply to new PPP sessions. |
| `allow-no-auth` | Hot-apply to new PPP sessions. |
| `mru`, `authentication allow` | Hot-apply to new PPP sessions only; existing sessions retain their policy. |
| `enabled` flip | Rejected with WARN. Restart required. |
| Listener endpoint change | Rejected with WARN. Restart required. |

## See also

- [PPPoE](pppoe) for direct-attach subscriber access (alternative to L2TP).
- [Firewall](firewall) for subscriber traffic filtering.
- [Policy Routing](policy-routing) for per-subscriber traffic steering.
- [Plugins](plugins) for the plugin list.

> Adapted from [main/docs/guide/l2tp.md](https://github.com/ze-software/ze/blob/main/docs/guide/l2tp.md).
