> **Pre-Alpha.** This page describes behavior that may change.

Ze gives you three different ways to watch a running daemon: an auto-refreshing peer dashboard for the operator at the keyboard, a live event stream for the engineer chasing a bug, and a Prometheus endpoint for everything else. They all read the same in-process state, so a number you see in the dashboard matches a metric you scrape from Prometheus.

## The live peer dashboard

Start an interactive session with `ze cli`, or SSH to the router, and type:

```text
monitor bgp
```

Only the bare command opens the dashboard. With a filter after it (`monitor bgp | limit peer 192.0.2.1`), or outside an interactive session (`ze cli -c "monitor bgp"`), Ze streams BGP events instead. A user whose profile denies `monitor bgp` gets the refusal and no dashboard.

Auto-refreshing once a second. Sortable, color-coded peer table with router identity, state, uptime, and update rates. Navigate with `j` and `k`, sort with `s` or `S`, hit Enter to drop into a peer's detail page, and Esc to exit.

Every column sorts by its value, not by the text it prints: addresses numerically (10.0.0.9 before 10.0.0.10, IPv4 before IPv6), uptime as a duration (59s before 1m0s), state by session progress, and Rate by the measured rate. A peer with no measured rate yet shows `--` and sorts after every peer that has one. Ties break on the peer address, so the order never shuffles between refreshes, and the highlight stays on the peer you selected when `s` or `S` re-orders the table.

The selected row is marked with a `>` prefix and bold text, not a background color. A peer keeps its own state color (green for established, yellow for a negotiating state, red for down) on the selected row too. Column widths are computed from what the terminal actually shows, not from the raw text length, so a colored State value still lines up under its header instead of drifting right.

If the CLI loses its connection to the daemon, `monitor bgp` prints the fault below the table in red. The header above the table never reports connection status: it states BGP facts only (AS, router ID, uptime, and the peer count). While the connection is healthy, no fault line is printed.

In the browser CLI, enter `run monitor bgp` in configuration mode, or `monitor bgp` in operational mode. The live view provides buttons for sorting, selection, peer detail, returning to peers, and help. **Stop**, Ctrl+C, or entering a new command ends updates and returns the input prompt. These controls use your signed-in account for reads and detail requests.

This is the screen you leave open on a side monitor when you are about to touch something risky. It is also the fastest way to confirm at a glance that a session you just brought up is actually moving messages.

## The event stream

```bash
ze cli -c "monitor event"
```

The raw firehose. Filter it before it overwhelms you.

```bash
ze cli -c "monitor event | limit peer upstream | limit event update | limit direction received"
ze cli -c "monitor event | limit event state"        # Just up and down
ze cli -c "monitor event | limit event !keepalive"   # Everything except keepalives
```

The filters compose. Each `| limit` key is given at most once. `limit peer <selector>` takes an address, a name, a glob or a remote AS (`as65001`), and a `!` in front of a name or address excludes it. `limit event <type>[,<type>]` keeps the listed event types, and `limit event !<type>` leaves them out. `limit direction received` or `limit direction sent` narrows to one side of the conversation. One word after `monitor event` is the event selection, so `monitor event update` streams updates only. The recognized BGP event types are `update`, `open`, `notification`, `keepalive`, `refresh`, `state`, `negotiated`, `eor`, and `rpki`.

In an interactive CLI session, command output and log-style monitors retain the most recent 512 KiB of display text. When older output is trimmed, the view begins with `[earlier output omitted]`. `clear` empties the scrollback and removes the notice. Ping and traceroute log views share the same 512 KiB limit. Streaming output from `ze cli -c` and supported `| save` pipes keep complete output.

For scripts, pipe the stream through `| json` and parse it. Every event uses the same envelope: a `peer` block, a `message` block with `id`, `direction`, and `type`, and the per-event payload (`update` carries `next-hop`, `as-path`, `local-preference`, and the per-family NLRI lists; `state` carries the new FSM state).

## Prometheus

Ze exposes a Prometheus endpoint when you set `telemetry { prometheus { ... } }` in the config. Metrics refresh every ten seconds.

The metrics you actually need most of the time are these.

| Metric | Why you care |
|---|---|
| `ze_peer_state{peer}` | 3 means Established. Anything else is a graphable problem. |
| `ze_peer_filter_data_wait{peer}` | 1 while an import filter without its data, such as an IRR prefix list, keeps the peer from starting. After one minute `ze show doctor` reports `doctor-bgp-peer-awaits-filter-data`, with the command that repairs it. |
| `ze_irr_refresh_outcomes_total{result}` | Fetches of an IRR prefix list by result. Any result but `stored` keeps the old list in force. See [bgp-filter-irr](bgp-filter-irr#metrics). |
| `ze_peer_messages_received_total{peer,type}` | Update rate, broken down by message type. |
| `ze_peer_messages_sent_total{peer,type}` | Same for outbound. |
| `ze_bgp_prefix_count{peer,family,mode}` | Current per-family prefix count for a peer (`mode`: `offered` or `installed`). |
| `ze_bgp_prefix_ratio{peer,family,mode}` | `count / maximum`. Alert above 0.9. |
| `ze_bgp_prefix_warning_exceeded{peer,family,mode}` | 1 if the warning threshold has been crossed. |
| `ze_bgp_pool_used_ratio` | Forwarding pool utilization. Anything above 0.8 means you are close to congestion teardown. |
| `ze_uptime_seconds` | The reactor's uptime. |
| `ze_info{version,router_id,local_as}` | Tag for joins. |

There are also histograms for connection timing (`ze_peer_dial_seconds`, `ze_peer_connect_attempt_seconds`, `ze_peer_backoff_seconds`), per-peer overflow counters, and prefix-limit teardown counters. The full list lives in the in-tree monitoring guide.

### Counters that name something silently dropped

Each of these counts an action Ze took that nothing else reports to an operator. A non-zero rate is worth an alert.

| Metric | Labels | What an increment means |
|---|---|---|
| `ze_bgp_announce_dropped_oversize_total` | `rail`, `stage` | An announce did not fit its build buffer and never reached one peer. Ze queries the encoded size before it writes, so the announce is abandoned whole and no truncated UPDATE goes out. The peer is not notified and the session is not disturbed. |
| `ze_bgp_wellknown_community_suppressed_total` | `community` | A route carrying NO_EXPORT, NO_ADVERTISE, or NO_EXPORT_SUBCONFED was withheld from one destination peer. One observation is one destination, so a route withheld from 20 peers counts 20. The suppression is not configurable and is never logged per route. |
| `ze_bgp_update_modify_failed_total` | `reason` | A configured egress modification (a next-hop rewrite, a community strip, a private-ASN removal) did not fit the route it applied to. Treat any increment as a policy that did not take effect. |
| `ze_bus_send_refused_total` | `participant`, `message` | A bus send was refused by the compiled bus filter. For BGP sends, `participant` is the endpoint (`unset` if unnamed) and `message` is `bgp:update`, `bgp:refresh`, or `bgp:raw`. Operator commands authorize through AAA and bypass the plugin send filter. |
| `ze_bgp_open_in_established_total` | `peer` | A peer tried to re-negotiate mid-session. Ze answers with a Finite State Machine Error NOTIFICATION (code 5) and closes the connection. |
| `ze_bgp_update_span_spill_total` | `peer` | A received UPDATE carried more path attributes than the inline span capacity of 8, so the remainder went on the heap. A public-internet corpus of 112M routes has 99.9% at 8 or fewer. The count is taken after publication-time repairs: an ordinary session first drops unrecognized non-transitive attributes, while a route-server client session retains them, so the same UPDATE can stay under the limit on one and spill on the other. It never measures the untouched wire attribute set. |
| `ze_bgp_open_rejected_bad_peer_as_total` | `peer` | An OPEN was refused with NOTIFICATION 2/2 Bad Peer AS: AS 0 (RFC 7607 Section 2), or an AS that is neither the configured `session asn remote` nor, with `migration` under `session asn`, the other AS of the migration pair (RFC 7705 Section 4.2). Usually a mistyped `session { asn { remote <asn>; } }` on one side. |
| `ze_bgp_update_nlri_malformed_total` | `peer`, `action` | A received typed NLRI (BGP-MUP) had a malformed body: `withdrawn` when treated as withdrawn, `discarded` when no route key forms to withdraw it by. |
| `ze_bgp_as_set_withdrawn_total` | | A route was written to a peer as a withdrawal because its AS_PATH or AS4_PATH held an AS_SET or AS_CONFED_SET (RFC 9774 Section 3), whatever produced it. A warning line, at most one a second per peer, names the peer. |
| `ze_rib_policy_hidden_paths` | `source` | Paths the Loc-RIB holds but an import chain (`<protocol> filter import`, `rib filter import`) hid. `show rib <prefix>` shows each one and the chain that hid it. |
| `ze_plugin_delivery_failures_total` | `plugin` | An event batch sent with no caller waiting failed to reach the plugin. `show doctor` reports it under `doctor-plugin-delivery-failed`. |
| `ze_plugin_delivery_slow_batches_total` | `plugin` | An event batch took over 500 ms to reach the plugin, on any transport. |
| `ze_rib_policy_rejected_total` | `source`, `chain` | Rejections by an import chain (`chain` is `source` or `central`). A reload counts a stored path again only when its verdict changes. |
| `ze_rib_srv6_sid_unresolvable_exclusions_total` | `family` | SRv6 service paths excluded before best-path selection because their extracted Service SID has no covering route in the Loc-RIB (`srv6-sid-resolvability`). |
| `ze_bgp_adj_rib_out_suppressed_total` | `peer` | A route was not sent to the peer because the peer already held it with the same attributes. Normal, and it tells a duplicate from a drop. |
| `ze_bgp_adj_rib_out_withheld_total` | `peer` | A withdrawal was not sent to the peer because the session had advertised nothing for it to name. |
| `ze_bgp_adj_rib_out_held_for_rib_total` | `peer` | A direct withdrawal was held back because the RIB's selected route holds that prefix on the peer. |
| `ze_adjribin_routes_filtered` | `peer` | Routes retained in `bgp-adj-rib-in` as import-filtered for `rs-client true` peers (RFC 7947 Section 2.1). |

### Contained panics

`ze_task_panics_total{component,task}` counts panics recovered at a network-input task boundary. Each one ended one unit (a BGP session, an OSPF interface reader, an L2TP tunnel, an SSH session, a gNMI call, one received packet) while Ze kept running. Any value above zero is a Ze defect: the ERROR log line names the unit and the stack, and `ze show crashes` lists a crash record of kind `recovered` to attach to the bug report. A component's tasks appear at zero once the component has a metrics registry. The in-tree monitoring guide lists every `component` and `task` pair and what one panic ends.

### PPPoE client IPv6

A home CPE on a PPPoE WAN publishes whether IPv6 reached the WAN and whether it holds a prefix for the LAN, one series per `pppoe-client` name:

| Metric | Meaning |
|---|---|
| `ze_pppoe_client_ipv6cp_opened{name}` | 1 while IPv6CP is Opened and IPv6 passes on the session |
| `ze_iface_delegated_prefixes_held{name}` | Delegated prefixes the client's DHCPv6 lease holds |
| `ze_pppoe_client_renegotiations_total{name}` | Network-phase LCP renegotiations the client started |

An alert on `ze_pppoe_client_ipv6cp_opened == 1 and ze_iface_delegated_prefixes_held == 0` finds a WAN with IPv6 whose ISP has not delegated a prefix. `show interface pppoe-client` shows the prefixes and their remaining lifetimes.

### Session lifecycle

| Metric | Type | Labels |
|---|---|---|
| `ze_peer_sessions_established_total` | counter | `peer` |
| `ze_peer_session_flaps_total` | counter | `peer` |
| `ze_peer_state_transitions_total` | counter | `peer`, `from`, `to` |
| `ze_peer_notifications_sent_total` | counter | `peer`, `code`, `subcode` |
| `ze_peer_notifications_received_total` | counter | `peer`, `code`, `subcode` |
| `ze_peer_session_duration_seconds` | gauge | `peer` |
| `ze_bgp_connect_retry_counter` | gauge | `peer` |

`ze_bgp_connect_retry_counter` is RFC 4271 Section 8.1.1 mandatory session attribute 2: the number of times this peer has tried to establish a session. The FSM raises it by one on each teardown that Section 8.2.2 gives an increment clause. Two events set it back to zero, and only these two: the operator starts the peer, and the operator stops it. A reconnect does not.

It is a **gauge, not a counter**, because those operator resets make the value go down, and a Prometheus counter that goes down reads as a counter reset to `rate()`. Use the value directly. The same number is on `show bgp peer | limit ip <address>` as `connect-retry-counter`.

### Selected BGP RIB and SysRIB view

| Metric | Type | Labels | Description |
|---|---|---|---|
| `ze_rib_selected_current_keys` | gauge | | Current selected native keys in the BGP RIB |
| `ze_rib_selected_destinations` | gauge | | Admitted destination sessions |
| `ze_rib_selected_pending_keys` | gauge | | Pending reconciliation keys across current destinations |
| `ze_rib_selected_inflight_keys` | gauge | | Keys in final-writer batches currently in flight |
| `ze_rib_selected_failed_destinations` | gauge | | Current destinations with an unresolved output failure |
| `ze_rib_selected_batches_total` | counter | `outcome` | Batches by `outcome` (`completed` or `failed`) |
| `ze_rib_view_ready` | gauge | | 1 when the authoritative SysRIB view and its output are synchronized |
| `ze_rib_view_resync_total` | counter | | SysRIB view reconstruction attempts |
| `ze_rib_view_pending_prefixes` | gauge | | Prefixes held for SysRIB snapshot or forwarding reconciliation |

### Traffic control qdisc and class metrics

Whenever `telemetry { prometheus { enabled true; } }` is active on Linux, a 1-second push collector exports live kernel queueing discipline and class statistics independently of `netdata.enabled` and without requiring a `traffic { control { } }` block. Stale series are removed automatically, read errors raise `doctor-traffic-qdisc-metrics-read-failed`, and VPP omits these series.

| Metric | Type | Labels | Description |
|---|---|---|---|
| `ze_traffic_qdisc_bytes_total` | gauge | `interface`, `qdisc`, `handle` | Qdisc transmitted bytes (raw kernel counter) |
| `ze_traffic_qdisc_packets_total` | gauge | `interface`, `qdisc`, `handle` | Qdisc transmitted packets (raw kernel counter) |
| `ze_traffic_qdisc_qlen` | gauge | `interface`, `qdisc`, `handle` | Qdisc instantaneous queued packets |
| `ze_traffic_qdisc_backlog_bytes` | gauge | `interface`, `qdisc`, `handle` | Qdisc instantaneous queued bytes |
| `ze_traffic_qdisc_drops_total` | gauge | `interface`, `qdisc`, `handle` | Qdisc dropped packets (raw kernel counter) |
| `ze_traffic_qdisc_overlimits_total` | gauge | `interface`, `qdisc`, `handle` | Qdisc rate-limit overlimit events (raw kernel counter) |
| `ze_traffic_qdisc_requeues_total` | gauge | `interface`, `qdisc`, `handle` | Qdisc requeued packets (raw kernel counter) |
| `ze_traffic_class_bytes_total` | gauge | `interface`, `qdisc`, `class`, `handle` | Class transmitted bytes (raw kernel counter) |
| `ze_traffic_class_packets_total` | gauge | `interface`, `qdisc`, `class`, `handle` | Class transmitted packets (raw kernel counter) |
| `ze_traffic_class_qlen` | gauge | `interface`, `qdisc`, `class`, `handle` | Class instantaneous queued packets |
| `ze_traffic_class_backlog_bytes` | gauge | `interface`, `qdisc`, `class`, `handle` | Class instantaneous queued bytes |
| `ze_traffic_class_drops_total` | gauge | `interface`, `qdisc`, `class`, `handle` | Class dropped packets (raw kernel counter) |
| `ze_traffic_class_overlimits_total` | gauge | `interface`, `qdisc`, `class`, `handle` | Class rate-limit overlimit events (raw kernel counter) |
| `ze_traffic_class_requeues_total` | gauge | `interface`, `qdisc`, `class`, `handle` | Class requeued packets (raw kernel counter) |

### Traffic usage metrics

When `traffic { usage { enabled true; ... } }` is active on Linux, the eBPF TCX plugin exports 5 IPv4 and IPv6 `GaugeVec` series (see [Traffic Usage](traffic-usage)):

| Metric | Type | Labels | Description |
|---|---|---|---|
| `ze_traffic_usage_ingress_port_bytes_total` | gauge | `interface`, `dst_port`, `protocol` | Ingress bytes per destination port and protocol |
| `ze_traffic_usage_egress_port_bytes_total` | gauge | `interface`, `src_port`, `protocol` | Egress bytes per source port and protocol |
| `ze_traffic_usage_ingress_bytes_total` | gauge | `interface`, `src_ip` | Ingress bytes per source IPv4 or IPv6 address (`track-ip` only) |
| `ze_traffic_usage_egress_bytes_total` | gauge | `interface`, `dst_ip` | Egress bytes per destination IPv4 or IPv6 address (`track-ip` only) |
| `ze_traffic_usage_map_entries` | gauge | `interface`, `map` | Live entry count per BPF map |

### Managed fleet metrics

Fleet management is an experimental, post-release capability. A hub serving managed clients exports fleet session, fetch, hash-chain, and registry metrics, and managed clients export their local hash-chain counters:

| Metric | Type | Labels | Description |
|---|---|---|---|
| `ze_managed_clients_declared` | gauge | | Managed clients declared in the running hub config |
| `ze_managed_clients_connected` | gauge | | Managed clients currently connected to the hub |
| `ze_managed_handshakes_pending` | gauge | | Unauthenticated managed handshakes in progress (cap 32) |
| `ze_managed_config_fetch_total` | counter | `result` | Hub config fetch requests (`served`, `current`, `error`) |
| `ze_managed_config_changed_pushed_total` | counter | | `config-changed` notifications pushed to clients |
| `ze_managed_device_records_written_total` | counter | `result` | Persisted device history writes (`ok`, `failed`) |
| `ze_managed_config_held_total` | counter | `result` | Held config uploads recorded on the hub (`stored`, `refused`) |
| `ze_managed_chain_mismatches_total` | counter | | Hub-observed SHA-1 config hash chain mismatches |
| `ze_managed_chain_resyncs_total` | counter | `method`, `result` | Hub hash chain resync outcomes (`method`: `diff`, `full`, `reanchor`, `result`: `ok`, `failed`) |
| `ze_managed_client_chain_mismatches_total` | counter | | Client-detected config hash chain mismatches |
| `ze_managed_client_resyncs_total` | counter | `method`, `result` | Client resync attempts (`method`: `diff`, `full`, `result`: `applied`, `fallback`, `failed`) |

### AAA login-service and security parse metrics

| Metric | Type | Labels | Description |
|---|---|---|---|
| `ze_aaa_login_service_refused_total` | counter | `service` | Login attempts refused by `system authorization login-service` (`ssh`, `web`, `looking-glass`, `rest`, `grpc`, `gnmi`, `mcp`, or `unknown`) |
| `ze_gnmi_login_refused_total` | counter | `reason` | gNMI logins refused: `credential`, or `limit` for a client past 10 refused logins in a minute |
| `ze_lg_login_refused_total` | counter | `reason` | Looking glass logins refused, with the same two reasons |
| `ze_ipsec_malformed_inbound_total` | gauge | | Cumulative inbound IKE packets dropped on wire parse errors |
| `ze_ipsec_send_failures_total` | gauge | `peer`, `kind` | Cumulative IKE datagram send failures (`kind`: `ike`, `path-probe-df-clear`) |
| `ze_ppp_malformed_frames_total` | counter | `protocol`, `reason` | Malformed PPP frames or control packets (`protocol`: `frame`, `lcp`, `ipcp`, `ipv6cp`, `reason`: `parse-error`, `echo-missing-magic`) |
| `ze_pppoe_discovery_parse_errors_total` | counter | | Malformed PPPoE discovery frames discarded before server handling |

### Service source access refusals

Every service with `allow-from` and `deny-from` counts the connections or datagrams it refuses in `ze_<service>_source_refused_total{reason}`, where `<service>` is one of `ssh`, `web`, `rest`, `grpc`, `gnmi`, `mcp`, `lg`, `prometheus`, `plugin_hub`, `bmp`, `image_server`, `tftp_server`, `l2tp`, `radius_coa`, `as112`, `geodns` or `dns_resolver`. The reason is `denied` when a `deny-from` prefix decides, and `not-allowed` when no `allow-from` prefix matches. WireGuard refusals are counted in the firewall: `show firewall ruleset | limit name wireguard_source_access`. See [source access lists](source-access-lists).

### Container metrics

| Metric | Type | Labels | Description |
|---|---|---|---|
| `ze_container_instances` | gauge | `state` | Configured containers in each state (`running`, `waiting-image`, `restarting`, `stopped`, `disabled`, `failed`) |
| `ze_container_instance_running` | gauge | `name` | 1 while the container runs |
| `ze_container_instance_restarts_total` | counter | `name` | Automatic restarts after the first start |
| `ze_container_instance_last_exit_status` | gauge | `name` | Last exit code, or 128 plus the signal number |
| `ze_container_instance_oom_kills_total` | counter | `name` | Out-of-memory kills |
| `ze_container_instance_healthy` | gauge | `name` | 1 when the configured `health-check` passes |
| `ze_container_instance_health_checks_total` | counter | `name`, `result` | Health checks by outcome (`healthy`, `unhealthy`, `timeout`, `error`) |

See [Containers](containers).

## Plugin event subscription

Plugins declare the messages they receive through the SDK and receive them by default once declared under `bus { endpoint ... }`. Add a `receive` filter only when narrowing which messages or senders reach the endpoint:

```text
bus {
    endpoint my-plugin {
        external {
            run "/usr/local/bin/my-plugin";
        }
        encoding json;
        receive {
            allow [ bgp:update bgp:state ];
        }
    }
}
```

A plugin send rejected by the compiled bus filter is counted by `ze_bus_send_refused_total{participant,message}`. The plugin receives each event through its `OnEvent` callback. The set of recognized event types matches the CLI filter list plus any extra types a plugin registers itself.

## OS metrics (Netdata-compatible)

Ze includes OS collectors that read `/proc` and `/sys` and expose system metrics through Prometheus, named and labeled after Netdata's Prometheus exporter, so dashboards built on Netdata's metric names can read them. No test compares the names, values or metric count against a running Netdata. The collectors are enabled automatically when the telemetry prometheus block is configured.

| Collector | Metrics |
|---|---|
| CPU | Per-core user/system/idle/iowait/steal, load averages, context switches. |
| Memory | Total, available, buffers, cached, swap, slab, hugepages. |
| Network | Per-interface rx/tx bytes/packets/errors/drops, carrier state. |
| Disk | Per-device reads/writes/io-time, filesystem usage. |
| Conntrack | Entries, max, searches, found, new, invalid, expect. |
| IPv6 | Per-interface in/out/forwarded/discarded counts. |
| Softirqs | Per-CPU softirq counts by type. |
| Sockstat6 | IPv6 socket statistics. |

## Host hardware metrics

On Linux, when the Prometheus exporter is active, Ze registers 11 `ze_host_*` gauges (refreshed every 30 seconds from a 60-second inventory cache):

| Metric | Labels | Description |
|---|---|---|
| `ze_host_memory_total_bytes` | | Total physical memory in bytes |
| `ze_host_memory_available_bytes` | | Available physical memory in bytes |
| `ze_host_cpu_logical_count` | | Number of logical CPUs |
| `ze_host_cpu_physical_cores` | | Number of physical CPU cores |
| `ze_host_uptime_seconds` | | Host uptime in seconds |
| `ze_host_ecc_correctable_errors_total` | | ECC correctable error count (gauge mirroring kernel counter) |
| `ze_host_ecc_uncorrectable_errors_total` | | ECC uncorrectable error count (gauge mirroring kernel counter) |
| `ze_host_nic_link_speed_mbps` | `name` | NIC link speed in Mbps |
| `ze_host_nic_carrier` | `name` | NIC carrier state (1=up, 0=down) |
| `ze_host_storage_size_bytes` | `name` | Block device size in bytes |
| `ze_host_thermal_temp_mc` | `name`, `device` | Thermal sensor reading in millicelsius |

SMART disk health and NIC firmware versions are CLI-only (`show host | storage`, `show storage smart`, and `show host | nics`), not Prometheus metrics.

## Continuous monitoring commands

### monitor ping

```bash
monitor ping <target>
monitor ping <target> interval 500ms
```

Continuous ICMP ping with live statistics: Sent, Recv, Loss%, Last, Min, Avg, Max, StDev. Use `| log` for scrollback output suitable for correlation with other events.

### monitor traceroute

```bash
monitor traceroute <target>
monitor traceroute <target> | log | origin
monitor traceroute <target> | log | resolve
```

mtr-style continuous traceroute with per-hop loss and latency statistics. `| log | origin` appends one line per round and annotates hops with ASN names. `| log | resolve` adds reverse DNS hostnames.

### monitor system netlink

```bash
monitor system netlink all
monitor system netlink link
monitor system netlink route
```

Streams live kernel events as JSON. Replaces `ip monitor`. Useful for observing route additions/deletions, link state changes, and address changes in real time.

### monitor interface rate

```bash
monitor interface rate
monitor interface rate | limit name eth0
```

Live per-interface rate tracking (rx/tx bytes, packets, errors, drops).

## Live packet capture

```bash
show capture interface eth0 format text tcp port 179 | first 10
show capture interface eth0 duration 10s format pcap tcp port 179
```

Replaces `tcpdump`. Uses AF_PACKET with BPF filters. Output in text or pcap format. The filter (`tcp port 179`) goes last.

## Diagnostics

Ze includes runtime diagnostics for production debugging. See [Production Diagnostics](production-diagnostics) for the full symptom-based guide.

| Feature | CLI |
|---|---|
| BGP FSM history | Global event ring and per-peer state transition history. |
| L2TP FSM history | Per-session event ring with disconnect reasons. |
| Capture rings | BGP, L2TP, and BFD packet capture rings, pcap export. |
| VPP trace | VPP per-node packet trace capture. |
| TCP connectivity | `show tcp-check <ip> <port>` for port probing. |
| Path tracing | `show traceroute <target>` for single-shot ICMP trace. |
| Socket state | `show system sockets` replaces `ss`. |
| Kernel log | `show system kernel-log` replaces `dmesg`. |
| Goroutine dump | `show system goroutines` for leak detection. |
| FD monitoring | `show system file-descriptors` for exhaustion detection. |
| Profiling | `show system profile cpu` or `show system profile heap` for pprof profiles. |
| DNS diagnostics | `show dns lookup <name>` and `show dns cache list` for DNS resolution and cache inspection. |
| Crash capture | `show crashes` for enriched panic reports (build/runtime metadata, ring-buffer context). |
| SMART disk health | `show storage smart` for per-device health, temperature, and self-test schedule. |
| Host resource trends | `show host trend` for built-in resource growth and exhaustion tracking (experimental). |
| PKI certificates | `show pki certificate pem \| limit name <name>` / `bundle pem confirm \| limit name <name>` / `fingerprint \| limit name <name>` for export and inspection. |
| Structured log query | Slog ring buffer query for recent structured log entries. |
| Readiness | `ze doctor` / `show doctor`: every known problem, each with a `fix:` line naming the command that clears it. See [Health Checks](health-checks). |
| Component health | `show health` and `/health` endpoint with per-component status (bgp, fib, firewall, iface, plugins, vpp, ipsec, pki, l2tp). |

## See also

- [Show commands](show-commands) for the read-only snapshot view.
- [Production Diagnostics](production-diagnostics) for symptom-based troubleshooting.
- [Health Checks](health-checks) for the health registry and `ze doctor`.
- [Plugins](plugins) for the event-bus consumer model.
- [Logging](logging) for log levels and backends.

> Adapted from [main/docs/guide/monitoring.md](https://github.com/ze-software/ze/blob/main/docs/guide/monitoring.md).
