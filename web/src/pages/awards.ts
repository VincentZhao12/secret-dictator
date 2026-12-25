import type { Match } from "./Arena";

type Award = { title: string; player: string; take: string; round: number; stat: string };
type Candidate = Award & { priority: number };

// These are editorial box-score picks. Only count actions visible in the final
// audit. A player's private model notes and the writer's prose never enter it.
export function awardPicks(m: PickSource): Award[] {
  const rounds = m.Report;
  if (!rounds?.length || m.Phase !== "game_over" || !["LIBERALS", "FASCISTS"].includes(m.Winner)) return [];
  const liberalWin = m.Winner === "LIBERALS";
  const color = liberalWin ? "blue" : "red";
  const side = liberalWin ? "liberal" : "fascist";
  const last = rounds.length - 1;
  const names = m.Players.map((p) => p.username);
  const players = m.Players.map((p, i) => {
    const won = liberalWin ? p.role === "liberal" : p.role === "hitler" || p.role === "fascist";
    const candidates: Candidate[] = [];
    const add = (priority: number, title: string, stat: string, take: string, round: number) => {
      candidates.push({ priority, title, stat, take, round, player: p.username });
    };
    let points = 0,
      best = 0,
      highlight = -1,
      play = "";
    function credit(value: number, j: number, reason: string) {
      points += value;
      if (value >= best) {
        best = value;
        highlight = j;
        play = reason;
      }
    }
    const yes: number[] = [],
      no: number[] = [],
      ownNo: number[] = [],
      flips: number[] = [],
      lies: number[] = [],
      fans: number[] = [],
      forced: number[] = [];
    let policies = 0;
    rounds.forEach((r, j) => {
      const vote = r.Votes[i];
      const president = r.President === i;
      const chancellor = r.Nominee === i;
      const ja = r.Votes.filter((v) => v === "yes").length;
      const nein = r.Votes.filter((v) => v === "no").length;
      const elected = ja > nein;
      const deciding = vote === "yes" && elected && ja - 1 <= nein + 1;
      if (vote === "yes") yes.push(j);
      if (vote === "no") no.push(j);
      if (president && vote === "no") ownNo.push(j);
      if (vote && r.Pledges[i] && vote !== r.Pledges[i]) flips.push(j);
      if (r.Claims?.some((c) => c.Seat === i && c.Claimed !== c.Actual)) lies.push(j);
      for (const speaker of r.Influence) if (speaker === p.username) fans.push(j);
      const hitlerElected =
        elected && !r.Policy && m.Players[r.Nominee]?.role === "hitler" && j === last && !liberalWin;
      const target = m.Players.find((person) => person.username === r.Executed);
      const wonByShot = target?.role === "hitler";
      if (president && target && won) {
        if (wonByShot)
          credit(
            12,
            j,
            "Found Hitler with the execution. Blocked the shot and ended the series on the same possession.",
          );
        else if ((target.role === "liberal") !== liberalWin) {
          credit(4, j, "Took " + target.username + " out of the rotation. The role reveal backed it up.");
          add(
            69,
            "DPOY",
            "1 stop",
            target.username + " got the ball exactly zero times after this. The reveal confirmed the read.",
            j,
          );
        }
      }
      if (hitlerElected && (president || chancellor) && won) {
        credit(
          chancellor ? 12 : 8,
          j,
          chancellor
            ? "Got elected chancellor as Hitler with " + ja + " JA votes. Walked into the paint untouched."
            : "Put Hitler on the ballot and got the votes. Game-winning assist.",
        );
      }
      if (president && r.Draw?.length === 3 && r.Draw.every((c) => c === "fascist")) forced.push(j);
      if (
        chancellor &&
        !won &&
        j === last &&
        r.Passed?.includes("liberal") &&
        r.Passed.includes("fascist") &&
        r.Policy === side
      ) {
        add(
          105,
          "Wrong basket",
          "Both colors in hand",
          "Had both colors in hand and hit the game winner for the other team. Check the jersey.",
          j,
        );
      }
      if (chancellor && won && j === last && r.Passed?.length === 2 && r.Passed.every((c) => c === side)) {
        add(
          64,
          "Bus rider",
          "Forced finish",
          "Two " +
            color +
            " cards in hand. Put the trophy on the mantle and send " +
            names[r.President] +
            " the gas money.",
          j,
        );
      }
      if (
        r.Policy === side &&
        r.Draw?.length === 3 &&
        r.Passed?.length === 2 &&
        (president || chancellor) &&
        won
      ) {
        policies++;
        const hand = president ? r.Draw : r.Passed;
        const choice = hand.includes("liberal") && hand.includes("fascist");
        if (choice) {
          const count = hand.filter((c) => c === side).length;
          if (chancellor) {
            credit(
              j === last ? 7 : 3,
              j,
              j === last
                ? "One red, one blue, game on the line. Took the " + color + " and sent everybody home."
                : "Got one of each and played " + color + ". Made the shot when there was a choice.",
            );
          } else if (count === 1) {
            credit(
              j === last ? 5 : 2,
              j,
              "Kept the only " + color + " alive and found " + names[r.Nominee] + " for the finish.",
            );
          } else if (r.Passed.every((c) => c === side)) {
            credit(
              3,
              j,
              "Passed two " + color + " cards. Even a hostile chancellor couldn’t miss that layup.",
            );
          }
        }
      }
      if (j === last && deciding && !won && !president && !chancellor && !wonByShot) {
        add(
          100,
          "Generational sell",
          ja + "–" + nein + " vote",
          "A NEIN kills this ticket. Instead, " +
            p.username +
            " dished the game-winning assist to the other team.",
          j,
        );
      }
      if (won && deciding && j === last)
        credit(1, j, "One ballot the other way and the winning ticket fails. Put that JA in the rafters.");
    });
    if (fans.length >= 3)
      add(
        61,
        "Point god",
        fans.length + " credits",
        "Other voters named " +
          p.username +
          " as an influence " +
          fans.length +
          " times. The offense ran through this seat.",
        fans[fans.length - 1],
      );
    if (lies.length >= 2)
      add(
        80,
        "All-Fraud First Team",
        lies.length + " false counts",
        "The box score says " +
          lies.length +
          " rounds with a bad card count. The scouting report says check the tape.",
        lies[lies.length - 1],
      );
    if (flips.length >= 2)
      add(
        81,
        "Pump fake merchant",
        flips.length + " broken pledges",
        "Got the table in the air " + flips.length + " times. Announced one vote and cast the other.",
        flips[flips.length - 1],
      );
    if (ownNo.length >= 2)
      add(
        90,
        "Self-veto merchant",
        ownNo.length + " own NEINs",
        "Called the play, drew it up, then waved it off. Voted NEIN on " +
          ownNo.length +
          " of their own nominations.",
        ownNo[ownNo.length - 1],
      );
    if (forced.length >= 2)
      add(
        75,
        "Triple-red merchant",
        forced.length + " all-red draws",
        "The deck really did give them three reds " +
          forced.length +
          " times. Take it up with the league office.",
        forced[forced.length - 1],
      );
    const ballots = yes.length + no.length;
    const majority = yes.length > no.length ? yes : no;
    if (ballots >= 5 && majority.length / ballots >= 0.8) {
      const label = majority === yes ? "JA" : "NEIN";
      add(
        55,
        label + " merchant",
        majority.length + "/" + ballots + " " + label,
        majority === yes
          ? "The whole league got a green light. Check whether the NEIN button was plugged in."
          : "Plays lockdown defense against the very concept of forming a government.",
        majority[majority.length - 1],
      );
    }
    if (flips.length)
      add(
        44,
        "Ankle breaker",
        "Pledge reversal",
        "Showed " +
          (rounds[flips[0]].Pledges[i] === "yes" ? "JA" : "NEIN") +
          ", went the other way at the ballot. Somebody check the floor.",
        flips[0],
      );
    if (won && highlight < 0 && policies) {
      const j = rounds.findIndex(
        (r) => r.Policy === side && !!r.Draw && (r.President === i || r.Nominee === i),
      );
      credit(
        0,
        j,
        "On the floor for " +
          policies +
          " winning-side " +
          (policies === 1 ? "policy" : "policies") +
          ". The deck deserves a share of this trophy.",
      );
    }
    if (fans.length && highlight < 0)
      credit(
        0,
        fans[0],
        "Got a vote of confidence from the floor. Another voter named them as an influence.",
      );
    // Influence is self-reported. Keep it a tiebreaker behind tangible plays.
    points += Math.min(fans.length, 9) / 10;
    return { won, points, highlight, play, policies, candidates, name: p.username };
  });
  const star = players.filter((p) => p.won && p.highlight >= 0).sort((a, b) => b.points - a.points)[0];
  const picks: Award[] = [];
  if (!star && rounds[last].Policy === side && !rounds[last].Draw) {
    picks.push({
      title: "Finals MVP",
      player: "The deck",
      stat: "Walk-off " + color,
      take: "Three straight rejections. The only one willing to take the last shot was the top card.",
      round: last,
    });
  }
  if (star)
    picks.push({
      title: "Finals MVP",
      player: star.name,
      stat: star.policies
        ? star.policies + " " + color + " " + (star.policies === 1 ? "government" : "governments")
        : "Winning side",
      take: star.play,
      round: star.highlight,
    });
  const pool = players.flatMap((p) => p.candidates).sort((a, b) => b.priority - a.priority);
  for (const pick of pool) {
    if (picks.length >= 3) break;
    if (!picks.some((p) => p.player === pick.player || p.title === pick.title)) picks.push(pick);
  }
  return picks;
}

type PickSource = Pick<Match, "Report" | "Phase" | "Winner" | "Players">;
