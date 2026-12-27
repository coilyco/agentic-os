// What a brokered channel asks of accounts and the broker: a ticket for each dial and an
// unlock token for each welcome (references/treehouse-broker.md, "The client").
import { AccountsError, type AccountsClient } from "./accounts";
import type { BrokerClient } from "./broker";
import type { Brokered } from "./daemon-host";

export function brokeredFor(accounts: Pick<AccountsClient, "unlockBySession" | "unlockByPasskey" | "restored">, broker: Pick<BrokerClient, "connect">, daemonId: string): Brokered {
  return {
    dial: async () => (await broker.connect(daemonId)).url,
    unlock: async (id, nonce) => {
      try {
        return (await accounts.unlockBySession(id, nonce)).token;
      } catch (error) {
        // A restored session runs no ceremony: the app's origin is outside the RP ID.
        if (error instanceof AccountsError && error.code === "forbidden" && accounts.restored) throw new AccountsError("forbidden", "Sign in once to type.", 403);
        // A session no longer user-verified is refused, and a fresh passkey answers it.
        if (error instanceof AccountsError && error.code === "forbidden") return (await accounts.unlockByPasskey(id, nonce)).token;
        throw error;
      }
    },
  };
}
