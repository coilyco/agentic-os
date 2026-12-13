// Where an app rests its refresh token: the Keychain or Keystore, through the device key
// plugin (references/kept-session.md). A browser page keeps none.
import type { Core } from "./native-notify";

export interface TokenStore {
  read(): Promise<string | null>;
  write(token: string): Promise<void>;
  clear(): Promise<void>;
}

const COMMAND = "plugin:devicekey|";

/** A store that cannot answer reads as empty, so the person signs in as before. */
export function nativeTokenStore(core: Core): TokenStore {
  const quietly = (command: string, args?: unknown) => core.invoke(COMMAND + command, args).catch(() => null);
  return {
    read: async () => {
      const reply = (await quietly("session_read")) as { value?: unknown } | null;
      return typeof reply?.value === "string" && reply.value ? reply.value : null;
    },
    write: async (token) => void (await quietly("session_write", { value: token })),
    clear: async () => void (await quietly("session_clear")),
  };
}
