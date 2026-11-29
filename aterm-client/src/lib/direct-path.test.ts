import { describe, expect, it } from "vitest";
import { directCandidate } from "./direct-path";

describe("the direct path to a tailnet host (COI-4031)", () => {
  it("is the daemon's own port for a bare tailnet name on Serve", () => {
    expect(directCandidate("wss://mac.tail0.ts.net/")).toBe("wss://mac.tail0.ts.net:7419/");
  });

  it("is nothing for a host that already names a port, loopback, an address, or plain ws", () => {
    expect(directCandidate("wss://mac.tail0.ts.net:7419/")).toBeNull();
    expect(directCandidate("wss://mac.tail0.ts.net:8443/")).toBeNull();
    expect(directCandidate("ws://localhost:7419/")).toBeNull();
    expect(directCandidate("wss://localhost/")).toBeNull();
    expect(directCandidate("wss://100.64.0.1/")).toBeNull();
    expect(directCandidate("ws://mac.tail0.ts.net/")).toBeNull();
    expect(directCandidate("wss://mac/")).toBeNull();
    expect(directCandidate("not a url")).toBeNull();
  });
});
