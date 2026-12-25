import assert from "node:assert/strict";
import test from "node:test";
import { awardPicks } from "../src/pages/awards.ts";

const blue = "liberal",
  red = "fascist";
const Players = [blue, blue, blue, red, "hitler"].map((role, i) => ({ username: "P" + i, role }));
const round = {
  President: 0,
  Nominee: 1,
  Votes: ["no", "yes", "no", "yes", "yes"],
  Influence: [],
  Pledges: [],
  Policy: blue,
  Draw: [red, blue, red],
  Passed: [red, blue],
};
const game = (...Report) => ({ Players, Phase: "game_over", Winner: "LIBERALS", Report });
test("MVP goes to a mixed-hand finisher and a repeated self-veto gets the right receipt", () => {
  const picks = awardPicks(game(round, round));
  assert.equal(picks[0].player, "P1");
  assert.equal(picks.find((p) => p.title === "Self-veto merchant").player, "P0");
  assert.ok(picks.every((p) => p.round === 1));
  assert.equal(new Set(picks.map((p) => p.player)).size, picks.length);
});
test("a forced finish belongs to the passer", () => {
  const picks = awardPicks(game({ ...round, Draw: [blue, blue, red], Passed: [blue, blue] }));
  assert.equal(picks[0].player, "P0");
  assert.equal(picks.find((p) => p.title === "Bus rider").player, "P1");
});
test("a top deck is no one's assist", () => {
  const picks = awardPicks(
    game({ ...round, Draw: null, Passed: null, Votes: ["no", "no", "yes", "no", "no"] }),
  );
  assert.equal(picks[0].player, "The deck");
  assert.equal(picks.length, 1);
});
test("an automatic Hitler win and an execution use the revealed roles", () => {
  const elected = { ...round, Draw: null, Passed: null, Policy: "", Nominee: 4 };
  const picks = awardPicks({ ...game(elected), Winner: "FASCISTS" });
  assert.equal(picks[0].player, "P4");
  assert.equal(awardPicks(game({ ...round, Policy: red, Executed: "P4" }))[0].player, "P0");
});
test("no spoilers and no off-ball blame in a unanimous vote", () => {
  assert.deepEqual(awardPicks({ ...game(round), Phase: "nomination" }), []);
  assert.ok(
    !awardPicks(game({ ...round, Votes: Array(5).fill("yes") })).some((p) => p.title === "Generational sell"),
  );
});
