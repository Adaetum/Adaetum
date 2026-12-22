//! Touchscreen, mouse and keyboard, as events of the page.
use crate::{console::Console, page::Page};
use ::input::{
    Libinput, LibinputInterface,
    event::{
        Event,
        keyboard::{KeyState as KeyPosition, KeyboardEvent, KeyboardEventTrait},
        pointer::{Axis, ButtonState, PointerEvent, PointerScrollEvent},
        touch::{TouchEvent, TouchEventPosition, TouchEventSlot},
    },
};
use blitz_shell::ViewInputState;
use blitz_traits::events::{
    BlitzKeyEvent, BlitzPointerId, BlitzWheelDelta, BlitzWheelEvent, BlitzWheelSource, KeyState, MouseEventButton,
    PointerCoords, UiEventData,
};
use keyboard_types::{Code, Key, Location, Modifiers, NamedKey};
use std::{
    collections::HashMap,
    fs::File,
    os::{
        fd::{AsRawFd, OwnedFd, RawFd},
        unix::fs::OpenOptionsExt,
    },
    path::Path,
    time::{Duration, Instant},
};

/// The cursor hides when the mouse rests: this is mostly a wall display or a touchscreen.
pub const CURSOR_STAYS: Duration = Duration::from_secs(5);

/// Opens the device files itself; the service's user is in their group. libinput asks to write
/// as well, for keyboard lights, but writing to a device can also type on it. Reading is enough.
struct DeviceFiles;
impl LibinputInterface for DeviceFiles {
    fn open_restricted(&mut self, path: &Path, flags: i32) -> Result<OwnedFd, i32> {
        File::options().custom_flags(flags).read(true).open(path).map(OwnedFd::from).map_err(|e| {
            eprintln!("{}: {e}", path.display());
            -e.raw_os_error().unwrap_or(libc::EIO)
        })
    }

    fn close_restricted(&mut self, file: OwnedFd) {
        drop(file);
    }
}

pub struct Input {
    devices: Libinput,
    state: ViewInputState,
    width: u32,
    height: u32,
    mouse: (f64, f64),
    mouse_moved: Option<Instant>,
    /// Where each finger was last: lifting one does not say where.
    fingers: HashMap<u32, (f64, f64)>,
    ctrl: bool,
    alt: bool,
}

impl AsRawFd for Input {
    fn as_raw_fd(&self) -> RawFd {
        self.devices.as_raw_fd()
    }
}

impl Input {
    pub fn open() -> Input {
        let mut devices = Libinput::new_with_udev(DeviceFiles);
        if devices.udev_assign_seat("seat0").is_err() {
            eprintln!("no input devices can be read; the page is shown without them");
        }
        Input {
            devices,
            state: ViewInputState::default(),
            width: 1,
            height: 1,
            mouse: (0., 0.),
            mouse_moved: None,
            fingers: HashMap::new(),
            ctrl: false,
            alt: false,
        }
    }

    pub fn set_area(&mut self, width: u32, height: u32) {
        (self.width, self.height) = (width, height);
        self.mouse = (width as f64 / 2., height as f64 / 2.);
    }

    /// While another console is in front, what is typed there is not for the page.
    pub fn pause(&mut self) {
        self.devices.suspend();
        (self.ctrl, self.alt) = (false, false);
        self.state.set_modifiers(Modifiers::empty());
    }

    pub fn resume(&mut self) {
        if self.devices.resume().is_err() {
            eprintln!("the input devices could not be read again");
        }
    }

    /// Where to draw the cursor. Says `changed` once when it is time to hide it.
    pub fn cursor(&mut self, changed: &mut bool) -> Option<(f64, f64)> {
        if self.mouse_moved?.elapsed() >= CURSOR_STAYS {
            self.mouse_moved = None;
            *changed = true;
            return None;
        }
        Some(self.mouse)
    }

    pub fn read(&mut self, page: &mut Page, console: &Console) {
        if let Err(e) = self.devices.dispatch() {
            eprintln!("input: {e}");
        }
        while let Some(event) = self.devices.next() {
            match event {
                Event::Pointer(event) => self.pointer(event, page),
                Event::Touch(event) => self.touch(event, page),
                Event::Keyboard(KeyboardEvent::Key(event)) => {
                    self.key(event.key(), event.key_state() == KeyPosition::Pressed, page, console);
                }
                _ => {}
            }
        }
    }

    fn pointer(&mut self, event: PointerEvent, page: &mut Page) {
        match event {
            PointerEvent::Motion(motion) => {
                self.move_mouse(self.mouse.0 + motion.dx(), self.mouse.1 + motion.dy(), page);
            }
            // Virtual machines and management consoles say where the mouse is, not how it moved.
            PointerEvent::MotionAbsolute(motion) => {
                self.move_mouse(
                    motion.absolute_x_transformed(self.width),
                    motion.absolute_y_transformed(self.height),
                    page,
                );
            }
            PointerEvent::Button(event) => {
                let button = match event.button() {
                    0x110 => MouseEventButton::Main,
                    0x111 => MouseEventButton::Secondary,
                    _ => return,
                };
                let state = pressed(event.button_state() == ButtonState::Pressed);
                let place = (self.mouse, place(self.mouse));
                self.state.pointer_button(BlitzPointerId::MOUSE, true, place, button, state, |e| page.event(e));
            }
            PointerEvent::ScrollWheel(wheel) if wheel.has_axis(Axis::Vertical) => {
                let notches = wheel.scroll_value_v120(Axis::Vertical) / 120.;
                page.event(UiEventData::Wheel(BlitzWheelEvent {
                    delta: BlitzWheelDelta::Lines(0., -notches * 3.),
                    phase: Default::default(),
                    source: BlitzWheelSource::Wheel,
                    coords: place(self.mouse),
                    buttons: self.state.buttons(),
                    mods: self.state.modifiers(),
                    element: Default::default(),
                }));
            }
            _ => return,
        }
        self.mouse_moved = Some(Instant::now());
    }

    fn move_mouse(&mut self, x: f64, y: f64, page: &mut Page) {
        self.mouse = (x.clamp(0., self.width as f64 - 1.), y.clamp(0., self.height as f64 - 1.));
        let event =
            self.state.pointer_move(BlitzPointerId::MOUSE, true, self.mouse, place(self.mouse), Default::default());
        page.event(event);
    }

    fn touch(&mut self, event: TouchEvent, page: &mut Page) {
        self.mouse_moved = None; // no arrow under a finger
        match event {
            TouchEvent::Down(down) => {
                let at = (down.x_transformed(self.width), down.y_transformed(self.height));
                let first = self.fingers.is_empty();
                self.fingers.insert(down.seat_slot(), at);
                let finger = BlitzPointerId::finger(down.seat_slot() as u64);
                let main = MouseEventButton::Main;
                self.state.pointer_button(finger, first, (at, place(at)), main, KeyState::Pressed, |e| page.event(e));
            }
            TouchEvent::Motion(motion) => {
                let at = (motion.x_transformed(self.width), motion.y_transformed(self.height));
                self.fingers.insert(motion.seat_slot(), at);
                let finger = BlitzPointerId::finger(motion.seat_slot() as u64);
                page.event(self.state.pointer_move(finger, true, at, place(at), Default::default()));
            }
            TouchEvent::Up(up) => {
                if let Some(at) = self.fingers.remove(&up.seat_slot()) {
                    let finger = BlitzPointerId::finger(up.seat_slot() as u64);
                    let main = MouseEventButton::Main;
                    self.state
                        .pointer_button(finger, true, (at, place(at)), main, KeyState::Released, |e| page.event(e));
                }
            }
            // The touchscreen decided it was not a touch, for example a palm.
            TouchEvent::Cancel(cancel) => {
                if let Some(at) = self.fingers.remove(&cancel.seat_slot()) {
                    let finger = BlitzPointerId::finger(cancel.seat_slot() as u64);
                    if let Some(event) = self.state.cancel_pointer_on_leave(finger, true, at, place(at)) {
                        page.event(event);
                    }
                }
            }
            _ => {}
        }
    }

    fn key(&mut self, number: u32, down: bool, page: &mut Page, console: &Console) {
        match number {
            29 | 97 => self.ctrl = down,
            56 | 100 => self.alt = down,
            // Shift+Tab goes back.
            42 | 54 => self.state.set_modifiers(if down { Modifiers::SHIFT } else { Modifiers::empty() }),
            // Ctrl+Alt+F1 to F10. The kernel would do this, but it no longer gets the keys.
            59..=68 if self.ctrl && self.alt => {
                if down {
                    console.switch_to(number as i32 - 58);
                }
            }
            _ => {
                let Some((key, code)) = key_of(number) else { return };
                let event = BlitzKeyEvent {
                    key,
                    code,
                    modifiers: self.state.modifiers(),
                    location: Location::Standard,
                    is_auto_repeating: false,
                    is_composing: false,
                    state: pressed(down),
                    text: None,
                };
                page.event(if down { UiEventData::KeyDown(event) } else { UiEventData::KeyUp(event) });
            }
        }
    }
}

fn pressed(yes: bool) -> KeyState {
    if yes { KeyState::Pressed } else { KeyState::Released }
}

fn place((x, y): (f64, f64)) -> PointerCoords {
    let (x, y) = (x as f32, y as f32);
    PointerCoords { page_x: x, page_y: y, screen_x: x, screen_y: y, client_x: x, client_y: y }
}

/// The keys that move around a page, by the kernel's number. They are in the same place on
/// every keyboard, and the page has nothing to type into, so no layout is needed.
fn key_of(number: u32) -> Option<(Key, Code)> {
    let named = |key, code| Some((Key::Named(key), code));
    match number {
        1 => named(NamedKey::Escape, Code::Escape),
        15 => named(NamedKey::Tab, Code::Tab),
        28 | 96 => named(NamedKey::Enter, Code::Enter),
        57 => Some((Key::Character(" ".into()), Code::Space)),
        102 => named(NamedKey::Home, Code::Home),
        103 => named(NamedKey::ArrowUp, Code::ArrowUp),
        104 => named(NamedKey::PageUp, Code::PageUp),
        105 => named(NamedKey::ArrowLeft, Code::ArrowLeft),
        106 => named(NamedKey::ArrowRight, Code::ArrowRight),
        107 => named(NamedKey::End, Code::End),
        108 => named(NamedKey::ArrowDown, Code::ArrowDown),
        109 => named(NamedKey::PageDown, Code::PageDown),
        _ => None,
    }
}
