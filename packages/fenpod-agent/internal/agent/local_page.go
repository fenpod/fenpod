package agent

import "net/http"

// localPageHTML is the status page the tray opens. It is self-contained (no assets, no
// token) and only reads /local/status, which is loopback-only like this page.
const localPageHTML = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>Fenpod agent</title>
<style>
body{font:14px/1.5 "Segoe UI",system-ui,sans-serif;margin:2rem auto;max-width:44rem;padding:0 1rem;color:#1f2328;background:#f6f8fa}
h1{font-size:1.3rem;margin:0 0 .2rem}
.sub{color:#59636e;margin-bottom:1.2rem}
.card{background:#fff;border:1px solid #d1d9e0;border-radius:8px;padding:1rem 1.2rem;margin-bottom:1rem}
.state{font-size:1.1rem;font-weight:600}
.busy{color:#9a6700}.ok{color:#1a7f37}.warn{color:#bc4c00}.off{color:#d1242f}
dl{display:grid;grid-template-columns:11rem 1fr;gap:.3rem 1rem;margin:0}
dt{color:#59636e}dd{margin:0;word-break:break-word}
ul{margin:.2rem 0 0;padding-left:1.2rem}
</style></head><body>
<h1>Fenpod agent</h1><div class="sub" id="build">&nbsp;</div>
<div class="card"><div class="state" id="state">Loading…</div><div id="detail"></div></div>
<div class="card"><dl id="facts"></dl></div>
<div class="card"><b>Running jobs</b><ul id="jobs"><li>none</li></ul></div>
<script>
function dur(s){s=s|0;if(s<60)return s+"s";if(s<3600)return (s/60|0)+"m "+(s%60)+"s";return (s/3600|0)+"h "+((s%3600)/60|0)+"m"}
function set(id,text,cls){var e=document.getElementById(id);e.textContent=text;if(cls!==undefined)e.className=cls}
function list(id,items){var e=document.getElementById(id);e.textContent="";items.forEach(function(t){var li=document.createElement("li");li.textContent=t;e.appendChild(li)})}
function facts(rows){var e=document.getElementById("facts");e.textContent="";rows.forEach(function(r){var dt=document.createElement("dt"),dd=document.createElement("dd");dt.textContent=r[0];dd.textContent=r[1];e.appendChild(dt);e.appendChild(dd)})}
function render(s){
  var a=(s.activity&&s.activity.activity)||{},jobs=(s.activity&&s.activity.runningJobs)||[],q=s.quiescence||{};
  function bare(t){return (t||"").replace(/^task:/,"")}
  var task=a.active?(bare(a.summary)||a.taskType||a.waitingOn||"working"):(jobs.length?(jobs[0].taskType||("job "+jobs[0].id)):"");
  var subject=bare(a.detail);if(subject===task||subject===a.taskType)subject="";
  if(task)set("state","Running: "+task,"state busy");
  else if(s.rebootPending)set("state","Reboot pending","state warn");
  else if(!s.ready)set("state","Setup in progress ("+s.setupPhase+")","state warn");
  else set("state","Ready","state ok");
  var bits=[];
  if(a.stepRemainingKnown&&(a.stepRemainingSec|0)===0&&(a.stepUsualSec|0)>0)bits.push("this step is past its usual "+dur(a.stepUsualSec));
  else if(a.stepRemainingKnown)bits.push("this step about "+dur(a.stepRemainingSec)+" left");
  if(a.remainingKnown&&!(a.stepRemainingKnown&&Math.abs((a.remainingSec|0)-(a.stepRemainingSec|0))<30))bits.push("plan about "+dur(a.remainingSec)+" left");
  var prog=a.progress||{};
  if((prog.etaSeconds|0)>0)bits.push("deploy about "+dur(prog.etaSeconds)+" left");
  var left=bits.join(" · ");
  set("detail",task?[subject,a.step,a.waitingOn&&a.waitingOn!==task?"waiting on "+a.waitingOn:"",a.logTail?"log: "+a.logTail:"",left].filter(Boolean).join(" · "):"");
  set("build",(s.build||s.version||"")+" · up "+dur(s.uptimeSeconds));
  var winAct=q.quiet?"idle for "+dur(q.quietForSeconds):((q.busy||[]).join("; ")||"settling");
  if(!q.quiet&&q.detail&&q.detail.length){winAct+=" · "+q.detail.join(" | ")}
  facts([["Setup phase",s.setupPhase||"-"],["Windows Setup",q.windowsSetupComplete?"complete":"not finished"],
    ["Windows activity",winAct],
    ["CPU",(q.cpuBusyPercent>=0?q.cpuBusyPercent+"%":"-")],["Reboot pending",s.rebootPending?"yes":"no"],
    ["Profile",s.profile||"-"],["Host",s.hostBase||"-"]]);
  list("jobs",jobs.length?jobs.map(function(j){return (j.taskType||"job")+" "+j.id+" (since "+j.startedAt+")"}):["none"]);
}
function tick(){fetch("/local/status",{cache:"no-store"}).then(function(r){return r.json()}).then(render)
  .catch(function(){set("state","Agent not responding","state off");set("detail","The service may be restarting or upgrading.")})}
tick();setInterval(tick,2000);
</script></body></html>`

// handleLocalPage serves the token-free status page to loopback clients only.
func (s *Server) handleLocalPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !isLoopbackRemote(r.RemoteAddr) {
		writeError(w, http.StatusForbidden, "local clients only")
		return
	}
	if r.URL.Path != "/local/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'")
	_, _ = w.Write([]byte(localPageHTML))
}
