import assert from "node:assert/strict";
import test from "node:test";
import { selectWorld } from "../src/components/worldSelection.ts";

test("falls back to the remaining world when the stopped container references a deleted world", () => {
  const worlds = [{ name: "world" }];
  assert.equal(selectWorld(worlds, undefined, "WORLD"), "world");
  assert.equal(selectWorld(worlds, "WORLD", "WORLD"), "world");
});

test("preserves valid explicit and last selections, including case", () => {
  const worlds = [{ name: "world" }, { name: "WORLD" }];
  assert.equal(selectWorld(worlds, "world", "WORLD"), "world");
  assert.equal(selectWorld(worlds, undefined, "WORLD"), "WORLD");
  assert.equal(selectWorld(worlds, undefined, undefined), "world");
});

test("does not select a world before loading or when none are left", () => {
  assert.equal(selectWorld(undefined, "world", "WORLD"), "");
  assert.equal(selectWorld([], "world", "WORLD"), "");
});
