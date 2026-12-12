package patches

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	v238WebsocketTransport = `function dne(a){a=(new URLSearchParams(a)).get("useWebSocket");return a!==null?a==="true"?"explicit":"off":"default"}`
	v238SidecarIframe      = `function R2c(a,b){a.style.width="100%";a.style.height="100%";a.style.border="none";a.title=b;a.dataset.testid="sidecar-iframe"}`
	v238SidecarComment     = `function y2c(a){var b=bm(),c=TP();(0,F.useEffect)(()=>{var d=f=>{var g=a.current;if(g?.contentWindow!=null&&f.source===g.contentWindow&&(g=Y1c(g))&&f.origin===g&&f.data?.type==="add-artifact-comment"){b(f.data.payload)}};window.addEventListener("message",d);return()=>{window.removeEventListener("message",d)}},[b,c,a])}`
	v238FolderPicker       = `var l=b?jle(typeof b==="string"?jg(b):b):"/";d=async n=>{return n};let m=g(await f(h({initialPath:l,fetchDirectoryContents:async n=>[]})));`
	v238ProjectKebab       = `function ATd(a){var {isOpen:b,onOpenChange:c,ariaLabel:d,sortMode:f,onSortModeChange:g,size:h="icon",surface:k="sidebar"}=a;a=yTd(a);var l=uM(),m=C_(),n=x4(k);return l||a.length===0&&!g?null:F.createElement(vO,{open:b,onOpenChange:c})}`
	v238AgentScreen        = `function xSd({initialQuery:a,initialCustomSubagent:b}){var c=wSd(),d=Kk().get("inputComponent"),{agentScriptsEnabled:f,selectedAgentScriptItem:g,setSelectedAgentScriptItem:h,globalScriptsDir:k,workspaceScriptsDir:l}=vNc(),{data:m,refetch:n,isLoading:p,error:q}=uNc(),r=(0,F.useMemo)(()=>m?.agentCustomizations??[],[m]),t=(0,F.useMemo)(()=>r.filter(v=>!v.agent?.disabled),[r]);VRd({isLoadingAgentScripts:p,agentScriptsError:q,selectedAgentScriptItem:g,enabledCustomizations:t,setSelectedAgentScriptItem:h});` + "\n" + `NRd({initialCustomSubagent:b,agentCustomizations:r,setSelectedAgentScriptItem:h});b=URd({agentScriptsEnabled:f,isLoadingAgentScripts:p,agentScriptsError:q,hideAgentSelectorIfEmpty:d?.hideAgentSelectorIfEmpty,agentCustomizationsCount:r.length,selectedAgentScriptItem:g})?F.createElement(YRd,{agentScriptsEnabled:f,selectedAgentScriptItem:g,setSelectedAgentScriptItem:h,globalScriptsDir:k,workspaceScriptsDir:l,agentCustomizations:r,refreshAgentScripts:n,isLoadingAgentScripts:p,agentScriptsError:q}):void 0;` + "\n" + `return F.createElement(f4,{cascadeId:void 0},null)}`
	v238UserStatus         = `catch(q){if(l(),console.warn("[UserStatusSync] Failed to fetch user status:",q),!f()){var n=q instanceof Th&&q.code===7?v9a(q.rawMessage||q.message):void 0;(a=n)?p(z9a(a)):(h==="clearStatus"&&p(ND(vc(H.UserStatusSchema))),g?.())}}}finally{k()}}` + "\n" + `function qkc(){var a=bm(),b=am(),c=(0,F.useContext)(fC),d=cm(Xl),f=Id()?.core.authService,g=Dp(),h=Kk(),k=h.get("models")?.geminiModelsOnly===!0,l=h.get("settings")?.onTelemetrySettingChanged,m=okc(),n=(0,F.useRef)(d?.context.authSuccessCount);(0,F.useEffect)(()=>{if(c)if(d?.state==="signedOut")n.current=d.context.authSuccessCount,a(ND(vc(H.UserStatusSchema))),a($E.util.resetApiState()),a(TD.util.resetApiState()),a(QE.util.resetApiState());else{var r=d?.context.authSuccessCount;d?.state==="signedIn"&&` + "\n" + `r!==void 0&&n.current!==void 0&&r!==n.current&&(a($E.util.resetApiState()),a(QE.util.resetApiState()));n.current=r;var t=!1,v=()=>t;nkc({agentService:c,store:b,geminiModelsOnly:k,onTelemetrySettingChanged:l,isDisposed:v,onStatusUnavailable:m,ifFetchFails:"clearStatus"});var w=setInterval(()=>{nkc({agentService:c,store:b,geminiModelsOnly:k,onTelemetrySettingChanged:l,isDisposed:v,onStatusUnavailable:m,ifFetchFails:"keepStatus"})},6E5);return()=>{t=!0;clearInterval(w)}}},[])}`
	v238FileUpload         = `var zPb=(a,b,c,d,f=5,g,h)=>{var k=tF(),l=(0,F.useCallback)((q,r)=>!1,[g,d,k]),m=(0,F.useCallback)(async q=>{var r=e,t=e;try{let z=c?jWa:[],A=pWa(q.name,q.type);if(A){if(!l(q,A))if(q.size>10485760)d?.("PDF file size exceeds 10MB limit"),k(gh.VALIDATION_CHECK_FAILED,Error("PDF file size exceeds 10MB limit"));else try{a([q])}catch(B){}}else{var v=yWa(q.name,q.type);if(v){if(!l(q,v))if(q.size>10485760)d?.("Document file size exceeds 10MB limit"),k(gh.VALIDATION_CHECK_FAILED,Error("Document file size exceeds 10MB limit"));else try{a([q])}catch(B){}}else{var w=EWa(q.name,q.type);if(w){if(!l(q,w))if(q.size>20971520)d?.("Zip file size exceeds 20MB limit"),k(gh.VALIDATION_CHECK_FAILED,Error("Zip file size exceeds 20MB limit"));else try{a([q])}catch(B){}}else{var x=wWa(q.name,q.type);if(x){if(!l(q,x))if(q.size>1048576)d?.("Text file size exceeds 1MB limit"),k(gh.VALIDATION_CHECK_FAILED,Error("Text file size exceeds 1MB limit"));else try{a([q])}catch(B){}}else if(z.includes(q.type.toLowerCase())){if(!l(q,q.type.toLowerCase()))try{a([q])}catch(B){}}else{var y=xWa(q.name,q.type);if(y){if(!l(q,y))if(q.size>20971520)d?.("Audio file size exceeds 20MB limit"),k(gh.VALIDATION_CHECK_FAILED,Error("Audio file size exceeds 20MB limit"));else try{a([q])}catch(B){}}else if(!["image/png"].includes(q.type.toLowerCase())){let B=q.type.toLowerCase();if(!l(q,B))if(q.size>20971520)d?.("File size exceeds 20MB limit"),k(gh.VALIDATION_CHECK_FAILED,Error("File size exceeds 20MB limit"));else try{a([q])}catch(C){}}}}}}}finally{r()}},[a,c,d,k,l,g]),n=(0,F.useCallback)(async q=>{var r=e,t=e;try{if(q.length!==0){d?.(null);var v=Array.from(q),w=v.flatMap(y=>yPb(y)??[]);if(w.length>0&&h?.(w)&&(v=v.filter(y=>!yPb(y)),v.length===0))return;q=f-b;if(q<=0)d?.("Maximum number of attachments reached");else{var x=v.slice(0,q);v.length>q&&d?.("Maximum number of attachments reached");t(await r(Promise.allSettled(x.map(m))))}}}finally{r()}},[b,m,d,f,h]);return{handleMediaFiles:n}};`
)

func TestAntigravity238PatchShapes(t *testing.T) {
	opts := Options{MobileUX: true, WorkspaceRoot: "/srv/work"}
	for _, tc := range []struct {
		id, src string
		want    []string
		forbid  []string
		syntax  bool
	}{
		{
			id:     "websocket-transport-default",
			src:    v238WebsocketTransport,
			want:   []string{`function dne(a){var _agyS=a??`, `wsTransport")==="1"?"off":"explicit"}`},
			syntax: true,
		},
		{
			id:     "sidecar-iframe-sandbox",
			src:    v238SidecarIframe,
			want:   []string{`a.dataset.testid="sidecar-iframe";a.dataset.sidecarLoopback!=="true"&&a.setAttribute("sandbox","` + SidecarFrameSandbox + `")`},
			syntax: true,
		},
		{
			id:     "sidecar-artifact-comment-origin",
			src:    v238SidecarComment,
			want:   []string{`(_agyF=>(g=Y1c(_agyF))&&f.origin===g||f.origin==="null"&&!!window.__agySidecarMessageOK&&window.__agySidecarMessageOK(_agyF.src,f.data))(g)`},
			syntax: true,
		},
		{
			id:     "folder-picker-initial-path",
			src:    v238FolderPicker,
			want:   []string{`h({initialPath:"/srv/work",fetchDirectoryContents:`},
			syntax: false, // contains await outside async function
		},
		{
			id:     "mobile-project-kebab-menu",
			src:    v238ProjectKebab,
			want:   []string{`var l=uM(),m=C_(),n=x4(k);return a.length===0&&!g?null:`},
			forbid: []string{`return l||`},
			syntax: true,
		},
		{
			id:     "mobile-agent-picker-hook",
			src:    `var z="agent-selector-submenu";` + v232AgentRouting + "\n" + v238AgentScreen,
			want:   []string{`window.__agyPhoneAgentPicker=function(){var b=typeof window!=="undefined"?`, `;function xSd({initialQuery:a,initialCustomSubagent:b}){`},
			syntax: true,
		},
		{
			id:     "file-upload-large-file-streaming-fallback",
			src:    v238FileUpload,
			want:   []string{`window.__agySyncMediaState&&window.__agySyncMediaState(b,f);`, `window.__agyShouldStreamSingle&&window.__agyShouldStreamSingle(q,b,f)`, `window.__agyPartitionFiles?window.__agyPartitionFiles(q,f-b,b)`},
			syntax: true,
		},
		{
			id:   "user-status-keep-on-error",
			src:  v238UserStatus,
			want: []string{`a(QE.util.resetApiState());else{var r=d?.context.authSuccessCount;`, `var w=setInterval(()=>{_agyRun(!1)},6E5);`},
		},
		{
			id:     "react-create-root-bridge",
			src:    `var p=(0,yo.createRoot)(d);`,
			want:   []string{`var p=(window.__agyCreateRoot=yo.createRoot,(0,yo.createRoot))(d);`},
			syntax: true,
		},
		{
			id:     "react-runtime-bridge",
			src:    `Q4("render");((z=k)=>{p.render(F.createElement(App,null))})();`,
			want:   []string{`p.render((window.__agyReact=F).createElement(App,null))`},
			syntax: true,
		},
		{
			id:     "sidebar-items-bridge",
			src:    `function uSc(a){var {groups:b,groupBy:c,collapsedSectionIds:d,onlyShowFirstFewConvos:n}=a;return []}`,
			want:   []string{`if(window.__agySidebarItemsWrap&&!a?.__agyRaw)return window.__agySidebarItemsWrap(uSc,a);var {groups:b,`},
			syntax: true,
		},
	} {
		t.Run(tc.id, func(t *testing.T) {
			got, status := applyWithStatus(t, tc.id, tc.src, opts)
			if status != StatusApplied {
				t.Fatalf("%s: got status %v, want applied", tc.id, status)
			}
			for _, w := range tc.want {
				if !strings.Contains(got, w) {
					t.Errorf("%s: missing %q in:\n%s", tc.id, w, got)
				}
			}
			for _, f := range tc.forbid {
				if strings.Contains(got, f) {
					t.Errorf("%s: unexpectedly kept %q in:\n%s", tc.id, f, got)
				}
			}
			if tc.syntax {
				checkSyntax(t, tc.id, got)
			}
		})
	}
}

func TestAntigravity238RuntimeBehavior(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}

	// 1. Validate runtimeUIAdapterScript parses cleanly as JavaScript.
	js := strings.TrimPrefix(runtimeUIAdapterScript, `<script id="agy-runtime-ui">`)
	js = strings.TrimSuffix(js, `</script>`)
	checkSyntax(t, "runtime-ui-adapter", js)

	// 2. Verify patched 2.38 websocket-transport-default and sidecar-artifact-comment-origin at runtime.
	wsPatched, status := applyWithStatus(t, "websocket-transport-default", v238WebsocketTransport, Options{})
	if status != StatusApplied {
		t.Fatalf("websocket-transport-default: %v", status)
	}
	commentPatched, status := applyWithStatus(t, "sidecar-artifact-comment-origin", v238SidecarComment, Options{})
	if status != StatusApplied {
		t.Fatalf("sidecar-artifact-comment-origin: %v", status)
	}

	harness := `
"use strict";
const assert = require("assert");
` + wsPatched + `
assert.strictEqual(dne(""), "explicit");
assert.strictEqual(dne("?useWebSocket=false"), "off");
assert.strictEqual(dne("?useWebSocket=true"), "explicit");
assert.strictEqual(dne("?wsTransport=1"), "off");
assert.strictEqual(dne("?wsTransport=2"), "explicit");

// Verify sidecar-artifact-comment-origin preserves iframe.src even after g=Y1c(g) overwrites g.
let capturedListener = null;
const received = [];
let seenSrc = null;
globalThis.window = {
  addEventListener: (_t, fn) => { capturedListener = fn; },
  removeEventListener: () => {},
  __agySidecarMessageOK: (src, data) => { seenSrc = src; return src.includes("tok=ok") && data.token === "ok"; },
};
const F = { useEffect: fn => fn() };
const bm = () => payload => received.push(payload);
const TP = () => null;
const Y1c = el => new URL(el.src).origin;
` + commentPatched + `
const fakeWin = {};
const fakeIframe = { contentWindow: fakeWin, src: "https://example.com/__agy/sidecar/s1/?tok=ok" };
y2c({ current: fakeIframe });
capturedListener({ source: fakeWin, origin: "null", data: { type: "add-artifact-comment", token: "ok", payload: { ok: 1 } } });
assert.strictEqual(seenSrc, fakeIframe.src);
assert.strictEqual(received.length, 1);
assert.strictEqual(received[0].ok, 1);
`
	f := filepath.Join(t.TempDir(), "v238_runtime.cjs")
	if err := os.WriteFile(f, []byte(harness), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(node, f).CombinedOutput(); err != nil {
		t.Fatalf("2.38 runtime verification failed: %v\n%s", err, out)
	}
}

func TestResilientConversationRowActionsAdapter(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}

	// Verify safeArea CSS reveals .agy-row-actions even when upstream adds .hidden on touch devices.
	for _, want := range []string{
		"@media (max-width: 768px), (pointer: coarse), (hover: none)",
		`[data-testid^="conversation-row-"]:not(:has([aria-disabled="true"])) .agy-row-actions`,
		`[data-agy-row-actions="1"]`,
		`[data-agy-row-reveal="1"]`,
		`[data-testid="conversation-kebab"]`,
		`[data-agy-runtime-kebab="1"]`,
	} {
		if !strings.Contains(safeArea, want) {
			t.Fatalf("safeArea CSS missing expected resilient selector %q", want)
		}
	}
	if strings.Contains(safeArea, ".agy-row-actions:not(.hidden)") {
		t.Fatal("safeArea CSS must not exclude .hidden on .agy-row-actions (upstream 2.39+ applies .hidden on touch)")
	}

	// Exercise runtime_ui.go syncConversationRowActions across 2.39+, offline, editing, archived, future-no-kebab, and desktop scenarios.
	js := strings.TrimPrefix(runtimeUIAdapterScript, `<script id="agy-runtime-ui">`)
	js = strings.TrimSuffix(js, `</script>`)
	harness := `
"use strict";
const assert = require("assert");

class FakeEl {
  constructor(tag, attrs = {}) {
    this.nodeType = 1;
    this.tagName = tag.toUpperCase();
    this.attrs = { ...attrs };
    this.children = [];
    this.parentElement = null;
    this.parentNode = null;
    this.style = { cssText: "" };
    this.className = attrs.class || "";
    this.listeners = {};
    this.isConnected = true;
    this.innerHTML = "";
  }
  get firstElementChild() { return this.children[0] || null; }
  get lastElementChild() { return this.children[this.children.length - 1] || null; }
  appendChild(ch) {
    ch.parentElement = this;
    ch.parentNode = this;
    ch.isConnected = true;
    this.children.push(ch);
    return ch;
  }
  removeChild(ch) {
    const idx = this.children.indexOf(ch);
    if (idx >= 0) this.children.splice(idx, 1);
    ch.parentElement = null;
    ch.parentNode = null;
    ch.isConnected = false;
  }
  getAttribute(k) { return k in this.attrs ? this.attrs[k] : null; }
  setAttribute(k, v) { this.attrs[k] = String(v); }
  removeAttribute(k) { delete this.attrs[k]; }
  contains(node) {
    let cur = node;
    while (cur) { if (cur === this) return true; cur = cur.parentElement; }
    return false;
  }
  addEventListener(t, fn) { (this.listeners[t] ||= []).push(fn); }
  dispatchEvent(ev) {
    for (const fn of (this.listeners[ev.type] || [])) fn(ev);
    return true;
  }
  getBoundingClientRect() { return { left: 100, bottom: 50, width: 28, height: 28 }; }
  matchesOne(sel) {
    sel = sel.trim();
    if (sel === ".agy-row-actions") return this.className.split(/\s+/).includes("agy-row-actions");
    if (sel === ".agy-row-status") return this.className.split(/\s+/).includes("agy-row-status");
    if (sel === "input" || sel === "textarea") return this.tagName.toLowerCase() === sel;
    if (sel === '[data-testid^="conversation-row-"]') return (this.getAttribute("data-testid") || "").startsWith("conversation-row-");
    if (sel === '.agy-sidebar-row[data-cascade-id]') return this.className.split(/\s+/).includes("agy-sidebar-row") && this.getAttribute("data-cascade-id") !== null;
    const eq = sel.match(/^(?:button)?\[([a-z0-9-]+)="([^"]+)"\]$/i);
    if (eq) {
      if (sel.startsWith("button") && this.tagName !== "BUTTON") return false;
      return this.getAttribute(eq[1]) === eq[2];
    }
    const sw = sel.match(/^(?:button)?\[([a-z0-9-]+)\^="([^"]+)"\]$/i);
    if (sw) {
      if (sel.startsWith("button") && this.tagName !== "BUTTON") return false;
      return (this.getAttribute(sw[1]) || "").startsWith(sw[2]);
    }
    return false;
  }
  matches(sel) { return sel.split(",").some(s => this.matchesOne(s)); }
  closest(sel) {
    let cur = this;
    while (cur) { if (cur.matches(sel)) return cur; cur = cur.parentElement; }
    return null;
  }
  querySelectorAll(sel) {
    const out = [];
    const walk = n => {
      for (const ch of n.children) {
        if (ch.matches(sel)) out.push(ch);
        walk(ch);
      }
    };
    walk(this);
    return out;
  }
  querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
}

const body = new FakeEl("body");

// Row 1: Antigravity 2.39 normal sidebar row where .agy-row-actions has .hidden on touch
const rowNormal = new FakeEl("div", { "data-testid": "conversation-row-sidebar", "data-cascade-id": "c1", class: "agy-sidebar-row" });
const trailing1 = new FakeEl("div");
const inner1 = new FakeEl("div");
const actions1 = new FakeEl("div", { class: "agy-row-actions hidden" });
const kebab1 = new FakeEl("button", { "data-testid": "conversation-kebab", "aria-label": "More options" });
actions1.appendChild(kebab1);
const status1 = new FakeEl("div", { class: "agy-row-status" });
inner1.appendChild(actions1);
inner1.appendChild(status1);
trailing1.appendChild(inner1);
rowNormal.appendChild(trailing1);
body.appendChild(rowNormal);

// Row 2: Offline row (aria-disabled="true") -> must remain untouched
const rowOffline = new FakeEl("div", { "data-testid": "conversation-row-sidebar", "data-cascade-id": "c2" });
rowOffline.appendChild(new FakeEl("a", { "aria-disabled": "true" }));
const actions2 = new FakeEl("div", { class: "agy-row-actions hidden" });
actions2.appendChild(new FakeEl("button", { "data-testid": "conversation-kebab", "aria-label": "More options" }));
rowOffline.appendChild(actions2);
body.appendChild(rowOffline);

// Row 3: Inline-rename editing row -> must remain untouched
const rowEditing = new FakeEl("div", { "data-testid": "conversation-row-sidebar", "data-cascade-id": "c3" });
rowEditing.appendChild(new FakeEl("input"));
const actions3 = new FakeEl("div", { class: "agy-row-actions hidden" });
actions3.appendChild(new FakeEl("button", { "data-testid": "conversation-kebab", "aria-label": "More options" }));
rowEditing.appendChild(actions3);
body.appendChild(rowEditing);

// Row 4: Archived row (delete/restore buttons, no conversation-kebab) -> tagged without kebab-only
const rowArchived = new FakeEl("div", { "data-testid": "conversation-row-history", "data-cascade-id": "c4" });
const actions4 = new FakeEl("div", { class: "agy-row-actions hidden" });
actions4.appendChild(new FakeEl("button", { "data-testid": "conversation-delete-button" }));
rowArchived.appendChild(actions4);
body.appendChild(rowArchived);

// Row 5: Future release that stops rendering conversation-kebab on touch -> fallback button + contextmenu
const rowFuture = new FakeEl("div", { "data-testid": "conversation-row-sidebar", "data-cascade-id": "c5" });
let ctxEvents = [];
rowFuture.addEventListener("contextmenu", ev => ctxEvents.push(ev));
const trailing5 = new FakeEl("div");
const inner5 = new FakeEl("div");
inner5.appendChild(new FakeEl("div", { class: "agy-row-status" }));
trailing5.appendChild(inner5);
rowFuture.appendChild(trailing5);
body.appendChild(rowFuture);

let isTouch = true;
globalThis.MouseEvent = class MouseEvent {
  constructor(type, init) { this.type = type; Object.assign(this, init); }
};
globalThis.history = { pushState() {}, replaceState() {} };
globalThis.requestAnimationFrame = fn => { fn(); return 0; };
globalThis.window = {
  innerWidth: 844, // iPhone landscape (>768px) with pointer:coarse
  location: { pathname: "/", search: "" },
  matchMedia: q => ({ matches: isTouch && (q.includes("coarse") || q.includes("hover: none")) }),
  getComputedStyle: () => ({ display: "flex", visibility: "visible", opacity: "1" }),
  addEventListener: () => {},
};
globalThis.document = {
  readyState: "complete",
  body,
  getElementById: () => null,
  createElement: tag => new FakeEl(tag),
  addEventListener: () => {},
  querySelector: sel => body.querySelector(sel),
  querySelectorAll: sel => body.querySelectorAll(sel),
};

` + js + `

// 1. Touch landscape mode (width 844, pointer: coarse):
assert.strictEqual(actions1.getAttribute("data-agy-row-actions"), "1");
assert.strictEqual(actions1.getAttribute("data-agy-kebab-only"), "1");
assert.strictEqual(rowNormal.querySelector('[data-agy-runtime-kebab="1"]'), null);

assert.strictEqual(actions2.getAttribute("data-agy-row-actions"), null);
assert.strictEqual(actions3.getAttribute("data-agy-row-actions"), null);

assert.strictEqual(actions4.getAttribute("data-agy-row-actions"), "1");
assert.strictEqual(actions4.getAttribute("data-agy-kebab-only"), null);

const fb = rowFuture.querySelector('[data-agy-runtime-kebab="1"]');
assert.ok(fb, "expected fallback kebab button when native kebab is absent");
fb.dispatchEvent({ type: "click", preventDefault() {}, stopPropagation() {} });
assert.strictEqual(ctxEvents.length, 1);
assert.strictEqual(ctxEvents[0].type, "contextmenu");
assert.strictEqual(ctxEvents[0].clientX, 114);
assert.strictEqual(ctxEvents[0].clientY, 54);

// 2. Desktop mouse mode (width 1280, pointer: fine, hover: hover): cleans up marks & fallback
isTouch = false;
window.innerWidth = 1280;
window.__agySyncConversationRowActions();
assert.strictEqual(actions1.getAttribute("data-agy-row-actions"), null);
assert.strictEqual(actions4.getAttribute("data-agy-row-actions"), null);
assert.strictEqual(rowFuture.querySelector('[data-agy-runtime-kebab="1"]'), null);
`
	f := filepath.Join(t.TempDir(), "resilient_row_actions.cjs")
	if err := os.WriteFile(f, []byte(harness), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(node, f).CombinedOutput(); err != nil {
		t.Fatalf("resilient conversation row actions test failed: %v\n%s", err, out)
	}
}
