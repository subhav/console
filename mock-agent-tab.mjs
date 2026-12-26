import {startServer, openWindow} from "./e2e/harness.js";
import {writeFileSync,mkdirSync} from "node:fs"; import {test} from "node:test";
const out="mockups"; mkdirSync(out,{recursive:true});
const I=(d)=>`<svg viewBox="0 0 10 10" width="10" height="10" fill="none" stroke="currentColor" stroke-width="1.5"><path d="${d}"/></svg>`;
const IN=I("M3.5 1.5L7 5L3.5 8.5"), OUT=I("M6.5 1.5L3 5L6.5 8.5");
const cell=(k,g,b,x="")=>`<div class="cell ${k}"><span class="gutter">${g}</span><div class="body">${b}</div>${x}</div>`;
const mark=(e,d,extra="")=>`<span class="markers" style="visibility:visible">${e?`<span class="exit ${e==="✓"?"ok":"failed"}">${e}</span>`:""}<span class="duration">${d}</span>${extra}</span>`;
const STOP='<button class="icon stop"><svg viewBox="0 0 16 16" width="11" height="11"><rect x="3" y="3" width="10" height="10" rx="1" fill="currentColor"/></svg></button>';
const ran=(c,o,m="",after="")=>`<div class="command ran">${cell("input",IN,c,m)}<div class="output">${o?cell("stdout",OUT,o):""}</div>${after}</div>`;
const ask=(q,m="",on="")=>cell("input",IN,`<span class="q">${q}</span>${on?`<span class="on">${on}</span>`:""}`,m);
const say=(h)=>cell("stdout",OUT,`<div class="say">${h}</div>`);
const fold=(h)=>`<div class="fold">${I("M3.5 1.5L7 5L3.5 8.5")}${h}</div>`;
const turn=(...h)=>`<div class="command">${h.join("")}</div>`;
const prompt=(h,who="Claude")=>`<div class="cell current idle"><span class="gutter"><span class="who">${who}</span>${IN}</span><div class="body">${h}</div></div>`;
const HINT='<i class="cur"></i><span class="hint">Ask, or tell it what to do</span>';
const CSS=`.say,.q{font:14px/1.5 var(--ui);white-space:normal} .q{font-weight:600} .say p{margin:0 0 4px} .say code{font:12px var(--mono)}
.ran{margin:6px 12px 6px 22px;border:1px solid var(--border)!important;border-radius:6px;overflow:hidden}
.more{font:italic 12px/1.6 var(--ui);color:var(--accent)} .diff div{padding:0 8px;tab-size:4} .del{background:color-mix(in srgb,var(--err-fg) 10%,transparent)} .add{background:color-mix(in srgb,var(--ok) 13%,transparent)}
.fold{display:flex;align-items:center;gap:6px;margin-left:22px;font:italic 13px/1.8 var(--ui);color:var(--muted)}
.who{font:600 13px var(--ui);color:var(--accent)} .cur{display:inline-block;width:1px;height:1.15em;margin-bottom:-.22em;background:var(--fg)} .hint{font:14px var(--ui);color:var(--muted)}
.on{display:inline-block;margin-left:10px;padding:0 7px;border:1px solid var(--border);border-radius:5px;font:400 12px/1.6 var(--mono);color:var(--text-2)}
.ok3{display:flex;gap:6px;align-items:center;padding:6px 10px 8px 22px;font:13px var(--ui);border-top:1px solid var(--border)} .ok3 span{flex:1} .ok3 b{font-weight:400;padding:3px 12px;border-radius:6px;background:var(--hover-fill)} .ok3 b.d{background:var(--accent);color:#fff}
.start{font:14px/1.5 var(--ui);white-space:normal;padding:14px 22px 10px} .start h3{margin:0 0 4px;font:inherit;font-weight:600;color:var(--text-2)} .start .r{display:flex;gap:10px;padding:4px 8px;margin:0 -8px;border-radius:6px} .start .r.on2{background:var(--hover-fill)} .start .r span:first-child{flex:1} .start .r span+span{color:var(--text-2)}`;
const DIFF='<div class="diff"><div class="del">-\treturn e.value, ok</div><div class="add">+\tif !ok || c.now().After(e.expires) {</div><div class="add">+\t\treturn nil, false</div><div class="add">+\t}</div><div class="add">+\treturn e.value, true</div></div>';
const r=(a,b,c="")=>`<div class="r ${c}"><span>${a}</span><span>${b}</span></div>`;
const long=(last)=>[
 turn(ask("Port the CLI flags to the new parser",mark("","14m")),fold("Read 22 files, edited 9, ran 31 commands"),say("<p>All the flags go through <code>cli.Parse</code> now, and the old parser is gone. Two tests relied on its order of errors, so I changed them.</p>")),
 turn(ask("Why does CI take longer than here?",mark("","48s")),fold("Read 3 files, ran 2 commands"),say("<p>It has no build cache: the first 90 seconds of each run compile the standard library.</p>")),
 last].join("");
const scenes={
 "1-start":["New conversation - Claude",`<div class="start"><h3>Recent in ~/project</h3>${r("Port the CLI flags to the new parser","2 min ago")}${r("Fix cache expiry","yesterday")}${r("Why is CI slower than local?","3 days ago")}</div>`+prompt(HINT),360],
 "2-permission":["Fix TestExpire - Claude",turn(ask("Fix this",mark("","36s",STOP),"go test ./...&nbsp; exit 1"),fold("Read 2 files"),say("<p><code>Get</code> never compares an entry’s expiry with the time.</p>"))+ran("Edit cache/cache.go",DIFF)+ran("go test ./cache","ok  \texample/cache\t0.004s",mark("✓","1.2s"))+ran("git push origin fix-expiry","","",'<div class="ok3"><span>Claude asks to run this</span><b>Deny</b><b>Always Allow</b><b class="d">Allow</b></div>')+prompt('<i class="cur"></i><span class="hint">Or tell it what to do instead</span>'),560],
 "3-long":["Port the CLI flags - Claude",long(turn(ask("Now update the docs, and run everything",mark("","3m 12s",STOP)),fold("Read 6 files, edited 2")))+ran("go test ./...",'<span class="more">61 more lines above</span>\nok  \texample/api\t0.012s\nok  \texample/cache\t0.061s\n',mark("","41s"))+prompt('<i class="cur"></i><span class="hint">Add something, for when it’s done</span>'),560],
 "4-follow":["Port the CLI flags - Claude",long(turn(ask("Now update the docs, and run everything",mark("","3m 12s")),fold("Read 6 files, edited 2, ran 3 commands")))+prompt('<span class="hint">Shown as it goes on elsewhere. Type to go on in a copy</span>'),470],
};
test("m",async()=>{
 const {url}=await startServer({args:["-agent","cat"]});
 const w=await openWindow(url,"gnome"); const {page}=w; await page.addStyleTag({content:CSS});
 const cdp=await page.context().newCDPSession(page);
 await page.setViewportSize({width:980,height:500}); await w.menu("New Tab"); await w.prompt.waitFor(); await page.waitForTimeout(500);
 for(const [name,[title,html,height]] of Object.entries(scenes)){
  await page.setViewportSize({width:980,height});
  await page.evaluate(([title,h])=>{const con=[...document.querySelectorAll("rag-console")].at(-1); con.querySelector(".cells").innerHTML=h;
   const tw=document.createTreeWalker(document.body,NodeFilter.SHOW_TEXT);let n,k=0;while(n=tw.nextNode()){if(n.parentElement.closest("rag-console"))continue; if(/ - (bash|Claude)$/.test(n.data.trim())){k++;if(k===2)n.data=title;}}},[title,html]);
  await page.waitForTimeout(300);
  const x=await cdp.send("Page.captureScreenshot",{format:"png",clip:{x:0,y:0,width:980,height,scale:2}}); writeFileSync(out+"/"+name+".png",Buffer.from(x.data,"base64"));
 } await page.close();
});
