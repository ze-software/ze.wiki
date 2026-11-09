> **Pre-Alpha.** This page describes behavior that may change.

Named AS-path regex filter (ordered entries, first match wins, accept/reject). Matches routes by AS-path regular expression using Go RE2 semantics (ReDoS-safe).

## Category

Policy.

## Configuration

Defined under the top-level `policy { }` root and referenced by name in peer filter chains:

```text
policy {
    as-path-list no-transit {
        entry ".*65000.*" {
            action reject;
        }
        entry ".*" {
            action accept;
        }
    }
}

bgp {
    filter {
        import { filters [ no-transit ]; final accept; }
    }
}
```

Each entry is keyed by regex. `action` is `accept` (default) or `reject`. Entries are evaluated in order; first match wins. The regex is matched against the space-separated decimal AS-path string.

## Source

`internal/component/bgp/plugins/filter_aspath/`
