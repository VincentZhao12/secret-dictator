import { FaThumbsUp, FaThumbsDown } from "react-icons/fa";

// Read the public suffix used by both the live feed and saved transcripts.
// Never infer a declaration from a player's prose.
function splitStatement(text: string) {
  const pledge = text.match(/\s*\[Pledge: (yes|no)\]$/);
  if (pledge) return { body: text.slice(0, pledge.index), pledge: pledge[1] };
  const hand = text.match(/\s*\[(Three drawn|Two received): ([0-3]) red, ([0-3]) blue\]$/);
  if (hand) {
    const size = hand[1] === "Three drawn" ? 3 : 2;
    const red = Number(hand[2]);
    if (red + Number(hand[3]) === size) {
      return { body: text.slice(0, hand.index), hand: { size, red } };
    }
  }
  return { body: text };
}

export function Ballot({ vote }: { vote: string }) {
  const yes = vote === "yes";
  return <span className={`ballot ${yes ? "for" : "against"}`}>
    {yes ? <FaThumbsUp aria-hidden /> : <FaThumbsDown aria-hidden />}
    {yes ? "JA" : "NEIN"}
  </span>;
}

export function TableEvent({ text }: { text: string }) {
  const result = text.match(/^(\d+)–(\d+) · Yes: (.*?) · No: (.*)$/);
  if (!result) return <div className="event">{text}</div>;
  return <div className="event election-result">
    {["yes", "no"].map((vote, i) => <div key={vote}>
      <Ballot vote={vote} />
      <b>{result[i+1]}</b>
      <span>{result[i+3] || "—"}</span>
    </div>)}
  </div>;
}

// Claims specify counts only. Actual cards can also be shown in deal order.
export function Hand({ cards }: { cards: string[] }) {
  const labels = cards.map(card => card === "liberal" ? "Blue liberal" : "Red fascist");
  return <span className="mini-hand" role="img" aria-label={labels.join(", ")} title={labels.join(", ")}>
    {cards.map((card, i) => <span key={i} aria-hidden className={card}>{card === "liberal" ? "L" : "F"}</span>)}
  </span>;
}

function Count({ size, red }: { size: number; red: number }) {
  return <Hand cards={Array.from({length:size}, (_,i)=>i<red?"fascist":"liberal")} />;
}

export function TableLine({ name, text }: { name: string; text: string }) {
  const { body, pledge, hand } = splitStatement(text);
  return <div className="line">
    <div className="speaker">
      <b>{name}</b>
      {pledge && <span className="pledge" title="A public promise. The ballot is still secret.">
        Pledged <Ballot vote={pledge} />
      </span>}
    </div>
    {body}
    {hand && <div className="hand-claim">
      <span>{hand.size === 3 ? "Claimed draw" : "Claimed hand"}</span>
      <Count {...hand} />
    </div>}
  </div>;
}

type PickerProps = { kind: string; value: string; onChange: (value: string) => void };
export function DeclarationPicker({ kind, value, onChange }: PickerProps) {
  const pledge = kind === "Vote pledge";
  const size = kind === "Three drawn" ? 3 : 2;
  const values = pledge ? ["yes", "no"] : Array.from({length:size+1},(_,i)=>String(i));
  const label = pledge ? "Pledge your vote" : size === 3 ? "Claim a draw" : "Claim what you received";
  return <fieldset className="declare">
    <legend>{label} · Optional</legend>
    <div>
      {values.map(v=><button key={v} type="button" aria-pressed={value===v}
        aria-label={pledge ? (v==="yes"?"Pledge JA":"Pledge NEIN") : `${v} red, ${size-Number(v)} blue`}
        onClick={()=>onChange(value===v?"":v)}>
        {pledge ? <Ballot vote={v}/> : <Count size={size} red={Number(v)}/>}
      </button>)}
    </div>
    <small>{value ? "Public when you speak. Tap again to clear." : "Choose a public statement or just speak."}</small>
  </fieldset>;
}

type CheckProps = { name: string } & (
  { kind: "vote"; pledge: string; vote: string } |
  { kind: "cards"; claimed: number; cards: string[]; quote: string }
);

export function RecordCheck(props: CheckProps) {
  const ballot = props.kind === "vote";
  const match = ballot ? props.pledge === props.vote :
    props.claimed === props.cards.filter(card=>card==="fascist").length;
  return <div className="record-check">
    <div className="speaker">
      <b>{props.name}</b>
      <strong className={match?"matched":"mismatch"}>
        {ballot ? (match?"Kept":"Broken") : (match?"Matched":"False count")}
      </strong>
    </div>
    <div className="comparison">
      <span>{ballot ? "Pledged" : props.cards.length===3?"Claimed draw":"Claimed hand"}
        {ballot ? <Ballot vote={props.pledge}/> : <Count red={props.claimed} size={props.cards.length}/>}
      </span>
      <span>{ballot ? "Voted" : props.cards.length===3?"Drew":"Received"}
        {ballot ? <Ballot vote={props.vote}/> : <Hand cards={props.cards}/>}
      </span>
    </div>
    {!ballot && <q>{props.quote}</q>}
  </div>;
}
