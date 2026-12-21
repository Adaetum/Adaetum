export interface AddressCheck {
  host: string;
  vantage: "cluster";
  checkedAt: string;
  dns: { addresses?: string[]; error?: string };
  reachable: { ok: boolean; status?: number; error?: string };
  certificate: { names?: string[]; issuer?: string; notAfter?: string; daysLeft?: number; matchesHost: boolean; trusted: boolean; privateOrSelfSigned: boolean; error?: string };
}

export async function checkAddress(host: string): Promise<AddressCheck> {
  const response = await authedFetch(`/api/v1/address-check?${new URLSearchParams({ host })}`, { credentials: "omit" });
  if (!response.ok) throw Object.assign(new Error(await response.text()), { status: response.status });
  return response.json() as Promise<AddressCheck>;
}
import { authedFetch } from "./auth";

