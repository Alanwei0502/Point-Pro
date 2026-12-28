# AGENTS.md

## Agent skills

### Issue tracker

Issues live in GitHub Issues for Alanwei0502/Point-Pro, managed with the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

Default vocabulary: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: one `GLOSSARY.md` and `docs/adr/` at the repo root. See `docs/agents/domain.md`.

### Testing workflow

BDD + TDD: Given/When/Then in the issue, then red → green. Read `docs/agents/testing.md` before adding a feature, fixing a bug, or adding tests to existing behaviour.
