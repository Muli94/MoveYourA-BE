# Go skills (vendored)

These skills come from [samber/cc-skills-golang](https://github.com/samber/cc-skills-golang) (MIT, licence in
`LICENSE-samber-cc-skills-golang`). They are pinned at commit `545e9d9aaf00df6a5ac8ff6c7bb3f977a6621bbf`
(2026-12-01) and copied here, so nothing changes without a reviewed commit. They were reviewed before copying: no
hooks, no MCP servers, no scripts, no hidden instructions.

## What is here

Only the skills about writing Go code: `code-style`, `naming`, `error-handling`, `context`, `concurrency`,
`safety`, `structs-interfaces`, `design-patterns`, `data-structures`, `testing`, `security`, `modernize`,
`troubleshooting`, `refactoring` and `performance`, each with the `golang-` prefix.

The skills about frameworks and tools were left out for now: the `samber-*`, `uber-*`, `google-wire`,
`spf13-*` and `stretchr-testify` skills, plus `grpc`, `graphql`, `swagger`, `cli`, `database` (its examples use
sqlx and GORM; here it is pgx + sqlc), `lint`, `continuous-integration`, `benchmark`, `gopls`, `pkg-go-dev`,
`dependency-*`, `observability`, `documentation`, `project-layout`, `popular-libraries`, `stay-updated` and the
`how-to` orchestrator.

## Changes made to the originals

- `evals/` folders removed (test data for the skills' authors).
- The `allowed-tools` line removed from every `SKILL.md`, so the skills never pre-approve tools (such as
  `Bash(git:*)` or `Bash(curl:*)`): the usual permission prompts apply.

The text itself is unchanged. It still links to skills that are not copied here (e.g. `golang-samber-oops`,
`golang-gopls`); those links lead nowhere and are ignored.

## Precedence

These are community defaults. Where they disagree with `AGENTS.md` or an accepted ADR in `docs/adr/`, the
repository wins. In particular:

- No new dependency without a reason and an ADR (AGENTS.md §2): the skills suggest `samber/oops`, `samber/lo`,
  `stretchr/testify` and others; none of them is used here.
- Tests use the standard `testing` package, table-driven, with hand-written fakes (AGENTS.md §6.4).
- The clock is injected as `now func() time.Time`, not a `Clock` interface.
- Logging rules from "Never, here in particular" in `AGENTS.md` (no coordinates, tokens, or a walk's times next to its
  walker) override any logging example in the skills.

## Updating

Clone the upstream repository, read the diff since the pinned commit, copy the same skills over, repeat the two
changes above and update the commit in this file.
