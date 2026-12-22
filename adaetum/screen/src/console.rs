//! The text console the page is shown on (systemd gives it as standard input). While the page
//! is there, the console must not draw text over it or pass keys to a login prompt. Someone can
//! still switch to the prompt with Ctrl+Alt+F1, for which the kernel asks this program to let
//! go of the display and says when it may have it back.
use std::os::linux::fs::MetadataExt;

// From linux/kd.h and linux/vt.h.
const KDSETMODE: libc::c_ulong = 0x4B3A;
const KDGKBMODE: libc::c_ulong = 0x4B44;
const KDSKBMODE: libc::c_ulong = 0x4B45;
const VT_SETMODE: libc::c_ulong = 0x5602;
const VT_RELDISP: libc::c_ulong = 0x5605;
const VT_ACTIVATE: libc::c_ulong = 0x5606;
const VT_WAITACTIVE: libc::c_ulong = 0x5607;
const KD_TEXT: libc::c_ulong = 0;
const KD_GRAPHICS: libc::c_ulong = 1;
const K_UNICODE: libc::c_ulong = 3;
const K_OFF: libc::c_ulong = 4;
const VT_AUTO: i8 = 0;
const VT_PROCESS: i8 = 1;
const VT_ACKACQ: libc::c_ulong = 2;

#[repr(C)]
struct SwitchMode {
    mode: i8,
    wait: i8,
    release_signal: i16,
    acquire_signal: i16,
    unused: i16,
}

pub struct Console {
    /// Its number, or none when standard input is not a console (a test from a terminal).
    number: Option<i32>,
}

fn ask(request: libc::c_ulong, argument: libc::c_ulong) {
    // SAFETY: these requests take a plain number. One that fails leaves the console as it was.
    unsafe { libc::ioctl(0, request as _, argument) };
}

fn switching(mode: i8) {
    let (release_signal, acquire_signal) = (libc::SIGUSR1 as i16, libc::SIGUSR2 as i16);
    let mode = SwitchMode { mode, wait: 0, release_signal, acquire_signal, unused: 0 };
    // SAFETY: the kernel reads the structure during the call.
    unsafe { libc::ioctl(0, VT_SETMODE as _, &raw const mode) };
}

impl Console {
    pub fn take() -> Console {
        let mut keyboard = 0i32;
        // SAFETY: the kernel writes one number.
        let is_console = unsafe { libc::ioctl(0, KDGKBMODE as _, &raw mut keyboard) } == 0;
        let device = std::fs::metadata("/dev/stdin").map(|m| m.st_rdev()).unwrap_or_default();
        Console { number: is_console.then(|| libc::minor(device) as i32) }
    }

    /// Brings the page's console to the front.
    pub fn show(&self) {
        let Some(number) = self.number else { return };
        ask(VT_ACTIVATE, number as _);
        ask(VT_WAITACTIVE, number as _);
        ask(KDSETMODE, KD_GRAPHICS);
        ask(KDSKBMODE, K_OFF);
        switching(VT_PROCESS); // only now, or the switch above would be announced to us as well
    }

    pub fn let_go(&self) {
        ask(VT_RELDISP, 1);
    }

    pub fn came_back(&self) {
        ask(VT_RELDISP, VT_ACKACQ);
    }

    pub fn switch_to(&self, number: i32) {
        if self.number.is_some() {
            ask(VT_ACTIVATE, number as _);
        }
    }
}

impl Drop for Console {
    fn drop(&mut self) {
        if self.number.is_some() {
            switching(VT_AUTO);
            ask(KDSKBMODE, K_UNICODE);
            ask(KDSETMODE, KD_TEXT);
        }
    }
}
