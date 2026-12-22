//! One plain picture on one display. The kernel shows a piece of ordinary memory; no graphics
//! driver is loaded and no GPU does any work.
use drm::{
    Device as _,
    buffer::{Buffer, DrmFourcc},
    control::{ClipRect, Device as _, Mode, connector, crtc, dumbbuffer::DumbBuffer, framebuffer},
};
use std::{
    fs::File,
    io,
    os::fd::{AsFd, BorrowedFd},
};

struct CardFile(File);
impl AsFd for CardFile {
    fn as_fd(&self) -> BorrowedFd<'_> {
        self.0.as_fd()
    }
}
impl drm::Device for CardFile {}
impl drm::control::Device for CardFile {}

pub struct Display {
    pub width: u32,
    pub height: u32,
    card: CardFile,
    controller: crtc::Handle,
    connector: connector::Handle,
    mode: Mode,
    frame: framebuffer::Handle,
    memory: Option<DumbBuffer>, // an Option only so that drop can take it
    /// A hash of each row on the display, to copy only the ones that change.
    rows: Vec<u64>,
}

/// The display's own mode, unless it has far more pixels than 1080p. Then the largest that has
/// not, which the display enlarges: four times the pixels would cost the processor four times
/// the work, for the same page.
fn choose(modes: &[Mode]) -> Option<Mode> {
    let pixels = |mode: &Mode| mode.size().0 as u32 * mode.size().1 as u32;
    let fits = |mode: &&Mode| pixels(mode) <= 1920 * 1200;
    let preferred = modes.first();
    preferred
        .filter(fits)
        .or_else(|| modes.iter().filter(fits).max_by_key(|mode| (pixels(mode), mode.vrefresh())))
        .or(preferred)
        .copied()
}

/// Never 0, which means that nothing was copied yet. The standard hashers are made to resist
/// attackers and take several times as long, on every picture.
fn hash(row: &[u8]) -> u64 {
    let mix = |hash: u64, word: &[u8]| {
        let word = u64::from_ne_bytes(word.try_into().expect("eight bytes"));
        (hash ^ word).wrapping_mul(0x9E37_79B9_7F4A_7C15).rotate_left(23)
    };
    let words = row.chunks_exact(8);
    let last = words.remainder().iter().fold(0, |last, byte| last << 8 | u64::from(*byte));
    mix(words.fold(0xCBF2_9CE4_8422_2325, mix), &last.to_ne_bytes()).max(1)
}

impl Display {
    /// None when nothing is plugged into the card.
    pub fn open(node: &str) -> io::Result<Option<Display>> {
        let card = CardFile(File::options().read(true).write(true).open(format!("/dev/dri/{node}"))?);
        // The first program to open a card owns its display already; asking again may fail.
        let _ = card.acquire_master_lock();
        let resources = card.resource_handles()?;
        for handle in resources.connectors() {
            let connector = card.get_connector(*handle, true)?;
            if connector.state() != connector::State::Connected {
                continue;
            }
            let Some(mode) = choose(connector.modes()) else { continue };
            let encoders = connector.encoders().iter().filter_map(|e| card.get_encoder(*e).ok());
            let Some(controller) = encoders.flat_map(|e| resources.filter_crtcs(e.possible_crtcs())).next() else {
                continue;
            };
            let (width, height) = (mode.size().0 as u32, mode.size().1 as u32);
            let memory = card.create_dumb_buffer((width, height), DrmFourcc::Xrgb8888, 32)?;
            let frame = card.add_framebuffer(&memory, 24, 32)?;
            let mut display = Display {
                width,
                height,
                controller,
                connector: *handle,
                mode,
                frame,
                memory: Some(memory),
                rows: vec![0; height as usize],
                card,
            };
            display.show()?;
            return Ok(Some(display));
        }
        Ok(None)
    }

    fn show(&mut self) -> io::Result<()> {
        self.rows.fill(0); // so the next picture is copied whole
        self.card.set_crtc(self.controller, Some(self.frame), (0, 0), &[self.connector], Some(self.mode))
    }

    pub fn connected(&self) -> bool {
        self.card.get_connector(self.connector, true).is_ok_and(|c| c.state() == connector::State::Connected)
    }

    /// Lets another console draw.
    pub fn release(&self) {
        let _ = self.card.release_master_lock();
    }

    pub fn take_back(&mut self) {
        let _ = self.card.acquire_master_lock();
        if let Err(e) = self.show() {
            eprintln!("could not take the display back: {e}");
        }
    }

    /// Copies the rows that changed, and tells the driver which those are.
    pub fn present(&mut self, picture: &[u8]) -> io::Result<()> {
        let line = self.width as usize * 4;
        let memory = self.memory.as_mut().expect("kept until drop");
        let pitch = memory.pitch() as usize;
        let mut shown = self.card.map_dumb_buffer(memory)?;
        let mut changed: Option<(usize, usize)> = None;
        for (y, row) in picture.chunks_exact(line).enumerate() {
            let hash = hash(row);
            if self.rows[y] == hash {
                continue;
            }
            self.rows[y] = hash;
            changed = Some((changed.map_or(y, |(first, _)| first), y));
            for (to, from) in shown[y * pitch..][..line].chunks_exact_mut(4).zip(row.chunks_exact(4)) {
                to.copy_from_slice(&[from[2], from[1], from[0], 0xff]); // the display wants blue first
            }
        }
        drop(shown);
        if let Some((first, last)) = changed {
            let area = ClipRect::new(0, first as u16, self.width as u16, last as u16 + 1);
            // Displays that read the memory by themselves do not have this call.
            let _ = self.card.dirty_framebuffer(self.frame, &[area]);
        }
        Ok(())
    }
}

impl Drop for Display {
    fn drop(&mut self) {
        let _ = self.card.destroy_framebuffer(self.frame);
        if let Some(memory) = self.memory.take() {
            let _ = self.card.destroy_dumb_buffer(memory);
        }
        self.release();
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn any_changed_pixel_changes_its_row() {
        let row = vec![7u8; 1366 * 4]; // a width that is not a multiple of eight bytes' pixels
        for at in [0, 1, 2700, row.len() - 1] {
            let mut other = row.clone();
            other[at] = 8;
            assert_ne!(hash(&row), hash(&other), "byte {at}");
        }
    }
}
