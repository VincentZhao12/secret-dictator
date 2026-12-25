import { useState } from "react";
import type { Match } from "./Arena";
import { Hand, Ballot, TableLine } from "./Declarations";

export type Question = {
  ID: number; Round: number; From: string; To: string; Text: string;
  Opportunities: number; Status: string;
};
type Labels = Record<string, string> | null;
export type Trace = {
  Seat: number; Round: number; Task: string; Prompt: string; Rejections?: string[];
  Decision: {
    Choice: string; Line: string; Declaration: string; Remember: string;
    influenced_by: string; Beliefs: Labels; Ask: string; Answers: number[] | null;
  };
};
type PublicRound = {
  Round: number; President: string; Nominee: string; Policy?:string; Executed?:string;
  Ballots?: Record<string,string>; Statements?:string[]; Claims?:string[];
};
type Facts = {
  you: string; stage: string; voice: string; president: string; nominee: string;
  next_president_if_alive: string; eligible_this_election: string[] | null;
  seats: string[]; legal_choices: string[]; private_cards: string[] | null;
  your_observations: string[] | null; your_beliefs: Labels; open_questions: Question[] | null;
  red: number; blue: number; failed: number; deck_count: number; discard_count: number;
  public_rounds: PublicRound[] | null; overused_phrases: string[] | null;
};
function Beliefs({ labels }: { labels: Labels }) {
  return <>{Object.entries(labels ?? {}).map(([player, label]) =>
    <div key={player}>{player} · <b>{label.replace("_"," ")}</b></div>)}</>;
}
function Questions({ list }: { list: Question[] }) {
  return <>{list.map(q => <div className="question" key={q.ID}>
    <small>#{q.ID} · R{q.Round} · {q.From} → {q.To}</small>
    <q>{q.Text}</q>
    <div>{q.Opportunities} reply turns · {q.Status === "answered" ? "marked answered by player" : q.Status}</div>
  </div>)}</>;
}
const pretty = (v:string) => v === "yes" ? "JA" : v === "no" ? "NEIN" : v;
export function AgentDebugger({m}: {m: Match}) {
  const [seat, setSeat] = useState("");
  const [round, setRound] = useState("");
  const [task, setTask] = useState("");
  const [index, select] = useState(0);
  const all = m.Trace ?? [];
  const steps = all.map((step,i) => ({...step, number:i+1})).filter(step =>
    (!seat || step.Seat === Number(seat)) && (!round || step.Round === Number(round)) && (!task || step.Task === task));
  const current = steps[index];
  const filters = [
    {label:"players", value:seat, set:setSeat, items:m.Players.map((p,i)=>[String(i),p.username])},
    {label:"rounds", value:round, set:setRound, items:[...new Set(all.map(t=>t.Round))].map(r=>[String(r),"Round "+r])},
    {label:"actions", value:task, set:setTask, items:[...new Set(all.map(t=>t.Task))].map(t=>[t,t])}
  ];
  return <section className="paper debugger">
    <div className="split"><h2>Agent debugger</h2><small>{all.length} committed AI decisions · postgame only</small></div>
    <div className="controls">{filters.map(f=><select key={f.label} aria-label={"Filter "+f.label} value={f.value}
      onChange={e=>{f.set(e.target.value);select(0)}}>
      <option value="">All {f.label}</option>
      {f.items.map(([v,label])=><option key={v} value={v}>{label}</option>)}
    </select>)}</div>
    {current ? <>
      <div className="controls nav">
        <button disabled={!index} onClick={()=>select(index-1)}>← Prev</button>
        <select aria-label="Decision" value={index} onChange={e=>select(Number(e.target.value))}>
          {steps.map((s,i)=><option key={s.number} value={i}>#{s.number} · R{s.Round} · {m.Players[s.Seat].username} · {s.Task}</option>)}
        </select>
        <button disabled={index===steps.length-1} onClick={()=>select(index+1)}>Next →</button>
      </div>
      <Inspector key={current.number} step={current} model={m.Models[current.Seat]}/>
    </> : <p>No decisions match these filters.</p>}
    {!!m.Questions?.length && <details><summary>Full match · {m.Questions.length} directed questions</summary>
      <Questions list={m.Questions}/></details>}
  </section>;
}

function PublicMemory({rounds}: {rounds: PublicRound[]}) {
  return <details>
    <summary>Public record at this decision ({rounds.length} rounds)</summary>
    {[...rounds].reverse().map(r => <details className="question" key={r.Round}>
      <summary>R{r.Round} · {r.President} → {r.Nominee}
        {r.Policy && <Hand cards={[r.Policy]}/>}</summary>
      {!r.Ballots ? <small>Ballots still private</small> : ["yes","no"].map(v=>
        <div key={v}><Ballot vote={v}/> {Object.entries(r.Ballots ?? {}).filter(([,vote])=>vote===v).map(([name])=>name).join(", ") || "—"}</div>)}
      {r.Executed && <div>Executed {r.Executed}</div>}
      {r.Statements?.map((line,i)=>{
        const split=line.indexOf(": ");
        return <TableLine key={i} name={line.slice(0,split)} text={line.slice(split+2)}/>;
      })}
    </details>)}
  </details>;
}

function Inspector({step,model}:{step:Trace;model:string}) {
  const f: Facts = JSON.parse(step.Prompt.slice(step.Prompt.lastIndexOf("\n")+1));
  const d = step.Decision;
  const beliefs = Object.keys(f.your_beliefs ?? {}).length;
  return <>
    <div className="debug-banner">
      <div><h2>{f.you}</h2><small>{model} · R{step.Round} · {f.stage}</small></div>
      <div><b>{f.blue} blue · {f.red} red · {f.failed} failed</b><small>{f.deck_count} in deck · {f.discard_count} discarded</small></div>
    </div>
    {!!step.Rejections?.length && <details><summary>{step.Rejections.length} rejected attempts before this move</summary>
      {step.Rejections.map((reason,i)=><div key={i}>{i+1}. {reason}</div>)}</details>}
    <div className="debug-panels">
      <article><h3>01 · At the table</h3>
        <small>President → Nominee</small>{f.president} → {f.nominee}
        <small>Next president if alive</small>{f.next_president_if_alive}
        {f.eligible_this_election && <><small>Eligible</small>{f.eligible_this_election.join(" · ")}</>}
        <small>Legal choices</small>{f.legal_choices.map(pretty).join(" · ")}
        <small>Rounds in memory</small>{f.public_rounds?.length ?? 0} including any current debate
        {!!f.overused_phrases?.length && <><small>Repeated phrases</small>{f.overused_phrases.join(" · ")}</>}
      </article>
      <article><h3>02 · Private context</h3>
        <small>Visible roles</small>{f.seats.filter(p=>/\((liberal|fascist|hitler)\)/.test(p)).join(" · ")}
        {!!f.private_cards?.length && <><small>Cards in view</small><Hand cards={f.private_cards}/></>}
        <small>Beliefs before acting</small>{beliefs ? <Beliefs labels={f.your_beliefs}/> : "None recorded"}
        <details><summary>Observations & notes ({f.your_observations?.length ?? 0})</summary>
          {f.your_observations?.map((o,i)=><div key={i}>{o}</div>)}</details>
        <details><summary>Personality</summary>{f.voice}</details>
      </article>
      <article><h3>03 · Decision</h3>
        <small>{step.Task}</small>
        {step.Task==="Vote"?<Ballot vote={d.Choice}/>:<b>{d.Choice}</b>}
        {d.Line && <div><q>{d.Line}</q></div>}
        {d.Declaration && <><small>Declaration</small>{step.Task==="Discuss" && /^\d$/.test(d.Declaration)?d.Declaration+" red":pretty(d.Declaration)}</>}
        {d.influenced_by && <><small>Credited</small>{d.influenced_by}</>}
        {d.Remember && <><small>New reminder</small>{d.Remember}</>}
        {!!Object.keys(d.Beliefs ?? {}).length && <><small>Belief updates</small><Beliefs labels={d.Beliefs}/></>}
      </article>
    </div>
    {!!f.open_questions?.length && <details><summary>Open questions at this decision ({f.open_questions.length})</summary><Questions list={f.open_questions}/></details>}
    {!!f.public_rounds?.length && <PublicMemory rounds={f.public_rounds}/>}
    <details><summary>Exact model input</summary><pre>{step.Prompt}</pre></details>
    <details><summary>Parsed decision</summary><pre>{JSON.stringify(d,null,2)}</pre></details>
  </>;
}
