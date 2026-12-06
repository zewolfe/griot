# griot architecture (draft, 2026-12-05)

griot is **built in** Go (the hackathon's assigned "far" stack for a TypeScript developer). Learners can **target any stack** in skills.json; no content is hard-coded for one target stack.

Stack: Go · Cobra · Viper · Bubble Tea v2 · Lip Gloss v2 (`charm.land/...` import paths). LLM: official `github.com/anthropics/anthropic-sdk-go`; model configurable via Viper.

Full plan with per-package features, commands and demo script: Claude Doc "Repository Plan: Go Beyond Your Stack" (https://claude.ai/artifact/QmXqgQu9xbLNLDYnyjv7ne). Agent rules: `claude/AGENTS.md`.

## Brief: five core capabilities (as worded on the challenge page)
- Skill profile: current skills, experience and goal.
- Gap analysis: the skills they're missing for that goal.
- Learning path: the steps to get there, **and how long they'll take**.
- Progress check: what's done and what's next.
- Agent feature: an LLM doing real work in your service.

## Scope (fixed 2026-12-05, 4 days to deadline)
Three ideas from the hackathon brief; anything serving none of them waits until the demo script runs end to end.

| Idea | Command | What it does | Without the model |
|---|---|---|---|
| Tell you what to skip | `griot gap` | Each topic marked skip / bridge / learn from the home stack; a skip sticks only after a 1-minute recall check | Verdicts already persisted; with none, all "learn" |
| Agent argues about order | `griot argue` | Learner proposes a move; agent defends or concedes with reasons (prerequisites, home stack); agreed order saved as a revision | Rule-based reply from prerequisite graph |
| 20 min before standup, survives a missed day | `griot today --minutes 20` | Due reviews (≤ half the budget, most overdue first) + next new step; overflow rolls forward, never a double session | No model needed |

Ladder: four tiers sized for one session — Recall (~2 min), Read (~4), Write (~12), Retain (spaced variant).
Path shows minutes per step, total time and projected finish date at the daily budget.

Cut until core works: real unit test runs, Build-tier milestones, automatic topic changes from failures/fast passes, model-based project goals, separate next/review/hint commands, MCP server, dashboard.

## Grading (decided 2026-12-05)
- Model grading is primary; real unit tests are extension #1.
- Each challenge is generated (lazily, when its topic is first scheduled) with prompt, optional starter files, reference answer and a 3–5 criterion rubric; persisted with the topic.
- `griot check`: the model judges each criterion via a forced tool call; **Go computes pass/fail** (all required criteria pass). Learner text is passed as delimited data; size-capped; only files inside the challenge folder are read.
- Offline: learner sees the reference + rubric and self-grades; attempt log records model- vs self-graded.
- Extension: generated unit tests kept only if the reference passes and the starter fails; run with the target toolchain when installed, else model grading.

## Package layout
```
main.go
cmd/                  profile, goal, gap, path, argue, today, check, status
internal/config       Viper settings (incl. model); API key from env only
internal/skillgraph   skills.json taxonomy + persisted topic sets per skill
internal/profile      skills, levels, experience, home stack, goal
internal/gap          goal → missing skills; overrides; skip/bridge/learn verdicts
internal/plan         path builder (minutes, total, finish date), move check, path diff
internal/ladder       tiers, topic states (new/practiced/retained/skipped), done rule (rubric verdict)
internal/schedule     Clock, spacing, session packer, missed-day roll-forward
internal/challenge    challenge model (prompt, starter, reference, rubric, minutes), persisted challenges, scaffolding
internal/coach        Coach interface; anthropic, static, fallback; topic + challenge generation, order debate, grading, hints
internal/store        Store interface; JSON file; topic revisions; attempt log
internal/tui          gap view, argue chat, session view, theme
testdata/             recorded model responses for tests and offline runs
```
(`internal/runner` returns only with the real-test-runs extension.)

## Skill graph model (skills.json analysed 2026-12-05)
- Flat list of `{id, name, parent_id}`: 100 skills, 40 roots, max depth 2. A taxonomy, not prerequisites.
- 20 roots have no children (e.g. Golang, Docker, GraphQL) → topics are needed under any target skill.
- Jira and Microsoft Power Platform precede their parents → two-pass loader.
- Some parent links are categories (DevOps → Bash, Android → Kotlin, JavaScript → Jest).

Layers: Skill (skills.json, unchanged) → Topic (generated, validated, persisted) → Challenge (generated per topic, persisted).
Goals: stack → skill + ancestors (removable); role → curated role file; project → keyword match on skill names, confirmed by learner.
Offline with nothing persisted: each missing skill becomes one topic with generic recall prompts, labelled offline.

## Topic lifecycle
Generate on first use per skill + home stack (topics, prerequisites, minutes, bridges, skip verdicts in one forced tool call) → validate (one repair request, then fallback) → persist revision (model, prompt version, time) → path and sessions → learner proposes a move in `griot argue` → agent defends or concedes (≤ 3 turns) → validated move operations → diff → learner accepts → new revision. Goal change → generate for new skills only. Path never reads a live model reply; slugs stable; earlier revisions kept.

## Key decisions
| Decision | Why |
|---|---|
| Scope = the brief's three ideas | 4 days; each idea maps cleanly onto the five required capabilities |
| Stack-agnostic content; no seed set | griot's build stack (Go) is not the learner's target; hard-coded content would make it a Go tutor |
| Model grading primary; real tests as extension | Works for any target stack without the learner's toolchain; "LLM doing real work"; tests need generation + verification + toolchain |
| Model judges criteria, Go computes the verdict | Deterministic, testable pass rule; free-text model output never decides a grade |
| Drop Build tier from core | Doesn't fit 20 minutes; Write tier keeps the path practical |
| skills.json never edited; topics layered on top | Gap analysis "starts from the skill graph" as the brief requires |
| Topics generated and persisted, changed only by agreement | Works for any stack; stable path; reproducible demo; argue is the visible agent feature |
| Persisted data is the offline fallback | Once generated, everything except new generation and model grading works without the model |
| Skip needs a passing recall check | Self-assessment is unreliable; retrieval confirms knowledge |
| Reviews ≤ half the session; overdue rolls forward | Missed days stretch review gaps instead of creating a backlog session |
| Recorded responses in `testdata/` | Deterministic tests; offline demo |
| JSON state file behind `Store` | Inspectable, zero setup |
| `Clock` + `--now` | Demo missed days; deterministic tests |
| API key from env only | "Never keep a secret" rule |

## Demo script
Example on screen (any skills.json stack works): `griot profile` → `goal set stack <skill>` → `gap` (skip/bridge/learn) → `path` (minutes, total, finish date) → `argue` (agent pushes back, concedes a smaller move) → `today --minutes 20` + `check` (model-graded rubric) → `today --now +2d` (still 20 min) → unset API key, `argue` and `check` again (offline: rule-based reply, self-grading).

## Open
- Curated role file contents
- Demo goal for the video
- Spacing gap values for a ~2–4 week horizon
