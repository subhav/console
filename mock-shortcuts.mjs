import {startServer, open, fakeSSH} from "./e2e/harness.js"; import {test} from "node:test"; import {existsSync, mkdirSync, readFileSync} from "node:fs";
// Shortcuts, drawn into the real app, as mock.mjs does. See README.md.
const D="mockups/"; mkdirSync(D,{recursive:true});
const SEGOE=process.env.SEGOE_ICONS; const seg=SEGOE&&existsSync(SEGOE)?readFileSync(SEGOE).toString("base64"):"";
const starPath="M8 1.6l1.95 4.1 4.45.6-3.25 3.1.8 4.45L8 11.7l-3.95 2.15.8-4.45L1.6 6.3l4.45-.6z";
const star=(p,on)=>p==="windows"?`<span style="font:16px 'Segoe Fluent Icons'">${on?"\uE735":"\uE734"}</span>`:`<svg width="16" height="16" viewBox="0 0 16 16" fill="${on?"currentColor":"none"}" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round"><path d="${starPath}"/></svg>`;
const CSS=`:root{--mono:"Cascadia Mono" !important;--ui:Inter !important}
.address .star{border:0;background:none;color:var(--text-2);width:30px;display:inline-flex;align-items:center;justify-content:center;padding:0;align-self:stretch} .address .star.on{color:var(--accent)}
.offered .choice{display:flex;gap:12px} .offered .choice .text{flex:none !important;min-width:84px} .offered .d{text-align:left !important;margin:0 !important} .offered .d{flex:1 !important;color:var(--text-2);overflow:hidden;text-overflow:ellipsis} .offered .do{color:var(--text-2)}
.fly{position:fixed;z-index:9;width:310px;box-sizing:border-box;padding:14px 16px;border:1px solid var(--stroke);border-radius:var(--float-radius);background:var(--menu);color:var(--text);box-shadow:var(--float-shadow);font:var(--chrome-font)}
.fly h3{margin:0 0 10px;font:inherit;font-weight:600} .fly label{display:grid;grid-template-columns:84px 1fr;align-items:center;margin-bottom:8px;color:var(--text-2)}
.fly i{font-style:normal;color:var(--text);border:1px solid var(--stroke);border-radius:var(--radius);padding:3px 8px;background:var(--bg);min-height:20px;white-space:nowrap;overflow:hidden} .fly i.f{outline:2px solid var(--accent);outline-offset:-1px} .fly i.n{border-color:transparent;background:none;padding-left:0} .fly i.p{color:var(--text-2)} .fly u{text-decoration:none;background:Highlight;color:HighlightText}
.fly .b{display:flex;gap:8px;justify-content:flex-end;margin-top:14px} .fly b{font-weight:400;border:1px solid var(--stroke);border-radius:var(--radius);padding:3px 16px;background:var(--bg)} .fly b.pri{background:var(--accent);border-color:var(--accent);color:#fff}
.prod .host{background:color-mix(in srgb,#d13438 15%,transparent) !important;color:#b3262b !important;border-radius:var(--radius)}`;
const ch=(t,d,o="",sel)=>`<div class="choice" role="option" aria-selected="${!!sel}"><span class="text">${t}</span><span class="d">${d}</span><span class="do">${o}</span></div>`;
const grp=(t)=>`<div class="group">${t}</div>`;
const it=(t,k="")=>`<div class="item" role="menuitem"><span class="text">${t}</span>${k?`<span class="key">${k}</span>`:""}</div>`, ln=`<div class="line"></div>`;
test("x",async()=>{const {bin}=fakeSSH(); const servers=await Promise.all(["devbox","prod"].map(h=>startServer({env:{PATH:`${bin}:${process.env.PATH}`},args:["web","-addr","127.0.0.1:0","-ssh",h]})));
 await Promise.all(["windows","gnome"].map(async(p)=>{const T=(s)=>p==="gnome"?s.replace("New tab","New Tab").replace("New window","New Window"):s;
 const make=async(i,dir,runs,w=720,h=320)=>{const c=await open(servers[i].url,{origin:"http://wails.localhost",platform:p}); const {page}=c; await page.addInitScript(()=>{window.chrome={webview:{postMessage(){}}}}); await page.reload(); await page.waitForFunction(()=>document.querySelector("rag-console")?.session.shellName);
  await page.addStyleTag({content:`@font-face{font-family:"Segoe Fluent Icons";src:url(data:font/ttf;base64,${seg})}`+CSS}); await c.run(`mkdir -p ${dir} && cd ${dir} && clear`); for(const r of runs) await c.run(r);
  await page.setViewportSize({width:w,height:h}); const cdp=await page.context().newCDPSession(page); await cdp.send("Emulation.setDeviceMetricsOverride",{width:w,height:h,deviceScaleFactor:2,mobile:false}); await page.waitForTimeout(400); return page;};
 const snap=async(page,n)=>{await page.waitForTimeout(250);await page.screenshot({path:`${D}sc-${p}-${n}.png`});};
 const page=await make(0,"~/Projects/console",["git init -q . 2>/dev/null; date +%A"]);
 const setStar=(on)=>page.evaluate(([html,on])=>{document.querySelector(".address .star")?.remove(); const b=document.createElement("button"); b.className="star"+(on?" on":""); b.innerHTML=html; document.querySelector("rag-nav .chevron").before(b)},[star(p,on),on]);
 await setStar(true);
 await page.evaluate(()=>{const r=document.querySelector(".address .star").getBoundingClientRect(); const f=document.createElement("div"); f.className="fly"; f.style.top=r.bottom+6+"px"; f.style.left=Math.min(r.right-310,innerWidth-318)+"px"; f.innerHTML=`<h3>Shortcut added</h3><label>Name<i class="f"><u>console</u></i></label><label>Address<i class="n">devbox:~/Projects/console</i></label><label>Shell<i>Default (bash)</i></label><label>Run first<i class="p">Nothing</i></label><div class="b"><b>Remove</b><b class="pri">Done</b></div>`; document.body.append(f)});
 await snap(page,"1"); await page.evaluate(()=>document.querySelector(".fly").remove());
 await page.locator("rag-nav .chevron").click(); await page.waitForTimeout(300);
 const list=(h)=>page.evaluate(h=>{document.querySelector(".offered").innerHTML=h},h);
 await list(grp("Shortcuts")+ch("console","~/Projects/console")+ch("logs","/var/log &nbsp;·&nbsp; tail -F app.log","new tab",1)+ch("prod","prod:/srv/app","new window")+grp("Recent folders")+ch("~/Projects","")+ch("/etc/nginx","")); await snap(page,"2");
 await page.evaluate(()=>{document.querySelector(".address input").value="lo"}); await list(grp("Shortcuts")+ch("logs","/var/log &nbsp;·&nbsp; tail -F app.log","new tab",1)+grp("Recent folders")+ch("/usr/local/lib","")); await snap(page,"3");
 await page.keyboard.press("Escape"); await page.keyboard.press("Escape"); await page.waitForTimeout(200); await page.locator(".new:visible").first().click({button:"right"}); await page.waitForTimeout(300);
 await page.evaluate(h=>{document.querySelector("rag-menu:popover-open").innerHTML=h},it(T("New tab"),"Ctrl+T")+it(T("New window"),"Ctrl+N")+ln+it("console")+it("logs")+ln+it(T("New tab with zsh"))+it(T("New tab with fish"))); await snap(page,"4"); await page.close();
 const q=await make(1,"~/app",["date +%A"],720,320); await q.evaluate(()=>document.querySelector(".address").classList.add("prod")); await snap(q,"5"); await q.close();
 }));});
