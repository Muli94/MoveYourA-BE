# CLAUDE.md

**moveyoura-api**: the backend of the MoveYourA app (`../MoveYourA`). How it is built, its rules and its Definition of Done:

@AGENTS.md

Decisions: `docs/adr/` (this repo, from 0001 on); why the backend is Go in its own repository:
`../MoveYourA/adr/2026-11-30_routing-backend-in-go.md`. `make check` passes before every commit; `make test-integration`
too when a change touches `adapter/postgres`, `platform/postgres` or `migrations/`.
