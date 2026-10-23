# Working agreement

- Advance authorized tickets using focused local tests and reproducible parity
  checks. Do not wait for GitHub Actions or ask for routine confirmation to
  continue work. Merge when the user has authorized it and the relevant local
  checks pass; report unrelated known failures without hiding or weakening them.
- If development or required verification needs a separate sandbox, stop and
  explain what the user needs to provision before continuing that work.

## CodeGraph

When a `.codegraph/` directory exists at the repository root, use
`codegraph_explore` or `codegraph explore` before grep/find or reading files to
understand or locate code. Otherwise, skip CodeGraph; indexing is the user's
decision.
