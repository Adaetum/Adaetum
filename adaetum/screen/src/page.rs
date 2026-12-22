//! The agent's page: following it as it changes, and what Blitz leaves to the program around it.
use crate::{fetch, wake};
use anyrender::PaintScene;
use blitz_dom::{BaseDocument, Document, DocumentConfig, NodeId, local_name, ns};
use blitz_html::{HtmlDocument, HtmlProvider};
use blitz_traits::{
    events::{UiEvent, UiEventData},
    navigation::{NavigationOptions, NavigationProvider},
    shell::{ColorScheme, ShellProvider, Viewport},
    time::Timestamp,
};
use keyboard_types::{Key, NamedKey};
use std::{
    sync::{
        Arc, Condvar, Mutex,
        atomic::{AtomicBool, Ordering},
    },
    task::{Context, Waker},
    time::{Duration, Instant},
};
use url::Url;

/// How often the agent is asked for the page.
const ASK: Duration = Duration::from_secs(3);
/// Someone may open another tab and walk away; the wall goes back to the first one.
const WALKED_AWAY: Duration = Duration::from_secs(120);

enum News {
    Page(String),
    /// The agent stopped answering.
    Lost,
}

/// Which page is wanted, and the newest answer. Shared with the thread that asks.
struct Feed {
    home: Url,
    wanted: Mutex<Url>,
    asked_for_another: Condvar,
    touched: Mutex<Instant>,
    news: Mutex<Option<News>>,
}

impl Feed {
    fn go(&self, to: Url) {
        if to.origin() == self.home.origin() {
            *self.wanted.lock().unwrap() = to;
            self.asked_for_another.notify_all();
        }
    }

    /// Asks every few seconds, or at once after a tap, and wakes the program only for a page
    /// that is not the same as the last.
    fn follow(&self, mut last: Option<String>) {
        let mut asked = self.home.clone();
        loop {
            let wanted = self.wanted.lock().unwrap();
            let mut wanted = self.asked_for_another.wait_timeout_while(wanted, ASK, |w| *w == asked).unwrap().0;
            if self.touched.lock().unwrap().elapsed() > WALKED_AWAY {
                *wanted = self.home.clone();
            }
            asked = wanted.clone();
            drop(wanted);
            let news = match fetch::get(&asked) {
                Ok(bytes) => {
                    let page = String::from_utf8_lossy(&bytes).into_owned();
                    if last.as_ref() == Some(&page) {
                        continue;
                    }
                    last = Some(page.clone());
                    News::Page(page)
                }
                Err(e) => {
                    if last.is_none() {
                        continue; // already said
                    }
                    eprintln!("the agent does not answer: {e}");
                    last = None;
                    News::Lost
                }
            };
            *self.news.lock().unwrap() = Some(news);
            wake::poke();
        }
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
    /// Where the content on the screen is from.
    from: Url,
    size: (u32, u32),
    started: Instant,
}

/// The agent's page in two: what is around the content, and the content of #root.
fn split(page: &str) -> Option<(&str, &str)> {
    let (head, rest) = page.split_once("<div id=\"root\">")?;
    let end = rest.rfind("</div>")?;
    Some((head, &rest[..end]))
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
        let feed = Arc::new(Feed {
            wanted: Mutex::new(home.clone()),
            asked_for_another: Condvar::new(),
            touched: Mutex::new(Instant::now()),
            news: Mutex::new(None),
            home: home.clone(),
        });
        let window = Arc::new(Window::default());
        let size = (1920, 1080);
        let page = Page {
            document: parse(&html, &feed, &window, size),
            head: split(&html).map(|(head, _)| head.to_string()).unwrap_or_default(),
            window,
            from: home,
            size,
            started: Instant::now(),
            feed: feed.clone(),
        };
        std::thread::spawn(move || feed.follow(Some(html)));
        page
    }

    /// Takes in what arrived, and says whether the page has to be drawn again.
    pub fn poll(&mut self, context: Context) -> bool {
        let news = self.feed.news.lock().unwrap().take();
        let arrived = news.is_some();
        match news {
            Some(News::Page(html)) => self.replace(&html),
            Some(News::Lost) => self.mark(Mark::Stale, true),
            None => {}
        }
        self.document.poll(Some(context)) | self.window.0.swap(false, Ordering::SeqCst) | arrived
    }

    fn replace(&mut self, html: &str) {
        let Some((head, content)) = split(html) else {
            eprintln!("the agent sent a page without #root");
            return;
        };
        let now_from = self.feed.wanted.lock().unwrap().clone();
        let same_page = now_from == self.from;
        self.from = now_from;
        if head != self.head {
            // An updated agent brought a new design. Only a new document reads a new head.
            self.head = head.to_string();
            self.document = parse(html, &self.feed, &self.window, self.size);
            return;
        }
        let mut document = self.document.inner_mut();
        let Some(root) = document.get_element_by_id("root") else { return };
        // New content is new elements, so where the reader was has to be carried over: how far
        // they scrolled, unless they opened another tab, and which link the keyboard is on.
        let scrolled =
            main(&document).filter(|_| same_page).and_then(|n| document.get_node(n)).map(|node| *node.scroll_offset());
        let focused = focused_link(&document);
        document.mutate().set_inner_html(root, content);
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
                // Blitz moves the focus with Tab but leaves following the link to us.
                if key.key == Key::Named(NamedKey::Enter) {
                    let link = focused_link(&self.document.inner());
                    if let Some(to) = link.and_then(|link| self.feed.home.join(&link).ok()) {
                        self.feed.go(to);
                        return;
                    }
                }
            }
            UiEventData::PointerDown(_) => self.mark(Mark::Keys, false),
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
        let now = self.now();
        self.document.resolve_and_settle(now, Some(waker));
    }

    pub fn animating(&self) -> bool {
        self.document.inner().is_animating()
    }

    pub fn paint(&mut self, scene: &mut impl PaintScene, width: u32, height: u32) {
        blitz_paint::paint_scene(scene, &mut self.document.inner_mut(), 1.0, width, height, 0, 0);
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

fn focused_link(document: &BaseDocument) -> Option<String> {
    let node = document.get_node(document.get_focussed_node_id()?)?;
    node.attr(local_name!("href")).map(String::from)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_page_comes_apart_around_its_content() {
        let page = "<head>css</head><body>\n<div id=\"root\">\n<div>a</div>\n</div>\n</body>";
        assert_eq!(split(page), Some(("<head>css</head><body>\n", "\n<div>a</div>\n")));
        assert_eq!(split("<p>not the agent's page</p>"), None);
    }
}
