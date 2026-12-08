# griot

griot is a command-line coach for learning a new skill in short daily sessions. Tell it what you already know and what you want to learn; it finds the gaps, plans the steps to close them with how long each takes, and fits each day's work into the minutes you have, reviews included.

**Built in Go** (1.26), with Cobra and Viper for the CLI and config, Bubble Tea v2, Bubbles and Lip Gloss v2 and huh for the terminal UI, and the Anthropic Go SDK for the model. It works without a model too: every model call has an offline fallback.

## What it does

| Capability | Command | What you get |
|---|---|---|
| Skill profile | `griot profile`, `griot goal set` | A short interview, optionally reading your resume first, that saves your background, years of experience, skills rated 1 to 5, and your goal |
| Gap analysis | `griot gap`, `griot gap edit` | The skills you are missing for the goal, starting from the skill graph in `skills.json`, each with a priority, weight and confidence; you can add, remove and leave out gaps |
| Learning path | `griot path` | Steps that close the gaps, with why each comes where it does, techniques, pitfalls, minutes per step, total time and a finish date |
| Progress check | `griot progress`, `griot done`, `griot undone` | What is done, what is next, time left, and finish dates at your planned pace and at the pace you have kept; steps a rebuilt path drops are listed as lost |
| Daily session | `griot today`, `griot reviewed` | Today's plan within your minutes: spaced reviews of finished steps first, then the next step |

## Quick start

You need Go 1.26 or later. An Anthropic API key is optional.

```sh
git clone https://github.com/zewolfe/griot && cd griot
go build -o griot .              # or: go run . <command>

export ANTHROPIC_API_KEY=...     # optional; without it griot runs offline
```

A first session, end to end:

```sh
./griot profile --resume resume.md    # interview; the resume is optional
./griot goal set stack Golang         # any skill name in skills.json
./griot gap                           # find and edit your gaps
./griot path --minutes 20             # build the path and see when you will finish
./griot today --minutes 20            # what to do today
./griot done 1                        # mark step 1 done
./griot progress                      # where you stand, at both paces
./griot today --minutes 20 --now +2d  # two days later: reviews come back, still 20 minutes
```

On a terminal, `profile`, `gap`, `path` and `progress` open interactive screens. In scripts, or when output is piped, the same commands print plain text, and `path`, `progress`, `done` and `undone` can print JSON.

## How it works

```
profile ──> goal ──> gap analysis ──> learning path ──> today's session
 interview   skill     graph skills,    steps, minutes,    reviews + next step
 (+resume)   graph     ranked by the    techniques,        in your daily budget
                       model, edited    pitfalls
                       by you              │
                                           └──> progress: done, next, pace
```

- **The skill graph is the starting point.** `skills.json` is a taxonomy of 100 skills with parents. Your goal is one of them, and gap analysis begins from the goal and its ancestors. The model may add other skills from the graph, but only by their ID, so every gap stays inside the graph. The file is validated when it loads (duplicate IDs or names, unknown parents and cycles are rejected) and is never edited.
- **The model does the judgement; Go decides.** Each model call returns a tool call with a fixed shape: the next interview question or the finished profile, the ranked gaps, or the path's steps. griot validates every field before using it: ranges, unique ranks, skill IDs that exist, step slugs, prerequisites that come earlier, text lengths and control characters. Thresholds are Go's, not the model's: griot asks you about gaps whose confidence is below 0.6, and the model's confidence never removes a gap by itself.
- **Your text stays data.** Your answers and resume reach the model inside a delimited, JSON-escaped data block, never as instructions, and answers and resumes are size-capped.
- **Saved, then read.** The profile, goal, gaps, path and progress live in one JSON state file. The path is built once and saved with the model, prompt version and date; later commands read the saved path and never a live model reply. Progress is stored by step slug, so it survives a rebuilt path for every step the new path keeps.
- **Time is passed in.** Planning and scheduling are pure functions that receive the current time, so tests use a fixed clock and `--now` can replay missed days.

## Using griot

### Skill profile

```sh
griot profile                      # interview, then save the profile
griot profile --resume resume.md   # the model reads your resume first and skips what it answers
griot goal set stack Golang        # your goal: any skill in skills.json, ignoring case
```

The model asks one question at a time, up to ten, and ends the interview with your background (the field, stack or craft you know best), years of experience and skills rated 1 (heard of it) to 5 (could teach it). The profile is saved only when the interview finishes. The resume must be plain text or Markdown, at most 64 KB.

On a terminal the interview opens with a welcome, each question is a form (enter submits, ctrl+c cancels without saving), and without `--resume` griot offers a file picker for your resume. A spinner shows while the model works. A new profile or goal clears the saved gap analysis and path.

### Gap analysis

```sh
griot gap        # analyse, then edit the result
griot gap edit   # edit the saved gaps later, without calling the model
```

Each gap has a **priority** (1 is first; prerequisites come before what builds on them), a **weight** from 1 to 5 (how much the goal depends on it) and the model's **confidence** from 0 to 1 that it is a real gap for you. Confidence is the model's own estimate and is not calibrated. When it is below 0.6, griot asks you about that gap once and analyses again with your answer.

On a terminal the result opens in a list. The selected gap's full reason shows underneath.

| Key | Does |
|---|---|
| space | Put the gap in or out of your learning path (`[x]` = in) |
| x | Remove the gap |
| a | Add any skill from `skills.json`; type `/` to search, enter to add |
| enter | Save |
| esc | Leave without saving |

Gaps you add are marked "added by you". Saving a change clears the saved path, so `griot path` rebuilds it from the gaps in your path only. Running `griot gap` again replaces your edits with a new analysis.

### Learning path

```sh
griot path                # build the path from your saved gaps, or show the saved one
griot path --minutes 30   # finish date at a different daily budget
```

The model splits each gap into steps sized for a few short sessions. Each step has why it comes at that point, 1 to 3 techniques, 1 to 3 pitfalls, its estimated minutes and the earlier steps it builds on. The finish date counts half of each day's budget for new steps and keeps the rest for reviews, so it is an upper bound.

On a terminal the path opens in a view: one row per step with its time as a bar, `^` beside the steps the selected step builds on and `v` beside the steps that build on it, its details below, and the time left with both finish dates at the bottom. Space marks a step done or open, enter saves, esc leaves without saving.

### Progress check

```sh
griot progress            # done and open steps, the next step, time left, both paces
griot done 1 2            # mark steps done, by number or slug
griot undone 2            # open a step again
```

Your pace is the step minutes you marked done per calendar day, from the day the path was built to your last update. griot shows when you will finish at that pace next to the planned one, and how long ago your last update was. The next step is the first open step whose earlier steps are done.

On a terminal, `griot progress` opens a screen with a **You** bar (minutes done) next to a **Plan** bar (where the planned pace would be by today), how far ahead or behind you are, both paces side by side, and the next step with a technique to try. Space marks the next step done, `u` undoes, enter saves, esc leaves without saving.

When `griot gap` rebuilds the path, finished steps the new path no longer has are listed as lost. They count as done again if a later path brings them back, and `griot undone <slug>` clears one.

### Today's session

```sh
griot today --minutes 20             # due reviews first, then the next step
griot today --minutes 20 --now +2d   # the session two days from now
griot reviewed 1 2                   # record that you recalled steps 1 and 2
```

A finished step comes back for a 3-minute recall review 1, 3, 7 and 14 days after it was done, each wait counted from the last review; after four reviews it is retained. Due reviews take at most half the session, most overdue first, and the rest goes to the next step, so a session never exceeds `--minutes`. Reviews that do not fit move to the next session: a missed day spreads reviews out instead of doubling the next session. Under 6 minutes there is no room for a review. `--now` takes `+Nd` or a date such as `2026-12-10`.

## Working without the model

griot works with no API key. A model call that times out, fails or returns something that fails validation switches the rest of the command to the offline coach, and griot says why, for example "The model is unavailable: the request timed out."

| Feature | Offline behaviour |
|---|---|
| Profile | Three fixed questions: background, years, skills with levels; the resume is not used |
| Gap analysis | Your goal and its ancestors in the skill graph, minus skills you rated 3 or higher, marked `offline` |
| Learning path | One step per gap with generic techniques and a rough time estimate |
| Progress, today, reviews | No model needed |

## JSON output

`griot path`, `progress`, `done` and `undone` take `--json` and print one document with the same shape, for other UIs. Notices go to stderr, so stdout is always valid JSON. Errors exit non-zero with the message on stderr.

| Field | Meaning |
|---|---|
| `goal`, `offline`, `model`, `prompt_version`, `built_at` | What the path is for and how it was built |
| `daily_minutes` | The `--minutes` budget used for the estimates |
| `steps[]` | `number`, `slug`, `title`, `skill`, `skill_id`, `minutes`, `why`, `techniques[]`, `pitfalls[]`, `requires[]` (slugs), `done`, `done_at`, `next` |
| `lost[]` | `slug`, `title`, `done_at` of finished steps the path no longer has; `[]` when none |
| `done_minutes`, `left_minutes`, `complete` | Totals |
| `expected_minutes` | Where the planned pace would be by today, counting the day the path was built as day one |
| `planned` | `minutes_per_day`, `days`, `finish` (YYYY-MM-DD); `null` when complete |
| `actual` | The same plus `last_update` and `days_since_update`; `null` until your pace is measured |

## Configuration

Settings merge in rising priority: defaults, an optional YAML file, then `GRIOT_*` environment variables. `griot config` shows the result.

| Key | Env var | Default |
|---|---|---|
| `model` | `GRIOT_MODEL` | `claude-sonnet-5-5` |
| `timeout` | `GRIOT_TIMEOUT` | `30s`, per model call; after it the offline coach takes over |
| `state_file` | `GRIOT_STATE_FILE` | `<user config dir>/griot/state.json` |

The config file defaults to `<user config dir>/griot/config.yaml`; `--config` picks another. Unknown keys are rejected. The API key is read only from `ANTHROPIC_API_KEY`: never from the file, never printed and never stored.

## Data and privacy

- Everything griot knows about you is in the state file: your profile, goal, gaps, path and progress. Delete it to start over.
- With an API key, your interview answers, resume, profile and gaps are sent to Anthropic to generate questions, gaps and paths. Without a key, nothing leaves your machine.
- The resume is read only from the path you give, and only as plain text up to 64 KB.

## Project layout

```
main.go             builds the skill graph in and runs the CLI
cmd/                commands: parse input, call the core, print or open a screen
internal/
  skillgraph        loads and validates skills.json
  profile           profile, goal and the interview loop
  gap               gap analysis rules, edits and the confidence threshold
  plan              path validation, progress, pace and finish dates
  schedule          review spacing and the daily session
  coach             the Anthropic coach, the offline coach and the fallback between them
  store             the JSON state file, written atomically
  config            settings from file and environment
  tui               terminal screens; imports nothing from griot
```

The core packages (`skillgraph`, `profile`, `gap`, `plan`, `schedule`) do no I/O and read no clock. Adapters (`coach`, `store`, `config`) do all I/O, and `cmd` is the only place they are wired together.

## Development

```sh
gofmt -l .            # prints nothing
go vet ./...
go test -race ./...   # no API key needed: model replies are recorded fixtures
go build ./...
staticcheck ./...     # if installed
```

Model replies used by the tests are in `internal/coach/testdata`. The tests drive the terminal screens key by key and run the commands end to end against temporary state files.

## Known limitations

- Goals are a single skill from the graph; role and project goals are not built.
- Running `griot gap` again replaces your edits to the gaps.
- Offline, skill names must match the graph exactly: "Go" does not count as "Golang".
- Long step details can be cut off in the terminal screens on narrow windows.
- Model confidence is the model's own estimate and is not calibrated.
- On terminals that support the kitty keyboard protocol, ctrl+c may not cancel while a spinner shows.

Planned next: `griot argue`, where the model defends or concedes a change to the order of the steps, and a quick recall check before a skill you claim is skipped. See `BACKLOG.md`.

## Project files

- `.worklog/README.md`: the decision log, with the commits that carry out each decision
- `AGENTS.md`: the rules the coding agent works by
- `architecture.md`: the design and the plan
- `BACKLOG.md`: known work, with priorities
- `skills.json`: the skill graph; `STACK_TIERS.md`: the hackathon's stack tiers
