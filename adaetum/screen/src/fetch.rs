//! Fetching from the agent on this machine, and from nowhere else.
use blitz_traits::net::{Bytes, NetHandler, NetProvider, Request};
use std::{
    io::{self, BufRead, BufReader, Read, Write},
    net::TcpStream,
    time::Duration,
};
use url::Url;

/// More than any page of the agent's; a wrong answer must not fill the memory.
const LARGEST: u64 = 8 * 1024 * 1024;

pub fn is_this_machine(url: &Url) -> bool {
    url.scheme() == "http" && matches!(url.host_str(), Some("127.0.0.1" | "localhost"))
}

fn ask(url: &Url) -> io::Result<TcpStream> {
    if !is_this_machine(url) {
        return Err(io::Error::new(io::ErrorKind::PermissionDenied, "not this machine's agent"));
    }
    let (host, port) = (url.host_str().unwrap_or_default(), url.port().unwrap_or(80));
    let mut agent = TcpStream::connect((host, port))?;
    agent.set_read_timeout(Some(Duration::from_secs(10)))?;
    agent.set_write_timeout(Some(Duration::from_secs(10)))?;
    let path = &url[url::Position::BeforePath..url::Position::AfterQuery];
    // HTTP/1.0: the answer is everything until the agent closes the connection.
    write!(agent, "GET {path} HTTP/1.0\r\nHost: {host}:{port}\r\n\r\n")?;
    Ok(agent)
}

pub fn get(url: &Url) -> io::Result<Vec<u8>> {
    let mut answer = Vec::new();
    ask(url)?.take(LARGEST).read_to_end(&mut answer)?;
    body(answer)
}

/// One connection the agent keeps sending the page on, with a zero byte after each. It sends
/// every second, so ten seconds of silence is an error here like any other.
pub struct Live(BufReader<TcpStream>);

impl Live {
    pub fn open(url: &Url) -> io::Result<Live> {
        let mut answer = BufReader::new(ask(url)?);
        let mut head = Vec::new();
        while !head.ends_with(b"\r\n\r\n") {
            if answer.by_ref().take(LARGEST - head.len() as u64).read_until(b'\n', &mut head)? == 0 {
                break;
            }
        }
        body(head)?;
        Ok(Live(answer))
    }

    /// The same connection, for another thread to end the wait in `next`.
    pub fn line(&self) -> io::Result<TcpStream> {
        self.0.get_ref().try_clone()
    }

    pub fn next(&mut self) -> io::Result<String> {
        let mut page = Vec::new();
        self.0.by_ref().take(LARGEST).read_until(0, &mut page)?;
        if page.pop() != Some(0) {
            return Err(io::Error::new(io::ErrorKind::UnexpectedEof, "it ended the connection"));
        }
        Ok(String::from_utf8_lossy(&page).into_owned())
    }
}

fn body(mut answer: Vec<u8>) -> io::Result<Vec<u8>> {
    let end = answer.windows(4).position(|w| w == b"\r\n\r\n").ok_or(io::ErrorKind::InvalidData)?;
    if answer.get(8..12) != Some(b" 200") {
        return Err(io::Error::other("the agent answered with an error"));
    }
    answer.drain(..end + 4);
    Ok(answer)
}

/// How the page gets its stylesheet and font.
pub struct Files;

impl NetProvider for Files {
    fn fetch(&self, _: usize, request: Request, handler: Box<dyn NetHandler>) {
        std::thread::spawn(move || {
            let name = request.url.to_string();
            match get(&request.url) {
                Ok(bytes) => handler.bytes(name, Bytes::from(bytes)),
                Err(e) => {
                    eprintln!("{name}: {e}");
                    handler.error(name, e.to_string());
                }
            }
            crate::wake::poke();
        });
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn it_asks_only_this_machine() {
        for (address, allowed) in [
            ("http://127.0.0.1:28480/", true),
            ("http://localhost:28480/", true),
            ("http://127.0.0.1.example.com/", false),
            ("http://10.0.0.5/", false),
            ("https://127.0.0.1/", false),
            ("file:///etc/shadow", false),
        ] {
            let url = address.parse().unwrap();
            assert_eq!(is_this_machine(&url), allowed, "{address}");
            assert!(allowed || get(&url).is_err());
        }
    }

    #[test]
    fn only_a_good_answer_has_a_body() {
        assert_eq!(body(b"HTTP/1.0 200 OK\r\nA: b\r\n\r\npage".to_vec()).unwrap(), b"page");
        assert!(body(b"HTTP/1.0 403 Forbidden\r\n\r\nno".to_vec()).is_err());
        assert!(body(b"HTTP/1.0 200 OK\r\nA: b".to_vec()).is_err());
        assert!(body(Vec::new()).is_err());
    }
}
