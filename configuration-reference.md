> **Pre-Alpha.** This page describes behavior that may change.

The exact shape of every configuration field in Ze lives in the YANG schemas themselves, not in a separately-maintained reference. The schemas are the code, and `ze schema show` prints them verbatim. This page is the index of the sources you read when you need the exact answer.

## Where the answers live

**The YANG schemas.** Under `main/internal/component/config/` and the per-plugin schemas under `main/internal/component/bgp/schema/`, `main/internal/component/bgp/plugins/*/schema/`, and `main/internal/component/iface/schema/`. Read them directly for the exact type, default, and validation rule for a leaf.

**`ze schema show`.** Runtime introspection reads from the same schemas the daemon uses. `ze schema list` gives you every registered module; `ze schema show <module>` prints the full YANG content of one.

```bash
ze schema list
ze schema show ze-bgp-conf
ze schema methods ze-bgp-conf        # All RPCs with parameters
```

See [Introspection](introspection) for the full set of schema discovery commands.

**The in-tree guide.** `main/docs/guide/configuration.md` is the hand-written version of the same material. It covers the common cases well. It is not exhaustive, but it is the fastest path to an answer for the common questions.

## Retired keywords

Ze accepts one spelling for each field and rewrites no file for you. A keyword Ze used to accept is refused as an unknown field, and the parse error names what to write instead: `unknown field in <block>: process (process is retired: write attach process instead) (line N)`. The retired keywords today:

| Retired | Write instead |
|---------|---------------|
| `process <name> { ... }` inside a peer or group | `attach process <name> { ... }` |
| `admin-distance` | `distance`, inside `rib { distance { ... } }`, which declares every protocol |
| `certificate-fingerprint` | `ca <pki-ca-name>`, naming the certificate authority root exported from the hub |

## See also

- [Configuration overview](overview) for the model and the commit workflow.
- [YANG model](yang-model) for how the schemas drive every surface.
- [BGP peers](peers) for the per-peer reference.
- [Introspection](introspection) for the schema discovery commands.
- [In-tree configuration guide](https://github.com/ze-software/ze/blob/main/docs/guide/configuration.md) for the hand-written long form.
