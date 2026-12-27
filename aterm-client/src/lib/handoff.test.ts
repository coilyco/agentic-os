import { expect, it } from "vitest";
import { startHandoff } from "./handoff";

it("asks accounts' page to make a passkey only when told to", async () => {
  const plain = new URL((await startHandoff("https://accounts.example/", "https://app.example/")).url);
  expect(plain.pathname).toBe("/signin");
  expect(plain.searchParams.has("intent")).toBe(false);
  const add = await startHandoff("https://accounts.example", "https://app.example/", "add");
  const url = new URL(add.url);
  expect(url.searchParams.get("intent")).toBe("add");
  expect(url.searchParams.get("state")).toBe(add.state);
  expect(url.searchParams.get("redirect_uri")).toBe("https://app.example/");
});
