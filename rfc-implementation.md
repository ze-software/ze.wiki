> **Pre-Alpha.** This page describes behavior that may change.

Ze implements a lot of standards documents. This page describes what stands behind that claim, including the parts that do not flatter it.

The short form: for every document Ze **enrols**, every MUST-level requirement in that document is either bound to tests that prove it in both directions, or carries a written reason why it is not. `./le rfc check` refuses the moment that stops being true. It is a stage of the full verification (`./le verify current`), which GitHub CI runs on every pushed commit.

Published figures and interactive tables live on the website at the [RFC coverage map](https://ze-software.net/quality/rfc-map/) (`/quality/rfc-map/`) and the [RFC compliance report](https://ze-software.net/quality/rfc-compliance/) (`/quality/rfc-compliance/`).

## Published RFC snapshot (2026-11-30)

The counting rules and history are recorded in [`plan/records/rfc-counting-history.md`](https://github.com/ze-software/ze/blob/main/plan/records/rfc-counting-history.md). As of 2026-11-30, published RFC figures count published IETF RFCs only:

| Measure | Published RFCs (2026-11-30) |
|---|---:|
| Implemented published RFCs | 193 |
| Implemented RFCs awaiting requirements review | 0 |
| Verified mandatory requirements (MUSTs) | 2,674 |
| Applicable mandatory requirements | 4,624 |
| Share verified (all applicable MUSTs) | 57.8% |
| Mandatory requirements for shipped features | 3,329 |
| Share verified (shipped features) | 80.3% |

### Counting rules

- **Non-RFC specifications counted separately.** Seven specifications from other publishers (GRUB environment block, Linux efivarfs, ext4 disk layout, serial console, OpenConfig gNMI authentication, sFlow v5, and ONIE NOS interface) live under `standards/<publisher>/` and are excluded from published RFC counts.
- **Internet-Drafts separated.** Seven enrolled `draft-*` Internet-Drafts are tracked separately in `DraftSections` and cannot be named as release-profile targets (`checkUseCases` refuses required `Use cases` on any `draft-*`).
- **Superseded requirements count as proven when satisfied.** When an older RFC requirement is marked `{superseded: restated as <RID>}` and its replacement in a newer RFC is proven, or marked `{superseded: dropped}` for a newer RFC Ze implements, it counts as proven rather than an open gap.
- **Default-path behavior governs compliance.** When Ze's default behavior satisfies an RFC MUST and tests verify it, an operator's ability to write custom policy overrides that break the RFC does not mark the requirement partial or a gap.
- **Non-software and non-Ze-role clauses are `{not-applicable}`.** Clauses binding only human operators, network topology, IANA, IETF processes, or roles Ze does not play (including section-heading role scoping verified against the source text) are excluded from the owed denominator with checked evidence.

The detailed ledger breakdown below comes from an earlier snapshot (2026-11-09) and names the file or command that produces each number so you can reproduce current counts directly from the repository.

## The shape of it

| Question | Answer | Where to check |
|---|---|---|
| Which documents are held to this? | 204 enrolled of 242 summaries: 196 RFCs, 7 IETF drafts, and the sFlow v5 specification | `rfc/enrolled.txt`, generated from each summary's `Meta` table |
| Held to what? | 4,817 gated MUST-level requirements, one per extracted obligation, out of 5,382 MUST-level requirements across all summaries | header of `ai/RFC-REQUIREMENTS.md` |
| What counts as proof? | a positive **and** a negative test, each naming the requirement identifier | `RFC requirement:` tags in the tests |
| How many are proven that way? | about half. The rest each carry a written annotation, and the `{single-polarity}` ones are proven in the one direction that exists | `Both` and `Annotated` columns of the index, per document |
| What happens when an obligation is not met? | a `{gap}` annotation saying so, and a matching disclosure on the public status page | `rfc/short/<stem>.md`, [`rfc-status.md`](https://github.com/ze-software/ze/blob/main/docs/features/rfc-status.md) |
| What enforces it? | 45 check functions in `./le rfc check` | `grep -h '^func check' internal/le/rfc/check*.go` |
| Is any enforced requirement unaccounted for? | one, in RFC 9234, proven in one direction only. The other 374 requirements that still owe work sit in summaries that are not enrolled | `Outstanding` column of the index |

Three files are worth opening before the rest of this page makes sense.

| File | What it holds |
|---|---|
| [`ai/RFC-REQUIREMENTS.md`](https://github.com/ze-software/ze/blob/main/ai/RFC-REQUIREMENTS.md) | The index. Coverage per RFC, the audit, discrimination and extraction rollups, and the declared remainder. About 100 KB. |
| `rfc/requirements/<stem>.md` | One file per document, holding that document's requirement rows with the tests that prove each one. 231 files. |
| [`docs/features/rfc-status.md`](https://github.com/ze-software/ze/blob/main/docs/features/rfc-status.md) | The plain-English view: one row per RFC, with the named gaps written out in prose. |

The split is recent. The ledger used to be one generated file of 1,073,168 bytes, so reading one RFC's coverage meant opening a megabyte, and moving one tagged test rewrote the whole file. Read one document without opening the index:

```bash
cat rfc/requirements/rfc7606.md
```

## Requirements have identifiers, and tests bind to them

A tracked document gets a summary under `rfc/short/<stem>.md`. The summary is a compression of the normative text, not a paraphrase of it: each MUST-level line quotes the obligation and carries a permanent identifier of the form `RFC7606-7.1-1`, meaning RFC 7606, section 7.1, first obligation.

That identifier is the contract. A test claims a requirement by naming it in a comment:

```go
// RFC requirement: RFC9234-4.1-1 positive -- a peer with a configured role advertises
// exactly one Role capability (code 9) in its OPEN.
// RFC requirement: RFC9234-4.1-1 negative -- a peer with no role, or an invalid or empty
// role, advertises no Role capability.
```

Both directions are required. A test that only proves the accept case still passes when the code accepts everything, and a test that only proves the reject case still passes when the code rejects everything. Demanding both means the pair fails on a blanket answer in either direction.

The links in `rfc/requirements/` are derived from those tags, never written by hand. Nobody maintains a table of which test covers which requirement, so nobody can quietly fix the table instead of the code. Identifiers are also allocated on a ratchet, which here means a check that only lets a number move one way: a new identifier cannot reuse one a section has already issued.

## What a green build actually proves

A tag is worth exactly what runs it. Ze records two things about every piece of evidence: which layer the test exercises, and whether any pipeline executes it.

| Evidence | Test file | Run by | On every push? | Links today |
|---|---|---|---|---|
| `unit/verify` | `*_test.go` | the unit stage of the full verification | yes | 9,411 |
| `functional/verify` | `*.ci` | `./le test functional gating`, `./le test functional exabgp` | yes, for the suites those actions name | 153 |
| `editor/verify` | `*.et` | `./le test functional editor` | yes | 0 |
| `interop/nightly` | `*.go` under `internal/le/interoplab/` | `./le test integration interop`, `interop-ipsec`, `interop-radius`, and two `./le test deployment` scenarios | no, scheduled and advisory | 59 |

A unit test proves the algorithm. A `.ci` test proves the daemon exposes the behavior to a user. An interop scenario proves a foreign implementation accepts it. These are not interchangeable, so every requirement row prints the distinction beside each test.

**Read that last column honestly: 9,411 of the 9,623 links are unit tests.** RFC evidence in Ze is overwhelmingly algorithm-level. The daemon-level and peer-level suites are large and run constantly, but they are mostly not bound to requirement identifiers yet, so they do not appear here. That is the biggest single weakness in this system today.

Three rules follow, and each exists because the alternative was tried:

- **A tag in a suite no pipeline runs is refused outright.** Not accepted with a caveat: refused, with an error naming the file. Moving a tagged test into an unrun suite is a build failure, not a quiet downgrade.
- **A tag in a package that does not compile is refused too.** The scanner reads text, so it once credited six requirements to a package holding an undefined symbol, where not a single test could run. Every package carrying a tag is now type-checked.
- **Evidence cannot be silently downgraded.** Swapping a functional test for a unit test on the same requirement fails the check even though the tag count is unchanged. The same applies to trading a proof that runs on every push for one that runs only nightly.

## What cannot silently get worse

The checker reads the working tree, and a tree cannot tell "never proven" from "stopped being proven". Many of the checks therefore compare against the previous commit rather than judging the tree alone. Nine are the named ratchets:

| Ratchet | Fires when |
|---|---|
| Enrolment only moves forward | a document whose requirements were enforced stops being enforced |
| Proof only moves forward | a requirement loses a direction it had at `HEAD`. Annotating it `{gap}` is not the escape, it is the move being blocked |
| Gating only moves forward | a requirement drops from MUST level to an advisory level, unless a dated correction quotes the RFC |
| Requirements do not vanish | a requirement identifier disappears from its summary, unless a dated retirement shows no sentence of the RFC states it |
| Adding a document adds checking | a summary new since `HEAD` declares MUST-level requirements and is not enrolled |
| Evidence only moves forward | a requirement loses an evidence layer or pipeline it had at `HEAD` |
| Extraction sign-off only moves forward | a signed document loses its sign-off, or its excluded-site count rises with no fresh reason and date |
| An exclusion carries its evidence | a `{not-applicable}`, `{feature-declined}` or `{lower-layer}` row added or changed lacks the evidence its kind owes, such as the RFC sentence that binds another role |
| A claim keeps its proof | a newly tagged test carries no discrimination record, or a recorded proof no longer verifies (below) |

Further one-way checks cover public disclosure, the audit verdicts described below and the identifier allocation above.

The fourth one exists for an unglamorous reason. Without it, deleting a checklist line would be the cheapest route from red to green, cheaper than declaring a gap, because a gap costs a public disclosure row. The check would then be pressuring contributors to hide obligations rather than declare them. Correcting a misquote is still allowed: you edit the text under the same identifier.

A separate check closes the matching hole on the public side: a newly enrolled RFC needs a row on the public status page, and an existing row cannot be deleted while its RFC stays enrolled. A gap admitted privately in a summary must be disclosed publicly. When a status row spells out how many requirements are missing, that number must equal the real count of gap annotations. And every summary in the tree is either enrolled or carries a recorded reason in `rfc/not-enrolled.txt`. Four properties of the public page are machine-checked. The rest of it, including the `Status` word itself, is a human judgement, and the page says so at the top.

## The honest part

An enrolled RFC is one where every MUST-level obligation has been **accounted for**. That is not the same as one where every obligation is **met**, and the difference is neither small nor hidden.

| Annotation | Meaning |
|---|---|
| `{gap: why; ref}` | Ze does not meet this. Most name the source file that fails it |
| `{partial: why}` | Ze meets part of it, and the reason names the part it does not |
| `{lower-layer: ...}` | a layer under Ze performs it (a Linux kernel option, a Go package, a vendored module), named so a reader can check it |
| `{not-applicable: "quote"; binds role; why}` | an obligation for a role Ze never plays, quoting the RFC sentence that scopes it to that role |
| `{single-polarity: dir; why}` | genuinely testable one way only, with the reason stated |

The annotations plus the requirements proven in both directions account for every enforced requirement; the `Coverage by RFC` table of the index carries the counts per document, so they are not copied here. Nothing in the enrolled set is silently untested.

A bare annotation is rejected: the checker requires a reason on every one. The convention is to name the function and file that fail the obligation, which most do, though the checker cannot enforce that the anchor stays current.

Three real gaps from `rfc/short/rfc4271.md`, chosen because the base BGP specification is the least comfortable place to have any:

| Requirement | What Ze does instead |
|---|---|
| `RFC4271-9.2.1.1-2` | there is no MinRouteAdvertisementIntervalTimer, so successive UPDATEs to one set of destinations are not spaced |
| `RFC4271-9.1.2-1` | an unresolvable NEXT_HOP does not exclude the route from the decision process |
| `RFC4271-8.2.1-3` | an incoming connection does not get its own state machine. The accepted connection is handed to the peer's existing session |

RFC 4271 carries 19 `{gap}` annotations today, and each is named in prose on the public status page, most with the source location. Somebody deciding whether Ze suits their network can find out what it does not do without reading the code.

Two gaps this page listed on 2026-08-01 are closed. `RFC4271-5-3` (the Partial bit on a re-advertised unrecognized transitive attribute) and `RFC4271-5.1.4-1` (MULTI_EXIT_DISC leaking to a second neighbouring AS) each now carry a test pair, and the MED one carries an interop scenario as well.

## What the checks cannot see

The checker can only judge requirements somebody wrote down. An obligation never extracted from the RFC is invisible to it, and silence is not conformance.

That hole has its own artifact. Enrolling a document now requires an extraction sign-off under `rfc/extraction/<stem>.json`, in which a reviewer classifies every normative site and every section of the full text. Only the classifications are written by hand: the sites, the sections, the quotes and every published count are derived from the source text when the check runs, and an artifact that edits a derived field is refused. A generated skeleton can never pass, because every site starts unclassified and an unclassified site fails. Mass-producing sign-offs makes the tree redder, not greener.

Two patterns are worth naming, because both were caught this way:

- **A `{not-applicable}` reading "Ze has no X at all."** That admission is often itself the violation of a separate MUST requiring X to exist. RFC 4271 section 5.1.4 requires a mechanism to remove MULTI_EXIT_DISC. That obligation was unextracted, and two other requirements were citing its absence as their own exemption.
- **A section whose siblings are enumerated but one clause is not.** RFC 8666 section 5's "MUST be ignored on reception" was missing while sections 6, 7.1 and 7.2 each carried it. An enumeration hole, not a style choice.

The sign-off also records which register the walk could use, and that grade is derived from the source text rather than claimed: `rfc2119` when the document uses capitalised keywords, `prose` when it states obligations in indicative modals, and `manual-walk` when no mechanical inventory exists at all. An artifact claiming a stronger grade than the derivation supports is refused.

That backlog has been drained. **All 204 enrolled documents carry a sign-off** (123 `rfc2119`, 78 `prose`, 3 `manual-walk`), and none is left exempt. `./le rfc extraction report` prints the counts. The drain schedule in `rfc/drain-budget.txt` still ships at rate 0.

The largest is RFC 7296 (IKEv2): 261 normative sites, 240 mapped to a requirement, 21 excluded with a reason, against 234 gated rows. Two of those exclusions are relocated to a named spec that owes the obligation, and the check refuses the sign-off once that spec stops naming it.

There is a second exempt set on the public side: **8 enrolled RFCs have no row on the status page at all.** Their requirements are enforced, so the obligation holds while the public page says nothing about the RFC. New enrolments are refused without a row, so that number can only shrink. It is derived and published in the index rather than kept in a list somebody could forget.

## A tagged test is the requirement

Once a test carries an `RFC requirement:` tag it stops being a test and becomes a requirement's proof, so the usual rule reverses: when it goes red, you fix the code, never the test.

An edit that changes the behavior of a tagged test is blocked at write time, in all four test file types. In Go the protected scope is the whole enclosing test function rather than the lines you touched, so moving an assertion out of reach does not help. For `.ci`, `.et` and `check.py` files it widens to the whole file. Removing the tag is checked first, since a tag is only a comment. Reformatting and comment edits pass. Renaming or re-asserting does not.

The escape is an approval from an independent reviewer. The agent or person that made the change never judges it: a separate reviewer running the `ze-test-judge` skill approves only when the new test proves at least what the old one did, or when the old expectation is shown wrong against the RFC text. The judge records the verdict with `./le rfc approve unit <package>.<TestName> reason "<verdict>"`, which writes an untracked file the edit hook and the commit gate read, and the commit carries one `RFC-approved: <package>.<TestName>: <reason>` trailer per test. No tracked ledger of approvals is kept in the repository; `git log --grep 'RFC-approved:'` lists every one.

The checks prove a link exists. They cannot judge whether the link is meaningful, because a test can keep its tag while its assertions are weakened into vacuity. That is what `/ze-rfc-audit` is for: it reads the RFC text and each tagged test and asks whether the test would actually fail if the code stopped complying. A verdict is fingerprinted against both the requirement text and the tested code, so it goes stale on its own when either moves, and a stale assurance becomes a request to re-read instead of sitting there looking green. A verdict may never be deleted, and upgrading one without the tested code changing requires a written reason.

The fingerprint is keyed on the tagged unit, which is the enclosing top-level test function, and not on the line number. An edit that moves a tagged test without changing a byte of it is reported as SHIFTED rather than stale, and `./le rfc reseal` re-stamps that class alone. A verdict whose test body, cited producer code, or requirement text actually moved is refused by the reseal and stays stale until a human re-reads it with `/ze-rfc-audit <rfc>`.

The audit is **sampled, not total**: 2,241 of the 3,005 requirements it could judge carry a verdict, across 159 of the 204 enrolled documents. Of the 2,404 recorded verdicts, 2,294 are fresh `enforced` verdicts and 110 are audited but not proven, each named in the index. The mechanical checks cover the rest.

A second proof reads what a tag claims rather than the test's verdict. A discrimination record under `rfc/discrimination/` stores a break of the producing code under which the tagged test went red, then green again once restored, and `./le rfc check` replays it on every run. 6,742 tagged units carry such a proof and 11 carry a checked escape (no break exists); 2,720 of the 8,933 tagged units on gated requirements are a grandfathered backlog, and any newly tagged test owes its record in the same change.

## Adding a document

The workflow, in order:

1. **Summarise first.** Write `rfc/short/<stem>.md` before any spec, giving every MUST-level line a permanent identifier. This forces "is this document worth implementing here" to be answered against a real list rather than an impression.
2. **Spec it.** A spec under `plan/` names the sections in scope, the acceptance criteria, and what is out of scope.
3. **Write the tests first,** tagged with the requirement identifiers, in both directions.
4. **Write the code,** citing the section in a comment at each non-trivial decision.
5. **Enrol it** in `rfc/enrolled.txt` once every requirement is proven or reasoned. Writing a summary does not enrol anything: enrolment is a separate, deliberate act, and it is the moment the checks start holding you to the document permanently. It also needs the source text under `rfc/full/` or `rfc/drafts/`, and, for a new enrolment, a public status row and an extraction sign-off.

A new summary cannot sit there unenrolled: once written, it must be enrolled in the same change. An older summary can sit in the declared remainder instead, recorded in `rfc/not-enrolled.txt` with a reason, and those two files between them account for all 242 summaries in the tree. 38 sit in that remainder today:

| Kind | Count | What it means |
|---|---|---|
| `backlog` | 5 | obligations are stated and not all proven. Labelled **DEBT** |
| `blocked` | 7 | the source text is not in the tree, or its extraction walk has not run yet, so enrolment waits. Labelled **DEBT** |
| `out-of-scope` | 15 | a profile lists the document as optional and the owner has not brought it into scope. Labelled **DEBT** |
| `non-normative` | 7 | the document states no MUST-level obligation. Not debt |
| `foundation` | 2 | the document defines or registers and obliges no implementer. Labelled **DEBT** until discharged |
| `third-party` | 2 | a layer under or beside Ze performs it (an RPKI cache, for the ROA object) and Ze holds no Go code for it. Labelled **DEBT** until discharged |

Only `non-normative` is a claim about the document, and it must rest on a property of the text rather than a judgement about what Ze owes. RFC 7454 (BCP 194) and RFC 8195 hold that disposition: a keyword scan over each source finds no MUST-level keyword outside the RFC 2119 key-words sentence itself.

The remainder holds 374 MUST-level requirements that still owe work; the `Outstanding` column of the index names them per document, the largest being RFC 6514 (BGP MCAST-VPN) with 133.

## What none of this proves

Worth stating plainly, since the rest of the page is a list of things that are checked:

- **It does not prove interoperability.** These tests prove Ze behaves as the document says. Whether Ze and a given vendor agree is what the [interop suites](testing) are for, against FRR, BIRD, GoBGP, strongSwan and others.
- **It is mostly unit-level evidence.** See the tag split above. A requirement can be proven at the algorithm and still be unreachable through the daemon.
- **It does not cover SHOULD-level text.** Only MUST-level obligations are enforced. Weaker statements are recorded in the summaries and read during review.
- **It does not make the `Status` column true.** `Supported`, `Partial` and the rest are a product-support judgement made by a human.
- **It says nothing about documents nobody summarised.** An RFC with no summary is on no list here.
- **It does not check this page.** The wiki lives outside the repository, so the figures above are a snapshot somebody typed. The commands below are what to trust.

## Reproduce the numbers

```bash
./le rfc check                          # the checks themselves, also a stage of the full verification CI runs
./le rfc update                         # regenerate the index and every rfc/requirements/ file
./le rfc extraction report              # extraction sign-off counts
./le rfc extraction create stem rfc7296 # write an unclassified extraction skeleton
./le rfc extraction classify            # apply authored decisions to a skeleton
./le rfc discriminate stem rfc7296      # what a stem has proven and still owes
./le rfc record                         # record one observed red of a tagged unit
./le rfc next                           # name the next RFC gap to close
./le rfc reseal                         # re-stamp the audit verdicts a code move only shifted
./le rfc selftest                       # exercise the engine against its own fixtures
```

Run them on a clean checkout. The check refuses to run against a stale index, so a dirty working tree reports a failure that is about the tree rather than about compliance. Freshness covers the index, every per-RFC file, and the set of files present, so deleting one is caught the same way editing one is. `./le rfc selftest` is the separate action that judges the engine rather than the tree: it runs every concern against in-process fixtures and reports one row per property.

## See also

- [RFC coverage map](https://ze-software.net/quality/rfc-map/) (`/quality/rfc-map/`) and [RFC compliance report](https://ze-software.net/quality/rfc-compliance/) (`/quality/rfc-compliance/`) on the Ze website.
- [Testing](testing) for the suites the evidence layers refer to.
- [Coding standards](coding-standards) for the test-first rule this depends on.
- [Contributing](contributing) for the spec-first workflow.
- [Claude Code](claude-code) for `/ze-rfc` and `/ze-rfc-audit`.
- `plan/records/rfc-counting-history.md`, `ai/rules/rfc-compliance.md`, `internal/le/rfc/` and `rfc/extraction/README.md` in the repo are the authoritative versions of everything above.
