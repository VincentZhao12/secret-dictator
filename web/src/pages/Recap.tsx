import { FaTrophy, FaBasketballBall } from "react-icons/fa";
import { awardPicks } from "./awards";
import type { Match } from "./Arena";
import { TableLine } from "./Declarations";

export type Article = {
  Model: string;
  Headline: string;
  Lead: string;
  Closing: string;
  Scenes: { Round: number; Line: number; Title: string; Body: string }[];
};
type Props = {
  m: Match;
  writing: boolean;
  error: string;
  write: () => void;
  inspect: (round: number) => void;
  connected: boolean;
};

export function Recap({ m, writing, error, write, inspect, connected }: Props) {
  if (!m.Report?.length) return null;
  const story = m.Article;
  const picks = awardPicks(m);
  const policies = m.Report.map((r) => r.Policy);
  const blue = policies.filter((p) => p === "liberal").length;
  const red = policies.filter((p) => p === "fascist").length;
  return (
    <article className="paper recap">
      <div className="mast">
        <span>The table report</span>
        <small>
          {m.Report.length} rounds · {blue} blue · {red} red
        </small>
      </div>
      {!story ? (
        <div aria-live="polite">
          <h2>{writing ? "Writing the match story…" : "What happened at the table?"}</h2>
          <p>
            {writing
              ? "The reporter is checking the conversation against the deals and ballots. The full record is ready below."
              : error ||
                "An independent AI reporter follows the bluffs, deals and turning points using the revealed game record."}
          </p>
          {!writing &&
            (connected ? (
              <button className="primary" onClick={write}>
                {error ? "Retry recap" : "Write recap"} · 1 ChatGPT request
              </button>
            ) : (
              <small>Connect ChatGPT from the arena to write this recap.</small>
            ))}
        </div>
      ) : (
        <>
          <div className="story">
            <h2>{story.Headline}</h2>
            <small>AI analysis · {story.Model} · Based on the revealed record</small>
            <p className="lead">{story.Lead}</p>
            {story.Scenes.map((scene, i) => {
              const quote = m.Report?.[scene.Round - 1]?.Lines?.[scene.Line - 1];
              return (
                <section key={i}>
                  <div className="scene-title">
                    <button
                      onClick={() => inspect(scene.Round - 1)}
                      aria-label={"Inspect round " + scene.Round}
                    >
                      R{scene.Round} ↓
                    </button>
                    <h3>{scene.Title}</h3>
                  </div>
                  {quote && (
                    <blockquote>
                      <TableLine name={m.Players[quote.Seat].username} text={quote.Text} />
                    </blockquote>
                  )}
                  <p>{scene.Body}</p>
                </section>
              );
            })}
            <p className="closing">{story.Closing}</p>
          </div>
        </>
      )}
      {!!picks.length && (
        <section className="awards" aria-label="Postgame awards">
          <div className="mast">
            <span>Inside the Table</span>
            <small>Postgame picks · Tap a card for the tape</small>
          </div>
          <div className="award-grid">
            {picks.map((pick) => (
              <button
                type="button"
                className={pick.title === "Finals MVP" ? "award mvp" : "award"}
                key={pick.title}
                onClick={() => inspect(pick.round)}
              >
                <span className="award-title">
                  {pick.title === "Finals MVP" ? <FaTrophy aria-hidden /> : <FaBasketballBall aria-hidden />}{" "}
                  {pick.title}
                </span>
                <strong>{pick.player}</strong>
                <span>{pick.take}</span>
                <small>
                  <span>{pick.stat}</span>
                  <span>R{pick.round + 1} ↘</span>
                </small>
              </button>
            ))}
          </div>
        </section>
      )}
      <a href="#match-record">Explore the full record ↓</a>
    </article>
  );
}
