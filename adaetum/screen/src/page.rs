//! The agent's page: following it as it changes, and what Blitz leaves to the program around it.
use crate::{fetch, game::Game, wake};
use anyrender::PaintScene;
use blitz_dom::{BaseDocument, Document, DocumentConfig, NodeId, local_name, ns};
use blitz_html::{HtmlDocument, HtmlProvider};
use blitz_traits::{
    events::{MouseEventButton, UiEvent, UiEventData},
    navigation::{NavigationOptions, NavigationProvider},
    shell::{ColorScheme, ShellProvider, Viewport},
    time::Timestamp,
};
use keyboard_types::{Key, NamedKey};
use peniko::kurbo::Rect;
use std::{
    io,
    net::{Shutdown, TcpStream},
    sync::{
        Arc, Mutex,
        atomic::{AtomicBool, Ordering},
    },
    task::{Context, Waker},
    time::{Duration, Instant},
};
use url::Url;

/// What the agent puts around text that changes every second.
const TICK: &str = "<span class=\"tick\">";
/// How the agent begins a bar that is filled so many percent.
const BAR: &str = "<i style=\"width:";
/// A bar is at its new width within this time (screen.css).
const GLIDE: Duration = Duration::from_millis(650);
/// Someone may open another tab and walk away; the wall goes back to the first one.
const WALKED_AWAY: Duration = Duration::from_secs(120);

/// The agent marks a page on which something travels with this, and it is there within this time.
const MOVING: (&str, Duration) = (" data-moving", Duration::from_millis(700));

enum News {
    Page(Url, String),
    /// The agent stopped answering.
    Lost,
}

/// Which page is wanted, and the newest answer. Shared with the thread that follows it.
struct Feed {
    home: Url,
    wanted: Mutex<Url>,
    /// The connection being followed, to end it when another page is wanted.
    line: Mutex<Option<TcpStream>>,
    touched: Mutex<Instant>,
    news: Mutex<Option<News>>,
}

impl Feed {
    fn go(&self, to: Url) {
        if to.origin() == self.home.origin() {
            *self.wanted.lock().unwrap() = to;
            if let Some(line) = &*self.line.lock().unwrap() {
                let _ = line.shutdown(Shutdown::Both);
            }
        }
    }

    fn wanted(&self) -> Url {
        let mut wanted = self.wanted.lock().unwrap();
        if self.touched.lock().unwrap().elapsed() > WALKED_AWAY {
            *wanted = self.home.clone();
        }
        wanted.clone()
    }

    fn tell(&self, news: News) {
        *self.news.lock().unwrap() = Some(news);
        wake::poke();
    }

    /// Takes in what the agent sends, for as long as the program runs.
    fn follow(&self) {
        let mut answers = true; // the first page is already here
        loop {
            let asked = self.wanted();
            if let Err(e) = self.watch(&asked, &mut answers)
                && self.wanted() == asked
            {
                if answers {
                    eprintln!("the agent does not answer: {e}");
                    self.tell(News::Lost);
                }
                answers = false;
                std::thread::sleep(Duration::from_secs(1));
            }
        }
    }

    /// Follows one page until another is wanted (Ok) or the agent stops sending.
    fn watch(&self, asked: &Url, answers: &mut bool) -> io::Result<()> {
        let mut address = asked.clone();
        address.set_path("/live");
        let mut live = fetch::Live::open(&address)?;
        *self.line.lock().unwrap() = Some(live.line()?);
        // Asked again after every page: a tap may come before there is a line to end.
        while self.wanted() == *asked {
            let page = live.next()?;
            *answers = true;
            self.tell(News::Page(asked.clone(), page));
        }
        Ok(())
    }
}

impl NavigationProvider for Feed {
    fn navigate_to(&self, options: NavigationOptions) {
        self.go(options.url);
    }
}

/// What the page asks of its window: only to be drawn again.
#[derive(Default)]
struct Window(AtomicBool);

impl ShellProvider for Window {
    fn request_redraw(&self) {
        if !self.0.swap(true, Ordering::SeqCst) {
            wake::poke();
        }
    }
}

pub struct Page {
    document: HtmlDocument,
    window: Arc<Window>,
    feed: Arc<Feed>,
    /// Everything before the content: the stylesheet's address, which changes with the design.
    head: String,
    /// The content without what ticks. While it stays the same, its elements stay too.
    still: String,
    /// How many percent each bar is filled, in the order of the page.
    bars: Vec<String>,
    /// Where the content on the screen is from.
    from: Url,
    size: (u32, u32),
    started: Instant,
    moves_until: Option<Instant>,
    game: Game,
    /// What the page says above the game now. Empty when the page was replaced.
    game_words: String,
}

/// The agent's page in two: what is around the content, and the content of #root.
fn split(page: &str) -> Option<(&str, &str)> {
    let (head, rest) = page.split_once("<div id=\"root\">")?;
    let end = rest.rfind("</div>")?;
    Some((head, &rest[..end]))
}

/// Takes out everything between start and end, and says what that was.
fn cut(content: &str, start: &str, end: &str) -> (String, Vec<String>) {
    let mut parts = content.split(start);
    let mut rest = parts.next().unwrap_or_default().to_string();
    let mut taken = Vec::new();
    for part in parts {
        let (inside, after) = part.split_once(end).unwrap_or((part, ""));
        taken.push(inside.to_string());
        rest.push_str(start);
        rest.push_str(after);
    }
    (rest, taken)
}

/// The content of #root in three: what stays, the texts that tick, and how full the bars are.
fn still(content: &str) -> (String, Vec<String>, Vec<String>) {
    let (rest, ticks) = cut(content, TICK, "</span>");
    let (still, bars) = cut(&rest, BAR, "%");
    (still, ticks, bars)
}

fn fill(document: &mut BaseDocument, bars: &[String]) {
    let shown = document.query_selector_all(".bar i").unwrap_or_default();
    for (node, percent) in shown.into_iter().zip(bars) {
        let style = blitz_dom::QualName::new(None, ns!(), local_name!("style"));
        document.mutate().set_attribute(node, style, &format!("width:{percent}%"));
    }
}

impl Page {
    /// Waits for the agent, however long that takes.
    pub fn open(home: Url) -> Page {
        let html = loop {
            match fetch::get(&home) {
                Ok(bytes) => break String::from_utf8_lossy(&bytes).into_owned(),
                Err(_) => std::thread::sleep(Duration::from_secs(1)),
            }
        };
        let page = Page::new(home, &html);
        let feed = page.feed.clone();
        std::thread::spawn(move || feed.follow());
        page
    }

    fn new(home: Url, html: &str) -> Page {
        let feed = Arc::new(Feed {
            wanted: Mutex::new(home.clone()),
            line: Mutex::new(None),
            touched: Mutex::new(Instant::now()),
            news: Mutex::new(None),
            home: home.clone(),
        });
        let window = Arc::new(Window::default());
        let size = (1920, 1080);
        let (head, content) = split(html).unwrap_or_default();
        let (still, _, bars) = still(content);
        Page {
            document: parse(html, &feed, &window, size),
            head: head.to_string(),
            still,
            bars,
            window,
            from: home,
            size,
            started: Instant::now(),
            moves_until: None,
            game: Game::new(),
            game_words: String::new(),
            feed,
        }
    }

    /// Takes in what arrived, and says whether the page has to be drawn again.
    pub fn poll(&mut self, context: Context) -> bool {
        let news = self.feed.news.lock().unwrap().take();
        let arrived = news.is_some();
        match news {
            Some(News::Page(from, html)) => self.replace(from, &html),
            Some(News::Lost) => self.mark(Mark::Stale, true),
            None => {}
        }
        self.document.poll(Some(context)) | self.window.0.swap(false, Ordering::SeqCst) | arrived
    }

    fn replace(&mut self, from: Url, html: &str) {
        let Some((head, content)) = split(html) else {
            eprintln!("the agent sent a page without #root");
            return;
        };
        let same_page = from == self.from;
        self.from = from;
        let (still, ticks, bars) = still(content);
        let only_ticks = same_page && head == self.head && still == self.still;
        self.still = still;
        let before = std::mem::replace(&mut self.bars, bars);
        let glides = same_page && before.len() == self.bars.len() && before != self.bars;
        if only_ticks {
            self.tick(&ticks);
            if glides {
                fill(&mut self.document.inner_mut(), &self.bars);
                self.moves_until = self.moves_until.max(Some(Instant::now() + GLIDE));
            }
            self.mark(Mark::Stale, false);
            return;
        }
        self.game_words.clear();
        self.moves_until = content.contains(MOVING.0).then(|| Instant::now() + MOVING.1);
        if head != self.head {
            // An updated agent brought a new design. Only a new document reads a new head.
            self.head = head.to_string();
            self.document = parse(html, &self.feed, &self.window, self.size);
            return;
        }
        let now = self.now();
        let mut document = self.document.inner_mut();
        let Some(root) = document.get_element_by_id("root") else { return };
        // New content is new elements, so where the reader was has to be carried over: how far
        // they scrolled, unless they opened another tab, and which link the keyboard is on.
        let scrolled =
            main(&document).filter(|_| same_page).and_then(|n| document.get_node(n)).map(|node| *node.scroll_offset());
        let focused = focused_link(&document);
        document.mutate().set_inner_html(root, content);
        if glides {
            // These are new bars. They start where the old ones were, or they would jump.
            fill(&mut document, &before);
            document.resolve_frame(now);
            fill(&mut document, &self.bars);
            self.moves_until = self.moves_until.max(Some(Instant::now() + GLIDE));
        }
        if let Some(offset) = scrolled
            && let Some(node) = main(&document).and_then(|n| document.get_node_mut(n))
        {
            *node.scroll_offset_mut() = offset;
        }
        if let Some(link) = focused
            && let Ok(Some(node)) = document.query_selector(&format!("a[href=\"{link}\"]"))
        {
            document.set_focus_to(node);
        }
        drop(document);
        self.mark(Mark::Stale, false);
    }

    fn tick(&mut self, ticks: &[String]) {
        let mut document = self.document.inner_mut();
        let shown = document.query_selector_all(".tick").unwrap_or_default();
        for (node, text) in shown.into_iter().zip(ticks) {
            document.mutate().set_inner_html(node, text);
        }
    }

    /// Sets or clears an attribute of #root that the agent's stylesheet knows.
    fn mark(&mut self, mark: Mark, on: bool) {
        let name = match mark {
            Mark::Stale => "data-stale",
            Mark::Keys => "data-keys",
        };
        let mut document = self.document.inner_mut();
        let Some(root) = document.get_element_by_id("root") else { return };
        let name = blitz_dom::QualName::new(None, ns!(), blitz_dom::LocalName::from(name));
        if on {
            document.mutate().set_attribute(root, name, "");
        } else {
            document.mutate().clear_attribute(root, name);
        }
    }

    pub fn event(&mut self, event: UiEventData) {
        *self.feed.touched.lock().unwrap() = Instant::now();
        match &event {
            UiEventData::KeyDown(key) => {
                self.mark(Mark::Keys, true);
                if key.key == Key::Character(" ".into()) && self.game.visible() {
                    self.game.tap(Instant::now());
                    return;
                }
                // Blitz moves the focus with Tab but leaves following the link to us.
                if key.key == Key::Named(NamedKey::Enter) {
                    let link = focused_link(&self.document.inner());
                    if let Some(to) = link.and_then(|link| self.feed.home.join(&link).ok()) {
                        self.feed.go(to);
                        return;
                    }
                }
            }
            UiEventData::PointerDown(finger) => {
                self.mark(Mark::Keys, false);
                // The game's taps end here. Nothing on the page is under it.
                if self.game.covers(finger.coords.page_x.into(), finger.coords.page_y.into()) {
                    if finger.is_primary && finger.button == MouseEventButton::Main {
                        self.game.tap(Instant::now());
                    }
                    return;
                }
            }
            _ => {}
        }
        let now = self.now();
        self.document.handle_ui_event(UiEvent::new(event, now));
    }

    pub fn resize(&mut self, width: u32, height: u32) {
        self.size = (width, height);
        self.document.inner_mut().set_viewport(viewport(self.size));
    }

    pub fn lay_out(&mut self, waker: &Waker) {
        self.game.step(Instant::now());
        self.set_game_words();
        let now = self.now();
        self.document.resolve_and_settle(now, Some(waker));
        self.game.place(field(&self.document.inner()).unwrap_or_default());
    }

    /// The agent leaves the game's element empty. Its words are set again only when they change.
    fn set_game_words(&mut self) {
        let mut document = self.document.inner_mut();
        let Some(node) = document.get_element_by_id("game") else { return };
        let words = self.game.words();
        if words != self.game_words {
            document
                .mutate()
                .set_inner_html(node, &format!("<div class=\"row\">{words}</div><div class=\"field\"></div>"));
            self.game_words = words;
        }
    }

    pub fn animating(&self) -> bool {
        self.game.moving() || self.document.inner().is_animating()
    }

    /// Whether something travels now, and not only the spinner turns.
    pub fn moving(&self) -> bool {
        self.game.moving() || self.moves_until.is_some_and(|until| Instant::now() < until)
    }

    pub fn paint(&mut self, scene: &mut impl PaintScene, width: u32, height: u32) {
        blitz_paint::paint_scene(scene, &mut self.document.inner_mut(), 1.0, width, height, 0, 0);
        self.game.paint(scene);
    }

    fn now(&self) -> Timestamp {
        Timestamp::from_duration(self.started.elapsed())
    }
}

enum Mark {
    Stale,
    /// Someone is using the keyboard, so the page shows where its focus is.
    Keys,
}

fn viewport((width, height): (u32, u32)) -> Viewport {
    Viewport::new(width, height, 1.0, ColorScheme::Dark)
}

fn parse(html: &str, feed: &Arc<Feed>, window: &Arc<Window>, size: (u32, u32)) -> HtmlDocument {
    HtmlDocument::from_markup(
        html,
        DocumentConfig {
            base_url: Some(feed.home.to_string()),
            viewport: Some(viewport(size)),
            navigation_provider: Some(feed.clone()),
            shell_provider: Some(window.clone()),
            net_provider: Some(Arc::new(fetch::Files)),
            html_parser_provider: Some(Arc::new(HtmlProvider)),
            ..Default::default()
        },
    )
}

/// The one part of the page that scrolls.
fn main(document: &BaseDocument) -> Option<NodeId> {
    document.query_selector("main").ok().flatten()
}

/// Where the page has room for the game.
fn field(document: &BaseDocument) -> Option<Rect> {
    let node = document.get_node(document.query_selector("#game .field").ok()??)?;
    let (at, size) = (node.absolute_position(0., 0.), node.final_layout().size);
    Some(Rect::from_origin_size((at.x as f64, at.y as f64), (size.width as f64, size.height as f64)))
}

fn focused_link(document: &BaseDocument) -> Option<String> {
    let node = document.get_node(document.get_focussed_node_id()?)?;
    node.attr(local_name!("href")).map(String::from)
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::{
        io::{BufRead, BufReader, Write},
        net::TcpListener,
    };

    #[test]
    fn a_page_comes_apart_around_its_content() {
        let page = "<head>css</head><body>\n<div id=\"root\">\n<div>a</div>\n</div>\n</body>";
        assert_eq!(split(page), Some(("<head>css</head><body>\n", "\n<div>a</div>\n")));
        assert_eq!(split("<p>not the agent's page</p>"), None);
    }

    fn at(time: &str, link: &str) -> String {
        format!(
            "<html><body><div id=\"root\"><p>It is <span class=\"tick\">{time}</span></p><main><a href=\"/\">{link}</a></main></div></body></html>"
        )
    }

    fn found(page: &Page, selector: &str) -> (NodeId, String) {
        let document = page.document.inner();
        let node = document.query_selector(selector).unwrap().unwrap();
        (node, document.get_node(node).unwrap().text_content())
    }

    /// A tap begins and ends on the same element, so a second passing must not replace it.
    #[test]
    fn a_passing_second_leaves_the_rest_of_the_page_alone() {
        let home = Url::parse("http://127.0.0.1:1/").unwrap();
        let mut page = Page::new(home.clone(), &at("01:00:01", "Apps"));
        let link = found(&page, "a");
        page.replace(home.clone(), &at("01:00:02", "Apps"));
        assert_eq!(found(&page, ".tick").1, "01:00:02");
        assert_eq!(found(&page, "a"), link);
        page.replace(home, &at("01:00:03", "Storage"));
        assert_eq!(found(&page, ".tick").1, "01:00:03");
        assert_eq!(found(&page, "a").1, "Storage");
    }

    /// How wide the bar is now, of 100.
    fn width(page: &mut Page) -> f32 {
        page.lay_out(Waker::noop());
        let document = page.document.inner();
        let bar = document.query_selector(".bar i").unwrap().unwrap();
        document.get_node(bar).unwrap().final_layout().size.width
    }

    /// Whether only its number changed or the page around it too, a bar never jumps.
    #[test]
    fn a_bar_glides_to_its_new_width() {
        let with = |percent: u32, words: &str| {
            format!(
                "<html><head><style>.bar {{ width: 100px }} .bar i {{ display: block; height: 9px; transition: width .6s linear }}</style></head><body><div id=\"root\"><p>{words}</p><div class=\"bar\"><i style=\"width:{percent}%\"></i></div></div></body></html>"
            )
        };
        let home = Url::parse("http://127.0.0.1:1/").unwrap();
        let mut page = Page::new(home.clone(), &with(20, "Ready"));
        assert_eq!(width(&mut page), 20.);
        for (percent, words, from) in [(80, "Ready", 20.), (10, "Not ready", 80.)] {
            page.replace(home.clone(), &with(percent, words));
            let start = width(&mut page);
            assert!((start - from).abs() < 15., "it jumped from {from} to {start}");
            assert!(page.moving() && page.animating());
            std::thread::sleep(Duration::from_millis(300));
            let halfway = width(&mut page);
            assert!(halfway > 11. && halfway < 79., "halfway it is at {halfway}");
            std::thread::sleep(Duration::from_millis(500));
            assert_eq!(width(&mut page), percent as f32);
            assert!(!page.moving() && !page.animating());
        }
        page.replace(home.join("/?tab=apps").unwrap(), &with(90, "Ready"));
        assert_eq!(width(&mut page), 90.); // another page's bar is another bar
    }

    /// Answers one request like the agent, and says what was asked.
    fn answer(agent: &TcpListener, pages: &[String]) -> (TcpStream, String) {
        let (mut line, _) = agent.accept().unwrap();
        let request: Vec<String> =
            BufReader::new(&line).lines().map(Result::unwrap).take_while(|l| !l.is_empty()).collect();
        write!(line, "HTTP/1.0 200 OK\r\n\r\n").unwrap();
        for page in pages {
            write!(line, "{page}\0").unwrap();
        }
        (line, request[0].clone())
    }

    fn arrives(feed: &Feed, expected: &str) {
        for _ in 0..500 {
            match &*feed.news.lock().unwrap() {
                Some(News::Page(from, page)) if format!("{from} {page}").ends_with(expected) => return,
                Some(News::Lost) if expected == "lost" => return,
                _ => {}
            }
            std::thread::sleep(Duration::from_millis(10));
        }
        panic!("never arrived: {expected}");
    }

    #[test]
    fn it_follows_one_connection_and_a_tap_changes_it_at_once() {
        let agent = TcpListener::bind("127.0.0.1:0").unwrap();
        let home = Url::parse(&format!("http://{}/", agent.local_addr().unwrap())).unwrap();
        let feed = Page::new(home.clone(), "").feed;
        let following = feed.clone();
        std::thread::spawn(move || following.follow());

        let (line, asked) = answer(&agent, &["one".into(), "two".into()]);
        assert_eq!(asked, "GET /live HTTP/1.0");
        arrives(&feed, "/ two");
        // The agent is silent now, so only the tap can end the wait.
        feed.go(home.join("/?tab=apps").unwrap());
        let (apps, asked) = answer(&agent, &["apps".into()]);
        assert_eq!(asked, "GET /live?tab=apps HTTP/1.0");
        arrives(&feed, "/?tab=apps apps");
        drop((line, apps));
        arrives(&feed, "lost");
        let _again = answer(&agent, &["back".into()]);
        arrives(&feed, "/?tab=apps back");
    }
}
