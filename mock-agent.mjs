import {startServer, openWindow} from "./e2e/harness.js";
import {writeFileSync,mkdirSync,chmodSync} from "node:fs"; import {test} from "node:test";
const out="mockups"; mkdirSync(out,{recursive:true});
const I=(d)=>`<svg viewBox="0 0 10 10" width="10" height="10" fill="none" stroke="currentColor" stroke-width="1.5"><path d="${d}"/></svg>`;
const IN=I("M3.5 1.5L7 5L3.5 8.5"), OUT=I("M6.5 1.5L3 5L6.5 8.5");
const cell=(k,g,b,x="")=>`<div class="cell ${k}"><span class="gutter">${g}</span><div class="body">${b}</div>${x}</div>`;
const say=(h)=>`<div class="say">${h}</div>`;
const mark=(e,d,extra="")=>`<span class="markers" style="visibility:visible">${extra}<span class="exit ${e==="✓"?"ok":"failed"}">${e}</span><span class="duration">${d}</span></span>`;
const ran=(c,o,m)=>`<div class="command ran">${cell("input",IN,c,m)}<div class="output">${o?cell("stdout",OUT,o):""}</div></div>`;
const CSS=`.say{font:14px/1.5 var(--ui);white-space:normal} .say p{margin:0 0 6px} .say code{font:12px var(--mono)} .q{font:600 14px/1.5 var(--ui);white-space:normal}
.ran{margin:6px 12px 6px 22px;border:1px solid var(--border)!important;border-radius:6px;overflow:hidden} .did{font:13px/1.7 var(--ui);color:var(--muted);white-space:normal}
.more{font:italic 12px/1.6 var(--ui);color:var(--accent)} .diff div{padding:0 8px;tab-size:4} .del{background:color-mix(in srgb,var(--err-fg) 10%,transparent)} .add{background:color-mix(in srgb,var(--ok) 13%,transparent)}
.who{font:600 13px var(--ui);color:var(--accent)} .cur{display:inline-block;width:1px;height:1.15em;margin-bottom:-.22em;background:var(--fg)} .hint{font:14px var(--ui);color:var(--muted)}
.start{padding-top:4px} .start h3{margin:14px 0 4px;font:inherit;font-weight:600;color:var(--text-2)} .start .r{display:flex;gap:10px;padding:5px 8px;margin:0 -8px;border-radius:6px} .start .r:first-of-type{} .start .r.on{background:var(--hover-fill)} .start .r span:first-child{flex:1;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap} .start .r span+span,.start p{color:var(--text-2)} .start p{margin:4px 0 0}`;
test("m",async()=>{
 const {url,dir}=await startServer({args:["-agent","cat"]});
 writeFileSync(dir+"/go",'#!/bin/sh\nprintf -- "--- FAIL: TestExpire (0.00s)\\n    cache_test.go:41: got \\"old\\", want nothing\\nFAIL\\nFAIL\\texample/cache\\t0.004s\\n"; exit 1\n');chmodSync(dir+"/go",0o755);
 const w=await openWindow(url,"gnome"); const {page}=w; await page.addStyleTag({content:CSS});
 const cdp=await page.context().newCDPSession(page); const size=async(height)=>{await page.setViewportSize({width:980,height});}; const snap=async(f)=>{const {width,height}=page.viewportSize(); const r=await cdp.send("Page.captureScreenshot",{format:"png",clip:{x:0,y:0,width,height,scale:2}}); writeFileSync(f,Buffer.from(r.data,"base64"));}; await size(460);
 await w.run("PATH=$PWD:$PATH; clear"); await w.run("go test ./...");
 await w.front.locator(".command").last().hover(); await page.waitForTimeout(200);
 const box=await w.front.getByRole("button",{name:"Ask the agent about this"}).last().boundingBox();
 await page.evaluate(async ({x,y})=>{const {MenuElement}=await import("./src/menu.js"); const t=(text)=>({text,run(){}});
  const m=new MenuElement(()=>[t("Ask a new agent"),t("Ask “Fix cache expiry”"),t("Ask “Port the CLI flags”"),null,t("Copy for an agent")]); document.body.append(m); await m.updateComplete; m.showAt(x-190,y+18);},box);
 await page.waitForTimeout(400); await snap(out+"/1-ask.png");
 await page.keyboard.press("Escape");
 await w.front.locator(".command").last().hover(); await w.front.getByRole("button",{name:"Ask the agent about this"}).last().click(); await page.locator("rag-agent .chosen").waitFor();
 await page.evaluate(()=>{const r=(a,b,c="")=>`<div class="r ${c}"><span>${a}</span><span>${b}</span></div>`;
  document.querySelector("rag-agent .log").innerHTML=`<div class="start"><h3>Ask Claude</h3>${r("New conversation","~/project","on")}<h3>Or go on from one in ~/project</h3>${r("Fix cache expiry","20 min ago")}${r("Port the CLI flags to the new parser","yesterday")}${r("Why is CI slower than local?","3 days ago")}<p>You talk to a copy, which knows all it did. The conversation itself isn’t changed.</p></div>`;});
 await page.waitForTimeout(200); await snap(out+"/2-panel.png");
 await page.getByRole("button",{name:"Close panel"}).click(); await size(620); await w.menu("New Tab"); await w.prompt.waitFor(); await page.waitForTimeout(500);
 const html=`<div class="command">${cell("input",IN,'<span class="q">Fix TestExpire</span>')}<div class="output">${cell("stdout",OUT,say("<div class='did'>Read cache/cache.go, cache/cache_test.go</div><p><code>Get</code> never compares an entry’s expiry with the time. I’ll do that, and run the test.</p>"))}</div></div>
 ${ran('Edit cache/cache.go','<div class="diff"><div class="del">-\treturn e.value, ok</div><div class="add">+\tif !ok || c.now().After(e.expires) {</div><div class="add">+\t\treturn nil, false</div><div class="add">+\t}</div><div class="add">+\treturn e.value, true</div></div>','')}
 ${ran('go test ./cache','ok  \texample/cache\t0.004s',mark("✓","1.2s"))}
 ${ran('go vet ./... && go test ./...','<span class="more">214 more lines above</span>\nok  \texample/server\t0.212s\nok  \texample/cache\t0.061s',mark("✓","9.4s"))}
 <div class="command">${cell("stdout",OUT,say("<p>Fixed: an expired entry is now treated as missing. All tests pass.</p>"))}</div>
 <div class="cell current idle"><span class="gutter"><span class="who">Claude</span>${IN}</span><div class="body"><i class="cur"></i><span class="hint">Ask, or tell it what to do</span></div></div>`;
 await page.evaluate((h)=>{const con=[...document.querySelectorAll("rag-console")].at(-1); con.querySelector(".cells").innerHTML=h;
  const tw=document.createTreeWalker(document.querySelector("rag-tabs")??document.body,NodeFilter.SHOW_TEXT);let n,k=0;while(n=tw.nextNode())if(/bash/.test(n.data)){k++; if(k===2)n.data="Fix TestExpire - Claude";}},html);
 await page.waitForTimeout(300); await snap(out+"/3-tab.png"); await page.close();
});
