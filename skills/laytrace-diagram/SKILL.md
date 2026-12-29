---
name: laytrace-diagram
description: Create interactive Laytrace architecture diagrams, workflows, API maps, code traces and PNGs from code, docs or proposed designs, with or without IaC.
---

# Draw a Laytrace diagram

1. Establish the audience, scope (whole app or specific path) and requested formats. For existing systems inspect relevant entry points, calls, IPC, storage, integrations, tests and docs. Trace actual paths. Use the user's language. Mark proposals, inference and uncertainties in the source or descriptions. Omit secrets and irrelevant internals. Never invent missing behavior.
2. For a whole app group related responsibilities into a few named components. For a focused flow include only relevant participants, messages, returns, decisions and evidenced failures. A proposed business process can use people and activities as components. Use the design supplied by the user as evidence.
3. Check `laytrace --version` and `laytrace diagram --list-icons` (source installs may use `Laytrace`). Use only listed IDs or omit icons. Default to a fresh local directory (`mktemp -d`) for editable JSON, offline HTML and a PNG of the requested view. Respect explicit paths and formats. Leave README and other project docs alone unless asked.
4. Write UTF-8 JSON using [the v1 schema](references/schema.json). Keep IDs short, stable and unique in each category. Use local node IDs for `from` and `to`. Overview connections may repeat. Workflow messages follow execution order independently, including replies. Replace a step with `{"decision":"Saved?","yes":[...],"no":[...]}` for alternatives. Each branch needs messages. Put shared continuation after the decision. For an early exit keep all remaining work inside the other branch. No nested decisions.

   ```json
   {
     "schemaVersion": 1, "title": "Offline notes", "source": "Proposed save path",
     "nodes": [{"id":"app","name":"Editor","icon":"lucide:monitor"},{"id":"disk","name":"Local files","icon":"lucide:folder"}],
     "connections": [{"id":"write","from":"app","to":"disk","label":"Write note"}],
     "workflows": [{"id":"save","name":"Save a note","steps":[
       {"operation":"write"},
       {"from":"disk","to":"app","label":"Write complete"}
     ]}]
   }
   ```

5. Run the actual CLI in the output directory. Fix validation errors at the reported paths. Use the returned workflow IDs, one snapshot per requested view. Omit `--workflow` for the overview.

   ```sh
   laytrace diagram architecture.json -o architecture.html
   laytrace snapshot architecture.html --workflow save -o save.png
   ```

6. Inspect the results for legible labels, correct direction, branch endings and scope. Simplify and rerender if needed. Link the requested artifacts and identify assumptions briefly. Report missing dependencies (PNG requires local Chromium or Chrome, optionally set `LAYTRACE_BROWSER` to the executable). Preserve successful files. Never substitute ASCII, hand-styled SVG or a generated image for Laytrace output.

## Choose the smallest useful document

| Request | Include |
| --- | --- |
| Show the system architecture | Main nodes, short descriptions and directed connections. Omit implementation detail. |
| Show how payments work | A focused workflow with calls, conditions, retries and replies supported by evidence. |
| Explain the payment API | Operation details, handler references, request and response types, authentication and errors. |
| Trace this request through code | Functions, calls, types and verified file paths, symbols and lines. Use a component's `internals` for a useful subdiagram. |

Define a handler once in the destination node's `functions`, e.g. `{"id":"create","name":"createPayment(request)","input":{"amount":"number"},"output":"PaymentResult","source":"src/payments.ts:42"}`. Use a type name or a flat field map. On the connection use `"details":{"method":"POST","endpoint":"/payments","targetFunction":"create"}`. The inspector inherits request, response, errors and source. Supply explicit wire types only when they differ. Incoming routes appear on the component automatically. Use node `endpoints` for routes without a drawn caller.

Give reused connections an `id`. Reference them with `{"operation":"charge","condition":"Retry after timeout"}` in steps or branches. Use inline messages for independent calls and replies. Each `internals` contains local `nodes` and `connections`. Keep workflows at the root. Use `sections` with `title` and `text` for domain notes, and `code` only for short, relevant excerpts. Every field is embedded offline. Omit secrets, mark inferred or proposed details where they appear and never rely on runtime lookups.
