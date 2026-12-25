import type { Article } from "./Recap";
import { useEffect, useRef, useState } from "react";
import type { Board, ChatEntry, Player } from "@types";
import { Board as GameBoard } from "../components/Board";
import { Postgame, type Round } from "./Postgame";
import { FaCrown, FaSkull, FaTrophy } from "react-icons/fa";
import { Ballot, DeclarationPicker, Hand, TableEvent, TableLine } from "./Declarations";
import { AgentDebugger, type Trace, type Question } from "./AgentDebugger";
import { readTrace, saveTrace } from "./traceStore";
import "./Arena.css";

type Persona = {Name:string;Style:string;Tactic:string};
export type Match = {
  Article?: Article;
  Trace?: Trace[]; TraceKey?: string; Questions?: Question[];
  Report?: Round[]; DeckCount: number; DiscardCount: number;
  Players: Player[]; Models: string[]; Human: boolean;
  Round: number; Calls: number; Limit: number; Revision: number;
  Board: Board; President: number; Nominee: number; Phase: string;
  Winner: string; History: ChatEntry[];
  Turn: { Declaration: string; Seat: number; Task: string; Cards: string[] | null; Options: string[] | null };
};
type Status = {
  Roster?: Persona[];
  Connected: boolean; Models: { slug: string; display_name: string }[] | null;
  Match: Match | null; ID: string; Error: string; URL: string;
};
function shuffle(roster:Persona[]) {
  const pool = [...roster];
  return Array.from({length:5},()=>pool.splice(Math.floor(Math.random()*pool.length),1)[0].Name);
}
function savedGames():Match[] {
  try {return JSON.parse(localStorage.getItem("arenaReports") || "[]");} catch {return [];}
}
const usage = <a target="_blank" rel="noreferrer" href="https://chatgpt.com/settings/usage">Manage usage ↗</a>;

export default function Arena() {
  const [status, setStatus] = useState<Status>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [auto, setAuto] = useState(false);
  const [human, setHuman] = useState(false);
  const [picks, setPicks] = useState<string[]>([]);
  const [names,setNames]=useState<string[]>([]);
  const [saved,setSaved]=useState<Match[]>(savedGames);
  const [writing,setWriting]=useState(false);
  const [writeError,setWriteError]=useState("");
  const [autoRecap,setAutoRecap]=useState(true);
  const [debug,setDebug]=useState(false);
  const [archive,setArchive]=useState<Match>();
  const [declaration,setDeclaration]=useState("");
  const [limit, setLimit] = useState(0);
  // Keep already-running local servers compatible without losing the match or login.
  const [fullMatch, setFullMatch] = useState(() => sessionStorage.getItem("arenaFullMatch"));
  const [line, setLine] = useState("");
  const [delay, setDelay] = useState(2300);
  const log = useRef<HTMLDivElement>(null);
  const started = useRef(false);
  const retried = useRef("");
  const roster=status?.Roster ?? [];
  const m = archive ?? status?.Match;
  const turn = m?.Turn;
  const done = m?.Phase === "game_over";
  const myTurn = m?.Human && turn?.Seat === 0;
  const fullGame = m?.Limit === 0 || fullMatch === status?.ID;
  const capped = m && m.Limit > 0 && m.Calls >= m.Limit && !myTurn;

  async function writeRecap(game: Match, id?: string) {
    if (writing || !game.Report || game.Article || game.Phase!=="game_over") return;
    setWriting(true);
    setWriteError("");
    try {
      const Archive=id ? undefined : {
        Players:game.Players.map(({username,role})=>({username,role})), Winner:game.Winner, Report:game.Report,
      };
      const response=await fetch("/api/arena",{
        method:"POST",headers:{"Content-Type":"application/json"},
        body:JSON.stringify({Action:"recap",ID:id,Archive}),
      });
      if(!response.ok)throw new Error("Could not reach the match reporter.");
      const result: {Article?: Article; Error?: string}=await response.json();
      const Article=result.Article;
      if(!Article) throw new Error(result.Error || "The writer did not return a story.");
      if(id)setStatus(prev=>prev?.ID===id && prev.Match?{...prev,Match:{...prev.Match,Article}}:prev);
      else setArchive({...game,Article});
      const recent=savedGames().map(x=>JSON.stringify(x.History)===JSON.stringify(game.History)?{...x,Article}:x);
      setSaved(recent);
      try { localStorage.setItem("arenaReports",JSON.stringify(recent)); }
      catch { setError("Recap ready, but browser storage is full."); }
    } catch(e) {
      setWriteError(e instanceof Error ? e.message : "Could not reach the match reporter.");
    } finally {setWriting(false)}
  }

  async function send(Action: string, args: Record<string, unknown> = {}) {
    setBusy(true);
    setError("");
    try {
      const response = await fetch("/api/arena", {
        method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ Action, ID: status?.ID, Revision: m?.Revision, ...args }),
      });
      if (!response.ok) throw new Error(response.status === 403 ? await response.text() : "Start the local server with LOCAL_ARENA=1 and open 127.0.0.1:8081.");
      const next: Status = await response.json();
      if (next.URL) { window.location.assign(next.URL); return; }
      if(next.Match?.Phase==="game_over"){
        const history=JSON.stringify(next.Match.History);
        next.Match.Article=savedGames().find(x=>JSON.stringify(x.History)===history)?.Article;
      }
      setStatus(next);
      if (next.Match?.Phase==="game_over") {
        const {Trace, ...summary}=next.Match;
        const game={...summary,TraceKey:Trace?.length ? next.ID : undefined};
        const recent=[game,...savedGames().filter(x=>JSON.stringify(x.History)!==JSON.stringify(game.History))].slice(0,10);
        setSaved(recent);
        try {
          localStorage.setItem("arenaReports", JSON.stringify(recent));
          if (Trace) await saveTrace(recent.map(x=>x.TraceKey),game.TraceKey,Trace);
        }
        catch { setError("Could not save the full replay. The current report is still available."); }
      }
      if(Action==="step" && autoRecap && next.Match?.Phase==="game_over" &&
          (!next.Match.Limit || next.Match.Calls<next.Match.Limit)) {
        void writeRecap(next.Match,next.ID);
      }
      // One automatic correction per AI turn. Never retry an ambiguous network
      // failure, a user move, a changed revision, or a spent request cap.
      if (next.Error) {
        const key = next.ID + "/" + next.Match?.Revision;
        if (auto && Action === "step" && !myTurn && next.ID===status?.ID &&
            next.Match && next.Match.Revision===m?.Revision && retried.current!==key &&
            (next.Match.Limit===0 || next.Match.Calls<next.Match.Limit) &&
            /Retry this turn\.$/.test(next.Error)) {
          retried.current=key;
          return;
        }
        throw new Error(next.Error);
      }
      if (next.Models?.length && !next.Match) {
        const list = next.Models;
        if (next.Roster?.length) {
          setNames(shuffle(next.Roster));
          setPicks(Array.from({length:5},(_,i) => list[i % list.length].slug));
        }
      }
      if (args.FullGame) {
        setFullMatch(next.ID);
        sessionStorage.setItem("arenaFullMatch", next.ID);
      }
      if (Action === "start" || (Action === "extend" && args.FullGame && !fullGame)) setAuto(true);
      if (Action === "step") {setLine("");setDeclaration("");}
      if (Action === "end" || Action === "disconnect") setAuto(false);
    } catch (e) {
      setAuto(false);
      setError(e instanceof Error ? e.message : "Could not reach the game.");
    } finally { setBusy(false); }
  }

  useEffect(() => {
    if (started.current) return;
    started.current = true;
    void send("status");
  });
  useEffect(() => {
    if (log.current) log.current.scrollTop = log.current.scrollHeight;
  }, [m?.History?.length, m?.Revision]);
  useEffect(() => {
    if (!auto || !m || done || busy || myTurn || (capped && !fullGame) || error) return;
    const timer = window.setTimeout(() => capped ? void send("extend", { FullGame: true }) : void send("step"), delay);
    return () => clearTimeout(timer);
  });

  const failed = new URLSearchParams(location.search).get("signin") === "failed";
  return <main className="arena">
    <div className="wrap">
      <header><a href="/">← Home</a><strong>SECRET DICTATOR</strong><span>Local arena</span></header>
      <div className="split">
        <h1>{m ? done ? m.Winner + " win" : "Round " + m.Round : "AI vs. AI"}</h1>
        {status?.Connected && <div className="usage">Using ChatGPT plan · {usage}</div>}
      </div>
      {error && <div role="alert">{error} {usage} {m && <button disabled={busy} onClick={()=>send("login")}>Sign in again</button>}</div>}
      {failed && !status?.Connected && <div role="alert">Couldn’t complete sign-in. Check that you approved plan usage and try again.</div>}
      {done && m && <div className="controls">
        <FaTrophy/><b>Postgame report</b>
        {!!m.Trace?.length && <>
          <button aria-pressed={!debug} onClick={()=>setDebug(false)}>Report</button>
          <button aria-pressed={debug} onClick={()=>setDebug(true)}>Agent debugger</button>
        </>}
        <button disabled={busy||writing} onClick={()=>{setWriteError("");setDebug(false);if(archive)setArchive(undefined);else void send("end")}}>{archive?"Back to arena":"New match"}</button>
      </div>}
      {!m && <>
        <p>Watch five models play a hidden-role game, or take the first seat and argue your case.</p>
        {!status?.Connected ? <div className="paper connect">
          <h2>Bring your ChatGPT plan</h2>
          <p>Each AI sees its own role and cards, public moves and the conversation. These go to OpenAI when that seat acts. Eligible requests use your plan or credits.</p>
          <button className="primary" disabled={busy || !status} onClick={() => send("login")}>Continue with ChatGPT</button>
          <p>Local session only. No OpenRouter. {usage}</p>
        </div> : <>
          {status.Models?.length ? <>
            <div className="controls">{["Watch 5 AIs","Play with 4 AIs"].map((label,i) =>
              <button key={label} aria-pressed={human === !!i} onClick={() => setHuman(!!i)}>{label}</button>)}</div>
            <div className="paper">
              <div className="split"><h2>Cast the table</h2><button onClick={()=>setNames(shuffle(roster))}>Shuffle names</button></div>
              {names.map((name,i) => <div className="pick" key={i}>
                {human && !i ? <b>You</b> : <div>
                  <select aria-label={`Seat ${i+1} name`} value={name} onChange={e=>{
                    const value=e.target.value;
                    setNames(names.map((n,j)=>j===i?value:n===value?name:n));
                  }}>{roster.map(p=><option key={p.Name}>{p.Name}</option>)}</select>
                  <small>{roster.find(p=>p.Name===name)?.Style}</small>
                  <span>{roster.find(p=>p.Name===name)?.Tactic}</span>
                </div>}
                {human && !i ? <strong>Seat 1</strong> : <select aria-label={`Seat ${i+1} model`} value={picks[i]} onChange={e => setPicks(picks.map((v,j)=>i===j?e.target.value:v))}>
                  {status.Models?.map(model => <option key={model.slug} value={model.slug}>{model.display_name || model.slug}</option>)}
                </select>}
              </div>)}
            </div>
            <div className="split"><label>Play length <select value={limit} onChange={e=>setLimit(Number(e.target.value))}><option value={0}>Until game over</option>{[10,30,60,120,200].map(n=><option key={n} value={n}>{n} requests</option>)}</select></label>
            <button className="primary" disabled={busy} onClick={() => send("start",{Names:names,Models:picks.map((v,i)=>human && !i?"":v),Limit:limit || 200,FullGame:limit===0})}>Deal &amp; start →</button></div>
            <label><input type="checkbox" checked={autoRecap} onChange={e=>setAutoRecap(e.target.checked)}/> Write an AI recap after the game · 1 extra ChatGPT request within the limit</label>
            <p>One call per AI move or speaking turn. A full match can take over 100 requests. Autoplay retries an invalid response once within the request limit. Pause anytime. The postgame debugger saves model inputs and moves in this browser. Full games use your ChatGPT plan or credits until the winner is revealed.</p>
          </> : <button disabled={busy} onClick={()=>send("status")}>Reload models</button>}
          <button disabled={busy} onClick={()=>send("disconnect")}>Disconnect ChatGPT</button>
        </>}
      </>}
      {!m && saved.length>0 && <details className="paper saved"><summary>Saved reports ({saved.length}) · This browser</summary>
        {saved.map((game,i)=><div className="pick" key={i}>
          <button onClick={async ()=>{
            setDebug(false);
            setError("");
            const Trace=game.TraceKey ? await readTrace(game.TraceKey).catch(()=>undefined) : undefined;
            if(game.TraceKey && !Trace)setError("The saved trace is unavailable. Showing the report.");
            setArchive({...game,Trace});
          }}>{game.Winner} · {game.Round} rounds · {game.Calls} calls</button>
          <span>{game.Players.map(p=>p.username).join(" · ")}</span>
        </div>)}
        <button onClick={()=>{if(confirm("Delete all saved reports in this browser?")){localStorage.removeItem("arenaReports");setSaved([]);void saveTrace([]).catch(()=>setError("Could not clear debugger traces."))}}}>Clear reports</button>
      </details>}
      {m && turn && <>
        <div className="seats">{m.Players.map((p,i)=><div key={p.username} className={(p.is_executed?"out ":"")+(turn.Seat===i?"active":"")}>
          <small>{p.is_executed?<FaSkull/>:i===m.President?<FaCrown/>:null} {p.is_executed?"Executed":i===m.President?"President":i===m.Nominee?"Nominee":"Seat "+(i+1)}</small>
          <b>{p.username}</b><small>{roster.find(x=>x.Name===p.username)?.Style}</small><small>{m.Models[i] || "Human"}</small>
          {p.role!=="hidden" && <strong className={p.role}>{p.role}</strong>}
        </div>)}</div>
        {done && (debug && m.Trace?.length ? <AgentDebugger m={m}/> : <Postgame m={m} writing={writing} error={writeError} connected={!!status?.Connected}
            write={()=>void writeRecap(m,archive?undefined:status?.ID)}/>)}
        {!done && <div className="layout">
          <div className="board-wrap"><GameBoard board={m.Board} deckCount={m.DeckCount} discardCount={m.DiscardCount}/></div>
          <div className="desk">
          <div className="paper feed" ref={log} aria-live="polite">
            {!m.History?.length && <p>The deal is private. {m.Players[m.President].username} opens with a nomination.</p>}
            {m.History?.map((entry,i)=>entry.sender_name==="Table"?<TableEvent key={i} text={entry.text}/>:
              <TableLine key={i} name={entry.sender_name} text={entry.text}/>)}
          </div>
          <aside className="paper">
            <small>{m.Calls}{fullGame ? " requests · Full game" : ` / ${m.Limit} requests`}</small>
            {!done && status && !fullGame && !capped && (
              <button disabled={busy} onClick={() => {
                sessionStorage.setItem("arenaFullMatch", status.ID);
                setFullMatch(status.ID);
                setAuto(true);
              }}>Play until game over</button>
            )}
            <h2>{done?"Roles revealed":m.Players[turn.Seat].username+" · "+turn.Task}</h2>
            {!done && (myTurn ? <>
              {turn.Cards && <div className="private-cards">Your private hand <Hand cards={turn.Cards}/></div>}
              {["Discuss","Nominate","Execute"].includes(turn.Task) && <textarea placeholder="Say something to the table…" value={line} onChange={e=>setLine(e.target.value)} maxLength={220}/>}
              {turn.Declaration && <DeclarationPicker kind={turn.Declaration} value={declaration} onChange={setDeclaration}/>}
              <div className="controls">{turn.Options?.map(v=><button disabled={busy || (v==="speak"&&!line.trim())} key={v} onClick={()=>send("step",{Choice:v,Line:line,Declaration:declaration})}>{turn.Task==="Vote" ? <Ballot vote={v}/> : v}</button>)}</div>
            </> : capped && !fullGame ? <button className="primary" disabled={busy} onClick={()=>send("extend", { FullGame: true })}>Play until game over</button> : <>
              <p>{busy?"Waiting for the model…":auto?"Playing automatically":"Paused"}</p>
              <div className="controls"><button className="primary" onClick={()=>setAuto(!auto)} disabled={!!error}>{auto?"Pause":"Resume"}</button>
              <button disabled={busy || auto || !!capped} onClick={()=>send("step")}>{error?"Retry":"Step"}</button></div>
              <label>Reading time <select value={delay} onChange={e=>setDelay(Number(e.target.value))}><option value={500}>Fast</option><option value={2300}>2 sec</option><option value={5000}>5 sec</option></select></label>
            </>)}
            <hr/>
            <button disabled={busy} onClick={()=>{if(done||confirm("End this game and clear the table?"))void send("end")}}>{done?"New match":"End match"}</button>
          </aside>
          </div>
        </div>}
      </>}
    </div>
  </main>;
}
