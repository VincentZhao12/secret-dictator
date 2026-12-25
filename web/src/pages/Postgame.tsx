import { Recap } from "./Recap";
import { TableLine, RecordCheck } from "./Declarations";
import { useState } from "react";
import type { Match } from "./Arena";

export type Round = {
  President: number; Nominee: number; Votes: string[]; Pledges: string[]; Influence: string[];
  Deck?: string[]; Remaining?: string[]; Draw?: string[]; Passed?: string[]; Discards: string[];
  Policy: string; Peek: string; Executed: string;
  Lines: {Seat:number; Text:string}[] | null;
  Claims: {Seat:number; Claimed:number; Actual:number; Kind:string; Quote:string}[] | null;
};

// Older games only published election results, dialogue and policy colors.
// Never reconstruct hands from a player's account of the deal.
function publicRounds(m: Match) {
  const records: Round[] = [];
  const seat = (name:string) => m.Players.findIndex(p=>p.username===name);
  for (const entry of m.History ?? []) {
    const text = entry.text;
    if (entry.sender_name === "Table") {
      const nomination = text.match(/^Round \d+ · (.+) nominated (.+)$/);
      if (nomination) {
        records.push({President:seat(nomination[1]),Nominee:seat(nomination[2]),Votes:[],Pledges:[],Influence:[],Discards:[],Policy:"",Peek:"",Executed:"",Claims:null,Lines:[]});
        continue;
      }
      const r = records[records.length-1];
      if (!r) continue;
      const vote = text.match(/Yes: (.*?) · No:(.*)/);
      if (vote) r.Votes=m.Players.map(p=>vote[1].split(", ").includes(p.username)?"yes":vote[2].trim().split(", ").includes(p.username)?"no":"");
      if (text==="Blue policy enacted") r.Policy="liberal";
      if (text==="Red policy enacted") r.Policy="fascist";
      if (text.includes(" executed ")) r.Executed=text.split(" executed ")[1];
    } else records[records.length-1]?.Lines?.push({Seat:seat(entry.sender_name),Text:text});
  }
  return records;
}

function Cards({cards}:{cards:string[]}) {
  return <span className="cardrun">{cards.map((card,i)=>
    <span key={i} className={'policy '+card} title={card}>{card==="liberal"?"L":"F"}</span>)}</span>;
}
const voteLabel = (v:string) => v==="yes"?"JA":v==="no"?"NEIN":"—";
const tally = (r:Round) => [r.Votes.filter(v=>v==="yes").length,r.Votes.filter(v=>v==="no").length];
function swing(r:Round, i:number) {
  const [yes,no]=tally(r);
  if (!r.Votes[i]) return false;
  const change=r.Votes[i]==="yes"?-1:1;
  return (yes>no)!==(yes+change>no-change);
}
function result(r:Round) {
  if (r.Policy) return r.Policy==="fascist"?"Red policy":"Blue policy";
  const [yes,no]=tally(r);
  return yes>no?"Elected":"Rejected";
}
export function Postgame({m,...writer}:{m:Match; writing:boolean; error:string; write:()=>void; connected:boolean}) {
  const rounds=m.Report ?? publicRounds(m);
  const [index,select]=useState(rounds.length-1);
  if(!rounds.length) return <p>Round records unavailable.</p>;
  const r=rounds[index];
  const name=(i:number)=>m.Players[i]?.username || "Unknown";
  const final=rounds[rounds.length-1];
  const [yes,no]=tally(final);
  const executedLeader=final.Executed && m.Players.find(p=>p.username===final.Executed)?.role==="hitler";
  const outcome=executedLeader ? name(final.President)+" executed Hitler." :
    !final.Policy && yes>no && m.Players[final.Nominee].role==="hitler" ?
      name(final.President)+" nominated Hitler. "+name(final.Nominee)+" won the election "+yes+"–"+no+"." :
      result(final)+" ended the game.";
  const events:{round:number; title:string; text:string}[]=[];
  rounds.forEach((rec,j)=>{
    const add=(title:string,text:string)=>events.push({round:j,title,text});
    rec.Claims?.forEach(c=>{
      if(c.Actual!==c.Claimed) add("False card count",name(c.Seat)+" claimed "+c.Claimed+" red. The hand contained "+c.Actual+".");
    });
    rec.Pledges.forEach((v,i)=>{
      if(v && v!==rec.Votes[i])add("Broken pledge",name(i)+" promised "+voteLabel(v)+" and voted "+voteLabel(rec.Votes[i])+".");
    });
    if(rec.Policy==="fascist" && rec.Draw?.includes("liberal")){
      const blocked=rec.Passed?.includes("liberal")?rec.Nominee:rec.President;
      add("Blue discarded",name(blocked)+" discarded the last blue option. A red policy passed.");
    }
    if(rec.Executed) add("Execution",name(rec.President)+" executed "+rec.Executed+" ("+m.Players.find(p=>p.username===rec.Executed)?.role+").");
    if(j===rounds.length-1) add("Winning move",outcome);
  });
  const inspect=(i:number)=>{select(i);document.getElementById("round-files")?.scrollIntoView({behavior:"smooth"})};
  return <div className="report">
    <Recap m={m} {...writer} inspect={inspect}/>
    <div className="paper" id="match-record">
      <small>{m.Report?"Admin view · Server record":"Public replay · Legacy match"} · {m.Calls} requests</small>
      <h2>{outcome}</h2>
      {!m.Report && <p>This game predates private records. Cards, discards and declarations were not saved. Dialogue is unverified.</p>}
      <div className="moments">{events.map((e,k)=>
        <button key={k} onClick={()=>inspect(e.round)}>
          <small>R{e.round+1} · {e.title}</small>{e.text}
        </button>)}</div>
    </div>
    <div className="paper">
      <h2>Voting record</h2>
      <div className="overflow-x-auto"><table><thead><tr><th>Player / model</th>{rounds.map((_,j)=><th key={j}><button onClick={()=>select(j)} aria-pressed={index===j}>R{j+1}</button></th>)}<th>Swings</th>{m.Report && <th>Credited</th>}</tr></thead>
      <tbody>{m.Players.map((p,i)=><tr key={i}>
        <td><b>{p.username}</b> · {p.role}<small>{m.Models[i]||"Human"}</small></td>
        {rounds.map((rec,j)=><td key={j} className={rec.Votes[i]}>{voteLabel(rec.Votes[i])}{swing(rec,i)?"*":""}</td>)}
        <td>{rounds.filter(rec=>swing(rec,i)).length}</td>
        {m.Report && <td>{rounds.flatMap(rec=>rec.Influence).filter(who=>who===p.username).length}</td>}
      </tr>)}</tbody></table></div>
      <small>* Changing this ballot alone would reverse the result. {m.Report && "Credited counts how often another voter named this speaker as an influence."}</small>
    </div>
    <div className="paper" id="round-files">
      <div className="controls">{rounds.map((rec,j)=><button key={j} aria-pressed={j===index} onClick={()=>select(j)}>R{j+1} {rec.Policy==="liberal"?"🔵":rec.Policy==="fascist"?"🔴":""}</button>)}</div>
      <small>Round {index+1} · {tally(r).join(" JA · ")} NEIN · {result(r)}</small>
      <h2>{name(r.President)} nominated {name(r.Nominee)}</h2>
      {r.Draw && r.Passed && <div className="hands">
        {[r.Draw,r.Passed,[r.Policy]].map((cards,i)=><div key={i}>
          <small>{["President drew","Chancellor received","Enacted"][i]}</small>
          <Cards cards={cards}/>
          {i<2 && <div>{name(i===0?r.President:r.Nominee)} discarded <Cards cards={[r.Discards[i]]}/></div>}
        </div>)}
      </div>}
      {r.Policy && !r.Draw && m.Report && <p>Three failed elections. The top policy passed automatically.</p>}
      {r.Peek && <p>{name(r.President)} peeked at <Cards cards={[r.Peek]}/></p>}
      {r.Executed && <p>{name(r.President)} executed {r.Executed}.</p>}
      {r.Deck && <details><summary>Deck order · top card first</summary>
        <small>At nomination</small><Cards cards={r.Deck}/>
        {r.Draw && r.Deck.length<3 && <p>The discard pile was shuffled before this draw.</p>}
        <small>End of round</small><Cards cards={r.Remaining??[]}/>
      </details>}
      {m.Report && <>
        <h3>Declarations vs. record</h3>
        {!r.Claims?.length && !r.Pledges.some(Boolean) && <p>No formal declarations this round.</p>}
        <div className="record-grid">
          {r.Claims?.map((c,j)=><RecordCheck key={j} name={name(c.Seat)} kind="cards"
            claimed={c.Claimed} cards={(c.Seat===r.President?r.Draw:r.Passed) ?? []} quote={c.Quote}/>)}
          {r.Pledges.map((v,i)=>v && <RecordCheck key={i} name={name(i)} kind="vote" pledge={v} vote={r.Votes[i]}/>)}
        </div>
        <small>Only explicit declarations are checked. A mismatch does not establish intent.</small>
        {r.Influence.some(Boolean) && <><h3>Who voters credited</h3>{r.Influence.map((v,i)=>v && <div key={i}>{name(i)} voted {voteLabel(r.Votes[i])} and named <b>{v}</b>.</div>)}</>}
      </>}
      <h3>At the table</h3>
      {r.Lines?.map((l,j)=><TableLine key={j} name={name(l.Seat)} text={l.Text}/>)}
    </div>
  </div>;
}
