import type { AuthState } from "../../lib/session";

interface LoginView {
  accounts: boolean;
  firstOwner: boolean;
  accountSignIn: boolean;
  token: boolean;
  toggle: boolean;
}

// loginView decides which forms the Login screen shows from what the agent offers
// (state is null until the agent has answered) and whether the operator chose the token.
export function loginView(state: AuthState | null, useToken: boolean): LoginView {
  const accounts = Boolean(state?.enabled && !state.unavailable);
  const setup = Boolean(state?.needsSetup);
  const hasAccounts = Boolean(state?.hasAccounts);
  const replicaWithoutAccounts = state?.mode === "replica" && !hasAccounts;
  return {
    accounts,
    firstOwner: accounts && setup,
    accountSignIn: accounts && !setup && hasAccounts && !useToken,
    token: !state || !accounts || useToken || replicaWithoutAccounts,
    toggle: accounts && hasAccounts && !setup,
  };
}
