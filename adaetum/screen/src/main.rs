//! Draws the agent's page on this machine's own screen (adaetum/agent/internal/screen), with no
//! browser, desktop or graphics driver: the processor makes the picture and the kernel shows it.
//!
//! The agent sends finished HTML. This program fetches it, lays it out, passes on taps, clicks
//! and keys, and draws again when something changed. It decides nothing about the content. Its
//! one own thing is the game to play during the install (game.rs).
//!
//!     adaetum-screen http://127.0.0.1:28480/
//!
//! ADAETUM_SCREEN_DEVICE names the one graphics card to use (`card0`, or a PCI address such as
//! `0000:03:00.0`). Without it only cards that cannot be a workload's GPU are used; see card.rs.
mod card;
mod console;
mod display;
mod fetch;
mod game;
mod input;
mod page;
mod wake;

use anyrender::{ImageRenderer, PaintScene};
use anyrender_vello_cpu::VelloCpuImageRenderer;
use console::Console;
use display::Display;
use input::Input;
use page::Page;
use std::{
    task::Context,
    time::{Duration, Instant},
};

/// The most often a changed page is drawn, for example while a finger scrolls it.
const FRAME: Duration = Duration::from_millis(33);
/// How often the spinner turns when nothing else happens: a first boot needs the processor more
/// than the spinner does. What travels across the page is drawn at FRAME for its short while,
/// and so is the game while someone plays.
const ANIMATION_FRAME: Duration = Duration::from_millis(250);
/// How often to look for a display when there is none and the kernel has not announced one.
const LOOK_AGAIN: Duration = Duration::from_secs(5);

fn main() {
    let address = std::env::args().nth(1).and_then(|a| url::Url::parse(&a).ok());
    let Some(address) = address.filter(fetch::is_this_machine) else {
        eprintln!("usage: adaetum-screen http://127.0.0.1:<port>/");
        std::process::exit(2);
    };
    let assigned = std::env::var("ADAETUM_SCREEN_DEVICE").ok().filter(|v| !v.is_empty());

    wake::on_signals();
    // The console keeps its login prompt until there is a page to show instead.
    let mut page = Page::open(address);
    let hotplug = udev::MonitorBuilder::new()
        .and_then(|m| m.match_subsystem("drm"))
        .and_then(|m| m.listen())
        .expect("the kernel's device announcements");
    let mut renderer = VelloCpuImageRenderer::new(1, 1);
    let mut picture = Vec::new();
    let mut display: Option<Display> = None;
    // Both are taken with the first display and then kept. Until then this program holds
    // nothing, so a machine whose only card it may not use still shows its login prompt.
    let mut taken: Option<(Console, Input)> = None;
    let mut in_front = true; // false while someone has switched to another console
    let mut look = true; // for a display
    let mut changed = true;
    let mut drawn: Option<Instant> = None;
    let mut told = false;

    loop {
        if look && in_front {
            look = false;
            if display.as_ref().is_some_and(|d| !d.connected()) {
                eprintln!("the display is gone");
                display = None;
            }
            if display.is_none() {
                display = find_display(assigned.as_deref());
                match &display {
                    Some(d) => {
                        let (console, input) = taken.get_or_insert_with(|| (Console::take(), Input::open()));
                        console.show();
                        input.set_area(d.width, d.height);
                        page.resize(d.width, d.height);
                        renderer.resize(d.width, d.height);
                        picture = vec![0; (d.width * d.height * 4) as usize];
                        (changed, told) = (true, false);
                    }
                    None => {
                        picture = Vec::new();
                        if !told {
                            eprintln!("no display to use; waiting for one");
                            told = true;
                        }
                    }
                }
            }
        }

        changed |= page.poll(Context::from_waker(wake::waker()));
        let cursor = taken.as_mut().and_then(|(_, input)| input.cursor(&mut changed));

        // How long nothing needs to happen, unless something wakes us.
        let mut quiet = if display.is_none() { LOOK_AGAIN } else { Duration::from_secs(60) };
        if let Some(d) = display.as_mut().filter(|_| in_front)
            && (changed || page.animating())
        {
            let due = drawn.map(|at| at + if changed || page.moving() { FRAME } else { ANIMATION_FRAME });
            let now = Instant::now();
            if let Some(early) = due.and_then(|due| due.checked_duration_since(now)).filter(|e| !e.is_zero()) {
                quiet = early;
            } else {
                (drawn, changed) = (Some(now), false);
                page.lay_out(wake::waker());
                renderer.reset();
                renderer.render(
                    |scene| {
                        page.paint(scene, d.width, d.height);
                        if let Some((x, y)) = cursor {
                            draw_cursor(scene, x, y);
                        }
                    },
                    &mut picture,
                );
                if let Err(e) = d.present(&picture) {
                    eprintln!("the display stopped accepting pictures: {e}");
                    display = None;
                }
                // Asked again: an animation in new content starts only once it is laid out.
                if page.animating() {
                    quiet = if page.moving() { FRAME } else { ANIMATION_FRAME };
                }
            }
        }
        if cursor.is_some() {
            quiet = quiet.min(input::CURSOR_STAYS);
        }

        let events = wake::wait(quiet, &hotplug, taken.as_ref().map(|(_, input)| input));
        if events.hotplug {
            hotplug.iter().for_each(drop);
        }
        look |= events.hotplug || (events.nothing && display.is_none());
        for signal in wake::signals() {
            match signal {
                // The two halves of switching consoles (console.rs).
                libc::SIGUSR1 => {
                    in_front = false;
                    if let Some(d) = &display {
                        d.release();
                    }
                    if let Some((console, input)) = &mut taken {
                        input.pause();
                        console.let_go();
                    }
                }
                libc::SIGUSR2 => {
                    in_front = true;
                    if let Some((console, input)) = &mut taken {
                        console.came_back();
                        input.resume();
                    }
                    if let Some(d) = &mut display {
                        d.take_back();
                    }
                    (look, changed) = (true, true);
                }
                _ => return, // asked to stop; dropping the console restores the login prompt
            }
        }
        if events.input
            && let Some((console, input)) = &mut taken
        {
            input.read(&mut page, console);
            changed = true;
        }
    }
}

fn find_display(assigned: Option<&str>) -> Option<Display> {
    for card in card::usable("/sys", assigned) {
        match Display::open(&card.node) {
            Ok(Some(d)) => {
                eprintln!("showing the page on {} ({}), {}x{}", card.node, card.driver, d.width, d.height);
                return Some(d);
            }
            Ok(None) => {} // nothing is plugged into it
            Err(e) => eprintln!("{} ({}): {e}", card.node, card.driver),
        }
    }
    None
}

/// An arrow with a dark edge, so it shows on any color. There is no cursor theme to load.
fn draw_cursor(scene: &mut impl PaintScene, x: f64, y: f64) {
    use peniko::{
        Color, Fill,
        kurbo::{Affine, BezPath, Stroke},
    };
    let mut arrow = BezPath::new();
    arrow.move_to((0., 0.));
    for point in [(0., 24.), (6., 18.5), (10., 27.), (14., 25.), (10., 17.), (18., 17.)] {
        arrow.line_to(point);
    }
    arrow.close_path();
    let at = Affine::translate((x, y));
    let smooth = anyrender::AntiAliasing::Enabled;
    scene.fill(Fill::NonZero, at, Color::WHITE, None, &arrow, smooth);
    scene.stroke(&Stroke::new(1.5), at, Color::BLACK, None, &arrow, smooth);
}
