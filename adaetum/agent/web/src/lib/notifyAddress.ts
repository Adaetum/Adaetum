export type EmailDestination = {
  server: string;
  port: string;
  secure: boolean;
  username: string;
  password: string;
  from: string;
  to: string;
};

// Apprise mailto uses SMTP credentials in userinfo and recipients/sender in its query.
// Encode each component independently so reserved characters cannot change URL structure.
export function buildEmailAddress(email: EmailDestination): string {
  const scheme = email.secure ? "mailtos" : "mailto";
  const credentials = `${encodeURIComponent(email.username)}:${encodeURIComponent(email.password)}`;
  const server = email.server.trim();
  const port = email.port.trim();
  const host = port ? `${server}:${port}` : server;
  const query = new URLSearchParams({ to: email.to.trim(), from: email.from.trim() });
  return `${scheme}://${credentials}@${host}/?${query.toString()}`;
}
