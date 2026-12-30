# Laytrace Diagram product specification

**Status** — Approved product intent

**Scope** — Laytrace Diagram and the official `laytrace-diagram` skill

## 1. Overview

Laytrace should make software architecture understandable before reading the code. A reader should be able to follow a request or event from its origin through the components that handle it, see what data moves and where it persists, and locate the relevant code when more detail is needed.

This document defines the required behavior of generated diagrams, interactive reports, exports and reusable project knowledge. **Must** denotes a requirement, **should** a preferred behavior that may yield to a higher priority, and **may** a permitted choice. Examples illustrate intent without prescribing a particular architecture.

## 2. Problem statement

A technically accurate inventory can still fail as an explanation. When deployment, monitoring, recovery and business traffic share the same visual hierarchy, a reader may follow a deployment path instead of a customer request. Generic labels hide responsibilities. Collapsing distinct workers into one component hides where work actually happens. A change of visual language between overview and workflow forces readers to relearn the diagram.

These problems become more pronounced when a report is embedded in a README, projected in a meeting or used to review unfamiliar AI-generated code. Repeated analysis across sessions also costs time and can produce inconsistent names and diagrams.

## 3. Vision and objectives

Support these reader tasks from a short natural-language request.

| Audience or setting | Desired outcome |
|---|---|
| Repository visitor | Understand the system from a standalone README image. |
| New developer or teammate | Explain a module and trace its interactions without opening dozens of files. |
| Presenter | Explain architecture and business processes from a distance. |
| Person building with AI | Verify what the agent built and how the parts interact. |
| Reviewer | Identify changed behavior, affected components and consequences. |
| Developer investigating a problem | Follow a path and find the code worth reading next. |

Resolve competing objectives in this order — factual correctness, visual readability, comprehension, consistency, completeness across views, then analysis efficiency. Readability is a condition of acceptance. Preserve detail through related views when showing everything together would obscure the main path.

## 4. Existing context

Laytrace already produces interactive offline HTML reports and static PNG snapshots from editable diagram definitions. Existing capabilities include an overview graph, sequence-style workflows, component details, search, navigation, change annotations and exports. The official skill interprets requests and prepares diagram content. The presentation can only explain relationships that the content captures.

The reference project, `checkout-engine`, illustrates the problem. A previous report gave Git and Argo CD the leftmost position, mixed backups and telemetry with purchase traffic, and combined several roles under “Go workers.” In its Kubernetes example, Kong routes `/checkouts` to the checkout API. Other roles do not all receive direct calls from Kong. A test client obtains a token from Keycloak and a local simulator performs the payment provider role. These facts illustrate how to distinguish business roles, runtime connections and deployment details. They are specific to this example.

## 5. Functional requirements

### Request interpretation and evidence

- **FR-001** The agent must infer scope, audience, level of detail and presentation context from natural language and repository context. A general whole-project request, including “Generate diagram of this entire project infra,” must produce an Application Overview, Infrastructure views for relevant environments and all significant business workflows supported by evidence. A focused request must prioritize its stated subject.
- **FR-002** The agent must inspect available context before asking questions. For material ambiguity it cannot resolve, it must use the host's native question form when available, including in Codex and Claude Code, with conversational fallback. It must group related questions and recommend an answer when justified. Routine layout and discovery choices must require no user input.
- **FR-003** The agent must trace relevant entry points, routing, calls, data ownership, event publishers and consumers, integrations and deployment boundaries. It must consider code, active configuration, infrastructure definitions, tests and documentation as applicable, following the evidence rules in section 8.
- **FR-004** Display names must communicate logical roles while retaining actual identifiers, technology and local implementation details for inspection. Distinct resources must remain distinguishable after simplification.

### Architecture and processes

- **FR-005** Application Overview must be the default whole-project view. It must show application entry points, independent services and workers, significant data flows, orchestration, stores and external integrations where present. Operational concerns belong in Infrastructure unless central to the application being explained.
- **FR-006** Infrastructure must show how the application runs in a specific environment, including relevant deployment, network, compute, storage, monitoring, backup and delivery relationships. Materially different environments must have separate views. A shared logical overview is valid only for behavior they share.
- **FR-007** Each independent service or worker must have its own identity and be individually accessible. Overview must represent each component once when expanded. Large projects must support collapsible groups, expansion to the full view and separate domain diagrams. Aggregation must preserve the ability to discover members and trace their relationships.
- **FR-008** The generator must identify significant business processes without a fixed count. It should combine related variants into branches when doing so improves understanding. Each Workflow must use the same graph language as Overview with its own layout optimized for execution order.
- **FR-009** Workflows must support ordered calls and replies, binary, multi-way and nested decisions, branching and rejoining, loops, retries, parallel work, asynchronous messages, waits for events, error handling and early exits. Show behavior significant to the selected process. Repeated appearances of a component are permitted when they improve readability and must identify the same underlying component.
- **FR-010** A module request must focus on that module and its relevant interactions. Detailed code flows must be generated only on explicit request. They must support following handlers, validation, business logic, function calls, data operations, results and errors to verified source files and symbols where available.
- **FR-011** Change Review must default to affected components and enough unchanged context to explain the impact, with access to the full architecture. It must distinguish additions, modifications, removals and unchanged context across components, connections and workflows, including behavioral changes. Preserve unaffected positions where readability permits.
- **FR-012** The same architecture must support interactive exploration, README embedding and presentation use. Layout may adapt to the target. Users must be able to export the overview, a selected workflow, group or module without losing the meaning of the selected view.

### Persistent project knowledge

- **FR-013** On first use in a repository, the agent must ask through the question mechanism in FR-002 whether to enable persistent project knowledge. It must remember the decision for that repository. Declining must leave diagram generation available without creating a project knowledge directory.
- **FR-014** When enabled, `.laytrace/` must separate shareable, versionable architecture definitions from local analysis cache, freshness information and working outputs. Shared knowledge must retain stable identities, responsibilities, descriptions, relationships, module and workflow definitions and sufficient source associations for reuse across team members and agents. Detailed code diagrams remain subject to FR-010.
- **FR-015** Each relevant Laytrace Diagram invocation must check freshness, identify direct and indirect effects, reuse verified knowledge and update affected definitions. Expand analysis up to the whole project when impact cannot be bounded reliably. Ordinary edits alone must not trigger analysis.
- **FR-016** Regeneration must preserve compatible manual names, descriptions, grouping and other deliberate edits. It must surface conflicts with current evidence and protect the user's work pending resolution.
- **FR-017** Before reporting completion, the agent must review content, visual output and suitability for the request against sections 8, 10 and 13. It must correct defects and reassess the result. If verification or correction remains incomplete, identify the affected views, limitations and remaining defects.

## 6. Non-functional requirements

| ID | Requirement |
|---|---|
| NFR-001 | A static image must communicate its primary path and responsibilities without hover, zoom, search or Inspector interaction. Both light and dark themes must preserve legibility. |
| NFR-002 | Target comprehension times are 5 seconds for orientation, 30 seconds for the main operation and 2 minutes for a selected workflow. Section 13 defines observable tasks. |
| NFR-003 | Shared definitions, local knowledge and generated artifacts must exclude secrets, credentials, actual token values, private keys and unnecessary copies of source code. |
| NFR-004 | Reports must remain self-contained and usable offline. Previously valid definitions, including sequence-style workflow inputs, must remain readable without manual migration and retain their meaning in graph views. |
| NFR-005 | Verified unaffected knowledge must be reusable across sessions. A bounded local change must not require rediscovering the whole project when the remaining knowledge can be verified. |
| NFR-006 | The workflow must remain independent of agent vendor. A different agent must be able to reuse shared knowledge without access to the original agent's local session. |
| NFR-007 | The same component must remain recognizable across overview, domain, workflow, change and export views. Layout adaptation must preserve identity, direction and behavior. |

## 7. Expected behavior and user flows

| User request or action | Expected experience |
|---|---|
| “Explain this project.” | Resolve the persistence preference on first use. Open on the application path, with access to infrastructure and significant business processes. |
| “Show the infrastructure.” | Prioritize deployment and runtime boundaries. Separate materially different environments. Clarify a consequential unresolved target choice. |
| “How does authentication work?” | Follow the actual caller, identity provider, request, token return, validation and relevant outcomes supported by this project. |
| “Explain the payment module.” | Show the module, its responsibilities and interactions. Provide a function-level trace when explicitly requested. |
| “Add caching and show the changes.” | Establish the comparison state before editing. Show changed calls, cache hit and miss paths and relevant storage context. Show outage handling only if implemented. Allow navigation to the full architecture. |
| “Generate a README diagram.” | Produce a standalone image readable at the intended embedding width. Use domain views when the full graph would be too dense. |
| A later session asks about a changed module | Check the current project against saved knowledge, follow affected dependencies, update the relevant views and retain verified unaffected work. |

## 8. Business rules and domain constraints

- **BR-001** Current code and applicable active configuration take precedence for actual behavior. Documentation explains intent and tests provide scenario evidence. Surface material contradictions. Distinguish proposed behavior from existing behavior.
- **BR-002** Show a plausible but unverified relationship only if there is evidence for it and its uncertainty is visible where it appears, including in exports. Omit unsupported claims. Ask before proceeding when unresolved ambiguity would make the overall result misleading.
- **BR-003** Simplification must preserve truth. A synthetic buyer may appear as “Client” and a simulator as “Payment Provider” with their actual nature in details. Do not infer a browser, a production provider or a route from a convenient layout. Equivalent replicas may share one representation. Independently responsible workers and distinct databases must remain identifiable.
- **BR-004** A workflow represents significant behavior, including meaningful failure paths. A possible low-level error alone does not warrant a decision node. An early exit cannot continue into later success steps. Parallel work must not imply a false serial dependency.
- **BR-005** Change status requires an identifiable comparison state. Preserve the distinction between pre-existing local work and the requested change. A removed interaction may appear as historical context but cannot appear as active execution.
- **BR-006** Project evidence takes precedence over saved knowledge. Check uncommitted changes, new files and indirect dependencies as well as committed revisions. Reusing an identifier must never conflate separate resources.

## 9. Edge cases and failure scenarios

| Situation | Required response |
|---|---|
| Repository lacks an evident entry point or business workflow | Explain the supported scope. Do not invent a client, purchase flow or production deployment to fill a view. |
| Documentation and runtime configuration disagree | Use applicable project evidence, surface the discrepancy and ask if the intended target remains materially ambiguous. |
| A graph exceeds readable space | Adapt layout, group related responsibilities and provide focused views. Keep individual services reachable. |
| A workflow revisits storage many times | Reuse a single identity across clearly linked appearances when this avoids confusing return lines. |
| A shared event contract or gateway rule changes | Reassess affected producers, consumers, routes and workflows beyond the edited module. |
| Branch switch, rename, move, deletion or new untracked file | Reconcile the current working tree. Preserve identity where justified and remove obsolete current relationships. |
| Missing, stale, partial or corrupt cache | Recover from verifiable project sources. Protect manual work and expand the analysis when necessary. |
| A manual annotation conflicts with the code | Identify the conflict and seek resolution without silently overwriting the annotation or presenting it as verified. |
| No reliable comparison baseline | State the limitation and omit unverified change statuses. |
| Visual verification is unavailable | Preserve usable results and disclose which checks could not be completed. Do not report those checks as passed. |

## 10. Design and experience requirements

- **UX-001** Preserve Laytrace's minimalist professional identity, typography, cards, iconography, restrained palette and both themes. Use recognizable cards for architectural components, diamonds for decisions and dedicated start and end elements for process boundaries. Show a meaningful type or omit it instead of repeating “Component.” Add a short responsibility only when useful.
- **UX-002** Prefer left-to-right reading for overview and workflow. Let the primary request, event or process determine the composition. Align peers and place related components together. Adapt orientation when the system or presentation space warrants it. Replies may travel in reverse.
- **UX-003** Visually distinguish infrastructure boundaries such as clusters from logical groups such as payments. Support nesting, collapse and expansion. Use subtle backgrounds and borders, readable headings, spacing and optional technology icons. Avoid implying physical co-location through logical grouping.
- **UX-004** Label edges with actions or data such as “Submit order,” “JWT access token” or “OrderCreated.” Keep protocol and endpoint details available when relevant. Show differing request and return payloads with independently readable directions and labels. Distinguish calls, replies, asynchronous events, success and failure with cues that survive loss of color.
- **UX-005** Visually emphasize the principal successful path without obscuring alternatives. Label branches with their actual outcomes. Keep the primary continuation in the reading direction where practical, with exceptions and retries easy to follow.
- **UX-006** Retain orthogonal connections with gently rounded corners. Lines must not cross unrelated cards or text. Labels must not overlap. Arrowheads, endpoints and parallel paths must remain distinguishable. Minimize crossings, bends and long detours without changing relationship semantics.
- **UX-007** Frame static output around the selected content with modest consistent margins, legible labels and arrowheads, no interface controls, no clipping and no excessive empty space. Favor compact composition for README use and distance legibility for presentations. Preserve the same meaning in each context.

## 11. Explicit constraints

- Retain standalone offline HTML, existing static export capabilities, Inspector, search, navigation, details and change review. Replace sequence-style workflow presentation with graphs while preserving valid existing input.
- Keep the official skill and Laytrace Diagram aligned on content, supported behavior and verification. Support general repositories across languages, platforms and architectures.
- Keep persistence optional. Never automatically commit or push generated project knowledge.
- No particular storage layout within `.laytrace/`, layout algorithm, schema extension, freshness mechanism, framework or agent provider is mandated.

## 12. Non-goals and out-of-scope items

- A visual redesign of Laytrace or a general-purpose drawing editor.
- New IaC adapters, redefinition of IaC reporting or changes to cost estimation.
- Live monitoring, continuous background analysis or automatic project architecture changes triggered by diagram generation.
- Speculative production architecture without an explicit request.
- Automatic exhaustive function diagrams or a separate workflow for every endpoint.
- Additional export formats beyond existing capabilities.

## 13. Acceptance criteria

Evaluate only the behaviors applicable to each example. Use representative projects or controlled examples with known relationships. The reference case in section 4 is one such example, not a required product template.

| ID | Requirements | Observable acceptance test |
|---|---|---|
| AC-001 | FR-001, FR-003, FR-005, FR-006, FR-008 | Give the whole-project prompt from FR-001 without layout instructions. The report opens on Application Overview, separates material environments, includes each significant business process identified in the example and omits unsolicited function traces. |
| AC-002 | FR-003, FR-004, FR-005, BR-001, BR-003, UX-001, UX-002 | In the reference Kubernetes checkout case, the application path starts with the client. Kong forwards checkout traffic to the API. No direct gateway calls to unrelated workers appear. Individual roles, Temporal, NATS and PostgreSQL are identifiable. Deployment and backup do not set the main reading direction. Client and provider details disclose their test implementations. |
| AC-003 | FR-002, BR-001, BR-002, NFR-006 | Supply conflicting docs and configuration. The report follows active evidence and identifies the conflict. A supported inference is visibly qualified even in an export. An unsupported route is absent. A consequential unresolved choice produces grouped native questions when available and conversational questions otherwise. Clear cases require no scope questions. |
| AC-004 | FR-006, FR-007, UX-003, BR-003 | With distinct Compose and Kubernetes deployments, each infrastructure view contains only its applicable resources. In a large example, expand nested logical and infrastructure groups, open a domain diagram and access the full view. Every independent service and worker appears once in the expanded overview. Distinct stores with similar names remain distinguishable. |
| AC-005 | FR-008, FR-009, UX-004, UX-005, BR-004 | Open a token workflow with a success and rejection path. The graph shows the request and token return with distinct directions and labels. The decision has readable outcomes. Rejection ends without reaching success steps. The main path is visually prominent and all paths remain understandable without color. |
| AC-006 | FR-009, BR-004, NFR-007 | Exercise examples covering nested and multi-way decisions, branch joins, retry loops, parallel execution, asynchronous delivery, event waits and terminal errors. Trace each expected path to its correct continuation or end. Parallel branches do not imply an execution order. Repeated storage appearances resolve to the same component. |
| AC-007 | FR-010 | Request a module explanation, then an explicit request trace. The first focuses on module interactions. The trace follows the actual handler, validation, calls, storage, errors and return where present. Every supplied source reference resolves to the stated file and symbol. |
| AC-008 | FR-011, BR-005, NFR-007 | Compare a known change adding a cache and removing a call. The focused view shows hit and miss behavior, retained storage context and the removed call outside active execution. Full architecture is accessible. Unrelated work is excluded from attributed changes. Without a baseline, unsupported statuses are absent and the limitation is visible. |
| AC-009 | FR-012, NFR-001, NFR-007, UX-006, UX-007 | Inspect overview, workflow, group and module exports in both themes at intended README and presentation sizes. The selected scope is complete, the principal flow is readable without interaction, and no UI controls, clipped labels, ambiguous arrowheads, text collisions or lines through unrelated cards appear. |
| AC-010 | FR-013, FR-014, NFR-006 | Test acceptance and refusal in separate repositories. Neither repeats the first-use prompt on the next invocation. Refusal still produces a report without a knowledge directory. With consent, a second agent can reuse shared definitions without local cache. No automatic commit or push occurs. |
| AC-011 | FR-014, FR-015, BR-006, NFR-005 | Change one isolated module. On the next invocation, verify reuse of unaffected knowledge. Then change a shared event contract. Affected producers, consumers and workflows are reassessed. Ordinary edits alone cause no analysis. |
| AC-012 | FR-015, FR-016, BR-006 | Repeat generation after a branch change, file move, deletion, uncommitted edit, new file and corrupt cache. Compare with current evidence. Obsolete dependencies disappear, compatible manual edits survive and conflicting edits are surfaced without silent loss. |
| AC-013 | NFR-003, FR-014 | Use recognizable dummy credential and private-key values in an example. Inspect shared knowledge, local outputs and reports. No supplied sensitive value or unnecessary source copy is present. A descriptive token label is allowed. |
| AC-014 | NFR-004, FR-008, UX-001 | Open an existing valid report definition with replies and decisions without editing it. The generated offline HTML shows equivalent workflow graphs. Disconnect networking and verify search, navigation, Inspector, details and theme switching. |
| AC-015 | FR-017, UX-006 | Supply a generated view with overlapping labels or a reversed connection. The agent corrects and rechecks it or identifies the unresolved defect. When visual checks are unavailable, the agent explicitly identifies the unverified output. |

### Comprehension targets

For **NFR-002**, compare a reader's answers against the known example while viewing the relevant diagram. Record which tasks the reader completed within the target time.

| ID | Exposure | Observable task |
|---|---|---|
| AC-016 | 5 seconds | Point to the origin, identify the main system areas and indicate the reading direction. |
| AC-017 | 30 seconds | Describe the main operation, the responsibilities of its principal participants and where data persists, if applicable. |
| AC-018 | 2 minutes | Trace a selected workflow, explain its important decisions and alternatives, and identify relevant code locations when references are available. |

These are usability targets. The population-level evaluation protocol remains open in section 16.

## 14. Confirmed decisions and rationale

| Decision | Rationale |
|---|---|
| Application-first default with separate infrastructure | A reader can follow business traffic without confusing it with deployment and recovery. |
| Expandable groups plus domain diagrams | Large systems need a readable entry point while retaining every independent responsibility. |
| One graph language with workflow-specific placement | Familiar visual elements reduce relearning. Process order can differ from architectural placement. |
| Logical names with inspectable implementation details | Readers understand responsibilities while retaining evidence about test doubles and deployment names. |
| Focused change review with access to full context | Reviewers can see the consequences of a change and check its wider impact. |
| Stable visual identity and adaptable exports | The same explanation must work in the product, a README and a presentation. |
| Optional shared definitions plus local cache | Teams can reuse knowledge across agents while keeping transient work local. |
| Mandatory review and evidence-first updates | A visually plausible but stale or misleading result fails the purpose of the product. |

## 15. Assumptions

- The agent can inspect the project sources made available to it. Missing runtime information may limit what can be asserted.
- Available evidence may describe only a local or test deployment. A production equivalent cannot be assumed.
- Comparison history, native question forms and visual inspection capabilities vary by environment. The fallback behavior in sections 5 and 9 applies.
- The intended display context may differ between requests. The same content can require different placement and grouping to remain readable.

## 16. Open questions

The following measurement details remain undecided. They do not change the approved reader tasks or functional scope.

- Which representative projects, audience profiles, sample sizes and success thresholds should be used to evaluate the timed comprehension targets?
- Which reference embedding widths, presentation sizes and viewing distances should be used for repeatable static readability checks?
