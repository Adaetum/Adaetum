export interface ErrorText {
  message: string;
  technicalDetail?: string;
}

// Keep server-provided text out of the main message: it may contain implementation
// details. Preserve it only for an explicit, collapsed technical disclosure.
export function errorText(error: unknown): ErrorText {
  const value = error as { status?: unknown; body?: unknown; message?: unknown } | null;
  const status = typeof value?.status === "number" ? value.status : (() => {
    const statusSource = typeof error === "string" ? error : typeof value?.message === "string" ? value.message : "";
    const match = statusSource.match(/(?:HTTP\s*)?(\d{3})\b/i);
    return match ? Number(match[1]) : undefined;
  })();
  const body = typeof value?.body === "string" ? value.body : undefined;
  const detail = body || (typeof value?.message === "string" ? value.message : error instanceof Error ? error.message : String(error));
  let message: string;
  if (status === 401 || /access token|sign in first|sign-in ended/i.test(detail)) message = "Your sign-in ended. Sign in again.";
  else if (status === 403) message = "You don't have permission to do this. Ask an owner.";
  else if (status === 404) message = "That could not be found.";
  else if (status === 409) message = "This conflicts with the current state. Refresh and try again.";
  else if (status === 429) message = "Too many requests. Wait a moment and try again.";
  else if (status !== undefined && status >= 500) message = "The agent had a problem. Try again; if it keeps happening, tell an admin.";
  else if (/network|fetch|offline|timeout|timed out|failed to fetch/i.test(detail)) message = "Can't reach this server. Check your connection and try again.";
  else message = "Something went wrong. Try again.";
  return { message, technicalDetail: detail && detail !== message ? detail : undefined };
}
