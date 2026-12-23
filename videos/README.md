# Videos

The explainer film for Adaetum, and the player that shows it. Every scene is a small Three.js
program that is a pure function of time, so any frame can be rendered on its own. The same scenes
feed the narration (Kokoro), the player, and the per-shot proxy packages (`export_h3.py`).

## Run the player

```bash
python3 fetch_assets.py   # once: downloads the Polyfork models the scenes use into assets/
python3 serve.py          # http://127.0.0.1:8001/player.html (narration included)
```

`serve.py` binds all interfaces so the player can be opened from another machine on the LAN.
Subtitles are drawn by the player only, never inside the scenes.

## What is here

| Path | What it is |
| --- | --- |
| `player.html` | the player: scrubber, chapter and episode bars, subtitles, narration audio |
| `case/` | the scenes. `main.js` assembles them; `lib.js` is the shared set (hall, altars, people); `shots/` holds the shots |
| `case/shots/what_when.js` | chapter C, "what happens when": one default scene driven by a table of scenarios |
| `cult/` | the flat, cartoon version of the explainer, and the kit for more videos in that style (see below) |
| `narration.json` | one narration line per shot |
| `objectives.json` | per shot: title, objective, what is on screen, and optionally `seconds` (up to 6; default 5.17) |
| `build_audio.py` | narration to `audio/narration.mp3` (Kokoro or Piper) |
| `export_h3.py` | builds a package per shot (`proxy.mp4`, `reference.png`, `prompt.txt`) for a video model. It only builds them; nothing here sends them anywhere |
| `storyboard*.md`, `REFACTOR_PLAN.md` | the script and the design notes |
| `vendor/` | Three.js r160 and its glTF loader (MIT) |

## Visual language

A server or machine is always a stone altar carrying an open book, with a service relic floating above it.
The five services are the relics. Where there is a person, there is one: you.

## The cult style

`cult/` draws the same narration as a flat motion infographic: ordinary people who worship their servers.
It has captions, music and effects, runs about six and a half minutes, and needs no models or assets.

```bash
node cult/sound.mjs     # out/explainer.wav
node cult/render.mjs    # out/explainer.mp4 (needs ffmpeg, Google Chrome and playwright-core)
```

Set `PLAYWRIGHT` to the package's `index.mjs` if playwright-core is not installed here. To scrub through the film,
open `http://127.0.0.1:8001/cult/index.html` from `serve.py` after building the sound.

| File | What it holds |
| --- | --- |
| `kit.js`, `people.js`, `tools.js` | shared props and sets, the cast (Maya, Sam, June, and Gary next door), and the tools as small gods |
| `scenes/part1.js` to `part3.js` | the scenes, each a function of its own time and of when each phrase is spoken |
| `films.js` | what plays, in order. A new video is a new list here, played with `--film name` |
| `film.js` | timing, captions and chapter curtains |
| `cues.js`, `sound.mjs` | sound effects by scene, and the synthesiser that makes them and the music |
| `cut.json`, `cut.mjs` | where each line and phrase sits in `audio/narration.mp3`. Run `node cult/cut.mjs` after rebuilding the narration |

### Films with their own cast

The main README shows two of these films, `ad_rent` and `once`. Small copies are kept in `images/demo/`, the only finished
videos in git, so replace them there when either film changes.
GitHub does not play video files kept in a repository, so the README links to them through jsDelivr, which serves them from
`main`. It can keep an old copy for some hours after a change.

These are stories. Each character has a voice, thoughts are captioned as clouds, and nothing is sped up.

| Film | Title | Length | Story |
|---|---|---|---|
| `holiday` | It Was Fine When We Left | 2:06 | Gary's servers fail while the family is away |
| `pete` | The One Who Knew | 1:16 | The person who built the bakery's system leaves |
| `once` | Just This Once | 1:14 | A quick fix by hand that nobody wrote down |
| `storage` | Storage Full | 1:00 | A photo subscription that keeps going up |
| `choices` | Why These Gods? | 8:28 | What each tool does, why it matters, and why it was picked over its rivals |
| `summon` | The Summoning | 9:33 | The install, cut open: what happens at each stage, and why |
| `lag` | Just Give It More | 3:31 | Why Gary's virtual machines lag, who keeps count of memory, and what Adaetum costs to run |

Short films, one per kind of person in `adaetum/agent/docs/persona-review.md`, about half a minute each. They share one
recording, `voices/people.json`: `for_sam`, `for_priya`, `for_dev`, `for_marcus`, `for_dana`, `for_jordan`, `for_alex`,
`for_carol`, `for_chad`, `for_maria`, `for_riley`.

`for_riley` says walls between apps, and limits on who signs in to which, can be set but are off by default (line 68), and
that whoever runs the cluster sees everything (line 69). Check both if default network policies or team roles are added.

Ads, 14 to 19 seconds each, sharing `voices/ads.json`: `ad_rent`, `ad_dinner`, `ad_system`, `ad_candles`, `ad_cost`.

`choices` states facts that will change. Before publishing it again, check lines 6 (Rocky's support date), 24 (GitLab's
memory), 41 (Kubewarden's one rule), 52 to 56 (the ingress controller), 59 (certificate lifetimes) and 64 (no log collection).

`summon` follows the install scripts, so check it when they change: lines 8 (eight setup steps), 25 to 27 (the recovery
password's rules), 40 and 41 (which disk is wiped), 44 (about half an hour), 47 to 53 (start or join), 54 to 68 (the order
of the phases), 73 to 78 (what a failed step does) and 82 to 86 (the recovery kit, then the burn).
Lines 13 to 20 say what GitHub, Cloudflare and Tailscale are used for and what is free; their plans and terms change, so check
their pricing pages too.

`lag` should be checked when these change: lines 19 to 21 (what is measured, and when a smaller size is suggested), 24 (which
parts add copies by themselves, and the 15 minutes) and 27 to 31 (the memory the first machine needs, and what is shared).
Its three-machines picture is reused by `summon` (line 95), `choices` (line 77) and `for_riley` (lines 65 and 66).

Props that more than one story uses are in `props.js`.

```bash
KOKORO_DIR=/path/to/kokoro-models python3 cult/record.py holiday    # only when the words change
node cult/sound.mjs --film holiday
node cult/render.mjs --film holiday                                 # preview: cult/index.html?film=holiday
```

To make another, write `voices/<name>.json` (who says what, and which Kokoro voice they have), record it, draw the scenes in
`scenes/<name>.js`, then list them in `films.js` with `cast: '<name>'` and add its effects to `cues.js` under the same name.
A line's place in the script is the number `films.js` and `cues.js` use for it.

## Rebuilding the narration

`audio/narration.mp3` is committed so the player has sound out of the box. Only that file is kept; the per-line clips are not.

```bash
pip install kokoro-onnx soundfile
KOKORO_DIR=/path/to/kokoro-models python3 build_audio.py
```

`KOKORO_DIR` holds `kokoro-v1.0.onnx` and `voices-v1.0.bin`. The script warns when a line is too long for its shot,
and fixes the pronunciation of "Adaetum" (a-DAY-tum), "Gitea" and "Cloudflared" before speaking.

## Credits

The props in the 3D version are low-poly models from [Polyfork](https://polyfork.dev), used under its free licence. They are
downloaded on demand and not stored in this repository.
