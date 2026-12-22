//! Which graphics card may show the page.
//!
//! A GPU bought for AI or Kubernetes work must never be opened by accident, so by itself this
//! program uses only cards that are no such thing. A person can name any other one.
use std::{fs, path::Path};

/// Display-only hardware: server management chips, virtual displays and the firmware's own
/// framebuffer. None can compute, so none can be a workload's GPU.
const DISPLAY_ONLY: &[&str] = &[
    "ast",
    "bochs",
    "bochs-drm",
    "cirrus",
    "cirrus-qemu",
    "efidrm",
    "hyperv_drm",
    "mgag200",
    "simple-framebuffer",
    "simpledrm",
    "udl",
    "vesadrm",
    "virtio-gpu",
    "virtio-pci",
    "virtio_gpu",
    "vkms",
    "vmwgfx",
];

/// Intel puts the graphics inside the processor at this address and never a card of its own.
/// It is often a small server's only display output. Showing a picture there uses its display
/// part only, so programs that use it to compute or to convert video are not affected.
const INTEL_BUILT_IN: &str = "0000:00:02.0";

#[derive(Debug, Clone, PartialEq)]
pub struct Card {
    /// Its name in /dev/dri.
    pub node: String,
    pub driver: String,
    /// Its PCI address, or its device name when it is not on a PCI bus.
    pub address: String,
    /// Whether the firmware showed its own screen here.
    boot: bool,
}

impl Card {
    fn is_safe(&self) -> bool {
        DISPLAY_ONLY.contains(&self.driver.as_str())
            || (matches!(self.driver.as_str(), "i915" | "xe") && self.address == INTEL_BUILT_IN)
    }
}

/// The cards that may be used, the likeliest to have the screen first. With `assigned`, that
/// card only: a wrong name shows nothing rather than something on another card.
pub fn usable(sys: &str, assigned: Option<&str>) -> Vec<Card> {
    let mut cards: Vec<Card> = fs::read_dir(format!("{sys}/class/drm"))
        .into_iter()
        .flatten()
        .flatten()
        .filter_map(|entry| read(&entry.path()))
        .filter(|card| match assigned {
            Some(name) => card.node == name || card.address == name,
            None => card.is_safe(),
        })
        .collect();
    cards.sort_by_key(|card| (!card.boot, card.node.clone()));
    cards
}

fn read(path: &Path) -> Option<Card> {
    let node = path.file_name()?.to_str()?.to_string();
    // The directory also lists each card's outputs (card0-HDMI-A-1).
    if !node.starts_with("card") || node.contains('-') {
        return None;
    }
    let device = path.join("device");
    let address = target_name(&device);
    let mut driver = target_name(&device.join("driver"));
    if driver.is_empty() {
        let uevent = fs::read_to_string(device.join("uevent")).unwrap_or_default();
        driver = uevent.lines().find_map(|line| line.strip_prefix("DRIVER=")).unwrap_or_default().to_string();
    }
    // Newer kernels give every display with no bus one shared driver; the device is named
    // after the real one.
    if driver == "faux_driver" {
        driver = address.clone();
    }
    let boot = fs::read_to_string(device.join("boot_vga")).is_ok_and(|v| v.trim() == "1");
    Some(Card { node, driver, address, boot })
}

fn target_name(link: &Path) -> String {
    let target = fs::canonicalize(link).ok();
    target.and_then(|t| Some(t.file_name()?.to_str()?.to_string())).unwrap_or_default()
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::os::unix::fs::symlink;

    const MANAGEMENT: &str = "0000:03:00.0";
    const GPU: &str = "0000:41:00.0";

    /// A copy of the kernel's layout under /sys with these cards: driver, address, boot.
    fn machine(name: &str, cards: &[(&str, &str, bool)]) -> String {
        let sys = std::env::temp_dir().join(format!("adaetum-screen-{name}-{}", std::process::id()));
        let _ = fs::remove_dir_all(&sys);
        fs::create_dir_all(sys.join("class/drm/card0-HDMI-A-1")).unwrap();
        for (i, (driver, address, boot)) in cards.iter().enumerate() {
            let node = format!("card{i}");
            let (driver, device) = (sys.join("drivers").join(driver), sys.join("devices").join(address));
            fs::create_dir_all(&driver).unwrap();
            fs::create_dir_all(device.join(&node)).unwrap();
            symlink(&driver, device.join("driver")).unwrap();
            fs::write(device.join("boot_vga"), if *boot { "1\n" } else { "0\n" }).unwrap();
            symlink(&device, device.join(&node).join("device")).unwrap();
            symlink(device.join(&node), sys.join("class/drm").join(&node)).unwrap();
        }
        sys.to_str().unwrap().into()
    }

    fn nodes(sys: &str, assigned: Option<&str>) -> Vec<String> {
        usable(sys, assigned).into_iter().map(|card| card.node).collect()
    }

    #[test]
    fn a_gpu_is_never_used_by_itself() {
        let both = machine("both", &[("nvidia", GPU, true), ("ast", MANAGEMENT, false)]);
        assert_eq!(nodes(&both, None), ["card1"]);
        // Not even when it is the only card, the boot display, or a separate Intel card.
        let only =
            machine("only", &[("nvidia", GPU, true), ("amdgpu", "0000:42:00.0", true), ("xe", "0000:43:00.0", false)]);
        assert!(nodes(&only, None).is_empty());
    }

    #[test]
    fn a_small_server_can_use_the_graphics_in_its_processor() {
        assert_eq!(nodes(&machine("intel", &[("i915", INTEL_BUILT_IN, true)]), None), ["card0"]);
    }

    #[test]
    fn the_card_the_firmware_used_comes_first() {
        let two = machine("two", &[("ast", MANAGEMENT, false), ("i915", INTEL_BUILT_IN, true)]);
        assert_eq!(nodes(&two, None), ["card1", "card0"]);
    }

    #[test]
    fn a_named_card_is_the_only_one() {
        let sys = machine("named", &[("ast", MANAGEMENT, true), ("amdgpu", GPU, false)]);
        assert_eq!(nodes(&sys, Some(GPU)), ["card1"]);
        assert_eq!(nodes(&sys, Some("card0")), ["card0"]);
        assert!(nodes(&sys, Some("0000:99:00.0")).is_empty());
    }
}
