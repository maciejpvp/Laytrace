# Ask your agent to diagram a codebase

Open a project in Codex or Claude Code and tell the agent what you want to understand. The **laytrace-diagram** skill guides it through reading the code and tests, tracing calls, and generating an interactive diagram you can open offline. It works with application code alone.

[Explore an example checkout](https://maciejpvp.github.io/Laytrace/payment-api.html#workflow=checkout) · [See a migration review](https://maciejpvp.github.io/Laytrace/changes.html)

## Ask your agent to set up Laytrace once

Paste this into a regular chat with your coding agent.

```text
Set up Laytrace diagrams for this coding agent. Follow the official guide
https://github.com/maciejpvp/Laytrace/blob/main/docs/INSTALL.md

Check "laytrace diagram --list-icons", "laytrace knowledge --help" and
"laytrace snapshot --help" with --view support. Install or update the CLI
if needed. Install the full laytrace-diagram skill from
https://maciejpvp.github.io/Laytrace/skills/laytrace-diagram.tar.gz
under ~/.agents/skills for Codex or ~/.claude/skills for Claude Code.
Keep both schemas and the knowledge guide with the skill. Verify the CLI and skill files,
then tell me whether PNG export is available on this machine.
```

Start a **new session** in your project so the agent can discover the skill. Use `$laytrace-diagram` in Codex or `/laytrace-diagram` in Claude Code. If the skill is missing, ask the agent to check that `laytrace-diagram/SKILL.md`, both schemas and `references/knowledge.md` are together under its [skills directory](https://github.com/maciejpvp/Laytrace/blob/main/docs/INSTALL.md#install-agent-skills).

## Get your first diagram

Try this in **Codex** on a project you want to understand.

```text
$laytrace-diagram I'm new to this repo. Show the main components and
trace one common user action from start to finish. Include source
locations, flag assumptions, and link the offline HTML.
```

In **Claude Code**, you can start with a specific question. Replace checkout with a feature in your project.

```text
/laytrace-diagram Trace checkout from the UI to storage and back.
Show where it can fail, which calls retry, and what the user sees.
Link the interactive HTML and a PNG of the checkout workflow.
```

The agent writes and validates the diagram, runs Laytrace, and links the files. Open the **HTML** for the interactive view. Keep the **JSON** alongside it so the agent can revise the diagram later. A **PNG** is useful in a pull request. If export fails, ask the agent to find [local Chromium](https://github.com/maciejpvp/Laytrace/blob/main/docs/INSTALL.md#browser-for-png-export) and retry the export using the existing HTML.

## Check the result and ask follow-up questions

Try these steps in the [Payment API example](https://maciejpvp.github.io/Laytrace/payment-api.html), which uses illustrative code and contracts.

1. Select **2 operations** between **API** and **Payment Service**. Expand **Refund payment** and follow **Handler** to inspect the function. Press `/` to find an endpoint or message.
2. Select **Payment Service → Explore inside** to see how validation and storage fit together.
3. Choose **Workflows → Authorize a payment**. Find both **Authorize charge** arrows. The second explains when the retry happens.

In your own project, ask the agent to check a detail against the implementation and update the same report.

```text
Which test proves that retry is safe? Add the file and function to the
diagram. If there is no evidence, mark the assumption. Regenerate the HTML.
```

## Review a change with your agent

For an existing branch, name the comparison point. Replace `main` with your target branch if needed.

```text
$laytrace-diagram Compare this branch with main. Show only the affected
components and calls, including anything removed. Link the evidence for
each change and give me an HTML report and a PNG for the PR.
```

For a new task, include the diagram in the implementation request so the agent captures the starting state before editing.

```text
/laytrace-diagram Add a timeout to the payment provider call. Then show
what changed in the checkout workflow, including the timeout path.
```

Open **Component changes** in the [migration example](https://maciejpvp.github.io/Laytrace/changes.html) and select **Checkout API** to find the removed function. The agent determines what changed from the code comparison. Laytrace displays the statuses it supplies.

Before sharing, ask the agent to remove secrets, private payloads and sensitive source excerpts. Anyone with the HTML can read even collapsed details.

[More prompts](https://github.com/maciejpvp/Laytrace/blob/main/skills/laytrace-diagram/example-prompt.md) · [CLI and format reference](https://github.com/maciejpvp/Laytrace/blob/main/docs/USAGE.md#application-diagrams)

## Explore the whole project

Ask “Explain this project.” The skill asks once whether to save architecture in this checkout. Declining keeps diagram generation available. When enabled it checks the working tree on later requests and flags affected views. See [knowledge commands](../../skills/laytrace-diagram/references/knowledge.md).

Start with Application Overview, switch environments in Views and follow decisions in Workflows. Search for a collapsed worker with `/`. For a narrow README export a [focused module or group](../USAGE.md#diagram-document-v2). Ask explicitly for a code trace when you need function-level detail.
