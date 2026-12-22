# The machine's own screen

Draws the agent's page on a monitor attached to a server: first boot while it runs, then the
state of the cluster. It works with a touchscreen, a mouse or a keyboard, and changes nothing.

This is not the full web interface. That stays in `adaetum/agent/web` and is opened from
another computer.

## How it works

1. The agent writes a finished page of HTML and CSS (`adaetum/agent/internal/screen`) and serves
   it on this machine only. There is no JavaScript.
2. This program keeps one connection open, on which the agent sends the page every second, and
   lays it out with [Blitz](https://github.com/DioxusLabs/blitz), an HTML and CSS engine without
   a browser. When only the clock moved, only the clock is replaced.
3. The processor draws the picture and the kernel shows it. There is no desktop, display server
   or graphics driver.

The page's content, wording and design are all in the agent, so updating the agent updates the
screen. The one exception is the game below.

| File | What it does |
|---|---|
| `src/main.rs` | The loop: when to draw, and when to sleep |
| `src/page.rs`, `src/fetch.rs` | Follow the page, keep the scroll position and focus |
| `src/card.rs`, `src/display.rs` | Choose the graphics card, show the picture |
| `src/game.rs`, `art/` | The game to play during the install, and its pictures |
| `src/console.rs`, `src/input.rs` | Share the console with the login prompt, read input |

The installer sets it up as `adaetum-screen.service`
(`ks-src/fragments/installers/kickstart/rocky10/72-screen.ksfrag`), as a user that owns nothing.

## The game

While a server installs, its screen has a small game: raise a temple by tapping (or pressing
Space) when the swinging floor is over the last one. Each floor is a part of the platform. Three
clean floors in a row make the temple wider.

- It is only play. A tap on it never reaches the agent or the install.
- It is there only while the install runs and the screen has room. If the install stops, it makes
  way for the reason, and the temple is still there when the install goes on.
- It draws 30 pictures a second while someone plays, and stands still 12 seconds after the last
  tap.

The agent decides where it goes, with an empty `<div id="game">`. This program keeps the rules,
because they need an answer to a tap right away and the page has no script. It draws the pictures
itself, over the page: laying out the page for every move would cost more.

To change the pictures, edit `art/temple.html`, open it in a browser and save its link as
`art/temple.webp`.

## Using it

- **Get to the login prompt:** Ctrl+Alt+F1. Ctrl+Alt+F7 comes back.
- **No monitor:** nothing to do. It waits, and draws when one is plugged in.
- **Turn it off:** `systemctl disable --now adaetum-screen`. The login prompt returns.

### Graphics cards

A GPU may belong to an AI or Kubernetes workload, so this program never opens one by itself. It
uses:

- display-only hardware: server management chips, virtual displays, the firmware's framebuffer
- the graphics inside an Intel processor, but only to show the picture

Any other card, including one from AMD or NVIDIA, has to be named. Put this in
`/etc/adaetum/screen.env` and restart the service:

```bash
ADAETUM_SCREEN_DEVICE=0000:03:00.0
```

It then uses that card and no other. Even there the processor does the drawing; the card holds
the finished picture, which is a few megabytes. There is no mode that draws with a GPU.

## Working on it

```bash
docker build --target test adaetum/screen
```

```bash
tasks/scripts/build-screen.sh arm64 dist/adaetum-screen
```

To change the page itself, see "a monitor attached to the server" in
[the agent's README](../agent/README.md); a browser shows it well enough to work on.

Blitz is a beta. These gaps matter when changing the page:

- `:focus-visible` does not work. The program sets `data-keys` on `#root` instead.
- Colors in SVG attributes cannot be CSS variables; use `currentColor`.
- Text in a font that is not loaded is invisible. The page brings its own (Inter).
- Text that is cut off gets no "…".
- An element with opacity is cut off at its own border, so what sticks out disappears.
- Only whole elements can be animated, not a part of an SVG.
- What is on a page marked `data-moving` is drawn 30 times a second for 0.7 seconds. All other
  animation gets 4 pictures a second.

Before moving to a newer Blitz, look at every view of the page on a real display again.

## Why not a browser

The first version was Firefox on Cage. Measured on Rocky Linux 10 in an ARM64 virtual machine
(4 processors, 1920x1080, December 2026):

| | Memory | Monitoring view | Install view | On disk |
|---|---|---|---|---|
| Cage and Firefox | 823–828 MB | 1.9% of a core | 33% of a core | 336 MB |
| This program | 25 MB | up to 0.2% of a core | 3–4% of a core | 16 MB |

This was before the page showed seconds. It now draws once a second in the monitoring view too, so
that figure is higher; it has not been measured again. The game adds about 30 MB while its pictures
are on the screen, and took about 20% of a core of an Apple laptop while someone played.

Also tried: Blitz with its experimental JavaScript engine (73 MB, and not published as a
package), WPE WebKit (about 385 MB, and not packaged for Rocky), and Slint (10 MB, but the page
would have to be redrawn without HTML).
