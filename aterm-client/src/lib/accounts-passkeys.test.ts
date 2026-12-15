import { beforeEach, describe, expect, it, vi } from "vitest";
import { AccountsClient, AccountsError } from "./accounts";

const assertion = { id: "old", response: "assert" };
const attestation = { id: "new", response: "attest" };
vi.mock("./passkey", async (original) => ({
  ...(await original<typeof import("./passkey")>()),
  getCredential: vi.fn(async () => assertion),
  createCredential: vi.fn(async () => attestation),
}));
const { getCredential, createCredential } = await import("./passkey");

const session = { access_token: "tok", expires_in: 600, refresh_token: "r1", account_id: "acct_1", name: "kai" };

/** Accounts answering a queue of replies, and every request it was sent. */
function server(...answers: [number, object][]) {
  const sent: { method: string; path: string; auth: string | null; body: Record<string, unknown> }[] = [];
  const fetchFake = vi.fn(async (url: string | URL | Request, init?: RequestInit) => {
    sent.push({ method: String(init?.method), path: new URL(String(url)).pathname, auth: new Headers(init?.headers).get("authorization"), body: init?.body ? JSON.parse(String(init.body)) : {} });
    const [status, json] = answers.shift() ?? [200, {}];
    return new Response(status === 204 ? null : JSON.stringify(json), { status });
  }) as unknown as typeof fetch;
  return { sent, fetch: fetchFake };
}

async function signedIn(...answers: [number, object][]) {
  const accounts = server([200, session], ...answers);
  const client = new AccountsClient({ baseUrl: "https://accounts.example", fetch: accounts.fetch });
  await client.handoff("code", "verifier");
  accounts.sent.length = 0;
  return { client, sent: accounts.sent };
}

beforeEach(() => vi.clearAllMocks());

describe("passkeys on an account", () => {
  it("lists them with a name and a date when there is one", async () => {
    const { client, sent } = await signedIn([200, { credentials: [{ id: "a", label: "Firefox", created: 1_800_000_000, transports: ["internal"], backup_eligible: true, backup_state: true }, { id: "b" }] }]);
    const { passkeys: list, googleLinked } = await client.passkeys();
    expect(googleLinked).toBe(false);
    expect(sent[0]).toMatchObject({ method: "GET", path: "/v1/auth/credentials", auth: "Bearer tok" });
    expect(list[0]).toEqual({ id: "a", label: "Firefox", created: 1_800_000_000, transports: ["internal"], backupEligible: true, backupState: true });
    expect(list[1]).toEqual({ id: "b", label: "Passkey", transports: [], backupEligible: false, backupState: false });
  });

  it("reads google_linked from the list", async () => {
    const { client } = await signedIn([200, { credentials: [], google_linked: true }]);
    expect((await client.passkeys()).googleLinked).toBe(true);
  });

  it("trades one touch on an existing passkey for a code", async () => {
    const { client, sent } = await signedIn([200, { ceremony: "c1", options: { publicKey: {} } }], [200, { grant: "ABCDE-FGHJK", expires_in: 120 }]);
    expect(await client.passkeyCode()).toEqual({ code: "ABCDE-FGHJK", expiresIn: 120 });
    expect(sent.map((each) => each.path)).toEqual(["/v1/auth/credentials/grant/begin", "/v1/auth/credentials/grant/finish"]);
    expect(sent.every((each) => each.auth === "Bearer tok")).toBe(true);
    expect(sent[1]!.body).toEqual({ ceremony: "c1", credential: assertion });
    expect(getCredential).toHaveBeenCalledTimes(1);
  });

  it("adds a passkey with a code and no session, then makes none", async () => {
    const { client, sent } = await signedIn([200, { ceremony: "c2", options: { publicKey: {} } }], [200, { credential: { id: "new", label: "Chrome", created: 1_800_000_100 } }]);
    const made = await client.addPasskey("ABCDE-FGHJK", "Chrome");
    expect(sent.map((each) => each.path)).toEqual(["/v1/auth/credentials/begin", "/v1/auth/credentials/finish"]);
    expect(sent.every((each) => each.auth === null), "the add routes carry no bearer").toBe(true);
    expect(sent[0]!.body).toEqual({ grant: "ABCDE-FGHJK", label: "Chrome" });
    expect(sent[1]!.body).toEqual({ ceremony: "c2", credential: attestation });
    expect(made).toMatchObject({ id: "new", label: "Chrome" });
    expect(createCredential).toHaveBeenCalledTimes(1);
  });

  it("leaves the label out when none is given", async () => {
    const { client, sent } = await signedIn([200, { ceremony: "c2", options: { publicKey: {} } }], [200, { credential: { id: "new" } }]);
    await client.addPasskey("ABCDE-FGHJK");
    expect(sent[0]!.body).toEqual({ grant: "ABCDE-FGHJK" });
  });

  it("spends the code at the first attempt, so a refused code stops before any prompt", async () => {
    const { client } = await signedIn([400, { error: "code_invalid", message: "no" }]);
    await expect(client.addPasskey("WRONG-WRONGX")).rejects.toMatchObject({ code: "code_invalid", status: 400 });
    expect(createCredential).not.toHaveBeenCalled();
  });

  it("removes one by id, encoded, with the bearer", async () => {
    const { client, sent } = await signedIn([204, {}]);
    await client.removePasskey("a/b+c");
    expect(sent[0]).toMatchObject({ method: "DELETE", path: "/v1/auth/credentials/a%2Fb%2Bc", auth: "Bearer tok" });
  });

  it("reports a refused removal as forbidden", async () => {
    const { client } = await signedIn([403, { error: "forbidden", message: "last" }]);
    await expect(client.removePasskey("a")).rejects.toBeInstanceOf(AccountsError);
  });

  it("names the accounts origin a code is read at", async () => {
    const { client } = await signedIn();
    expect(client.origin).toBe("https://accounts.example");
  });
});

describe("page dismissals on an account", () => {
  const away = { pageId: "pg_1", at: 1_800_000_000_000, dismissed: true };

  it("reads the set with a GET, and merges some with a POST that returns the whole set", async () => {
    const { client, sent } = await signedIn([200, { dismissals: [away] }], [200, { dismissals: [away, { ...away, pageId: "pg_2" }] }]);
    expect(await client.pageDismissals()).toEqual([away]);
    expect(await client.pageDismissals([{ ...away, pageId: "pg_2" }])).toHaveLength(2);
    expect(sent[0]).toMatchObject({ method: "GET", path: "/v1/page-dismissals", auth: "Bearer tok" });
    expect(sent[1]).toMatchObject({ method: "POST", path: "/v1/page-dismissals", auth: "Bearer tok" });
    expect(sent[1]!.body).toEqual({ decisions: [{ ...away, pageId: "pg_2" }] });
  });

  it("surfaces a 404 as a refusal the caller can read", async () => {
    const { client } = await signedIn([404, { error: "not_found", message: "no" }]);
    await expect(client.pageDismissals()).rejects.toMatchObject({ status: 404 });
  });
});
