// What a host's push status means to a person, in words (COI-6554). Pure, so the
// sentences are tested apart from the screen.
import type { PushStatus, PushTestResult } from "./protocol";

/** "3 h ago" from the newest delivery, or the plain fact that there is none. */
export function sinceWords(at: number | null, now: number): string {
  if (at === null) return "none yet";
  const seconds = Math.max(0, Math.round((now - at) / 1000));
  if (seconds < 90) return "just now";
  const minutes = Math.round(seconds / 60);
  if (minutes < 90) return `${minutes} min ago`;
  const hours = Math.round(minutes / 60);
  if (hours < 36) return `${hours} h ago`;
  return `${Math.round(hours / 24)} days ago`;
}

/** The Web Push leg: browsers this host sends to directly. */
export function webPushWords(status: PushStatus, now: number): string {
  if (!status.webPush) return "Web Push is off on this host, it has no push key.";
  if (status.subscriptions === 0) return "No browser is subscribed to this host.";
  const n = status.subscriptions === 1 ? "1 browser" : `${status.subscriptions} browsers`;
  return `${n} subscribed. Last delivery ${sinceWords(status.lastOk, now)}.`;
}

/** The leg a phone app is reached by, through the broker. The broker gives no receipt. */
export function brokerWords(broker: string): string {
  switch (broker) {
    case "sent":
      return "The broker link is up, so the phone app is reached through it.";
    case "no_link":
      return "The broker link is down, so the phone app is not reached until it returns.";
    case "unsupported":
      return "The broker in use does not carry notifications.";
    default:
      return "This host has no broker, so the phone app is not reached through it.";
  }
}

/** Whether anything at all can reach the person from this host. */
export function reaches(status: PushStatus): boolean {
  return (status.webPush && status.subscriptions > 0) || status.broker === "sent";
}

/** One sentence for what a test push did, per leg. */
export function testWords(result: PushTestResult): string {
  const broker = result.broker === "sent" ? "handed to the broker" : result.broker === "no_link" ? "not sent, the broker link is down" : result.broker === "unsupported" ? "not sent, the broker does not carry notifications" : "no broker";
  const { state, tried, accepted } = result.push;
  const web = state === "settled" ? `taken by ${accepted} of ${tried}` : state === "no_subscriptions" ? "no browser subscribed" : state === "disabled" ? "off, no push key" : state === "pending" ? "still sending" : state;
  return `Broker: ${broker}. Web Push: ${web}.`;
}

/** Whether a test push was received by nothing at all, which is the answer to a person
 * asking why nothing arrived. */
export function testReachedNothing(result: PushTestResult): boolean {
  return result.broker !== "sent" && result.push.accepted === 0;
}
