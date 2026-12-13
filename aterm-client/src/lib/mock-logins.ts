import type { OperatorLogin } from "./operator-logins";
import type { HostEvent, OperatorLoginChannel } from "./protocol";

// The dev host's sign-in cards: `?logins=1` lists a waiting AWS and gcloud login, and no
// real login runs. A code of `wrong` shows the failure.
export function mockLogins(search: string, emit: (event: HostEvent) => void): OperatorLoginChannel | undefined {
  if (new URLSearchParams(search).get("logins") !== "1") return undefined;
  const base = { userCode: "", needsCode: false, error: "", seat: "", state: "waiting" as const };
  let list: OperatorLogin[] = [
    { ...base, id: "aws1", provider: "aws", title: "AWS", url: "https://example.awsapps.com/start/#/device?user_code=WXYZ-QRST", userCode: "WXYZ-QRST" },
    { ...base, id: "gc1", provider: "gcloud", title: "Google Cloud", url: "https://accounts.google.com/o/oauth2/auth?mock=1", needsCode: true },
  ];
  const move = (id: string, change: Partial<OperatorLogin>): void => {
    list = list.map((each) => (each.id === id ? { ...each, ...change } : each));
    emit({ type: "operator_logins", logins: list });
  };
  return {
    list: async () => list,
    code: async (id, code) => move(id, code === "wrong" ? { state: "failed", url: "", error: "the sign-in command failed: ERROR: invalid_grant" } : { state: "done", url: "" }),
    cancel: async (id) => move(id, { state: "failed", url: "", error: "cancelled" }),
  };
}
