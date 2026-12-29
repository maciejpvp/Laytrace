---
name: laytrace-diagram
description: Create interactive Laytrace architecture, system, component, application, workflow and data-flow diagrams and PNGs from code, docs or proposed designs, with or without IaC.
---

# Draw a Laytrace diagram

1. Establish the audience, scope (whole app or specific path) and requested formats. For existing systems inspect relevant entry points, calls, IPC, storage, integrations, tests and docs. Trace actual paths. Use the user's language. Mark proposals, inference and uncertainties in the source or descriptions. Omit secrets and irrelevant internals. Never invent missing behavior.
2. For a whole app group related responsibilities into a few named components. For a focused flow include only relevant participants, messages, returns, decisions and evidenced failures. A proposed business process can use people and activities as components. Use the design supplied by the user as evidence.
3. Check `laytrace --version` and `laytrace diagram --list-icons` (source installs may use `Laytrace`). Use only listed IDs or omit icons. Default to a fresh local directory (`mktemp -d`) for editable JSON, offline HTML and a PNG of the requested view. Respect explicit paths and formats. Leave README and other project docs alone unless asked.
4. Write UTF-8 JSON using [the v1 schema](references/schema.json). Keep IDs short, stable and unique within nodes or workflows. Every endpoint must reference a node. Overview connections may repeat. Workflow messages follow execution order independently, including replies. Replace a step with `{"decision":"Saved?","yes":[...],"no":[...]}` for alternatives. Each branch needs messages. Put shared continuation after the decision. For an early exit keep all remaining work inside the other branch. No nested decisions.

   ```json
   {
     "schemaVersion": 1, "title": "Offline notes", "source": "Proposed save path",
     "nodes": [{"id":"app","name":"Editor","icon":"lucide:monitor"},{"id":"disk","name":"Local files","icon":"lucide:folder"}],
     "connections": [{"from":"app","to":"disk","label":"Write note"}],
     "workflows": [{"id":"save","name":"Save a note","steps":[
       {"from":"app","to":"disk","label":"Write note"},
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
