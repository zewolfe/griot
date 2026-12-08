# Work log

Record the decisions that shaped your solution, and why you made them. Pick real choices you had to weigh, not every small step. Judges and reviewers read this alongside your code, demo and agent files.

Keep it short: a few lines per field is enough. Don't put your name or other personal details in this file.

## Linking decisions to your git history

Every decision must be traceable in your commits. Follow these three rules:

1. **Give each decision an ID**: `D1`, `D2`, `D3`, and so on, in the order you make them.
2. **Log it when you make it.** Add the entry to this file in the same commit as the first code that carries the decision out, or in an earlier commit. Don't write the log at the end.
3. **Tag every commit that carries the decision out** with a trailer on the last line of the commit message:

   ```
   Add retry wrapper for outbound HTTP calls

   Decision: D4
   ```

   A commit that carries out more than one decision gets one trailer line per decision.

Don't squash, rebase or force-push your history, because that removes the link between this log and your code.

Check your links before you submit:

```
git log --grep="Decision: D4" --oneline
git log --oneline -- .worklog/README.md
```

The first command should list the commits for that decision. The second should show this file growing over the five days, not appearing in one commit at the end.

## About your build

| | |
|---|---|
| Stack you built in | Go 1.26: Cobra, Viper, Bubble Tea v2, Bubbles, Lip Gloss v2, huh, Anthropic Go SDK |
| Interface (API, CLI, UI, other) | CLI with interactive terminal screens; `--json` output for path and progress |
| Coding agent(s) and model(s) | pi coding agent with Claude Opus 5.5 (`claude-opus-5-5`) |
| LLM used in the agent feature | Claude Sonnet 5.5 (`claude-sonnet-5-5`, set with `GRIOT_MODEL`); also tested with `claude-sonnet-4-6` |
| Extensions built, if any | Terminal UI (interview forms with a resume picker, editable gap list, path view, progress screen); `today` daily sessions with spaced reviews and `--now`; JSON output; lost-progress tracking |

## Decisions

Copy the block below once per decision.

### D1. Title of the decision

- **When:** day 1, 2, 3, 4 or 5
- **Area:** for example architecture, data, testing, tooling, interface, agent setup
- **Context:** what problem or question you faced
- **Options considered:** the alternatives you weighed, at least two
- **Choice:** what you went with
- **Why:** the reasons, including trade-offs you accepted
- **Agent's role:** what you asked your coding agent to do here, and where you steered, corrected or overruled it
- **Commits:** short hashes of the commits tagged `Decision: D1`, filled in as you go
- **Looking back:** would you decide the same way? What would you change with more time?
### D1. Config: Viper instance, file + env, API key from env only

- **When:** day 1
- **Area:** architecture, security
- **Context:** the coach needs a model, a call timeout and a state path; the API key must never be stored.
- **Options considered:** flags only; global Viper with `init()`; a `viper.New()` instance behind one `config.Load` function.
- **Choice:** `config.Load(path)` with defaults < optional YAML file < `GRIOT_*` env; `UnmarshalExact` rejects unknown keys; the key comes only from `ANTHROPIC_API_KEY` as a `Secret` type that redacts itself when printed or marshalled.
- **Why:** no package-level state, typos fail loudly, and an `api_key` in the file is an error instead of a silent leak. `GRIOT_TIMEOUT=1ms` doubles as a demo lever for the fallback.
- **Agent's role:** agent proposed and implemented the package and tests; scope and line budget set by me.
- **Commits:** `69172d9` (initial commit, made before trailers were in use)
- **Looking back:**
### D2. Profile interview: forced tool calls, stateless turns, sticky fallback

- **When:** day 2
- **Area:** agent feature, security
- **Context:** the profile is built by a model interview that must end on its own, accept a resume and still work offline.
- **Options considered:** free-text replies parsed by Go; tool calls with a running conversation; tool calls with the resume and all answers resent each turn.
- **Choice:** forced tool calls (`ask_question` or `finish_profile`, finish forced at 10 questions), with the resume and answers resent each turn as JSON inside one `<data>` block. On any failure the rest of the interview uses three fixed questions, and the UI says why in a few words.
- **Why:** the termination signal is a validated tool call, never free text; JSON escaping keeps learner text inside the data block; the turn loop is a pure, tested core function. Trade-off: the model sees its earlier questions as data, not as its own turns.
- **Agent's role:** agent designed and implemented it; I raised the line budget for tests. Its tests caught an off-by-one in the question cap and a cap that broke a late fallback.
- **Commits:** `a4882ce` (no `Decision:` trailer; history is not rewritten, so it is recorded here); `d66800e`, `02c5327`
- **Looking back:** `claude-sonnet-5-5` rejects a forced `tool_choice` (400), which broke all three model calls (D2, D4, D5) on the first live test. They now use `auto` with one tool call allowed, the prompt asks for a tool call, and the interview offers only `finish_profile` at its limit; validation already treated a text reply as a failure. Hand-written fixtures could not catch this, so I would run one live call per feature earlier next time. The second live test showed the background shared the 64-byte skill-name limit, so descriptive backgrounds failed validation; it now has its own 200-byte limit, both limits are in the tool schema, and the fallback notice says which check failed.
### D3. Profile is not tied to software: `background`, not `home_stack`

- **When:** day 3
- **Area:** data, agent feature
- **Context:** learners may move between fields (software to hardware), but the profile field, interview prompt and offline question all assumed a software stack.
- **Options considered:** leave it software-only; neutral wording in the profile now; also let goals outside skills.json generate their own skills.
- **Choice:** rename `home_stack` to `background` (free text: field, stack or craft) and neutralise the prompt, question and output. Goals outside the graph wait until the demo script runs.
- **Why:** the rename is free before any state file exists and needs a migration after. Gap analysis still starts from skills.json, which the brief requires, so non-software goals have no target yet.
- **Agent's role:** agent assessed the fit and proposed the options; I chose option two.
- **Commits:** `a4882ce` (same commit as D2, no trailer)
- **Looking back:**
### D4. Gap analysis: model ranks graph skills, Go validates and decides when to ask

- **When:** day 3
- **Area:** agent feature, data
- **Context:** each gap needs a priority, a weight and the model's confidence, and low confidence should prompt the learner for more information.
- **Options considered:** gaps from the graph only (goal + ancestors); free-form gaps from the model; the model ranking skills from the graph, by ID, through a forced tool call.
- **Choice:** the model returns graph skill IDs with priority (unique rank), weight 1-5, confidence 0-1 and an optional question. Go validates them, and asks the learner about gaps below 0.6 once (at most 5 questions) before a second analysis. Offline: goal + ancestors minus skills rated 3+, with no confidence shown.
- **Why:** IDs keep the analysis inside the skill graph, as the brief requires; Go owns the threshold, so the model cannot decide whether to interrupt the learner. Model confidence is uncalibrated, so it only decides what to ask, never what is skipped.
- **Agent's role:** agent designed and built it, and ran it end to end against a fake API. I set the requirements and raised the line budget for tests. The tests caught two bugs: a reply calling the wrong tool, or missing its gaps field, read as "no gaps found"; and the shared fallback returned a value alongside the cancel error.
- **Commits:** `afe6009` (no `Decision:` trailer, recorded here)
- **Looking back:**
### D5. Learning path: one model call for the whole path, saved and then read-only

- **When:** day 3
- **Area:** agent feature, data
- **Context:** the path must give steps, time, techniques, pitfalls and why each step, and must never be read live from the model.
- **Options considered:** one call per gap skill, cached per skill and background (as first planned); one call for the whole path; offline-only steps from the graph.
- **Choice:** one forced tool call returns all steps (slug, skill, minutes, why, 1-3 techniques, 1-3 pitfalls, earlier steps required). Go validates and saves it with model, prompt version and date; `griot path` then only reads it. The finish date counts half of each day's budget, the rest kept for reviews.
- **Why:** one call keeps the steps consistent across gaps and needs one fallback. Steps are capped at 20 to keep the reply short enough for one call's 30 s timeout; not yet measured against the real API. Trade-offs: a new goal regenerates every step, not only new skills; offline steps are keyed `skill<ID>`, so progress on them will not carry over to a later online path.
- **Agent's role:** agent designed and built it and ran it against a fake API, online, offline and with the API down. The hand runs caught an off-by-one finish date and an unordered "Builds on" list; the tests found no further code bugs. Two deliberate breaks (always rebuilding, counting hours instead of calendar days) were caught by the tests.
- **Commits:** `e977091`
- **Looking back:**
### D6. Progress check: steps marked done by the learner, pace measured to the last update

- **When:** day 3
- **Area:** data, interface
- **Context:** the learner needs to see what is done and what is next, and a finish date that reflects how fast they actually go, not only the plan.
- **Options considered:** model-graded challenges decide when a step is done (the planned `griot check`); the learner marks steps done; for pace, measure up to today or up to the last update.
- **Choice:** `griot done` marks steps by number or slug and saves the date per slug. `griot progress` lists the steps, the next open step whose prerequisites are done, and two finish dates: the planned pace and the learner's pace, measured from the path's creation to the last update.
- **Why:** marking done works now, for any stack, without the challenge system; grading can set the same done dates later. Pace stops at the last update because griot only knows about work recorded until then; the output shows how stale that is. Trade-off: after a long break the learner's pace looks better than it is.
- **Agent's role:** agent designed and built it and ran it end to end offline. The tests found no code bugs; two deliberate breaks (pace measured to today, overwriting a step's done date) were caught.
- **Commits:** `59e6fb7`
- **Looking back:**
### D7. One JSON document for path and progress; lost steps kept, not deleted

- **When:** day 3
- **Area:** interface, data
- **Context:** a UI will display and edit the path, so commands need machine-readable output; a rebuilt path can drop finished steps; learners need to unmark steps.
- **Options considered:** a JSON shape per command or one shared document; delete progress for dropped steps or keep it; a separate `update` command or `done`/`undone`.
- **Choice:** `path`, `progress`, `done` and `undone` all print one `pathView` document with `--json` (notices to stderr). Progress for dropped steps is kept and listed as `lost` with its title; `undone <slug>` clears it. Done entries now store the title next to the date.
- **Why:** one shape means one parser in the UI, and every edit returns the new state. Keeping lost steps means a later path that brings a step back restores it. The state file change stays readable: old entries (a bare date) still load, without a title.
- **Agent's role:** agent designed and built it and ran it end to end, including a simulated rebuild. Two deliberate breaks (notices on stdout, `lost` as null) were caught by the tests.
- **Commits:** `fa6e607`
- **Looking back:**
### D8. Terminal UI: huh forms in a package that knows nothing about griot

- **When:** day 3
- **Area:** interface, architecture
- **Context:** onboarding (the profile interview) needs a real UI, with a resume file picker; the UI must stay decoupled from the core and adapters.
- **Options considered:** one long-running Bubble Tea program bridged to the interview with channels; one small huh form per prompt behind the existing `AskFunc` signature.
- **Choice:** `internal/tui` imports only Charm v2 libraries and the standard library. `Forms.Ask` has the `AskFunc` shape, so the interview core is unchanged; `PickFile` takes a validation function from `cmd`. `cmd` uses the forms only when stdin and stdout are terminals.
- **Why:** no goroutine bridge, no change to the core, and the TUI can be replaced without touching the rest. A coach wrapper in `cmd` adds a spinner around every model call and holds coach notices until it clears. The spinner reads no input: one that quit at once left its reader behind and swallowed the next answer. Trade-off: accessible mode reads ahead on pipes, so tests feed it one byte at a time.
- **Agent's role:** agent checked huh v2's API and the v2-only rule, built it, and drove real terminal sessions (offline, ctrl+c, model with resume picker, model failing mid-interview) through a pseudo-terminal, which is how the swallowed-keystroke bug was found. I asked for the spinner as a follow-up.
- **Commits:** `5506c0d`, `eb63b74`
- **Looking back:** with no input reader, huh's spinner still asked the terminal for its background colour, and the reply (`^[]11;rgb:…`) was printed on screen. The spinner is now our own small Bubble Tea model that sends no queries. Bubble Tea's renderer still enables the kitty keyboard protocol in every program, which terminals that support it may answer the same way.
### D9. Gap analysis in an editable list; edits stored on the gaps themselves

- **When:** day 4
- **Area:** interface, data
- **Context:** the brief requires adding and removing skills in the gap analysis; the learner also wants to choose which gaps go into the path.
- **Options considered:** a viewport showing the table; a bubbles list. For storage: separate override lists applied to each analysis, or flags on each gap.
- **Choice:** a bubbles list in `internal/tui` (generic items, no griot imports): space toggles in or out of the path, x removes, a adds from the skill graph, enter saves. Gaps carry `not_in_path` and `by_learner`; `Analysis.Edit` applies the learner's picks and validates them. The path uses `InPath()` only.
- **Why:** each gap is a selectable item, so actions need no hand-built cursor; the full reason shows under the list because the list cuts long lines. Flags keep one source of truth, readable by old state files. Trade-off: `griot gap` again replaces the edits.
- **Agent's role:** agent built it and drove it in a pseudo-terminal, which found a panic on the first resize and a help bar still offering "q quit". I chose the list over a viewport.
- **Commits:** `3f13f13`
- **Looking back:**

---
### D10. Learning path view: a timeline list, not a drawn graph

- **When:** day 4
- **Area:** interface
- **Context:** show the path, its prerequisites and time in a terminal, and let the learner mark steps.
- **Options considered:** a drawn dependency graph (Lip Gloss canvas); a tree; a list with time bars and prerequisite markers.
- **Choice:** one row per step with a time bar; selecting a step marks what it builds on (^) and what builds on it (v); details and finish dates below; space marks done, through `plan.Mark`.
- **Why:** steps can need several earlier steps, so a tree repeats them and a drawn graph needs its own layout code that breaks on resize. Text markers also work without colour. `tui` gets only keys and a refresh callback.
- **Agent's role:** agent built it, drove it in a pseudo-terminal and broke three behaviours on purpose to check the tests. I chose the list after we weighed a graph.
- **Commits:** `cabda56` (no `Decision:` trailer, recorded here)
- **Looking back:**
### D11. Progress screen: You and Plan bars instead of a second list

- **When:** day 4
- **Area:** interface
- **Context:** the progress check must say what is done, what is next and whether the pace holds; the path view already lists the steps.
- **Options considered:** another list; a viewport; a plain table; bars, a pace table and a next-step card.
- **Choice:** two `bubbles/progress` bars (done vs where the plan would be by today), a Lip Gloss table of both paces, and a next card; space marks the next step done, u undoes from in-memory snapshots, enter saves.
- **Why:** the bars answer "am I behind" at a glance; undo restores the exact earlier state, including the date pace is measured to. `tui` gets plain numbers, text and a callback.
- **Agent's role:** agent recommended and built it, checked it in a pseudo-terminal, and broke two behaviours on purpose to check the tests.
- **Commits:** `9e274d8` (no `Decision:` trailer, recorded here)
- **Looking back:**
### D12. Today's session: spaced reviews in half the budget, rest on the next step

- **When:** day 4
- **Area:** scheduling
- **Context:** `today --minutes 20` must fit the budget, keep reviews to half of it, and survive missed days; the spacing values were an open question.
- **Options considered:** reviews with their own budget; a review backlog after missed days; reviews capped at half, overflow moved on, waits counted from the last actual review.
- **Choice:** 3-minute recall reviews at 1, 3, 7 and 14 days (retained after four), most overdue first in at most half the budget; the rest goes to the next step. `--now +2d` replays missed days; `griot reviewed` records reviews.
- **Why:** the session never grows, and a late review restarts its wait, so missed days stretch the gaps instead of piling up work. Pure functions with the time passed in, so tests use a fixed clock.
- **Agent's role:** agent built and tested it, broke four rules on purpose to check the tests, and found that `/dev/null` passed as a terminal.
- **Commits:**
- **Looking back:**

## Anything else

Optional: known limitations, shortcuts you took because of the five-day window, or what you'd build next.
