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

## Long details are cut short in the list views

- **Priority:** Should
- **Problem:** the detail pane under the path view and the gap list is capped at `detailLines` (6) lines. A step with long techniques and pitfalls, or a long gap reason with an open question, loses its last lines, worst on narrow terminals.
- **Where:** `detailLines` and the `MaxHeight` detail box in `internal/tui/path.go` and `internal/tui/list.go`.
- **Options:**
  - Size the pane to the selected item's wrapped text and shrink the list to fit.
  - Put the details in a scrollable viewport, with keys to scroll it.
  - Open the full details on a key press, on a separate screen.
- **Done when:** every line of the selected item's details can be read at 80 columns, with a test that renders a long detail.

## Block characters may be drawn twice as wide

- **Priority:** Nice to have
- **Problem:** the time bars use `█` and `░`, which Unicode marks as ambiguous width. Terminals set to treat ambiguous characters as wide (common in CJK locales) draw each one two columns wide, so the rows overflow and wrap.
- **Where:** `barWidth` and the bar in `stepDelegate.Render`, `internal/tui/path.go`.
- **Options:**
  - Use ASCII bars (`#` and `.`), always one column.
  - Keep the blocks but fall back to ASCII when the locale suggests wide ambiguous characters.
- **Done when:** rows keep their width with ambiguous characters drawn wide, checked in such a terminal.
