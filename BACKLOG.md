# Backlog

Work that is known but not scheduled. Each item says its priority and where the current shortcut lives.

| Priority | Meaning |
|---|---|
| Must | Needed for the demo script or the brief |
| Should | Clear value; do once the demo runs end to end |
| Nice to have | Polish; do if time allows |

## Offline skill name inference

- **Priority:** Nice to have
- **Problem:** offline gap analysis matches the learner's skill names to `skills.json` exactly, ignoring case. A learner who rates "Go", "React" or "Postgres" is not matched to "Golang", "React.js" or "PostgreSQL", so offline analysis lists skills they already know.
- **Shortcut today:** `Static.Analyze` in `internal/coach/static.go`, marked `// shortcut:`. `TestStaticAnalyze` pins the current behaviour ("alias not matched").
- **Options:**
  - Normalise names before matching, for example dropping `.js` and punctuation. Small, but only catches some cases.
  - Let the model map each profile skill to a graph skill ID when the profile is built online, and persist the ID. Offline then needs no inference. Costs a schema change to `profile.Skill`.
  - Ask the learner to confirm close matches offline. Most accurate, but adds questions.
- **Done when:** a profile skill named "Go" counts as knowing "Golang" offline, with a test.
