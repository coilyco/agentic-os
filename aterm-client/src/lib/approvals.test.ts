import { describe, expect, it } from "vitest";
import { approvalIdOfTag, kindWords, parseApprovals, parseChoice, pickSigner, timeLeft } from "./approvals";

describe("approvals", () => {
  it("keeps whole rows, drops partial ones, and asks the soonest to expire first", () => {
    const rows = parseApprovals([
      { id: "b", kind: "passkey-enroll", what: "mint a code", host: "mac", asker: "Imp", expires: "2026-11-29T19:05:00Z" },
      { id: "a", kind: "passkey-enroll", what: "mint a code", host: "mac", asker: "Imp", expires: "2026-11-29T19:01:00Z" },
      { id: "c", kind: "passkey-enroll", what: "", host: "mac", asker: "Imp", expires: "2026-11-29T19:01:00Z" },
      { id: "d", kind: "passkey-enroll", what: "x", host: "mac", asker: "Imp", expires: "soon" },
      null,
    ]);
    expect(rows.map((row) => row.id)).toEqual(["a", "b"]);
    expect(parseApprovals(undefined)).toEqual([]);
  });

  it("reads the id from a push tag and nothing else", () => {
    expect(approvalIdOfTag("treehouse-approval-3fa9")).toBe("3fa9");
    expect(approvalIdOfTag("treehouse-approval-")).toBeNull();
    expect(approvalIdOfTag("seat-imp")).toBeNull();
    expect(approvalIdOfTag(7)).toBeNull();
  });

  it("takes only the two choices", () => {
    expect(parseChoice("approve")).toBe("approve");
    expect(parseChoice("deny")).toBe("deny");
    expect(parseChoice("yes")).toBeNull();
  });

  it("says the time left, and Expired at zero", () => {
    expect(timeLeft(250_000, 0)).toBe("4m 10s left");
    expect(timeLeft(40_000, 0)).toBe("40s left");
    expect(timeLeft(0, 0)).toBe("Expired");
    expect(kindWords("passkey-enroll")).toBe("passkey enroll");
  });

  it("signs with the app's key first, then a usable passkey the daemon offered", () => {
    expect(pickSigner({ deviceKey: true, passkeyOffered: true, passkeyUsable: true })).toBe("device-key");
    expect(pickSigner({ deviceKey: false, passkeyOffered: true, passkeyUsable: true })).toBe("passkey");
    expect(pickSigner({ deviceKey: false, passkeyOffered: true, passkeyUsable: false })).toBeNull();
    expect(pickSigner({ deviceKey: false, passkeyOffered: false, passkeyUsable: true })).toBeNull();
  });
});
