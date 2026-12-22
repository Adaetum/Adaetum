//! Raise the temple: something to do at the machine while it installs. Each floor swings above
//! the last; a tap drops it, and what hangs over breaks off.
//!
//! It is only play. It knows nothing of the install, and nothing here reaches the agent. The
//! agent decides whether there is room for it, by putting an element called `game` on the page.
use anyrender::{AntiAliasing, PaintScene};
use peniko::{
    Blob, Color, Fill, Gradient, ImageAlphaType, ImageBrush, ImageData, ImageFormat,
    kurbo::{Affine, Circle, Rect, Stroke},
};
use std::{
    f64::consts::PI,
    io::Cursor,
    sync::Arc,
    time::{Duration, Instant},
};

/// All pictures in one, drawn by art/temple.html. Its lengths are in the game's units.
const PICTURES: &[u8] = include_bytes!("../art/temple.webp");
/// Pixels in one unit of the pictures.
const DETAIL: f64 = 2.;
const ROW: f64 = 106.;
const LIT: f64 = 0.;
const DARK: f64 = 275.;
const WHOLE_END: f64 = 550.;
const BROKEN_END: f64 = 586.;

/// The page's background (screen.css), for the temple to fade into.
const PAGE: Color = Color::from_rgb8(0x11, 0x11, 0x13);

/// The field is this wide and at least this high, however large it is on the screen.
const WIDTH: f64 = 640.;
const LEAST_HEIGHT: f64 = 236.;
/// What is below the first floor.
const GROUND: f64 = 46.;
const FLOOR: f64 = 76.;
const WIDEST: f64 = 273.;
const FIRST: f64 = 236.;
/// How far the ends of a floor reach past it.
const END: f64 = 14.;
/// Closer than this counts as exactly on top.
const CLEAN: f64 = 8.;
/// Every third clean floor in a row is wider by this much.
const WIDER: f64 = 48.;
/// Less than this left to stand on ends the game.
const LEAST: f64 = 6.;
/// Nobody tapped for this long, so they left. The processor is needed elsewhere.
const LEFT: Duration = Duration::from_secs(12);

/// In the order of the rows in the pictures.
const FLOORS: [(&str, &str); 11] = [
    ("Rocky Linux", "It is a very good rock"),
    ("RKE2", "Who is steering? Yes"),
    ("Longhorn", "The horned one keeps three copies"),
    ("cert-manager", "Seal it. Seal everything"),
    ("OpenBao", "It always takes three keys"),
    ("Argo CD", "The summoning went a bit too well"),
    ("Gitea", "Prune the branches. Drink the tea"),
    ("Authentik", "Say the word. No, the other word"),
    ("Tailscale", "All points are one point"),
    ("Prometheus", "It sees all. It also toasts"),
    ("Adaetum", "The inner sanctum. Mind the candles"),
];

#[derive(Clone, Copy, PartialEq, Debug)]
enum State {
    Ready,
    Playing,
    Paused,
    Over,
}

/// How a floor gives when it lands: when, and its width and height then.
type Squash = &'static [(f64, f64, f64)];
const LAND: Squash = &[(0., 1.07, 0.8), (0.19, 0.98, 1.05), (0.42, 1., 1.)];
const HOP: Squash = &[(0., 1.1, 0.72), (0.21, 0.95, 1.12), (0.39, 1.03, 0.96), (0.6, 1., 1.)];

#[derive(Clone)]
struct Block {
    /// Counted from the ground.
    level: usize,
    x: f64,
    width: f64,
    /// Where the left side of its whole room is. The block shows a part of that.
    room: f64,
    lit: bool,
    broken: [bool; 2],
    tilt: f64,
    fallen: f64,
    falling: f64,
    /// 1 or -1: where it swings or falls to.
    way: f64,
    squash: Option<(Squash, f64)>,
    /// Its place and width before it grew, and how far that is.
    grows: Option<(f64, f64, f64)>,
}

impl Block {
    fn new(level: usize, x: f64, width: f64) -> Block {
        Block {
            level,
            x,
            width,
            room: x + width / 2. - WIDEST / 2.,
            lit: false,
            broken: [false; 2],
            tilt: 0.,
            fallen: 0.,
            falling: 0.,
            way: 1.,
            squash: None,
            grows: None,
        }
    }

    fn center(&mut self) {
        self.room = self.x + self.width / 2. - WIDEST / 2.;
    }
}

/// A star or a puff of dust.
struct Bit {
    star: bool,
    from: (f64, f64),
    by: (f64, f64),
    size: f64,
    age: f64,
}

impl Bit {
    fn lasts(&self) -> f64 {
        if self.star { 0.75 } else { 0.5 }
    }
}

pub struct Game {
    state: State,
    blocks: Vec<Block>,
    swinging: Block,
    pieces: Vec<Block>,
    bits: Vec<Bit>,
    /// Clean floors in a row.
    streak: usize,
    grew: bool,
    best: usize,
    camera: f64,
    /// How far the roof has come down, from 0 to 1.
    roof: f64,
    stepped: Option<Instant>,
    tapped: Option<Instant>,
    busy: bool,
    /// Where it is on the screen.
    field: Rect,
    /// About 30 MB with the renderer's copy, so only while there is something to see.
    pictures: Option<ImageData>,
}

impl Game {
    pub fn new() -> Game {
        let mut game = Game {
            state: State::Ready,
            blocks: Vec::new(),
            swinging: Block::new(0, 0., 0.),
            pieces: Vec::new(),
            bits: Vec::new(),
            streak: 0,
            grew: false,
            best: 0,
            camera: 0.,
            roof: 0.,
            stepped: None,
            tapped: None,
            busy: false,
            field: Rect::ZERO,
            pictures: None,
        };
        game.start();
        game
    }

    fn start(&mut self) {
        let mut first = Block::new(0, (WIDTH - FIRST) / 2., FIRST);
        first.lit = true;
        self.blocks = vec![first];
        self.pieces.clear();
        self.bits.clear();
        (self.streak, self.grew, self.roof, self.camera) = (0, false, 0., 0.);
        self.next();
    }

    fn next(&mut self) {
        let level = self.blocks.len();
        let width = self.blocks[level - 1].width;
        let way = if level % 2 == 1 { 1. } else { -1. };
        self.swinging = Block::new(level, if way > 0. { END } else { WIDTH - END - width }, width);
        self.swinging.way = way;
    }

    fn floors(&self) -> usize {
        self.blocks.len() - 1
    }

    /// Whether this place on the screen is the game's.
    pub fn covers(&self, x: f64, y: f64) -> bool {
        self.visible() && self.field.contains((x, y))
    }

    pub fn visible(&self) -> bool {
        self.field.width() >= 1. && self.field.height() >= 1.
    }

    /// Where it is on the screen now. An empty place puts it away until there is one again.
    pub fn place(&mut self, field: Rect) {
        self.field = field;
        if !self.visible() {
            self.pictures = None;
            self.busy = false;
            if self.state == State::Playing {
                self.state = State::Paused;
            }
        }
    }

    pub fn tap(&mut self, now: Instant) {
        self.tapped = Some(now);
        match self.state {
            State::Playing => self.drop(),
            State::Ready | State::Paused => self.state = State::Playing,
            // A tap meant for the floor that missed must not also start over.
            State::Over if self.roof < 1. => {}
            State::Over => {
                self.start();
                self.state = State::Playing;
            }
        }
        if !self.busy {
            self.stepped = Some(now);
            self.busy = true;
        }
    }

    fn drop(&mut self) {
        let mut block = self.swinging.clone();
        let below = self.blocks.last_mut().expect("the first floor is always there");
        below.grows = None;
        let (left, right) = (below.x, below.x + below.width);
        let off = block.x - left;
        self.grew = false;
        block.tilt = 0.;
        if off.abs() < CLEAN {
            self.streak += 1;
            block.x = left;
            block.center();
            block.lit = true;
            block.squash = Some((HOP, 0.));
            if self.streak.is_multiple_of(3) && block.width < WIDEST {
                let more = WIDER.min(WIDEST - block.width);
                block.grows = Some((block.x, block.width, 0.));
                block.x -= more / 2.;
                block.width += more;
                self.grew = true;
            }
        } else {
            self.streak = 0;
            let side = usize::from(off > 0.);
            let way = if off > 0. { 1. } else { -1. };
            let (from, to) = (block.x.max(left), (block.x + block.width).min(right));
            if to - from < LEAST {
                block.way = way;
                self.pieces.push(block);
                self.best = self.best.max(self.floors());
                self.state = State::Over;
                return;
            }
            let mut piece = block.clone();
            (piece.x, piece.width) =
                if off > 0. { (to, block.x + block.width - to) } else { (block.x, from - block.x) };
            piece.broken[1 - side] = true;
            piece.way = way;
            self.pieces.push(piece);
            (block.x, block.width) = (from, to - from);
            block.broken[side] = true;
            block.squash = Some((LAND, 0.));
        }
        self.burst(&block);
        self.blocks.push(block);
        self.next();
    }

    fn burst(&mut self, on: &Block) {
        let y = -(on.level as f64) * FLOOR;
        for way in [-1., 1.] {
            for i in 0..3 {
                let (i, x) = (i as f64, if way > 0. { on.x + on.width } else { on.x });
                let size = 14. + i * 5.;
                let by = (way * (16. + i * 15.), -4. - i * 9.);
                self.bits.push(Bit { star: false, from: (x, y - size / 2.), by, size, age: 0. });
            }
        }
        let (stars, far) = if !on.lit {
            return;
        } else if self.grew {
            (14, (80., 90.))
        } else {
            (6, (46., 52.))
        };
        for i in 0..stars {
            let part = (i as f64 + 0.5) / stars as f64;
            let turn = PI * (1. + part);
            let by = (turn.cos() * far.0, turn.sin() * far.1);
            self.bits.push(Bit { star: true, from: (on.x + on.width * part, y - FLOOR), by, size: 26., age: 0. });
        }
    }

    /// Whether it has to be drawn again right away.
    pub fn moving(&self) -> bool {
        self.busy
    }

    /// Units of the screen for one of the game, and how many are visible above each other.
    fn scale(&self) -> (f64, f64) {
        let scale = (self.field.width() / WIDTH).min(self.field.height() / LEAST_HEIGHT);
        (scale, self.field.height() / scale)
    }

    pub fn step(&mut self, now: Instant) {
        if !self.busy {
            return;
        }
        // A machine too busy to draw slows the game down instead of making the floor jump.
        let past = self.stepped.map_or(0., |then| (now - then).as_secs_f64().min(0.1));
        self.stepped = Some(now);
        if self.state == State::Playing && self.tapped.is_none_or(|at| now - at > LEFT) {
            self.state = State::Paused;
        }
        let mut busy = self.state == State::Playing;
        if busy {
            let block = &mut self.swinging;
            block.x += block.way * (190. + block.level as f64 * 9.).min(440.) * past;
            let furthest = WIDTH - END - block.width;
            if block.x >= furthest || block.x <= END {
                block.way = if block.x >= furthest { -1. } else { 1. };
                block.x = block.x.clamp(END, furthest);
            }
            block.tilt = ((block.x - WIDTH / 2.) / 32.).sin() * 1.6;
            block.center();
        }
        for block in &mut self.blocks {
            if let Some((frames, age)) = &mut block.squash {
                *age += past;
                if *age >= frames[frames.len() - 1].0 {
                    block.squash = None;
                }
            }
            if let Some((_, _, done)) = &mut block.grows {
                *done += past * 2.2;
                if *done >= 1. {
                    block.grows = None;
                }
            }
            busy |= block.squash.is_some() || block.grows.is_some();
        }
        for piece in &mut self.pieces {
            piece.falling += 1100. * past;
            piece.fallen += piece.falling * past;
            piece.tilt += piece.way * 95. * past;
            piece.x += piece.way * 60. * past;
            piece.room += piece.way * 60. * past;
        }
        self.pieces.retain(|piece| piece.fallen < 900.);
        self.bits.iter_mut().for_each(|bit| bit.age += past);
        self.bits.retain(|bit| bit.age < bit.lasts());
        busy |= !self.pieces.is_empty() || !self.bits.is_empty();
        if self.state == State::Over && self.roof < 1. {
            self.roof = (self.roof + past * 1.5).min(1.);
            busy = true;
        }
        let up = self.camera_goal() - self.camera;
        if up.abs() > 0.3 {
            self.camera += up * (past * 6.).min(1.);
            busy = true;
        }
        self.busy = busy;
    }

    /// High enough to see what swings above the temple, or its roof.
    fn camera_goal(&self) -> f64 {
        if !self.visible() {
            return self.camera;
        }
        (GROUND + self.blocks.len() as f64 * FLOOR + 112. - self.scale().1).max(0.)
    }

    /// The words above the field, for the page to set.
    pub fn words(&self) -> String {
        let floors = self.floors();
        let last = FLOORS[floors % FLOORS.len()];
        let high = format!("{floors} {} high", if floors == 1 { "floor" } else { "floors" });
        let (title, line) = match self.state {
            State::Ready => ("Raise the temple", "Tap to begin"),
            State::Paused => ("The temple waits", "Tap to go on"),
            State::Over => (high.as_str(), "Tap to build again"),
            State::Playing if self.grew => (last.0, "The temple is pleased: wider!"),
            State::Playing => last,
        };
        let lit = if self.grew { 3 } else { self.streak % 3 };
        let marks: String = (0..3).map(|i| if i < lit { "<i class=\"on\"></i>" } else { "<i></i>" }).collect();
        let best = self.best.max(floors);
        format!(
            "<p class=\"t4 quiet\"><strong>{title}</strong> {line}</p>\
             <p class=\"t4 quiet score\"><span class=\"streak\">{marks}</span><strong>{floors}</strong> Best {best}</p>"
        )
    }

    pub fn paint(&mut self, scene: &mut impl PaintScene) {
        if !self.visible() {
            return;
        }
        let pictures = self.pictures.get_or_insert_with(pictures).clone();
        let (scale, _) = self.scale();
        let (field, camera) = (self.field, self.camera);
        let world = Affine::translate((field.center().x - WIDTH / 2. * scale, field.y1 - (GROUND - camera) * scale))
            * Affine::scale(scale);
        let mut draw = Pictures { scene, image: ImageBrush::new(pictures) };
        draw.scene.push_clip_layer(Fill::NonZero, Affine::IDENTITY, &field);
        draw.part(world * Affine::translate((WIDTH / 2. - 210., -28.)), Rect::new(0., 0., 420., 102.), (0., 1276.), 1.);
        for block in &self.blocks {
            // Most of a tall temple is below the edge.
            if camera - (block.level as f64 + 1.) * FLOOR < GROUND + 16. {
                draw.block(world, block);
            }
        }
        for piece in &self.pieces {
            draw.block(world, piece);
        }
        if matches!(self.state, State::Playing | State::Paused) {
            draw.block(world, &self.swinging);
        }
        if self.state == State::Over
            && let Some(top) = self.blocks.last()
        {
            let down = ease(self.roof);
            let at = (top.x + top.width / 2., -(top.level as f64 + 1.) * FLOOR + 5. - (1. - down) * 90.);
            let size = Affine::scale(((top.width + 34.) / 304.).max(0.3));
            draw.part(world * Affine::translate(at) * size, Rect::new(-152., -108., 152., 0.), (0., 1166.), down);
        }
        for bit in &self.bits {
            let done = ease(bit.age / bit.lasts());
            let at = Affine::translate((bit.from.0 + bit.by.0 * done, bit.from.1 + bit.by.1 * done));
            let place = world * at * Affine::scale(0.4 + 0.7 * done);
            let half = bit.size / 2.;
            if bit.star {
                draw.part(place, Rect::new(-half, -half, half, half), (310., 1166.), 1. - done);
            } else {
                let (dust, faint) = (Circle::new((0., 0.), half), 1. - done as f32);
                let smooth = AntiAliasing::Enabled;
                let color = |r, g, b| Color::from_rgb8(r, g, b).with_alpha(faint);
                draw.scene.fill(Fill::NonZero, place, color(203, 184, 147), None, &dust, smooth);
                draw.scene.stroke(&Stroke::new(2.), place, color(43, 23, 34), None, &dust, smooth);
            }
        }
        // A temple that goes on below the edge fades out there.
        if camera > 1. {
            let (from, to) = (field.y1 - 40. * scale, field.y1);
            let fade = Gradient::new_linear((0., from), (0., to)).with_stops([PAGE.with_alpha(0.), PAGE]);
            let edge = Rect::new(field.x0, from, field.x1, to);
            draw.scene.fill(Fill::NonZero, Affine::IDENTITY, &fade, None, &edge, AntiAliasing::Enabled);
        }
        draw.scene.pop_layer();
    }
}

fn ease(part: f64) -> f64 {
    1. - (1. - part.clamp(0., 1.)).powi(3)
}

fn pictures() -> ImageData {
    let mut file = image_webp::WebPDecoder::new(Cursor::new(PICTURES)).expect("the game's pictures");
    let (width, height) = file.dimensions();
    let mut pixels = vec![0; file.output_buffer_size().expect("their size")];
    file.read_image(&mut pixels).expect("the game's pictures");
    ImageData {
        data: Blob::new(Arc::new(pixels)),
        format: ImageFormat::Rgba8,
        alpha_type: ImageAlphaType::Alpha,
        width,
        height,
    }
}

struct Pictures<'a, S: PaintScene> {
    scene: &'a mut S,
    image: ImageBrush,
}

impl<S: PaintScene> Pictures<'_, S> {
    /// Draws the part of the pictures that begins at `from` into `into`.
    fn part(&mut self, place: Affine, into: Rect, from: (f64, f64), visible: f64) {
        self.image.sampler.alpha = visible as f32;
        let cut = Affine::translate((into.x0 - from.0, into.y0 - from.1)) * Affine::scale(1. / DETAIL);
        self.scene.fill(Fill::NonZero, place, self.image.as_ref(), Some(cut), &into, AntiAliasing::Enabled);
    }

    /// A room, cut to its width, and the two ends that keep its edges from being straight.
    fn block(&mut self, world: Affine, block: &Block) {
        let (x, width) = match block.grows {
            Some((x, width, done)) => {
                let done = ease(done);
                (x + (block.x - x) * done, width + (block.width - width) * done)
            }
            None => (block.x, block.width),
        };
        let (wide, high) = block.squash.map_or((1., 1.), |(frames, age)| squashed(frames, age));
        let place = world
            * Affine::translate((x, block.fallen - (block.level as f64 + 1.) * FLOOR))
            * Affine::rotate_about(block.tilt.to_radians(), (width / 2., FLOOR / 2.))
            * Affine::translate((width / 2., FLOOR))
            * Affine::scale_non_uniform(wide, high)
            * Affine::translate((-width / 2., -FLOOR));
        let row = (block.level % FLOORS.len()) as f64 * ROW;
        let from = if block.lit { LIT } else { DARK };
        self.part(place, Rect::new(0., -12., width, 92.), (from + x - block.room, row), 1.);
        for (side, broken) in block.broken.into_iter().enumerate() {
            let from = if broken { BROKEN_END } else { WHOLE_END };
            let place = if side == 0 { place } else { place * Affine::new([-1., 0., 0., 1., width, 0.]) };
            self.part(place, Rect::new(-END, -12., 34. - END, 92.), (from, row), 1.);
        }
    }
}

fn squashed(frames: Squash, age: f64) -> (f64, f64) {
    for pair in frames.windows(2) {
        let ((from, w0, h0), (to, w1, h1)) = (pair[0], pair[1]);
        if age < to {
            let done = ease((age - from) / (to - from));
            return (w0 + (w1 - w0) * done, h0 + (h1 - h0) * done);
        }
    }
    (1., 1.)
}

#[cfg(test)]
mod tests {
    use super::*;

    struct Table {
        game: Game,
        now: Instant,
    }

    impl Table {
        fn new() -> Table {
            let mut game = Game::new();
            game.place(Rect::new(0., 0., 1000., 500.));
            Table { game, now: Instant::now() }
        }

        fn wait(&mut self, seconds: f64) {
            for _ in 0..(seconds * 30.) as usize {
                self.now += Duration::from_millis(33);
                self.game.step(self.now);
            }
        }

        fn drop(&mut self, off: f64) {
            self.game.swinging.x = self.game.blocks.last().unwrap().x + off;
            self.game.swinging.center();
            self.game.tap(self.now);
        }

        fn top(&self) -> (f64, f64) {
            let top = self.game.blocks.last().unwrap();
            (top.x, top.width)
        }
    }

    #[test]
    fn the_first_tap_starts_and_drops_nothing() {
        let mut table = Table::new();
        assert!(!table.game.moving(), "it is still until someone plays");
        table.game.tap(table.now);
        assert_eq!((table.game.floors(), table.game.state), (0, State::Playing));
        assert!(table.game.moving());
    }

    #[test]
    fn what_hangs_over_breaks_off() {
        let mut table = Table::new();
        table.game.tap(table.now);
        table.drop(30.);
        assert_eq!(table.top(), (232., FIRST - 30.));
        assert_eq!(table.game.blocks[1].broken, [false, true]);
        table.drop(-20.);
        assert_eq!(table.top(), (232., FIRST - 50.));
        assert_eq!((table.game.pieces[0].width, table.game.pieces[1].width), (30., 20.));
    }

    #[test]
    fn three_clean_floors_in_a_row_make_it_wider_but_never_wider_than_its_room() {
        let mut table = Table::new();
        table.game.tap(table.now);
        table.drop(60.);
        let narrow = FIRST - 60.;
        for off in [5., -5., 0.] {
            assert_eq!(table.top().1, narrow);
            table.drop(off);
        }
        assert_eq!(table.top().1, narrow + WIDER);
        for _ in 0..9 {
            table.drop(0.);
        }
        assert_eq!(table.top().1, WIDEST);
        for block in &table.game.blocks {
            assert!(block.room <= block.x + 0.01 && block.x + block.width <= block.room + WIDEST + 0.01);
        }
    }

    #[test]
    fn a_miss_ends_it_and_the_next_tap_waits_for_the_roof() {
        let mut table = Table::new();
        table.game.tap(table.now);
        table.drop(0.);
        table.drop(400.);
        assert_eq!((table.game.state, table.game.best), (State::Over, 1));
        table.game.tap(table.now);
        assert_eq!(table.game.state, State::Over);
        table.wait(4.);
        assert!(!table.game.moving(), "nothing moves after the end");
        table.game.tap(table.now);
        assert_eq!((table.game.state, table.game.floors(), table.game.best), (State::Playing, 0, 1));
    }

    #[test]
    fn it_stands_still_when_the_player_leaves_and_goes_on_where_it_was() {
        let mut table = Table::new();
        table.game.tap(table.now);
        table.drop(0.);
        table.wait(LEFT.as_secs_f64() + 2.);
        assert_eq!(table.game.state, State::Paused);
        assert!(!table.game.moving());
        table.game.tap(table.now);
        assert_eq!((table.game.state, table.game.floors()), (State::Playing, 1));
    }

    #[test]
    fn it_makes_way_and_keeps_the_temple() {
        let mut table = Table::new();
        table.game.tap(table.now);
        table.drop(0.);
        table.game.place(Rect::ZERO);
        assert!(!table.game.moving() && !table.game.covers(0., 0.));
        table.game.place(Rect::new(0., 0., 1000., 500.));
        assert_eq!((table.game.state, table.game.floors()), (State::Paused, 1));
    }

    #[test]
    fn the_swinging_floor_stays_on_the_field() {
        let mut table = Table::new();
        table.game.tap(table.now);
        for _ in 0..300 {
            table.wait(0.034);
            let block = &table.game.swinging;
            assert!(block.x >= END && block.x + block.width <= WIDTH - END);
        }
    }

    #[test]
    fn the_pictures_are_as_large_as_the_places_they_are_cut_from() {
        let all = pictures();
        assert_eq!((all.width, all.height), (622 * DETAIL as u32, (11 * 106 + 212) * DETAIL as u32));
        assert_eq!(all.data.data().len(), (all.width * all.height * 4) as usize);
    }
}
