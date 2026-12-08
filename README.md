# Go beyond your stack  

**Build learning paths in an unfamiliar stack**

This repo contains the info to get you started with this challenge and submit your solution.

Questions go to the [#hackathon-2026](https://proxify.slack.com/archives/C0CM2646JDD) channel in the network Slack.

## Your distance and stacks

Your distance (close, medium, or far) and available stacks are on your dashboard in the Proxify Hackathons app. Pick one stack for your solution and start building with it.

## In this repo

- **`README.md`**: the one you and your agents are reading now.
- **`skills.json`:** the skill graph, a simplified version of Proxify's skill taxonomy.
- **`.worklog/README.md`:** the work log template.
- **`STACK_TIERS.md`:** the stack tiers table, showing the stacks in each distance for every home stack.

Clone this repo, then copy these files into your own new repository and build there. You can't push to this one. Your first commit in your own repository comes after kick-off.

## What you need

You need git and a coding agent signed in with your own account.

**Never keep a secret.** No keys, tokens or `.env` values in your repo, your logs or the data your service stores.

## The five core capabilities of your solution

All five core capabilities must be shown working on screen in your demo.

| Capability | It must |
|---|---|
| Skill profile | Store skills, levels, experience and goal (a role, a project or a new stack) of users. |
| Gap analysis | List the skills missing for the goal, starting from the skill graph. Additional skills can be added or removed. |
| Learning path | Show the path to achieve the missing skills. |
| Progress check | Tell when a step is done, what comes next, and what happens if the path changes. |
| Agent feature | Show how the use of LLM/agent changes the experience. |

Judges score every entry the same way. Your video must show the five core capabilities working. Then we score how idiomatic your code is in the stack you built in, and how well your agent feature works, including when an LLM call fails.

## Extensions

Done with the five core capabilities? Go further with features of your own, and show each one in your video. Extensions don't add points, but if two shortlisted entries are tied, the one with more extensions wins.

## Interface and running it

- Any interface works: API, command line or UI.
- Your README explains how to run it locally.

## Submission checklist

| Item | What we need |
|---|---|
| Repository | A link to your code in your own public repository. |
| README | Names the stack you built in and explains how to run the service locally. |
| Stack | The stack you built in, entered in the submission form. |
| Demo video | Up to 3 minutes, screen recording only. All five core capabilities running on screen. Host it anywhere (YouTube, Vimeo, Loom) and send the link. |
| Decision log | Your main decisions and why you made them. Use the template, keep it under 200 lines, and be kind to the humans that will read it. |
| Agent files | Your agent configuration as it lives in your repo (for example AGENTS.md, hooks, plugins, a `.claude` folder), plus any session logs your tool keeps. There's no set format. Remove paths, emails and account IDs from your logs before you submit. |
| Git history | Keep it as it is: don't squash, rebase or force-push. |

If your tool keeps no session logs, you can still submit your solution. The downside is that your agentic engineering practice will not be reviewed.

## Where to submit

Submit using the challenge page in the Proxify Hackathons app, **before Wed 9 Dec, 09:00 CET**. Results come on Mon 14 Dec, 12:00 CET.

## Rules reminder

- Solo.
- No client code or client data in your repo, your video or your examples.
- Your first commit comes after kick-off. Public templates, generators, libraries, plugins, and skills are fine; your own earlier code isn't, unless it's a public plugin or skill you wrote that other people already use.
- Build in one of the stacks that was assigned based on your distance tier. Solutions built in a different stack are discarded.
- Deadline: Wed 9 Dec, 09:00 CET.

## Skill profile

```sh
griot profile                      # interview, then save the profile
griot profile --resume resume.md   # the model reads your resume first and skips what it answers
```

The model asks one question at a time and ends the interview with your background (the field, stack or craft you know best), years of experience and skills rated 1 (heard of it) to 5 (could teach it). The profile is saved to `state_file` only when the interview finishes, replacing any earlier one. The resume must be plain text or Markdown, at most 64 KB.

Without `ANTHROPIC_API_KEY`, or when a model call fails, times out or returns something invalid, griot says so and asks three fixed questions instead. The resume is not used offline.

On a terminal, `griot profile` opens with a welcome, shows each question as a form (enter submits, ctrl+c cancels without saving) and keeps the questions and answers on screen. Without `--resume` and with a model available, it first offers a file picker for a `.txt`, `.md` or `.markdown` resume; a file that is too large or not text is reported in the picker. While the model works, a spinner says what it is doing (on `profile`, `gap` and `path`, but not with `--json`); if the model fails meanwhile, the switch to offline is announced once the spinner clears. When input or output is not a terminal, such as in scripts, griot uses plain line prompts and no spinner.

## Goal and gap analysis

```sh
griot goal set stack Golang   # any skill name from skills.json, ignoring case
griot gap                     # find, rank and save the skills you are missing
```

Gap analysis starts from your goal and its ancestors in `skills.json`; the model adds other skills from the graph the goal needs and leaves out what your profile already covers. Each gap has:

| Field | Meaning |
|---|---|
| Priority | The order to address it in, 1 first; prerequisites come before what builds on them |
| Weight | 1 to 5: how much the goal depends on it (5 = unreachable without it) |
| Confidence | The model's own 0 to 1 estimate that it is a real gap. Not calibrated. |

When a gap's confidence is below 0.6, griot asks you about it once, then analyses again with your answers.

On a terminal, the result opens in a list, and `griot gap edit` reopens it later:

| Key | Does |
|---|---|
| space | Put the selected gap in or out of your learning path (`[x]` = in) |
| x | Remove the gap |
| a | Add any skill from `skills.json`; type `/` to search, enter to add |
| enter | Save |
| esc | Leave without saving |

The full reason, and any open question, for the selected gap shows under the list. Gaps you add are marked "added by you" with a middle weight. Saving a change clears the saved path, and `griot path` builds the new one from the gaps in your path only. Running `griot gap` again replaces your edits with a new analysis. Without the model, the gaps are your goal and its ancestors, minus skills you rated 3 or higher, shown as `offline`. A new profile or goal clears the saved analysis.

## Learning path

```sh
griot path                # build the path from your saved gaps, or show the saved one
griot path --minutes 30   # project the finish date at a different daily budget
```

The model splits each gap into steps sized for a few short sessions. Each step shows why it comes at that point, 1 to 3 techniques, 1 to 3 pitfalls, its estimated minutes and the earlier steps it builds on. The path ends with the total time and a finish date: half of each day's budget is kept for reviews, so the date is an upper bound.

On a terminal, `griot path` opens the path in a view: one row per step with its time as a bar, `^` beside the steps the selected step builds on and `v` beside the steps that build on it, the selected step's details below, and the time left with both finish dates at the bottom. Space marks a step done or open and updates the dates, enter saves, esc leaves without saving. In scripts, or with `--json`, it prints as before.

The path is saved on first build, with the model, prompt version and date, and later runs show the saved path without calling the model. Run `griot gap` again to rebuild it. Offline, each gap becomes one step with generic techniques and a rough time estimate.

## Progress check

```sh
griot progress            # each step done or open, the next step, time left and finish dates
griot done 1              # mark step 1 done; several numbers or slugs work too
griot done react.hooks
griot undone 2            # open a step again; mark it done later for a new date
```

`griot progress` shows two finish dates for the steps left: at your planned pace (half your daily `--minutes`, the rest kept for reviews) and at the pace you have actually kept. Your pace is the step minutes you marked done per day, from the day the path was built to your last update, and the output says how long ago that update was. The next step is the first open one whose earlier steps are done.

On a terminal, `griot progress` opens a progress screen: a **You** bar (step minutes done) next to a **Plan** bar (where the planned pace would be by today) with how far ahead or behind you are, both paces side by side, and the next step with a technique to try. Space marks the next step done, `u` undoes, enter saves and esc leaves without saving. `griot done` and `undone` stay one-shot commands.

Progress is saved by step slug, so it is kept when `griot gap` rebuilds the path. Finished steps the new path no longer has are listed as lost by `griot path` and `griot progress`; they count as done again if a later path brings them back, and `griot undone <slug>` clears one.

### JSON output

`griot path`, `progress`, `done` and `undone` take `--json` and print one document with the same shape, for UIs. Notices about the model go to stderr, so stdout is always valid JSON; errors exit non-zero with the message on stderr.

| Field | Meaning |
|---|---|
| `goal`, `offline`, `model`, `prompt_version`, `built_at` | What the path is for and how it was built |
| `daily_minutes` | The `--minutes` budget used for the estimates |
| `steps[]` | `number`, `slug`, `title`, `skill`, `skill_id`, `minutes`, `why`, `techniques[]`, `pitfalls[]`, `requires[]` (slugs), `done`, `done_at` (when done), `next` |
| `lost[]` | `slug`, `title`, `done_at` of finished steps the path no longer has; `[]` when none |
| `done_minutes`, `left_minutes`, `complete` | Totals |
| `expected_minutes` | Where the planned pace would be by today, counting the day the path was built as day one |
| `planned` | `minutes_per_day`, `days`, `finish` (YYYY-MM-DD); `null` when complete |
| `actual` | The same plus `last_update` and `days_since_update`; `null` until your pace is measured |

## Today's session

```sh
griot today --minutes 20             # due reviews first, then the next step
griot today --minutes 20 --now +2d   # what the session looks like two days from now
griot reviewed 1 2                   # record that you recalled steps 1 and 2
```

A finished step comes back for a 3-minute recall review 1, 3, 7 and 14 days after it was done, each wait counted from the last review; after four reviews it is retained. Due reviews take at most half the session, most overdue first, and the rest of the time goes to the next step, so a session never exceeds `--minutes`. Reviews that do not fit move to the next session: a missed day stretches the gaps between reviews instead of doubling the next session. Under 6 minutes there is no room for a review. `--now` takes `+Nd` or a date, on `today` and `reviewed`.

## Configuration

Settings merge in rising priority: defaults, an optional YAML file, then `GRIOT_*` env vars. `griot config` shows the result.

| Key | Env var | Default |
|---|---|---|
| `model` | `GRIOT_MODEL` | `claude-sonnet-5-5` |
| `timeout` | `GRIOT_TIMEOUT` | `30s` (per model call, then the static coach takes over) |
| `state_file` | `GRIOT_STATE_FILE` | `<user config dir>/griot/state.json` |

The file defaults to `<user config dir>/griot/config.yaml` (`--config` to override). Unknown keys are rejected. The API key is read only from `ANTHROPIC_API_KEY`, never from the file, and is never printed. Without it griot runs offline.
