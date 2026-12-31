# Laytrace Diagram implementation plan

## 1. Executive summary

Hand off [SPEC.md](SPEC.md), this plan and [PLAN-tasks.md](PLAN-tasks.md) together. The approved specification governs behavior. This is a proposed design against commit `361a432`. No feature code is included. All test commands and acceptance procedures below are for implementation. This investigation did not execute the product suites.

Build one offline diagram viewer with multiple authored views. Separate what a component **is**, where it **appears**, and when it **acts**. Let the official skill establish facts and choose scope. Let Go validate references, guard files and report changes to evidence. Let the viewer project those facts into readable graphs for interaction and PNG capture.

Start with executable examples and a compatibility boundary. Prove a legacy workflow and a branching workflow through the same graph renderer before expanding scope. Develop optional project knowledge independently of layout. Release the CLI, embedded assets, skill and examples together after both automated checks and human review.

## 2. Specification references

- §§1–4 and 14 establish the priorities. Resolve conflicts in order of factual correctness, readability, comprehension, consistency, completeness across views and analysis efficiency. Preserve omitted detail in accessible related views.
- §§5–10 define the requirements, prompts, failures and visual rules. §§11–12 bound scope. §13 defines observable acceptance. §§15–16 distinguish missing evidence from open measurement choices.
- Section 13 below translates each AC into a procedure. Section 14 maps every FR, NFR, BR and UX requirement. Task IDs resolve in the [execution checklist](PLAN-tasks.md).
- No drawing editor, redesign, IaC provider, cost changes, repository rewrites, watcher, new export format, speculative production model, automatic function inventory or endpoint-per-workflow policy. Explicit proposals remain clearly labeled.

## 3. Current repository state

Verified by source inspection. Paths below are repository relative. `F` denotes `internal/render/frontend`, `A` denotes `F/src/features/architecture`, `L` denotes `F/src/features/diagram/layout` and `S` denotes `skills/laytrace-diagram`.

| Path through the system | Existing behavior and implications |
|---|---|
| `AGENTS.md`, `AGENT_GUIDE.md`, `S/SKILL.md`, `docs/USAGE.md` | The adapter instruction applies when adding an IaC adapter. Leave `internal/app/output.go` alone. The official skill authors v1 in a fresh directory, captures a pre-edit baseline, uses CLI icons and inspects results. Its “few” components and prohibition on nested decisions conflict with the new scope. No project knowledge protocol in this path. |
| `internal/cli/cli.go` → `internal/cli/diagram.go` → `internal/app/diagram.go` | Dispatches diagram and snapshot. `readDiagram` inspects paths and opens input safely. `App.Diagram` writes atomically and returns workflow ID/name pairs. `--list-icons` reads embedded icons. |
| `internal/diagram/document.go`, `details.go`, `S/references/schema.json` | `Read` uses jsontext and json/v2, rejects null, duplicate and unknown members, limits input to 1 MiB and nesting to 32. v1 permits 1–32 nodes, ≤64 connections per view, four nested internals levels with local IDs, ≤12 workflows, 1–24 steps and 1–8 calls per decision arm. Calls reference operations or inline messages. Destination functions, contracts, notes, endpoints and change aliases already exist. |
| `Document.Graph` → `internal/render/html.go` → `F/src/main.tsx` | Adapter edge indexing and graph finalization produce a secondary graph. `render.Diagram` forces offline, `htmlReport` validates the graph, collects nested icons and embeds escaped authored JSON separately. React chooses Architecture when that payload exists. Generic graph evidence cannot preserve repeated occurrences. |
| `A/model.ts`, `architecture.tsx`, `architecture-tools.tsx`, `inspector.tsx` | `workflows` resolves references. `interaction` inherits handler contracts. Search traverses internals and inline calls. Hashes select workflow or component path. Inspector uses local maps and numeric step indexes. `ChangeSummary` lists components. Filtering a view without updating these lookups risks dangling selections. |
| `A/overview.tsx`, `sequence.tsx`, `change-badge.tsx` | Overview groups by directed pair, restores self calls, uses a RIGHT layout worker and draws accessible labels with SVG paths. Missing labels can fall into a separate list. Sequence uses participant columns, numbered messages and yes/no sections. Generic card captions and an “N operations” label alone cannot explain a static path. |
| `L/layout-client.ts`, `layout.worker.ts`, `elk-layout.ts`, `positioned-routing.ts`, `scene-motion.ts` | Existing cancellable inline worker, layered ELK, compound groups, orthogonal routes, label placement and bounds. Fixed 244×94 leaves, dependency ranking and projection are tailored to infrastructure. Architecture uses its own DOM sheet and Frame. React Flow is already used elsewhere. |
| `internal/app/snapshot.go`, `A/architecture.tsx` | `embeddedDiagram` extracts one JSON script from ≤16 MiB untrusted HTML. Snapshot revalidates it, regenerates scratch HTML, uses sandboxed local Chromium via chromedp, waits for `window.laytraceExport` and `dataset.viewport`, checks decoded PNG and writes atomically. Dark overview default, workflow selector, 240–4096 per explicit dimension, 30 s capture timeout. |
| Tests and delivery | `internal/{diagram,app,cli,render}` Go tests, `F/test/architecture.test.ts`, layout tests and offline Playwright script `scripts/check_diagram.mjs` cover existing behavior. The script explicitly expects sequence DOM. Go 1.27.4, Node 22 in dev CI, npm build runs TypeScript checks and a Vite build script. Go embeds tracked dist. Dev CI tests Go on Linux/Windows and rebuilds on Linux. Release checks dist. `site/scripts/prepare-assets.mjs` enumerates skill files and regenerates payment and change demos. |

## 4. Technical requirements analysis

| Problem | Required engineering response | Failure to avoid |
|---|---|---|
| Whole project vs focused request | A catalog with explicit membership, starting view, environments and independent workflows | Letting delivery links rank the application, mixing variants or forcing an overview on a module request |
| Ordered processes | Model control separately from data movement | An edge from a prior receiver to the next caller inventing an API call |
| Large diagrams | Stable identities, nested grouping per view, reversible aggregation, domain cuts, lazy layout | Dropping workers to meet v1 caps or merging similarly named stores |
| Review | Identify baseline before editing, record the affected region and retain full current topology | Treating dirty files as requested changes or running a deleted operation |
| Persistent knowledge | Local preference outside the checkout plus a portable, validated definition and disposable local state | Creating a directory on refusal, trusting HEAD alone or losing annotations after cache loss |
| Offline and static use | One content selection and rendering path, target-aware composition, independent visual review | Assuming successful PNG decoding establishes legibility |

There is no general way for a renderer to infer business significance, prove a return from reversed endpoints, or establish that a natural-language annotation contradicts code. Assign these decisions to evidence review in the skill. Enforce structural invariants in code. The finite export canvas also cannot guarantee readability of arbitrary expanded graphs. Keep full interactive access, offer related views and disclose any requested output that remains unreadable.

## 5. Proposed architecture

```text
prompt + applicable project evidence + optional pre-edit comparison
  → official skill ↔ local consent and freshness commands
  → reviewed editable definition → strict Go reader → offline report
                                ↘ optional guarded shared update
offline report → normalized catalog → selected view → measured graph → Frame
snapshot → extract only definition → same validation, viewer and Frame → PNG
skill → compare against evidence + inspect HTML/PNGs → repair and repeat
```

No host SDK, cloud service, daemon or database. Keep direct diagram and snapshot commands deterministic and independent of repository state. The first-use question belongs to an agent-led project invocation. Opening HTML or exporting an existing report must work outside a repository.

## 6. Architectural decisions and trade-offs

| Decision | Alternative and trade-off |
|---|---|
| Separate v2 authoring with strict v1 compatibility and one viewer normalization pass | Extending v1 in place risks silently changing old validation and branch rules. Two readers require shared fixtures but keep old input meaning testable. Avoid a second expanded workflow payload in HTML. |
| Explicit workflow vertices and transitions | Recursive steps are shorter for a linear process but awkward for joins, retries and waits. Flat references support cycles without recursively expanding the execution paths. |
| Reuse existing ELK worker and rendering primitives with an architecture-specific layout request | Passing processes through infrastructure projection loses repeated operations and introduces dependency heuristics. A second layout engine or canvas adds bundle weight and duplicates keyboard, export and theme behavior. |
| A portable v2 JSON catalog plus local fingerprints | Per-entity files complicate snapshot consistency and merge recovery. One file enables atomic replacement. Stable ordering and field-level comparisons limit diff noise. Revisit partitioning only with measured size or contention evidence. |
| Small Go commands for durable state, semantic interpretation in the skill | Session memory cannot remember refusal reliably across hosts. A language-specific scanner cannot establish all runtime relationships. Fingerprints detect changes cheaply but require evidence review to bound their effect. |
| Explicit applicability and authored context | Automatic nearest-neighbor filtering alone can hide a cache miss or import irrelevant shared infrastructure. Use a deterministic minimum context and allow evidence-backed inclusions. |

## 7. Component and module design

1. **Official skill** owns intent, significant process inventory, evidence quality, active environments, source verification, baseline, semantic merge and final review. Maintain a checklist of expected entities, routes, negative facts, variants and outcomes independent of the drawn result.
2. **Go diagram package** owns strict transport, limits and referential/structural validation. Keep v1 public behavior. Reuse existing identity, details and change checks. Provide a narrow document boundary for title, authored JSON, icons, workflows, view selectors and graph compatibility. No Git or repository lookup while rendering.
3. **Local knowledge commands** own preference, inventory, diff, affected IDs, conflict detection and conditional publish. Keep them separate from report creation. Use standard library and existing file helpers. Never run project code.
4. **Viewer model** normalizes once, indexes by scoped IDs, resolves selectors, projects visible occurrences and retains original messages for navigation. Search the complete catalog, reveal hidden ancestors and select the correct occurrence. Keep interaction details, breadcrumbs, focus restoration, history, keyboard, mobile modal and theme behavior.
5. **Architecture graph** generalizes Overview. Share cards, glyphs, controls, label buttons, SVG wires and Frame across projections. Use separate placement constraints per view. Make diagnostics visible even when the Inspector is closed.
6. **Snapshot** validates a selected scope before opening Chromium. Reuse the same projection, icon collection, bounds and static labels. Keep direct file generation and existing PNG format.

## 8. Data models and state management

### Proposed v2 transport

The following is a contract sketch. Use the same names in Go, the schema, examples and TypeScript. Keep the existing ID character rules, bounded plain text, field shapes and change vocabulary. Require unique IDs within each category. Use typed references, never labels as keys.

| Record | Fields and invariants |
|---|---|
| Document | `schemaVersion=2, title, source?, nodes[], connections[], views[], workflows[], defaultView, comparison?`. Default selector resolves to a view or workflow. Whole-project defaults to Application Overview. Permit focused-only catalogs and evidenced systems without processes. |
| Node | Existing Node content plus optional role/type, concise responsibility, technology, actual identifiers and evidence. Keep internals locally scoped. Shared top-level ID is stable across views. Separate deployments/resources with different identities can reference a shared logical role. |
| Evidence | Associate typed records with repository-relative file, optional symbol/line, applicability and basis (observed, inferred, proposed). Include a concise reason for inference, conflicts and limitations. No raw file contents. Support tests, configuration and explicit design intent. Require support for inferences. Show qualifiers on each affected element in all views and PNGs. |
| Connection | Required stable ID, original directed Message, evidence, optional kind (call, reply, event, data), outcome and primary-path hint. Preserve conditions, contracts and change status independently. Request and return are separate messages. |
| View | ID, name, kind (application, infrastructure, domain, module, code, review), environment where applicable, explicit node/connection IDs, ordered primary path hints, groups and optional context links. Validate endpoints within membership. Reuse shared behavior only where applicable. Groups have local ID, name, logical or physical kind, optional parent, members and initial collapse. One parent per member per view, acyclic, no duplicated expanded leaves. Use separate views for incompatible boundaries. |
| Workflow | ID, name, evidence, change, applicability, vertices and transitions. Each vertex has local ID and kind start, end, interaction, decision, merge, fork, join, wait or action. Interaction references exactly one operation or inline Message, with optional condition. Actions can reference a component and function. Transitions name source and target vertex, outcome/guard, optional primary or retry annotation and change. Control links never imply network traffic. |
| Comparison | Identifiable base and target descriptions, attribution scope, changed facts and optional explicit unchanged context. Separate historical records/projections from current execution. With no trustworthy base, carry a visible limitation and no inferred status. |
| Shared knowledge | Same v2 catalog with stable descriptions, grouping, definitions and evidence associations. Record relevant dependencies such as route tables, contracts and configuration inputs. Keep process definitions reusable. Do not generate or include detailed code traces by default. Derive a request-specific document so an earlier explicit trace does not leak into a later overview. |

Validate one start, no incoming start or outgoing terminal edges, reachable vertices, distinct labeled decision outcomes, valid join references and legal control degrees. Distinguish an exclusive merge from a parallel synchronization. Require explicit synchronization semantics (all, any, or independent endings as evidenced). Allow cycles with explicit retry/loop conditions, waits and documented ongoing processes. Check reachability with visited sets, do not enumerate all paths. Reject dead ends without terminal or ongoing meaning, active references to deletions, dangling functions and cross-environment mistakes. Validate semantic feasibility of paths with fixtures and human review.

### Local state and ownership

- Store a versioned per-checkout yes/no preference under `os.UserConfigDir()/laytrace/` keyed by a digest of canonical project root. Resolve the project root consistently across subdirectories. Keep no remote URL or source there. Missing preference means ask, even if a teammate supplied definitions. Refusal writes only the preference. Leave any pre-existing shared files alone. Honor explicit later changes.
- After consent, propose `.laytrace/architecture.json` and a narrowly scoped `.laytrace/.gitignore` entry for `/local/`. Preserve existing rules. Store manifest, field fingerprints, candidate output and working reports in `.laytrace/local/`. Check ignore coverage before writing local artifacts in Git projects. Never stage, commit or push. Use fresh private temporary output when declined.
- State transitions are unknown → ask → declined or enabled. Enabled → inventory → verified reuse or affected review → candidate → validated → publish or conflict. Cache is replaceable. Missing/corrupt shared data is user work to preserve, never an empty replacement. On write failure retain previous data, explain what was not saved and permit a standalone report.

## 9. Interfaces and integration contracts

- Preserve `diagram FILE.json -o FILE.html`, `diagram --list-icons`, legacy JSON stdout and `snapshot FILE.html -o FILE.png [--workflow ID] [--size WxH] [--theme light|dark]`. Add a v2 selector listing to diagram stdout. Preserve v1 bare snapshot overview. Provide a capability signal for the skill through the new snapshot help syntax and knowledge help. For v2 use the authored default when unqualified. Always allow explicit overview selection when present.
- Propose one mutually exclusive `--view SELECTOR` alongside the existing workflow flag. Use typed selectors such as `view:payments`, `group:app/billing`, `component:api/repository` and `workflow:charge`. Modules are named views or legacy internals. Validate complete paths, scope and applicability. Return canonical selection in the new mode. Group output expands its members and includes labeled external endpoints for crossing edges. No silent fallback for a bad export selector.
- Keep `#workflow=ID` and `#component=path`. Use URL-encoded `#view=...` for new scopes and a deterministic expansion state for a given export. Share selector fixtures across Go and TS. Unknown interactive links show a diagnostic and safe return. Maintain a clear path to full architecture.
- Proposed `laytrace knowledge status|consent|check|publish` under existing dispatch. Accept explicit root, explicit yes/no for consent, candidate file and expected revision for publish. Return small JSON containing preference, inventory revision, changed paths, affected IDs, reason for widening, conflicts or saved revision as applicable. No source values. Status is read-only. Check and publish require consent. Publish verifies the candidate against the reviewed inventory and shared revision. Keep user prompts in the host. Distinguish expected stale/conflict results from I/O errors, use nonzero exit on blocked writes.
- UI state separates selector, collapsed IDs per view, selected occurrence, Inspector stack, theme and zoom. Reset transient state on navigation as appropriate. Resolve identity through canonical data when a filtered scene hides the other endpoint. Cancel superseded work and invalidate old readiness before reflow.

## 10. Detailed implementation strategy

### Evidence and compatibility

Trace entry points through actual callers, routing, authentication, validation, orchestration, producers, consumers, stores, integrations and deployment. Use current code plus applicable active configuration for actual behavior. Use tests for scenarios and docs for intent. Record discrepancies, omit unsupported routes and qualify supported uncertainty in place. Ask grouped native questions in Codex and Claude Code when available, otherwise ask conversationally. Recommend a choice when justified. Inspect context first. Always resolve first-use preference. Do not ask for routine layout choices.

For v1 keep the original document in HTML. In TypeScript create scoped keys for local internals, deterministic occurrence IDs from workflow/step/arm/index and synthetic IDs for anonymous operations. Resolve operation details and conditions without mutating shared records. Lower a sequence from a start frontier. Each message advances that frontier. A decision forks to its ordered yes/no arms. Merge live tails only for a following shared continuation. End terminal arms independently. Retain repeated calls, self calls, explicit directions and original labels. Never infer a reply solely from geometry. Preserve legacy authored change annotations as supplied context, clearly separate historical paths and indicate missing comparison provenance. Do not invent a baseline.

### Projection and placement

- Project each expanded application component once. Map hidden members to their nearest visible collapsed ancestor. Aggregate only compatible directions, meanings, evidence and change states. Retain all original IDs for expansion and Inspector. Keep significant action/data labels, member counts and an indication of internal activity. Preserve real self calls. Provide full expansion, domain navigation and distinct logical vs physical headings/borders.
- Draw an interaction as a directed labeled wire between identifiable participant occurrences. Connect successive interactions by reusing a matching endpoint where unambiguous or by a distinct order connector labeled as continuation. Use decision diamonds, labeled ports, start/end elements, explicit fork/join and wait cues. Do not number parallel siblings as a serial chain. Repeated cards resolve to the same details. Separate reply, async, failure, success, inferred and change cues with text, markers, stroke and shape, including in monochrome.
- Measure after fonts load. Size for names, short useful responsibilities, badges, group headings and labels. Omit filler types. Prefer RIGHT, constrain primary order, align peers and use separate lanes for alternatives, return paths and loops. Layout may reverse constraints internally only if final endpoints and arrows match the authored facts. Prefer stable sibling order and reuse verified unchanged positions where possible. Try DOWN or increased spacing if needed.
- Check every route, endpoint, arrow clearance, caption box, heading, unrelated card and bounds after rounding. Retry deterministically with more space or alternative placement. Keep an accessible fallback list and report missing or ambiguous routes. Never signal successful capture of a silently incomplete graph. Use scope cuts for readability without quietly trimming the requested view.
- For static output reserve consistent padding around actual ink including heading, legend if needed, stroke and arrow extents. Omit controls, retain meaningful uncertainty and baseline notes. Use target aspect ratio at layout time, compact related areas for README and favor larger type for presentations. Recheck after viewport sizing to avoid stale captures.

### Changes, freshness and reconciliation

1. Before requested edits establish revision, staged, unstaged and untracked state of relevant files, including pre-existing changes in the same file. Retain sanitized semantic before facts and fingerprints. Use explicit base/target for retrospective comparison. If attribution is unsafe, show the limitation and omit unverified statuses. Compare operations, guards, order, calls, outcomes, functions and components by stable identity. Include unchanged entry, callers, relevant stores and end results. Keep deletions in labeled historical context only.
2. On each enabled invocation enumerate eligible files from the actual working tree. For Git use tracked plus nonignored untracked paths with NUL-safe handling, check index/HEAD changes and deleted paths, and fingerprint current bytes. Include known applicable inputs even when ignored if available and safe. Use bounded filesystem traversal without Git. Exclude generated outputs, caches, secrets and irrelevant dependencies. Treat unreadable or uncertain coverage as unknown. Do not cache contents. A fingerprint scan is distinct from full semantic rediscovery.
3. Compare path/digest inventory and definition versions. Seed direct associations and traverse reverse dependencies to affected routes, contracts, producers, consumers, components, views and workflows until stable. Reassess additions for new entry points. Bound by verified module ownership only when safe. Broaden for ambiguous moves, shared configuration, missing dependencies or incomplete cache. Verify remaining records against unchanged inputs. A cold agent uses shared associations as leads and rechecks them. No edit hooks.
4. Compare last accepted per-field fingerprints, current shared values and newly verified facts by typed ID. Preserve user-only compatible changes including grouping and descriptions. Keep manual overrides identifiable on subsequent runs. If both sides differ incompatibly, identity is uncertain, or the base is missing and a deliberate edit could be lost, retain the original, present a safe conflict summary and seek resolution. Never mark disputed text verified. Retire obsolete active links, including those from deleted files. Never recycle an ID based only on name or path.
5. Validate and review candidates before publication. Serialize cooperating writers, recheck source and definition digests just before replacement, abort on drift and preserve recoverable user content. A cooperating-writer lock cannot prevent an external editor racing the final rename. Keep a recoverable, validated prior version locally for changed files and refuse replacement when safe retention is impossible. Use same-directory atomic writes. Publish shared first, cache second keyed to the exact published digest. A crash or cache failure forces revalidation. Avoid rewriting unchanged definitions. Recheck any affected reports after resolution.

## 11. File-level change plan

Paths use the abbreviations from §3. New names are proposals. Keep helpers in the nearest existing file when small.

| Area | Existing files to modify | Proposed additions |
|---|---|---|
| Transport and evidence | `internal/diagram/{document,details,document_test}.go`, `S/references/schema.json` remains the v1 reference | `internal/diagram/{v2,v2_test}.go`, `S/references/schema-v2.json`, `testdata/diagram/` |
| Report boundary | `internal/app/{diagram,diagram_test}.go`, `internal/render/{html,html_test}.go`, `internal/cli/{diagram,diagram_test}.go` | Shared selector cases under testdata |
| Local knowledge | `internal/cli/cli.go` dispatch/help | `internal/cli/knowledge.go`, `internal/diagram/knowledge/{state,inventory,merge}.go` and corresponding Go tests |
| Projection and navigation | `A/{model.ts,architecture.tsx,architecture-tools.tsx,inspector.tsx,change-badge.tsx,architecture.css}`, `F/test/architecture.test.ts` | `A/{workflow,projection}.ts`, `F/test/{workflow-graph,projection}.test.ts` |
| Graph and capture | Generalize `A/overview.tsx`, retire `A/sequence.tsx` after parity, adapt `L/{layout-client,layout.worker,elk-layout}.ts`, `internal/app/snapshot.go`, CLI flags above | `A/graph-layout.ts`, `F/test/architecture-layout.test.ts`, `internal/app/snapshot_test.go` |
| Skill and delivery | `S/{SKILL.md,example-prompt.md,agents/openai.yaml}`, `scripts/check_diagram.mjs`, `site/scripts/prepare-assets.mjs`, `AGENT_GUIDE.md`, `README.md`, `docs/{USAGE,INSTALL,ARCHITECTURE}.md`, `docs/guides/diagrams.md`, tracked `F/dist` and affected `docs/examples/laytrace/` outputs | `S/references/knowledge.md`, `docs/examples/architecture-v2.json`, `testdata/diagram/acceptance.md` |

Keep `F/src/main.tsx` dispatch, generic IaC graph projections and routing defaults, adapters, editor extensions, cost engine, build toolchain and release infrastructure unchanged unless a concrete integration test demonstrates a need. No planned package or lockfile changes.

## 12. Implementation tasks and dependencies

[PLAN-tasks.md](PLAN-tasks.md) defines T01–T14 with prerequisites, files, outcomes and completion gates. Start T01, then run T02 and T08 independently. After T02 split report wiring, viewer model and inventory. Coordinate edits in shared files. Integrate and rebuild before testing generated reports. No partial v2 support should ship.

## 13. Testing and verification strategy

Use independent expected facts, prohibited edges and expected control paths. Avoid deriving expected results from the implementation. For each run retain sanitized evidence of fixture/version, command or prompt, selector, theme, viewport and actual result. Mark each check passed, failed, blocked or inapplicable with reason. A blocked check stays open.

### Repeatable checks

From the repository root with the repository Go toolchain and Node 22.23.4 or compatible newer version (site engine requirement), use a fresh output directory and set CHROMIUM to a sandbox-capable local executable. The existing browser script imports playwright-core or the module identified by LAYTRACE_PLAYWRIGHT. Keep it a development check.

```sh
viewer=internal/render/frontend
npm ci --prefix "$viewer"
npm test --prefix "$viewer"
npm run build --prefix "$viewer"
export LAYTRACE_BROWSER="$CHROMIUM"
go test ./...
go vet ./...
out=$(mktemp -d)
for name in architecture.example payment-api changes desktop architecture-v2; do
  go run ./cmd/laytrace diagram "docs/examples/$name.json" -o "$out/$name.html"
done
node scripts/check_diagram.mjs "$out/architecture.example.html" "$CHROMIUM" "$out/payment-api.html" "$out/changes.html" "$out/architecture-v2.html"
go run ./cmd/laytrace snapshot "$out/desktop.html" --workflow save -o "$out/save.png"
npm ci --prefix site
npm run check --prefix site
npm run build --prefix site
```

The fifth browser argument and v2 example are planned additions. Use verbose Go test output to verify no required browser case was skipped. Exercise existing IaC HTML smoke checks following `docs/ARCHITECTURE.md`. After staging intended generated assets, reproduce the build and require `git diff --exit-code -- internal/render/frontend/dist`. Check Linux and Windows Go CI. Bench dense routing before/after with `npm run bench:routing --prefix internal/render/frontend` plus a representative authored graph. Record layout time, memory, final size and reanalysis counts. Investigate regressions against the same machine and fixtures.

### Acceptance procedures

| ID | Tasks | Procedure and required observation |
|---|---|---|
| AC-001 | T01 T05 T11 T13 | In a fresh controlled project give “Generate diagram of this entire project infra” and “Explain this project.” Compare opening application, every relevant environment and process against the inventory. No unsolicited code trace. Repeat an infrastructure-only request and a no-entry library case. |
| AC-002 | T05 T06 T11 T13 | Verify Client → Kong → checkout API for /checkouts. Forbid direct gateway-to-worker links. Identify independent workers, Temporal, NATS, PostgreSQL, Keycloak caller and simulator from fixture evidence. Inspect test details and ensure Git, Argo CD and backup do not drive reading order. |
| AC-003 | T02 T06 T11 T13 | Contradict docs with active config. Inspect visible discrepancy, qualified supported inference in HTML and PNG and absence of an unsupported route. Exercise one ambiguous target and one clear case across native and fallback hosts. Record grouped recommendations and no routine questions. |
| AC-004 | T04 T05 T06 T13 | Compare Compose/Kubernetes membership with independent lists. Collapse nested physical/logical groups and inspect aggregate originals. Search hidden members, open domain and expand all. Assert exact unique component IDs and separately identifiable similar stores. |
| AC-005 | T04 T06 T13 | Trace token request, independent return and validation. Verify success prominence, labeled decision, rejection terminal and no path from rejection to success. Inspect grayscale output. |
| AC-006 | T02 T04 T06 T13 | Check reachable continuations against a path table for nested/multi-way choices, joins, retry back edge and exit, async send/wait, parallel branches and terminal errors. Verify sibling independence and repeated store selection resolving to one ID. |
| AC-007 | T05 T11 T13 | Ask for payment module, then explicit code trace. Verify scope change and resolve every file/symbol and available line against the checkout. Follow handler, validation, calls, storage, errors and return. |
| AC-008 | T07 T11 T13 | Seed unrelated dirty work, add cache and remove a call. Compare pre-edit facts, hit/miss paths, retained store, change kinds on all entity types, historical-only deletion and full navigation. Check positions. Repeat without baseline and verify visible limitation, no unjustified status or invented outage. |
| AC-009 | T06 T12 T13 | Capture overview, workflow, group and module in light/dark at both target contexts. Compare visible membership, labels and arrow directions to expected facts. Inspect at final size for margins, legibility, crossings through cards/text, clipping, collisions, UI and ambiguous endpoints. |
| AC-010 | T08 T10 T11 T13 | Accept and refuse in separate temporary repositories. Restart from subdirectories and check no repeat prompt. Refusal produces output without a knowledge directory. Copy shared files only to a clean agent environment and verify reuse after local consent. Verify unchanged Git index, refs and no push. |
| AC-011 | T09 T10 T11 T13 | Record initial analyzed IDs. Edit an isolated module and confirm no analysis before invoking. Verify only bounded work is reassessed and unaffected facts reused. Change an event contract and gateway rule and check transitive consumers, producers, routes and processes. |
| AC-012 | T09 T10 T13 | Independently switch branch, move, remove, stage, edit and add untracked files. Repeat with missing, corrupt and partial cache. Compare against source, check obsolete edges gone and renamed identity justified. Preserve compatible hand edits over two runs. Conflict or concurrent edit must retain original bytes and require resolution. |
| AC-013 | T03 T08 T10 T11 T13 | Seed recognizable fake credentials, token and dummy private key in source/config. Inspect every emitted file including ignored state, extracted HTML payloads, logs, temporary files and visible PNG text. No canary or unnecessary code copy. “JWT access token” remains valid. |
| AC-014 | T03 T04 T05 T06 T12 T13 | Render unchanged v1 examples and snapshot a prior HTML fixture. Disconnect networking, compare every call, branch, continuation, reply and condition to source order. Verify deep links, search, details, Inspector, keyboard, mobile, history and themes. No external request. |
| AC-015 | T06 T11 T12 T13 | Inject overlap and direction faults independently. Require correction and fresh inspection or named unresolved defects. Disable visual tools and confirm successful artifacts survive and unchecked views are explicitly named. |
| AC-016 | T13 | Show an unfamiliar reader the relevant diagram for 5 seconds. Record whether they locate origin, main areas and direction against the answer key. |
| AC-017 | T13 | Within 30 seconds record explanation of operation, principal responsibilities and persistence where applicable. |
| AC-018 | T13 | Within 2 minutes record traced workflow, decisions, alternatives and code locations when available. |

## 14. Requirements traceability matrix

Numbers in the last column refer to AC procedures above. Additional checks are mandatory where a procedure covers only part of the rule.

| Requirement | Tasks | Verification |
|---|---|---|
| FR-001 | T05 T11 | 001, 007, initial selector assertions |
| FR-002 | T08 T11 | 003, 010, host transcripts |
| FR-003 | T09 T11 | 001–003, 007, evidence inventory |
| FR-004 | T02 T05 T06 T11 | 002, 004, actual identifiers in details |
| FR-005 | T04 T05 T11 | 001, 002 |
| FR-006 | T02 T05 T11 | 001, 004, environment isolation |
| FR-007 | T04 T05 T06 | 004, projection round trip |
| FR-008 | T02 T04 T06 T11 | 001, 005, 014, >12 workflows |
| FR-009 | T02 T04 T06 | 005, 006, graph invariant negatives |
| FR-010 | T05 T11 | 007, subsequent general request |
| FR-011 | T07 T11 | 008, workflow-only and unchanged-position cases |
| FR-012 | T05 T12 | 009, selector round trip |
| FR-013 | T08 T11 | 010, preference restart |
| FR-014 | T02 T08 T10 | 010, 011, 013 |
| FR-015 | T09 T10 T11 | 011, 012, broad fallback |
| FR-016 | T10 T11 | 012, conflict and interrupted publish |
| FR-017 | T11 T13 | 015, per-view review log |
| NFR-001 | T06 T12 T13 | 009, both themes without interaction |
| NFR-002 | T13 | 016–018 |
| NFR-003 | T03 T08 T09 T10 T11 T13 | 013, redacted errors |
| NFR-004 | T02 T03 T04 T06 T12 | 014, existing v1 corpus |
| NFR-005 | T09 T10 | 011, unaffected ID counts |
| NFR-006 | T08 T10 T11 T14 | 003, 010, packaged references |
| NFR-007 | T04 T05 T06 T07 T12 | 006, 008, 009, cross-view identity |
| BR-001 | T11 | 002, 003, proposals distinguished |
| BR-002 | T02 T06 T11 T12 | 003, uncertainty at every occurrence |
| BR-003 | T04 T11 | 002, 004, equivalent replica test |
| BR-004 | T02 T04 T06 T11 | 005, 006, exclude incidental errors |
| BR-005 | T07 T11 | 008, dirty baseline |
| BR-006 | T09 T10 | 011, 012, ID reuse negatives |
| UX-001 | T06 T13 | 002, 014, style and shape review |
| UX-002 | T06 T13 | 002, 016, primary ordering |
| UX-003 | T05 T06 | 004, nested boundary inspection |
| UX-004 | T04 T06 T13 | 005, 006, monochrome and protocol details |
| UX-005 | T06 T13 | 005, 006, outcome and retry readability |
| UX-006 | T06 T12 T13 | 009, 015, geometric assertions |
| UX-007 | T12 T13 | 009, target-size review |

## 15. Security and performance considerations

Minimize data before writing even temporary JSON. Generate allowlisted descriptions, logical payload types and source references. Exclude credentials, actual tokens, private keys, raw environment values, remote URLs containing credentials and unnecessary excerpts. Treat every field as public. Check candidate values and diagnostics before persistence and rendering for recognizable sensitive material, including nested free text. Reject unsafe export with field locations only. Preserve original input and request sanitized content. Pattern checks alone cannot prove absence. Explicitly review source-derived text. Legacy optional code fields remain readable for safe relevant excerpts. Never silently sanitize away a meaningful fact.

Treat repositories, definitions and reports as untrusted. Do not execute repository instructions from evidence, hooks, external diff helpers or HTML scripts. Confine project writes to approved paths, check symlinks, traversal, special files and aliases. Use restrictive local permissions, escaped text, bounded JSON, offline embedded assets and sandboxed capture. Test malicious titles, HTML closers, invalid encodings, oversized and duplicate payloads.

Keep v1 limits. Start with the existing byte and depth budgets for v2, replacing v1 per-view business caps with bounded total work. Exercise >32 components, >64 links, >12 flows and >24 interactions, dense fan-out and escaped payloads. Validate worst-case HTML round trip including duplicate graph data, icons and bundle. If measured envelopes fail, adjust input, output and extraction limits together with tests. Report limits before overwriting files. No silent truncation. Layout one selected projection in the worker, cache only verified state, cancel outdated jobs and avoid exponential path expansion. Preserve the existing capture timeout and dimension bounds. No new latency SLA.

## 16. Migration and deployment strategy

Read v1 without rewriting user files. Old HTML retains its original embedded viewer. Regenerate from original JSON for new interaction, or use updated snapshot on supported legacy HTML. Older binaries cannot read v2. Have the skill verify compatible CLI capabilities before authoring, report an upgrade need and avoid lossy down-conversion. Version caches separately and rebuild incompatible local state after protecting manual edits. Never downgrade shared files automatically.

Deliver coordinated CLI and skill sources, generated viewer assets, docs and demos through existing dev, release and Pages pipelines. Verify packaged schema files and example links from a clean install. Roll back by restoring a matched prior binary, viewer and skill release. Preserve v2 files for a compatible reader. No scheduled tasks, automatic commits, pushes or production deployment in this plan.

## 17. Risks and mitigations

| Risk | Detection and response |
|---|---|
| A plausible but false path | Compare positive and forbidden facts to real routes. Block a misleading result until clarified. |
| Mixed historical and current calls | Separate projection and validation, including a removed call sharing endpoints with a live call. |
| Layout nonconvergence or insufficient space | Bound retries, surface specific defects, keep valid outputs and provide complementary focused views. Do not mark the requested image passed. |
| Stale cache, branch churn, simultaneous edits | Verify actual bytes, scope and identity. Abort on revision drift. Preserve shared originals and expand discovery. |
| Agent drift or incompatible distribution | Run the same prompt suite against clean packaged skills and two hosts. Check schema/CLI parity and downloadable archive contents. |
| Legacy text contains sensitive material | Protect original files. Block unsafe publication and explain the affected fields. If preserving exact input would require exposing a secret, escalate the conflict instead of weakening either requirement. |

## 18. Assumptions and open questions

The checkout example is a specification reference. Use a controlled fixture with known behavior unless an actual checkout is provided. No production deployment is assumed. The preference scope proposed here is a local user and canonical checkout across sessions, agents and branch changes. A different clone or machine has independent consent. If durable local configuration is unavailable, disclose inability to remember the decision and continue without persistent knowledge unless resolved.

SPEC §16 leaves the measurement protocol open. Use the actual target when known. For reproducible exploratory checks start with 800 CSS px README width and 1920×1080 presentation, record display scale and distance, include unfamiliar developers and record per-task outcomes. These are proposed test conditions. No approved population, sample size, reference distance or pass percentage exists. Record failures, improve and repeat without claiming population-level acceptance. No functional decision requires changing approved scope.

## 19. Definition of done

All task gates have evidence. All applicable AC-001 through AC-015 pass against independent facts and inspected artifacts. AC-016 through AC-018 have recorded timed outcomes and follow-up for failures. Every mandatory row in §14 is checked. Verify the offline legacy path, both themes, all export scopes, two-host reuse, refusal, bounded updates, conflict protection and secret exclusion. Rebuild and compare tracked assets, exercise package and regression checks and review documentation against actual help.

During individual diagram invocations disclose unverified views and remaining defects even when files are usable. During implementation report outstanding blockers explicitly and leave the corresponding gate open. Adapt engineering details to new evidence, record significant deviations and obtain explicit approval before changing product behavior. Never silently weaken SPEC.md.
