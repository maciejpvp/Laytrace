# Optional project knowledge

Run from the checkout. All actions accept `--root DIR`. Git subdirectories resolve to their checkout. For a non-Git project specify the same root every time.

```sh
laytrace knowledge status
laytrace knowledge consent --decision yes
laytrace knowledge check
laytrace knowledge check --candidate .laytrace/local/candidate.json
# Review the result and set revision to its "revision" value before publishing.
laytrace knowledge publish --candidate .laytrace/local/candidate.json --revision "$revision"
```

1. Read status first. For unknown preference ask using the host question form. Enable only on explicit yes. On no use `laytrace knowledge consent --decision no`, including for revocation. A local per-checkout preference survives restarts. A teammate's file is never consent. Declined means skip knowledge entirely and use a fresh private temporary directory. If settings cannot be saved, explain and continue without persistence. Never erase existing work on refusal.
2. Enabled consent initializes .laytrace with ignored local work. Share only architecture.json and the ignore rule. Never stage, commit or push automatically. Store the reviewed v2 catalog without request-only code traces. Associate records with evidence files and symbols. Use dependsOn with typed IDs such as node:api, connection:route, view:app and workflow:auth for indirect ownership, shared contracts and routes.
3. Run check on every enabled project request and again after requested edits. No edit hooks. A plain check reports inventory only. Review changed paths, affected and reused IDs and any widening reason. Verify additions, dirty work, branches, moves and deletions. Follow contracts to producers and consumers and gateway changes through routes to processes. Reuse verified unaffected records. Widen to full discovery when coverage is uncertain. An empty revision blocks publication.
4. Treat shared records as leads on cold start. Verify against current evidence. Preserve compatible hand edits to names, descriptions and groups. Never reuse IDs for unrelated replacements. Remove obsolete current links. Reconcile structural edits to calls, membership and evidence explicitly in the candidate. If a manual annotation conflicts, stop publication, summarize the disputed fields safely and ask for resolution. Never mark disputed text verified. With no trustworthy local base, review the entire existing definition. Only publish an identical verified copy to establish a base. If it disagrees with evidence, protect the original and request reconciliation.
5. Keep candidates in local or outside the checkout. Check for secrets, validate and inspect the candidate. Always run `knowledge check --candidate FILE` before publishing. Verify every reported change, including newly referenced ignored files. Use the returned revision for that exact candidate. Any edit, including formatting, requires a fresh check and review. Never force overwrite a conflict, corrupt file or failed backup. A local cache failure after publication requires revalidation. Inspect the saved result, regenerate affected reports and retain usable standalone output on failure. Cooperating writers serialize, but an external editor can race final replacement.

After switching to a branch that has never tracked the definition, review the project from scratch before publishing. A `missing-definition` conflict protects a deletion. Confirm the user's intent before restoring the file. When evidence files change, use stable identifiers or symbols to verify that manual descriptions still apply. Explicitly review and include any manual labels that still apply after a connection changes endpoints.
