import { useSyncExternalStore } from "react";
import { trackBusy } from "./busy";

// Access to the agent. When an agent is reachable from the network it requires an
// access token on every API call (see cmd/adaetum-agent/exposure.go); the page
// itself is public static files with no host data in them. When the agent is only
// reachable from the machine itself it asks for nothing, and this module stays out
// of the way: the login screen appears only if the agent answers 401.

// The token lives in sessionStorage: it survives a reload but not closing the
// tab, and is never written anywhere that outlives the session. It is deliberately
// not a cookie, so no other site can make the browser send it. Storage can be
// blocked, so every access is guarded, and the value is also held in memory so the
// page works without it. It is one shared value with subscribers, so every part of
// the UI always agrees on it.
//
// Decision (do not reopen without a new threat): scanners flag web storage for auth
// tokens because script injected into the page could read it. Accepted here. This UI
// is only reachable from the machine itself, serves static files with no host data
// and renders no third-party content, and the token is tab-scoped. An HttpOnly cookie
// would need a login endpoint, CSRF protection (the thing this design avoids) and
// HTTPS, since Secure cookies are not sent over plain HTTP.
const TOKEN_KEY = "adaetum.agentToken";
let memoryToken = "";
const listeners = new Set<() => void>();
const AUTH_REQUIRED_EVENT = "adaetum-auth-required";

export function subscribeAuthRequired(listener: () => void): () => void {
  window.addEventListener(AUTH_REQUIRED_EVENT, listener);
  return () => window.removeEventListener(AUTH_REQUIRED_EVENT, listener);
}

export const tokenStore = {
  get(): string {
    try {
      return window.sessionStorage.getItem(TOKEN_KEY) ?? memoryToken;
    } catch {
      return memoryToken;
    }
  },
  set(token: string) {
    memoryToken = token;
    try {
      if (token) window.sessionStorage.setItem(TOKEN_KEY, token);
      else window.sessionStorage.removeItem(TOKEN_KEY);
    } catch {
      /* the token is still held in memory for this page */
    }
    listeners.forEach((notify) => notify());
  },
  subscribe(listener: () => void): () => void {
    listeners.add(listener);
    return () => listeners.delete(listener);
  },
};

// useToken re-renders when the token is set or cleared.
export function useToken(): string {
  return useSyncExternalStore(tokenStore.subscribe, tokenStore.get, () => "");
}

// AuthRequiredError means the agent wants a token (or did not accept the one sent).
export class AuthRequiredError extends Error {
  constructor() {
    super("This agent needs an access token.");
  }
}

// authedFetch sends the token, when there is one, and turns a 401 into
// AuthRequiredError so the app can show the sign-in screen instead of an error.
//
// Every call counts toward the global throbber unless it is `quiet`, which background
// polling must be so the throbber only ever means "you are waiting on this".
export async function authedFetch(input: string, init: RequestInit & { quiet?: boolean } = {}): Promise<Response> {
  const { quiet, ...request } = init;
  const headers = new Headers(request.headers);
  const token = tokenStore.get();
  if (token) headers.set("Authorization", `Bearer ${token}`);
  const sent = fetch(input, { ...request, headers });
  const response = await (quiet ? sent : trackBusy(sent));
  if (response.status === 401) {
    window.dispatchEvent(new Event(AUTH_REQUIRED_EVENT));
    throw new AuthRequiredError();
  }
  return response;
}
