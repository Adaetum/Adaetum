//! The program sleeps until something happens. This is everything that can wake it.
use crate::input::Input;
use std::{
    os::fd::AsRawFd,
    sync::{Arc, OnceLock},
    task::{Wake, Waker},
    time::Duration,
};

/// Both ends of a pipe. A byte in it wakes the program: 0 to look again, otherwise the number
/// of a signal, because a signal handler may do little more than write a byte.
static PIPE: OnceLock<[i32; 2]> = OnceLock::new();

fn pipe() -> [i32; 2] {
    *PIPE.get_or_init(|| {
        let mut ends = [0; 2];
        // SAFETY: pipe2 writes two descriptors into the array.
        let made = unsafe { libc::pipe2(ends.as_mut_ptr(), libc::O_NONBLOCK | libc::O_CLOEXEC) };
        assert_eq!(made, 0, "no pipe");
        ends
    })
}

fn write(byte: u8) {
    // SAFETY: one byte from a local. A full pipe refuses it, and then a wake is already waiting.
    unsafe { libc::write(pipe()[1], (&raw const byte).cast(), 1) };
}

/// Wakes the program from any thread.
pub fn poke() {
    write(0);
}

pub fn waker() -> &'static Waker {
    struct Poke;
    impl Wake for Poke {
        fn wake(self: Arc<Self>) {
            poke();
        }
    }
    static WAKER: OnceLock<Waker> = OnceLock::new();
    WAKER.get_or_init(|| Arc::new(Poke).into())
}

extern "C" fn on_signal(number: i32) {
    write(number as u8);
}

pub fn on_signals() {
    pipe(); // made here, because a handler may not
    let handler = on_signal as extern "C" fn(i32) as libc::sighandler_t;
    for signal in [libc::SIGTERM, libc::SIGINT, libc::SIGUSR1, libc::SIGUSR2] {
        // SAFETY: the handler only writes to a pipe, which is allowed in one.
        unsafe { libc::signal(signal, handler) };
    }
}

/// The signals that arrived since the last call.
pub fn signals() -> Vec<i32> {
    let mut bytes = [0u8; 256];
    // SAFETY: reads at most the buffer's length; an empty pipe returns -1.
    let read = unsafe { libc::read(pipe()[0], bytes.as_mut_ptr().cast(), bytes.len()) };
    bytes[..read.max(0) as usize].iter().filter(|b| **b != 0).map(|b| *b as i32).collect()
}

pub struct Events {
    pub nothing: bool,
    pub hotplug: bool,
    pub input: bool,
}

pub fn wait(at_most: Duration, hotplug: &udev::MonitorSocket, input: Option<&Input>) -> Events {
    // poll ignores a descriptor of -1.
    let mut watched = [pipe()[0], hotplug.as_raw_fd(), input.map_or(-1, |i| i.as_raw_fd())].map(|fd| libc::pollfd {
        fd,
        events: libc::POLLIN,
        revents: 0,
    });
    let milliseconds = at_most.as_micros().div_ceil(1000) as i32;
    // SAFETY: the array outlives the call and its length is given.
    let ready = unsafe { libc::poll(watched.as_mut_ptr(), watched.len() as libc::nfds_t, milliseconds) };
    Events { nothing: ready == 0, hotplug: watched[1].revents != 0, input: watched[2].revents != 0 }
}
