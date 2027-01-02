import { describe, expect, it } from "vitest";
import type { PushStatus } from "./protocol";
import { brokerWords, reaches, sinceWords, testReachedNothing, testWords, webPushWords } from "./push-words";

const NOW = Date.UTC(2027, 0, 2, 20, 0, 0);
const status = (over: Partial<PushStatus> = {}): PushStatus => ({ webPush: true, subscriptions: 1, lastOk: NOW - 3 * 3600_000, broker: "sent", questionText: false, ...over });

describe("sinceWords", () => {
  it("says none yet for a host never sent through", () => expect(sinceWords(null, NOW)).toBe("none yet"));
  it("reads minutes, hours and days", () => {
    expect(sinceWords(NOW - 20_000, NOW)).toBe("just now");
    expect(sinceWords(NOW - 10 * 60_000, NOW)).toBe("10 min ago");
    expect(sinceWords(NOW - 3 * 3600_000, NOW)).toBe("3 h ago");
    expect(sinceWords(NOW - 3 * 86_400_000, NOW)).toBe("3 days ago");
  });
});

describe("what a host says", () => {
  it("names a host with no push key, ahead of any count", () => {
    expect(webPushWords(status({ webPush: false, subscriptions: 0 }), NOW)).toContain("no push key");
  });
  it("names a host nothing is subscribed to", () => expect(webPushWords(status({ subscriptions: 0, lastOk: null }), NOW)).toBe("No browser is subscribed to this host."));
  it("counts the browsers and dates the last delivery", () => {
    expect(webPushWords(status(), NOW)).toBe("1 browser subscribed. Last delivery 3 h ago.");
    expect(webPushWords(status({ subscriptions: 2, lastOk: null }), NOW)).toBe("2 browsers subscribed. Last delivery none yet.");
  });
  it("words each broker state apart", () => {
    const words = ["sent", "no_link", "unsupported", "off"].map(brokerWords);
    expect(new Set(words).size).toBe(4);
    expect(brokerWords("no_link")).toContain("down");
  });
  it("can send by a subscribed browser or by a live broker link, and by neither it cannot", () => {
    expect(reaches(status({ broker: "off" }))).toBe(true);
    expect(reaches(status({ subscriptions: 0, broker: "sent" }))).toBe(true);
    expect(reaches(status({ subscriptions: 0, broker: "no_link" }))).toBe(false);
    expect(reaches(status({ webPush: false, subscriptions: 0, broker: "off" }))).toBe(false);
  });
});

describe("a test push", () => {
  it("reports each leg", () => {
    expect(testWords({ broker: "sent", push: { state: "settled", tried: 2, accepted: 1 } })).toBe("Broker: handed to the broker. Web Push: taken by 1 of 2.");
    expect(testWords({ broker: "no_link", push: { state: "no_subscriptions", tried: 0, accepted: 0 } })).toBe("Broker: not sent, the broker link is down. Web Push: no browser subscribed.");
    expect(testWords({ broker: "off", push: { state: "disabled", tried: 0, accepted: 0 } })).toBe("Broker: no broker. Web Push: off, no push key.");
  });
  it("is nothing received only when neither leg took it", () => {
    expect(testReachedNothing({ broker: "off", push: { state: "no_subscriptions", tried: 0, accepted: 0 } })).toBe(true);
    expect(testReachedNothing({ broker: "sent", push: { state: "no_subscriptions", tried: 0, accepted: 0 } })).toBe(false);
    expect(testReachedNothing({ broker: "off", push: { state: "settled", tried: 1, accepted: 1 } })).toBe(false);
  });
});
