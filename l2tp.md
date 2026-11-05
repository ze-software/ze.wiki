> **Pre-Alpha.** This page describes behavior that may change.

Ze includes a native L2TPv2 (RFC 2661) LNS/LAC implementation for use as a BNG (Broadband Network Gateway) component. It terminates L2TP tunnels over UDP, runs PPP negotiation (LCP, authentication, IPCP/IPv6CP), assigns peer IPs, and hands the kernel data plane to the `l2tp_ppp` module via netlink. Subscriber routes are tracked for redistribution into BGP.

The reliable delivery engine supports control message priority: Hello keepalives and StopCCN teardowns are sent ahead of bulk ICRQ/ICRP session-setup traffic, preventing tunnel liveness issues under high session churn.

## Configuration

```text
l2tp {
    enabled true;
    shared-secret <secret>;       // CHAP-MD5 tunnel auth (RFC 2661 S4.2)
    auth-method chap-md5;          // PPP Auth-Protocol first advertised
    allow-no-auth false;           // explicit opt-in required for no-auth
    mru 1500;                     // session limit, 68 to 1500; IPv6 needs 1280
    authentication { allow [ chap-md5 ]; } // explicit CHAP-only policy
    hello-interval 60;             // seconds of peer silence before HELLO
    max-tunnels 1024;              // 0 = unbounded (16-bit ceiling)
    max-sessions 1024;             // per-tunnel, 0 = unbounded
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

`mru` counts PPP Information-field octets and defaults to 1500. It limits both the receive MRU Ze requests in LCP and the session's transmit MTU. Ze transmits at most the smaller of this admitted limit and the peer's negotiated receive MRU, including omitted-MRU and accepted proxy sessions. An omitted peer option means a peer receive MRU of 1500; it does not raise the local transmit cap. A smaller request does not reduce receive capacity: Ze still accepts a full 1500-octet Information field.

The supported configuration range is 68..1500. IPv6CP is enabled by default and requires a configured MRU of at least 1280. For an IPv4-only MRU smaller than 1280, explicitly set `l2tp ncp enable-ipv6cp false`. If the peer negotiates a receive MRU below 1280, Ze retains supported IPv4 service but withholds IPv6 negotiation and addresses; an IPv6-only session with an unsupported size fails.

## Originating tunnels (LAC / initiator)

L2TP previously only answered tunnels (the LNS role). It can now also originate them (the LAC / initiator role). It implements the initiator half of the L2TPv2 control channel: it encodes the request messages it previously only parsed (SCCRQ, SCCCN, ICRQ, ICCN, OCRQ) and parses the replies it previously only encoded (SCCRP, ICRP, OCRP). A dial sends SCCRQ, completes the SCCRP handshake with mutual CHAP-MD5, and adopts the tunnel ID the peer assigns in its SCCRP as the tunnel ID of every message it sends afterwards.

A `remote` list under `l2tp {}` declares dial targets. Declaring a remote grants no dial by itself: an operator command (RPC) or a PPPoE relay binding drives the actual dial.

```text
l2tp {
    enabled true;
    remote lns-retail {
        address 203.0.113.10;   // control-plane IP to dial (SCCRQ destination)
        port 1701;              // remote UDP port (default 1701)
        shared-secret <secret>; // per-remote CHAP-MD5 (empty = no Challenge)
        outgoing-calls true;    // permit `request l2tp outgoing-call` to this remote
    }
    relay internet {            // PPPoE Service-Name -> L2TP incoming call (LAC)
        remote lns-retail;      // must reference an l2tp/remote above
    }
}
```

### Outgoing call

Place an LNS-side outgoing call (RFC 2661 S10.4) with:

```text
request l2tp outgoing-call remote lns-retail called <number>
```

The command dials the remote if no tunnel is up, sends an OCRQ, and blocks until the call establishes (returning the local and remote session IDs) or fails. On failure it reports the cause and, when known, the RFC 2661 Result Code: tunnel auth reject, tie-breaker loss, peer CDN, or timeout. The remote must have `outgoing-calls true`.

### Relay binding

The `relay` binding is the LAC path: a PPPoE subscriber whose Service-Name matches is relayed into an L2TP incoming call (ICRQ) toward the bound remote instead of terminating PPP locally. The binding key is the PPPoE Service-Name (empty string matches a subscriber that requests no specific service), and `remote` must name a declared `l2tp/remote`. See [PPPoE](pppoe) for the subscriber-side view.

Initiator tunnel interop is verified against xl2tpd.

## Rejecting a malformed SCCRQ

RFC 2661 Section 4.4.3 makes the Assigned Tunnel ID "a 2 octet non-zero unsigned integer". An SCCRQ that carries zero is a protocol error, and Ze answers it with a StopCCN carrying Result Code 2 (general error, see the Error Code) and Error Code 3 (a field value out of range). The reply goes out with Tunnel ID 0, because the peer supplied no tunnel id to address it by, and no tunnel entry is created for it.

The reply is rate-bounded: one StopCCN per source-address slot per second, over a fixed 256-slot table. A spoofed SCCRQ flood therefore allocates nothing and draws at most 256 replies per second from the whole reactor. Every other malformed TunnelID=0 datagram keeps its silent drop.

## Refusals Ze answers

Several malformed or unsupported messages are now answered as the RFCs require, rather than dropped or accepted:

| Received | Ze's answer |
|---|---|
| An SCCRQ or SCCRP missing one of the AVPs RFC 2661 Section 6.1 makes mandatory (Protocol Version and Framing Capabilities were not checked before) | Refused as malformed (Section 7.1). Earlier builds established the tunnel with a framing mask of 0 |
| A control message of unknown type with the M bit set | StopCCN with error code 8, which clears the tunnel (RFC 2661 Section 4.4.1). A hidden Message Type AVP is malformed |
| A PPP protocol Ze does not run, while LCP is Opened | LCP Protocol-Reject (RFC 1661 Section 5.7). A dual-stack CPE no longer retransmits IPV6CP into silence |
| An NCP Configure-Nak or Configure-Reject whose option list does not parse | Silently discarded (RFC 1661 Sections 4.3 and 5.4). It no longer tears the session down |
| An LCP Configure-Request carrying Ze's own Magic-Number | Configure-Nak with a different value (RFC 1661 Section 6.4) |

An operator `clear` of a tunnel, and a peer hanging up, now tell every session subscriber, so RADIUS accounting sends its Stop. A cancelled session sends no further Interim-Update.

## Control plane after the first session

When a tunnel's first session reaches the kernel data plane, Ze hands the kernel a second UDP socket, bound to the listener's own address and port with `SO_REUSEPORT` and connected to the peer. Linux ranks a connected socket above an unconnected one when demultiplexing, so from that moment every datagram from that peer arrives on the adopted socket. The kernel consumes only data frames; control frames fall through to that socket's receive queue, and Ze reads them there.

Without that read, Ze went deaf to the peer's control plane once the first session came up: no second ICRQ, no CDN, no HELLO, no StopCCN.

The reorder queue also carries the session id through gap-fill delivery. It previously carried only the sequence number and payload, so a gap-filled frame was delivered with session id 0, which is reserved and never allocated. Every reordered session message (ICCN, ICRP, OCCN, OCRP, CDN, WEN, SLI) was therefore dropped as an unknown session id, and a peer whose ICCN was reordered ahead of its ICRQ left Ze stuck in wait-connect while the peer believed the call was up.

## PPP negotiation

When a session is established (ICRQ/ICRP/ICCN exchange), the subsystem creates kernel L2TP tunnel and session resources via Generic Netlink, opens a PPPoL2TP socket, and attaches a `/dev/ppp` channel and unit. The kernel creates a `pppN` interface.

PPP negotiation proceeds through these phases:

1. **LCP** (RFC 1661): MRU, authentication method, magic number, echo keepalive. LCP proxy (RFC 2661 Section 4.4.5) is supported.
2. **Authentication**: PAP (RFC 1334), CHAP-MD5 (RFC 1994), or MS-CHAPv2 (RFC 2759). Dispatched to the registered auth handler.
3. **IPCP** (RFC 1332): IPv4 address assignment + DNS options (RFC 1877).
4. **IPv6CP** (RFC 5072): interface identifier negotiation. Runs in parallel with IPCP when both NCPs are enabled.

Router Advertisements sent to the subscriber on `pppN` leave with Hop Limit 255, as RFC 4861 requires. Earlier builds sent a lower value, every conforming subscriber discarded them, and IPv6 autoconfiguration never worked.

LCP authentication fallback stays within `authentication { allow [ ... ]; }`. Without an explicit list, `chap-md5` permits only CHAP-MD5, `ms-chap-v2` only MS-CHAPv2, `pap` permits CHAP-MD5 then PAP, and `none` permits no method. An explicit list must include `auth-method`, cannot contain `none`, and cannot accompany `auth-method none`; malformed policy is refused. `none` still requires `allow-no-auth true`.

CHAP is offered before PAP. A valid Configure-Nak advances through untried allowed methods; a valid Configure-Reject removes Auth-Protocol rather than trying another method. Required authentication closes LCP before Opened on rejection or exhaustion; with `allow-no-auth true`, negotiation can continue without authentication. **Migration:** CHAP configurations no longer silently fall back to PAP. Permit PAP intentionally with `authentication { allow [ chap-md5 pap ]; }`, or configure the peer to accept CHAP.

Proxy LCP admission checks the allowed authentication method and the local receive MRU in the LAC's Last-Sent Configure-Request (absent MRU means 1500). The peer receive MRU from Last-Received is separate. A proxy result outside local policy triggers fresh LCP negotiation instead of bypassing policy. A larger peer receive MRU can remain admitted, while Ze's installed transmit MTU still respects the session cap.

Authentication refusals name only the affected transport's repair. Editor leaf-lists take one member per command: to intentionally permit PAP while retaining CHAP-MD5, run `set l2tp authentication allow chap-md5` followed by `set l2tp authentication allow pap`. The warning does not change policy automatically.

Periodic re-auth is configurable via `reauth-interval` under `l2tp > authentication`. NCP-related env vars (`ze.l2tp.ncp.*`) have also been promoted to YANG config leaves.

## Authentication

Ze separates PPP auth wire format from credential validation. Two auth handlers ship. The slot holds one handler, and configuration decides its owner: `l2tp-auth-radius` claims it when a RADIUS server is configured, and `l2tp-auth-local` keeps it otherwise. Both transports read that one slot, so the same rule governs a PPPoE subscriber.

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
- **CoA/DM**: Change of Authorization and Disconnect-Message listener (RFC 5176) for RADIUS-initiated session changes and disconnects. The listener is off until `coa-port` is set (no default, so an upgrade never starts accepting CoA on its own), and requests are accepted only from the configured RADIUS server addresses.

The `require-message-authenticator` leaf sets how strict that listener is. RFC 5176 Section 3.4 makes the Message-Authenticator attribute OPTIONAL, and the leaf defaults to `false`, so a request that carries no Message-Authenticator is processed after its Request Authenticator verifies against the shared secret. Set the leaf to `true` to discard a request that carries no Message-Authenticator.

```text
l2tp {
    auth {
        radius {
            nas-identifier ze-lns;
            nas-port-id-format "{nas-id}:{tunnel-id}.{session-id}";
            timeout 3;
            retries 3;
            acct-interval 300;
            coa-port 3799;             // RFC 5176 CoA/Disconnect listener; unset = off (no default)
            server main {
                address 10.0.0.10;     // mandatory; the list key is the entry name
                port 1812;
                shared-key radiussecret;
            }
        }
    }
}
```

The interim-update cadence follows RFC 2869 Section 2.1. A configured `acct-interval` leaf wins. Without it, the server's `Acct-Interim-Interval` attribute from the Access-Accept applies, clamped to 60 to 3600 seconds. Without both, the cadence is 300 seconds. The YANG leaf carries no default, so an unset leaf is distinguishable from a configured 300.

#### Accounting attributes

Every Accounting-Request carries User-Name, Acct-Status-Type, Acct-Session-Id, Service-Type (Framed), Framed-Protocol (PPP), NAS-Port-Type (Virtual) and NAS-Port. Ze sends a NAS identity in every request, which RFC 2865 Section 4.1 and RFC 2866 Section 4.1 require. It sends NAS-IP-Address when an IPv4 `source-address` is set. It sends NAS-Identifier when the `nas-identifier` leaf is set. When neither leaf is set, it sends NAS-Identifier carrying the OS hostname, so the identity is never empty. NAS-Port-Id is added when it is configured. Stop and Interim-Update add Acct-Session-Time, the input and output octet and packet counters, and the RFC 2869 gigaword counters when a counter passes 2^32.

**Framed-IP-Address** carries the address the session was actually given, which RFC 2866 Section 4.1 requires of the attribute. The value is the IPCP-negotiated peer address the reactor put on `pppN`, so a RADIUS server can join an accounting record to a subscriber. RFC 2865 Section 5.8 makes the attribute four octets, so a session with no address yet, or one whose only assignment is IPv6, sends no attribute rather than a wrong one.

**NAS-Port-Id** (RFC 2869 Section 5.17) is composed by the operator, because an LNS has no physical port to number. `nas-port-id-format` is a template over `{nas-id}`, `{tunnel-id}` and `{session-id}`; every other character is copied. All three values are known before the session has an interface, so the Access-Request and every accounting record of one session carry the same text and a billing system can join them. The text is resolved once per session, so a config reload does not move it mid-session.

Every Start, Interim-Update and Stop record also carries **Event-Timestamp** (RFC 2869 Section 5.3). **Calling-Station-Id** carries the Calling Number the LAC sent in the ICRQ (RFC 2661 attribute 22), on every accounting record. The Stop record carries **Acct-Terminate-Cause** (RFC 2866 Section 5.10), and only the Stop record, as the RFC says.

An operator can hold an attribute back with `attributes { exclude { ... } }` under `l2tp auth radius`. Each of `calling-station-id`, `event-timestamp`, `acct-delay-time`, `acct-terminate-cause`, `nas-port-id` and `framed-ip-address` is its own container. Naming it alone suppresses the attribute everywhere; a `packet-type` list under it (`access-request`, `accounting-start`, `accounting-interim`, `accounting-stop`, as the attribute allows) narrows that.

```text
l2tp { auth { radius {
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

Session-down events release allocated addresses back to the pool.

## Traffic shaping

The `l2tp-shaper` plugin applies TC rules on `pppN` interfaces. RADIUS CoA can update the rate dynamically after the session is up.

`default-rate` shapes the download direction with the egress qdisc. `upload-rate` is enforced by a policer on the `pppN` ingress hook, because ingress has no queue to delay a packet into. Earlier builds stored and reported `upload-rate` and never enforced it. PPPoE subscribers terminate on `pppN` too, so the same policer covers them. A rate RADIUS supplies is bounded before it is scaled, so an out-of-range value can no longer overflow into a rate nobody configured.

```text
l2tp {
    shaper {
        qdisc-type tbf;            // tbf or htb
        default-rate 10mbit;       // download rate for new sessions
        upload-rate 2mbit;         // upload rate (defaults to default-rate)
    }
}
```

## CQM (Call Quality Metrics)

Firebrick-style CQM monitoring for L2TP sessions:

- **Per-session event ring**: circular buffer of state transitions (tunnel-up, session-up, session-down, echo-rtt, disconnect-requested). Disconnect events include the actor, reason text, and optional cause code.
- **Per-login CQM sample ring**: 100-second aggregated buckets with echo RTT statistics (min, avg, max), echo count and loss ratio, and session state. 24h retention (864 buckets) by default.

LCP echo probes measure RTT. Each 100s bucket is closed and appended to the sample ring. The web UI streams new buckets via SSE for live chart updates.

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

### RADIUS metrics

| Metric | Type | Description |
|--------|------|-------------|
| `ze_radius_up` | gauge | Server reachability (1=up, 0=down) |
| `ze_radius_auth_sent_total` | counter | Access-Request packets sent |
| `ze_radius_acct_sent_total` | counter | Accounting-Request packets sent |
| `ze_radius_interim_sent_total` | counter | Interim-Update packets sent |

## Web UI

The web interface at `/l2tp` provides session management and CQM graphing (requires authentication).

| URL | Purpose |
|-----|---------|
| `/l2tp` | Session list with sortable columns |
| `/l2tp/<sid>` | Session detail: state, PPP options, CQM chart, event timeline, disconnect |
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
| `show l2tp tunnels` | Array of tunnel summaries. |
| `show l2tp tunnel <id>` | One tunnel's detail (AVPs, capabilities, session list). |
| `show l2tp sessions` | Array of session summaries (flattened across tunnels). |
| `show l2tp session id <id>` | One session's detail (PPP state, assigned IP, speeds, negotiated MRU and authentication method). |
| `show l2tp statistics` | Protocol counters. |
| `show l2tp listeners` | Bound UDP endpoints. |
| `show l2tp config` | Effective runtime config; `shared-secret` redacted. |

`show l2tp config` includes configured `mru` and effective `authentication-allow`. Both `show l2tp sessions` and `show l2tp session id <id>` report actual negotiated `mru` (the peer's receive MRU) and `auth-method`, not configured preferences. Both keys are JSON `null` until known; negotiated no-auth is the string `"none"`.

### Destructive commands

| Command | Effect |
|---------|--------|
| `clear l2tp tunnel id <id>` | Sends StopCCN Result Code 6 (administrative). |
| `clear l2tp tunnel all` | Same, for every live tunnel. |
| `clear l2tp session id <id> [reason <text>] [cause <code>]` | Sends CDN Result Code 3 (administrative). |
| `clear l2tp session all` | Same, for every live session. |

The `clear` verb already means tear down, so no `teardown` token is needed. `reason <text>` records a free-text audit reason in the per-session event ring; `cause <code>` records a RADIUS Disconnect-Cause value (uint16) alongside it.

### Offline dispatcher

`ze l2tp show`, `ze l2tp tunnel {id <id> | all}`, and `ze l2tp session {id <id> | all}` are client commands that forward to the running daemon over SSH and print the same JSON the daemon handler returns. Each accepts `--user <name>` (short alias `-u`) to name the SSH login user; without it the login resolves to the zefs super-admin. A flag left in the positional tail is rejected rather than forwarded, so a misplaced `--user` never silently answers for the default user.

## Route redistribution

When a PPP NCP completes, the subsystem emits a route-change event with the assigned peer IP as a /32 (IPv4) or /128 (IPv6) prefix:

```text
redistribute {
    destination bgp {
        import l2tp {
            family [ ipv4/unicast ipv6/unicast ];
        }
    }
}
```

## Reload semantics

| Field | Reload behaviour |
|-------|------------------|
| `shared-secret` | Hot-apply; takes effect on new SCCRQs. |
| `hello-interval` | Hot-apply; new tunnels use the new interval. |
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
