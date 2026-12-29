# Implement Laytrace diagrams and the laytrace-diagram skill

Work in this Laytrace checkout. Implement the feature end to end, including the CLI, viewer, PNG export, installable skill, docs and tests. Read AGENTS.md and follow the existing Go, frontend, packaging and release conventions. Inspect the current code before editing. Preserve existing IaC commands, reports and skills. Keep this release CLI-only.

## User experience

A coding agent should be able to inspect a project and produce a high-level diagram of an entire application or a single flow. Support desktop apps, web services, data pipelines, business processes and mixed cloud/local systems. A user can also describe a proposed design directly. The agent supplies meaning and scope. Laytrace handles layout, icons, typography, routing and framing. The same document should produce a stable layout at a fixed viewport.

Use the supplied architecture.example.json as the reference fixture. If it is outside the checkout, copy it from the prompt attachment. Move it into an appropriate examples or testdata directory and update references. Preserve the two paths from the README and the conditional image processing sequence. Add a small cloud-free desktop example.

## CLI contract

Implement these commands through internal/cli and internal/app, following existing flag and error conventions.

```sh
laytrace diagram architecture.json -o architecture.html
laytrace diagram --list-icons
laytrace snapshot architecture.html -o overview.png
laytrace snapshot architecture.html --workflow image-processing -o processing.png
laytrace snapshot architecture.html --workflow search --size 1920x1080 --theme light -o search.png
```

- Make diagram output self-contained and offline by default. Do not launch a browser automatically. On success write JSON to stdout with output and workflows (array of id/name pairs). List supported icon identifiers in a machine-readable format.
- Snapshot defaults to the overview, automatic bounds with padding and a readable theme. Support light/dark and explicit WIDTHxHEIGHT with bounded dimensions, preserved aspect ratio and no clipping. Return the output path and selected view on success.
- Keep diagnostics on stderr and exit nonzero on errors. Include the failing JSON path or available workflow IDs when relevant. Reuse regular-file, collision and safe output handling. Validate before replacing a report. Failures must preserve existing files.

## Document and graph

Create a versioned input model under internal/diagram. Use strict JSON decoding and actionable validation. Document this contract and include a machine-readable schema for agents. Keep schema, implementation and fixtures consistent.

- schemaVersion is 1. title is required. source is optional free text describing the evidence or design intent.
- nodes contain unique stable id, display name, optional description and optional icon. Support lucide:<kebab-case-name> and existing bundled cloud icons such as aws:s3. A node needs no provider or IaC type.
- connections contain from, to, label and optional description. Support directed relationships and repeated interactions. The overview may contain isolated components.
- workflows are optional. Each has a unique id, name and ordered steps. A message has from, to, label and optional description. A decision has a question in decision and nonempty yes/no arrays of messages. Support one level of branching in v1. Workflow messages can include replies and repeated calls independently of overview edges.
- Reject unknown fields, invalid IDs, unknown icons, dangling references, empty required fields and malformed branches. Bound input size and rendering work. Treat user data as plain text. Use a shared icon catalog for validation, listing and rendering. Resolve names locally without external URLs, arbitrary markup or executable input.

Project the overview into internal/graph.Graph using existing graph conventions. Preserve labels and descriptions in evidence, merging duplicate edge keys without losing distinct interactions. Validate with g.Validate() before any report write. Keep ordered workflow data separate from graph normalization. Add a regression test for invalid graphs and preserved outputs. If adding an IaC adapter, follow the additional AGENTS.md requirements for both HTML and JSON.

## Viewer

Extend internal/render/html.go and the frontend entry point. Keep laytrace-data compatible and embed separate optional laytrace-diagram JSON for the document metadata and scenarios. Reuse the offline viewer bundle and safe JSON embedding. Rebuild assets using the repo workflow.

- Reuse the existing diagram layout, cards and routing where applicable. Show custom names, icons and readable edge labels. Make descriptions accessible on selection. Show title and source when supplied. Hide deployment-specific controls in this mode.
- Reuse lucide-react with a build-time catalog that keeps bundle size reasonable. Include generic icons for applications, users, devices, files, databases, processes and networks. Retain the existing service icon path and a fallback for omitted icons.
- Offer an overview and named workflow picker. Direct links using #workflow=<id> must restore the view. Support keyboard navigation and both themes.
- Render workflows as ordered sequences with participant columns, directed messages, replies, repeated calls and explicit decision branches. Use first appearance for participant order. Show automatic step numbers. Make the termination of the delete branch clear. Keep labels readable and avoid overlaps. Do not infer sequence order from graph stages.
- Provide an export mode with no controls or animation, a deterministic viewport and a readiness signal after layout, fonts and icons settle. Fit all content, including labels and branch boundaries.

## PNG export

Use a local headless Chromium-compatible browser from Go, reusing existing tooling if available. Document browser discovery and installation requirements. Extract the embedded document from the supplied HTML with an HTML parser, validate it and render it using the trusted bundled viewer. Never execute scripts from the input report. Keep rendering offline, use a bounded timeout, clean up browser processes and temporary files, and verify PNG output before replacement. Report missing browser, unsupported report and timeout errors clearly. Test with an input report containing an unrelated script that must never run.

## Installable skill

Ship skills/laytrace-diagram/SKILL.md and skills/laytrace-diagram/example-prompt.md. Follow the repository's existing skill conventions. Use name: laytrace-diagram and a concise English description that routes requests for architecture, system, component, application, workflow and data-flow diagrams to this skill. It should work in unrelated repositories with no IaC files. Include examples such as:

- /laytrace-diagram Show the flow from the browser to the data store and back.
- /laytrace-diagram Draw a high-level diagram of how this entire desktop app works.
- /laytrace-diagram Turn this README's ASCII diagrams into an interactive report and PNGs for each workflow.
- /laytrace-diagram Show how this proposed offline sync process handles conflicts.

The skill must teach the agent to:
1. Identify the requested audience, scope and output. Inspect relevant entry points, calls, IPC, storage, integrations, tests and docs. Trace actual paths and distinguish observed behavior from proposed or inferred behavior. Avoid secrets and irrelevant implementation detail.
2. Choose a useful level of abstraction. For an entire app, group related responsibilities into a small set of named components. For a flow, trace the requested path and include relevant returns, decisions and failure paths. Use the user's language for labels. Do not invent missing behavior.
3. Check CLI availability and supported icons. Use the packaged schema or a concise reference and example. Produce valid JSON with stable IDs. Use the actual CLI to generate HTML and requested PNGs, fix validation errors and inspect output for readability. Never substitute ASCII, hand-styled SVG or a generated image for the requested Laytrace output.
4. Default to a fresh local output directory with editable JSON, offline HTML and a PNG for the requested view. Respect explicit paths and formats. Only edit README or project docs when requested. Link the artifacts and briefly identify assumptions. Explain missing dependencies and preserve any successfully generated files.
5. Keep the main instructions short. Package any required references with the skill so it works outside this repo. Use the existing installation mechanism and verify discovery, packaging and installation. Add the skill to site/src/features/agent-skills.astro and verify the site downloads. Update README, AGENT_GUIDE.md and relevant installation/CLI docs with usage and a non-cloud example. Show the host's supported skill invocation syntax alongside the slash examples where needed.

## Acceptance checks

- Run repository Go, frontend, build and installation checks relevant to the changes. Verify existing IaC reports still open and retain their behavior.
- Run the built CLI on the README fixture. Produce an offline HTML and three PNGs (overview, image-processing, search). Verify the 8 components, 9 overview connections and 10 message steps across the processing branches. Confirm that rejected images never reach indexing. Check a 1920x1080 export and both themes.
- Exercise the skill from a separate non-IaC desktop project or fixture. Verify that a whole-app request and a focused flow request produce appropriately scoped outputs.
- Test invalid references, duplicate IDs, invalid icons, malformed branches, unknown workflow, missing browser and preservation of existing files. Verify repeated renders have stable positions and that hostile input remains inert.
- Inspect actual rendered images for clipping, label collisions, excessive whitespace and illegible text. Fix issues before finishing. Return links to sample artifacts, the skill and documentation, plus the exact checks run and any remaining limitations. Keep generated demonstration outputs out of version control unless they are intentional fixtures.
