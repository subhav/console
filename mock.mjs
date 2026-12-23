import {startServer, open} from "./e2e/harness.js"; import {test} from "node:test"; import {existsSync, mkdirSync, readFileSync} from "node:fs";
// Drawn into the real app, so with its fonts, colors and spacing. See README.md.
const D="mockups/"; mkdirSync(D,{recursive:true});
// Windows' icons, if there's a copy of its font: it can't be in here.
const SEGOE=process.env.SEGOE_ICONS; const seg=SEGOE&&existsSync(SEGOE)?readFileSync(SEGOE).toString("base64"):"";
const I=(d,w=10)=>`<svg viewBox="0 0 10 10" width="${w}" height="${w}" fill="none" stroke="currentColor" stroke-width="1.5"><path d="${d}"/></svg>`;
const IN=I("M3.5 1.5L7 5L3.5 8.5"), OUT=I("M6.5 1.5L3 5L6.5 8.5"), ERR=I("M2 2l6 6M8 2l-6 6");
const cell=(k,g,b,x="")=>`<div class="cell ${k}"><span class="gutter">${g}</span><div class="body">${b}</div>${x}</div>`;
const mark=(e,d,t,extra="")=>`<span class="markers" style="visibility:visible">${extra}<span class="exit ${e==="✓"?"ok":"failed"}">${e}</span><span class="duration">${d}</span>${t?`<span class="time">${t}</span>`:""}</span>`;
const cmd=(t,outs,m="",cls="")=>`<div class="command ${cls}">${cell("input",IN,t,m)}<div class="output">${outs}</div></div>`;
const v=(s)=>`<span class="tok-variableName">${s}</span>`, st=(s)=>`<span class="tok-string">${s}</span>`;
const FAIL=`--- FAIL: TestExpire (0.05s)
    cache_test.go:31: entry still there after 50ms
FAIL	example/cache	0.061s`;
const test1=(extra)=>cmd(`${v("go")} test ./...`,cell("stdout",OUT,`ok  	example/server	0.212s\n${FAIL}`),mark("1","1.4s","2:14 PM",extra),"failed");
const git=cmd(`${v("git")} status -s`,cell("stdout",OUT,` M cache/cache.go\n M cache/cache_test.go`));
const prompt=(who,body="",cls="idle")=>`<div class="cell current ${cls}"><span class="gutter"><span class="dir"><bdi>${who}</bdi></span>${IN}</span><div class="body">${body}<i class="cur"></i></div></div>`;
const ask=(text,btns)=>`<div class="cell current stdin prompting ask"><span class="gutter">${IN}</span><div class="body">${text}<span class="btns">${btns.map((b,i)=>`<button class="${i?"":"pri"}">${b}</button>`).join("")}</span></div></div>`;
const step=(t,r)=>`<div class="step"><span>${t}</span><span class="r">${r}</span></div>`;
const diff=`<div class="diff"><div class="del">-	if now.After(e.at) {</div><div class="add">+	if now.After(e.at.Add(c.ttl)) {</div></div>`;
const why="The test is right. <code>Get</code> compares the current time with when the entry was <em>stored</em>, not when it expires, and <code>Set</code> refreshes that time on every read. So an entry that’s read often never goes away.";
const CSS=`:root{--mono:"Cascadia Mono" !important;--ui:Inter !important}
.say{font-family:var(--ui);white-space:normal;line-height:1.5} .say p{margin:0 0 6px} .say code{font-family:var(--mono)}
.cur{display:inline-block;width:1px;height:1.15em;margin-bottom:-.22em;background:var(--fg);vertical-align:baseline}
.step{display:flex;gap:10px;font-family:var(--ui);color:var(--muted);line-height:1.6} .step code{font-family:var(--mono)} .step .r{color:var(--muted)} .step .ok{color:var(--ok)}
.diff{margin:3px 0 7px;border-left:2px solid var(--fold);tab-size:4} .diff div{padding:0 8px} .del{background:color-mix(in srgb,var(--err-fg) 10%,transparent)} .add{background:color-mix(in srgb,var(--ok) 13%,transparent)}
.ask .body{font-family:var(--ui)} .ask code{font-family:var(--mono)} .btns{display:inline-flex;gap:6px;margin-left:auto;padding-left:12px}
.btns button,.mini{font:12px var(--ui);padding:2px 10px;border:1px solid var(--fold);border-radius:4px;background:var(--bg);color:var(--fg)} .btns .pri{background:var(--accent);border-color:var(--accent);color:#fff}
.mini{padding:0 7px;font-size:11px;color:var(--accent)}
.ctx{display:inline-block;font:11px/16px var(--mono);color:var(--accent);border:1px solid var(--fold);border-radius:3px;padding:0 6px;background:var(--surface);margin-right:6px;white-space:nowrap}
.note{font-family:var(--ui);color:var(--muted)}`;
const desk=async(url,name,h,cells,o={})=>{const c=await open(url,{origin:"http://wails.localhost",platform:"windows"}); const {page}=c;
 await page.addInitScript(()=>{window.chrome={webview:{postMessage(){}}}}); await page.reload(); await page.waitForFunction(()=>document.querySelector("rag-console")?.session.shellName);
 await page.addStyleTag({content:`@font-face{font-family:"Segoe Fluent Icons";src:url(data:font/ttf;base64,${seg})}`+CSS});
 if(o.agentTab){await page.locator(".new:visible").first().click(); await page.waitForTimeout(900);}
 const cdp=await page.context().newCDPSession(page); await cdp.send("Emulation.setDeviceMetricsOverride",{width:o.w??860,height:h,deviceScaleFactor:2,mobile:false}); await page.waitForTimeout(400);
 await page.evaluate(({cells,o})=>{const con=[...document.querySelectorAll("rag-console")].find(e=>e.checkVisibility({visibilityProperty:true})); const box=con.querySelector(".cells"); box.innerHTML=cells;
  if(o.panel){const pg=con.parentElement; pg.style.cssText+="display:flex;flex-direction:row"; con.style.flex="1"; const d=document.createElement("div"); d.style.cssText="flex:none;width:350px;border-left:1px solid var(--line,#ddd);display:flex;flex-direction:column;background:var(--panel,var(--bg))"; d.innerHTML=o.panel; pg.append(d);}
  if(o.titles){const w=document.createTreeWalker(document.querySelector("rag-tabs"),NodeFilter.SHOW_TEXT);let i=0,n;while(n=w.nextNode())if(/ - bash|^\s*(project|bash)\s*$/.test(n.data)&&i<o.titles.length)n.data=o.titles[i++];}
 },{cells,o}); await page.waitForTimeout(300); await page.screenshot({path:D+name+".png"}); await page.close();};
const phone=async(url,name,html,o={})=>{const c=await open(url); const {page}=c; await page.emulateMedia({colorScheme:o.dark?"dark":"light"}); await page.setViewportSize({width:390,height:780}); const cdp=await page.context().newCDPSession(page); await cdp.send("Emulation.setDeviceMetricsOverride",{width:390,height:780,deviceScaleFactor:2,mobile:false});
 await page.evaluate((h)=>{document.body.innerHTML=h},html); await page.addStyleTag({content:CSS+PH}); await page.waitForTimeout(300); await page.screenshot({path:D+name+".png"}); await page.close();};
const PH=`body{margin:0;display:flex;flex-direction:column;height:100vh;background:var(--bg);--mono-size:13px;--icon:10px;--beside:6px;--gutter:22px;overflow:hidden}
.st{display:flex;justify-content:space-between;padding:12px 26px 6px;font:600 14px var(--ui)} .top{display:flex;align-items:center;gap:10px;padding:6px 14px 10px;border-bottom:1px solid var(--border);font:600 17px/22px var(--ui)} .top small{display:block;font:12px/15px var(--ui);color:var(--muted)} .top .g{flex:1;min-width:0} .top svg{color:var(--accent)}
.big{font:700 28px var(--ui);padding:8px 18px 10px} .sec{font:600 12px var(--ui);color:var(--muted);padding:16px 18px 5px}
.row{display:flex;gap:10px;align-items:center;padding:10px 18px;border-bottom:1px solid var(--border)} .row .t{flex:1;min-width:0;font:13px/19px var(--mono);white-space:nowrap;overflow:hidden;text-overflow:ellipsis} .row small{display:block;font:12px/17px var(--ui);color:var(--muted);overflow:hidden;text-overflow:ellipsis} .row .e{font:12px var(--ui);color:var(--muted)} .row.y{background:var(--prompting)} .row.y small{color:var(--prompting-fg)}
.scroll{flex:1;min-height:0;overflow:hidden;display:flex;flex-direction:column;justify-content:flex-end} .cell.current{flex:none}
.keys{display:flex;gap:6px;padding:7px 8px;background:var(--bar,#f3f3f3);border-top:1px solid var(--border)} .keys b{flex:1;text-align:center;font:13px/32px var(--ui);background:var(--bg);border:1px solid var(--border);border-radius:6px}
.kb{height:236px;background:color-mix(in srgb,var(--fg) 14%,var(--bg));padding:8px 4px;box-sizing:border-box;display:flex;flex-direction:column;gap:9px} .kb div{display:flex;gap:5px;justify-content:center} .kb i{font:19px/42px var(--ui);width:33px;text-align:center;background:var(--bg);border-radius:5px}
.answers{display:flex;gap:8px;padding:10px 12px;background:var(--prompting)} .answers button{flex:1;font:600 15px/40px var(--ui);border-radius:8px;border:1px solid var(--fold);background:var(--bg);color:var(--fg)} .answers .pri{background:var(--accent);border-color:var(--accent);color:#fff}
.sheet{position:absolute;z-index:9;left:0;right:0;bottom:0;background:var(--bg);border-radius:14px 14px 0 0;box-shadow:0 0 0 100vh rgba(0,0,0,.32);padding:8px 0 22px} .sheet h3{font:13px/19px var(--mono);margin:0;padding:10px 18px 12px;border-bottom:1px solid var(--border)} .sheet h3 small{display:block;font:12px/18px var(--ui);color:var(--muted)} .sheet p{margin:0;font:16px/46px var(--ui);padding:0 18px;border-bottom:1px solid var(--border)} .sheet p:last-child{border:0}
.grab{width:36px;height:4px;border-radius:2px;background:var(--fold);margin:0 auto}`;
const ST=`<div class="st"><span>2:16</span><span>5G</span></div>`;
const back=I("M6.5 1.5L3 5L6.5 8.5",18), more=`<svg width="20" height="20" viewBox="0 0 20 20" fill="currentColor"><circle cx="4" cy="10" r="1.6"/><circle cx="10" cy="10" r="1.6"/><circle cx="16" cy="10" r="1.6"/></svg>`;
const top=(t,s)=>`${ST}<div class="top">${back}<div class="g">${t}<small>${s}</small></div>${more}</div>`;
const row=(t,s,e,y="")=>`<div class="row ${y}"><div class="t">${t}<small>${s}</small></div><span class="e">${e}</span></div>`;
const kb=`<div class="kb">${["qwertyuiop","asdfghjkl","zxcvbnm"].map(r=>`<div>${[...r].map(k=>`<i>${k}</i>`).join("")}</div>`).join("")}<div><i style="width:80px;font-size:14px">123</i><i style="width:190px"></i><i style="width:80px;font-size:14px">Run</i></div></div>`;
const wide=cmd(`${v("make")} deploy`,cell("stdout",OUT,`building server… done\nuploading 41 MB to devbox… done\n12 files on devbox differ from this build`),"","");
test("x",async()=>{const {url}=await startServer({}); await Promise.all([
 desk(url,"a1",430,cmd(`<span class="say">why does TestExpire fail?</span>`,cell("stdout",OUT,`${step("Read <code>cache/cache.go</code>, <code>cache/cache_test.go</code>","")}<div class="say"><p>${why}</p><p>I’d compare with the expiry instead:</p></div>${step("Edited <code>cache/cache.go</code>",`<span class="ok">+1</span> −1`)}${diff}`))+ask(`Claude wants to run <code>go test ./...</code>`,["Allow","Always","Deny"]),{agentTab:1,titles:["project - bash","Claude - project"]}),
 desk(url,"a2",430,git+test1(`<button class="mini">Ask Claude</button>`)+prompt("project",`${v("go")} test -run TestExpire -v ./cache `),{w:1000,panel:`<div style="font:600 14px/36px var(--ui);padding:0 12px;border-bottom:1px solid var(--border)">Claude</div><div class="say" style="flex:1;padding:10px 12px;font-size:13px"><p><span class="ctx">go test ./...  exit 1</span></p><p>${why}</p><p>To see it on its own:</p><p style="display:flex;gap:8px;align-items:center;border:1px solid var(--border);border-radius:4px;padding:5px 8px"><code style="flex:1;font-size:12px">go test -run TestExpire -v ./cache</code><button class="mini">To prompt</button></p></div><div style="margin:10px 12px;border:1px solid var(--fold);border-radius:4px;padding:6px 8px;font:13px var(--ui);color:var(--muted)">Ask about this command</div>`}),
 desk(url,"a3",430,git+test1("")+cmd(`<span class="say">why?</span>`,cell("stdout",OUT,`<div class="say"><p>${why}</p></div>${step("Read <code>cache/cache.go</code>","")}`),`<span class="markers" style="visibility:visible">Claude&nbsp; 6.2s</span>`)+prompt("Claude",`<span class="say">fix it and run the test again</span>`)),
 phone(url,"p1",`${ST}<div class="big">devbox</div><div class="sec">Waiting for you</div>${row("make deploy","Overwrite 12 files? [y/N]","1 min","y")}<div class="sec">Running</div>${row("claude rc","~/Projects/console","3 h")}${row("go test -count=50 ./...","~/Projects/cache","4 min")}<div class="sec">At the prompt</div>${row("git push","~/Projects/console &nbsp;·&nbsp; done, 0.9s","12 min")}${row("tail -100 app.log","/var/log &nbsp;·&nbsp; done","2 h")}<div style="flex:1"></div><div class="row" style="justify-content:center;border:0;border-top:1px solid var(--border);padding:16px;font:600 16px var(--ui);color:var(--accent)">New Session</div>`),
 phone(url,"p2",`${top("project","devbox")}<div class="scroll">${git}${cmd(`${v("go")} test ./...`,cell("stdout",OUT,`ok  	example/server	0.212s\n${FAIL}`),"","failed")}${prompt("project",`${v("go")} test -run TestE`)}</div><div class="keys"><b>Tab</b><b>^C</b><b>-</b><b>/</b><b>|</b><b>↑</b><b>↓</b></div>${kb}`),
 phone(url,"p3",`${top("make deploy","devbox · project · 1 min")}<div class="scroll">${wide}<div class="cell current stdin prompting"><span class="gutter">${IN}</span><div class="body"><span class="lead">Overwrite 12 files? [y/N] </span><i class="cur"></i></div></div></div><div class="answers"><button class="pri">y</button><button>N</button><button>^C</button></div><div style="height:20px;background:var(--prompting)"></div>`),
 phone(url,"p4",`${top("project","devbox")}<div class="scroll" style="justify-content:flex-start">${git}${cmd(`${v("go")} test ./...`,cell("stdout",OUT,`ok  	example/server	0.212s\n${FAIL}`),"","failed selected")}${prompt("project")}</div><div class="sheet"><div class="grab"></div><h3>go test ./...<small>exit 1 · 1.4s · project · 2:14 PM</small></h3><p>Run Again</p><p>Edit in Prompt</p><p>Copy Output</p><p>Find in Output</p><p>Ask Claude</p></div>`),
]);});
