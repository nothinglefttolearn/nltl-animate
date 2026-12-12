# Domain Docs

How the engineering skills should use this repo's domain documentation when exploring the codebase. This is a single-context repo.

## Before exploring, read these

- **`CONTEXT.md`** at the repo root: the glossary.
- **`docs/adr/`**: read the ADRs that touch the area you're about to work in.

If any of these files don't exist, **proceed silently**. Don't flag their absence, and don't suggest creating them upfront. The `/domain-modeling` skill (reached through `/grill-with-docs` and `/improve-codebase-architecture`) creates them when terms or decisions are actually resolved.

## File structure

```
/
├── CONTEXT.md
├── docs/adr/
│   ├── 0001-split-presets-into-grade-and-motion.md
│   └── ...
├── cmd/
└── internal/
```

## Use the glossary's vocabulary

When your output names a domain concept (in an issue title, a refactor proposal, a hypothesis, a test name), use the term as defined in `CONTEXT.md`. Don't drift to synonyms the glossary lists under _Avoid_. This covers prose and new names; existing code identifiers stay as they are (see [writing.md](writing.md#terms)).

If the concept you need isn't in the glossary yet, that's a signal. Either you're inventing language the project doesn't use (reconsider), or there's a real gap (note it for `/domain-modeling`).

## Flag ADR conflicts

If your output contradicts an existing ADR, say so explicitly instead of silently overriding it:

> _Contradicts ADR 0003 (live renders on the GPU), but worth reopening because…_
