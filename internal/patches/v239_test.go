package patches

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	v239MobileNewConvo = `var P7d=()=>{var a=lO(),b=BZ();return(0,F.useCallback)((c,d)=>{b(AZ.map(f=>({trigger:f,ran:!1})));a(c,{project:d})},[a,b])},Q7d=()=>{var a=km(),b=lm(XHa),c=P7d(),d=hl(),{q:f}=Go({strict:!1}),g=(0,F.useRef)(null),[h,k]=(0,F.useState)(null),l=(0,F.useRef)(null),m=(0,F.useRef)(null),[n,p]=(0,F.useState)(0),q=(0,F.useCallback)(t=>{g.current=t;k(t)},[]),r=(0,F.useCallback)(t=>{a(VHa(t))},[a]);JEd({container:h,storedScrollPosition:b,saveScroll:r});(0,F.useEffect)(()=>{var t=()=>{var u=m.current?.offsetTop??0;p(x=>x!==u?u:x)};t()},[]);M4("MOBILE_HOME_VIEW");return F.createElement("div",{"data-media-drop-scope":"",className:"w-full h-full flex flex-col min-h-0 animate-fade-in"},F.createElement("div",{ref:q,["data-sidebar-scroll-container"]:"true",className:` + "`flex-1 min-h-0 overflow-y-auto flex flex-col relative ${d?\"pb-1\":\"pb-2\"}`" + `},F.createElement("div",{ref:l,className:` + "`shrink-0 flex flex-col empty:hidden ${d?\"gap-0.5 pt-1 pb-1\":\"gap-2 pt-2 pb-3\"}`" + `},F.createElement(N7d,{showNewConversation:!1,compact:!0,className:"px-2",conciergeTestId:"mobile-home-concierge",surface:"background"})),F.createElement("div",{ref:m,className:"shrink-0"},F.createElement(qJd,null,F.createElement(B7d,{surface:"background",scrollElementRef:g,scrollMargin:n})))),F.createElement("div",{className:` + "`shrink-0 ${d?\n\"px-2 py-1\":\"p-2\"}`" + `}))};`
	v239MobileHomeRow  = `function N7d({showNewConversation:a=!0,compact:b=!1,className:c,conciergeTestId:d,surface:f="sidebar"}){var g=D_(),k=N4b(),l=oZd(),E=!1,P=!1,Q=[],H=!1,J=!1,x=()=>{},S=!1,y=()=>{},C=u=>u,A="/",L="",Y=()=>void 0,V=a||l||E||P||Q.length>0||H||J,X=(0,F.useRef)(null);return V?F.createElement("div",{ref:X,className:Sj("flex flex-col",b?"gap-0.5":g?"gap-1":"gap-1.5",c),"data-testid":"sidebar-navigation-items"},a&&F.createElement(j5,{icon:F.createElement(ky,{name:"add"}),variant:g?"outline":"secondary",text:"New Conversation",badge:Y(L,"new-conversation-shortcut"),href:C(A),"data-testid":"new-conversation-button",onActivate:()=>{x();S&&y()},selected:!g&&k,tooltipText:"New Conversation"})):null}`
	v239RulesEditor    = `var hyc=({name:a,path:b,onCopyPath:c,description:d,badge:f,disabled:g=!1,adminDisabled:h=!1,disabledReason:k,toggleTooltip:l,isLast:m=!1,onDelete:n,deleteTitle:p,onToggle:q,toggleChecked:r,toggleDisabled:t=!1,expandableContent:v,actions:u})=>{var x="Toggle "+a;p=p??"Delete";var y=u||n||q,[z,A]=(0,F.useState)(!1),B=(0,F.useId)();return null};`
	v239AuthRetry      = `async function rH(a,b=0,c){var d=e,f=e,g=1,k=!1,l=!0;try{}catch(q){if(a._authState.state==="uninitialized"){a.startupAuth.lastErrorCode=Qub(q);let r=$ub(q),t=k||!c?void 0:c,v=!!t&&q instanceof Qi&&q.code===4;if(b>0&&r&&!v){l=!1;a.activeValidations--;` + "\n" + `let u=4-b;f(await d(new Promise(x=>{setTimeout(x,1E3*2**u)})));return sH(a,g)?void 0:fvb(a,b-1)}}}}`
	v239UserStatus     = `catch(q){if(l(),console.warn("[UserStatusSync] Failed to fetch user status:",q),!f()){var n=q instanceof Qi&&q.code===7?uab(q.rawMessage||q.message):void 0;(a=n)?p(yab(a)):(h==="clearStatus"&&p(MB(Dc(I.UserStatusSchema))),g?.())}}}finally{k()}}` + "\n" + `function puc(){var a=km(),b=jm(),c=(0,F.useContext)(bA),d=lm(fm),f=Fd()?.core.authService,g=up(),h=Xk(),k=h.get("models")?.geminiModelsOnly===!0,l=h.get("settings")?.onTelemetrySettingChanged,m=nuc(),n=(0,F.useRef)(d?.context.authSuccessCount),p=(0,F.useRef)(!1);(0,F.useEffect)(()=>{if(c){var t=d?.state==="signedIn",v=p.current&&!t;p.current=t;if(d?.state==="signedOut"||v){if(n.current=d?.context.authSuccessCount,a(MB(Dc(I.UserStatusSchema))),kuc(a,b),d?.state==="signedOut"||d?.state==="validatingLogin")return}else if(d?.state===` + "\n" + `"validatingLogin")return;t=d?.context.authSuccessCount;d?.state==="signedIn"&&t!==void 0&&n.current!==void 0&&t!==n.current&&(a(aD.util.resetApiState()),a(WB.util.resetApiState()),a(RC.util.resetApiState()));n.current=t;var u=!1,x=()=>u;muc({agentService:c,store:b,geminiModelsOnly:k,onTelemetrySettingChanged:l,isDisposed:x,onStatusUnavailable:m,ifFetchFails:"clearStatus"});var y=setInterval(()=>{muc({agentService:c,store:b,geminiModelsOnly:k,onTelemetrySettingChanged:l,isDisposed:x,onStatusUnavailable:m,` + "\n" + `ifFetchFails:"keepStatus"})},6E5);return()=>{u=!0;clearInterval(y)}}},[a,b,c,d,k,l,m])}`
	v239SidecarComment = `function Ned(a){var d=km();(0,F.useEffect)(()=>{var q=r=>{var t=a.current;if(t?.contentWindow!=null&&r.source===t.contentWindow){var v=med(t);if(v&&r.origin===v){var u=r.data?.type;v=u==="replace-artifact-comment";if(u==="add-artifact-comment"||v)d(r.data.payload)}}};window.addEventListener("message",q);return()=>{window.removeEventListener("message",q)}},[a,d])}`
	v239LoopbackGate   = `var cfg={browserAuxPane:{feature:!1,applyAll:[{runtimeGating:{host:[Gj.Web.Desktop,Gj.Web.Mobile],userCohort:["google"]},feature:tnc},...(a.buildBindings?.liveBrowser?[{runtimeGating:{host:[Gj.Web.Desktop],userCohort:["google"],customFlag:a.buildBindings.liveBrowser.mendelCustomFlag},feature:{engine:"extension",newTabLabel:"New Browser",paneTitle:"Browser",openLinkMenuItem:{id:"open-in-preview",label:"Open in Side Panel",testId:"link-context-menu-open-in-preview"},content:a.buildBindings.liveBrowser.content}},...(a.buildBindings.liveBrowser.unifiedMendelCustomFlag&&a.buildBindings.liveBrowser.unifiedContent?[{runtimeGating:{host:[Gj.Web.Desktop],userCohort:["google"],customFlag:a.buildBindings.liveBrowser.unifiedMendelCustomFlag},feature:{engine:"extension",newTabLabel:"New Browser",paneTitle:"Browser",openLinkMenuItem:{id:"open-in-preview",label:"Open in Side Panel",testId:"link-context-menu-open-in-preview"},content:a.buildBindings.liveBrowser.unifiedContent}}]:[])]:[]),{runtimeGating:{host:[Gj.Electron],customFlag:"enable-hub-builtin-browser"},feature:C?vnc:!1}]},remoteConversationBrowserPane:{feature:!1,applyAll:[{runtimeGating:{host:[Gj.Web.Desktop],userCohort:["google"],customFlag:"enable-remote-conversation-preview"},feature:unc}]}};`
	v239SidePanelBody  = `var body=F.createElement("div",{className:"flex-grow basis-0 overflow-hidden","data-side-panel-body":!0},Ya.map(bb=>F.createElement("div",{key:bb.mountKey,hidden:!bb.isSelected,className:bb.isSelected?"h-full w-full":"hidden h-full w-full"},F.createElement(vae,{panelScope:a,tabId:bb.id,tab:bb.tab,isActive:bb.isSelected}))),!wa&&Ya.length===0&&F.createElement(Xae,{panelScope:a,isPaneOpen:ha}));`
)

func TestAntigravity239PatchShapes(t *testing.T) {
	opts := Options{MobileUX: true, WorkspaceRoot: "/srv/work"}
	for _, tc := range []struct {
		id, src string
		want    []string
		forbid  []string
		syntax  bool
	}{
		{
			id:     "mobile-new-convo-view",
			src:    v239MobileNewConvo,
			want:   []string{`a(c,{project:d,replace:!0})`, `"mobile-new-convo-empty"`},
			syntax: true,
		},
		{
			id:     "mobile-home-new-conversation-row",
			src:    v239MobileHomeRow,
			want:   []string{`;var _agyHome=d==="mobile-home-concierge";_agyHome&&(window.__agyNewRowOnTop=!0);var V=a||_agyHome||`, `variant:_agyHome?"ghost":(g?"outline":"secondary")`},
			syntax: true,
		},
		{
			id:     "settings-rules-editor",
			src:    v239RulesEditor,
			want:   []string{`p=p??"Delete";var _R=F,`, `var agyDoEdit=_canEdit?async()=>`},
			syntax: true,
		},
		{
			id:     "auth-startup-retry",
			src:    v239AuthRetry,
			want:   []string{`fvb(a,b>1?b-1:Date.now()<(a.__agyAuthRetryUntil??=Date.now()+3E5)?1:0)`},
			syntax: true,
		},
		{
			id:   "user-status-keep-on-error",
			src:  v239UserStatus,
			want: []string{`var u=!1,x=()=>u;let _agyRetry,`, `var y=setInterval(()=>{_agyRun(!1)},6E5);`},
		},
		{
			id:     "sidecar-artifact-comment-origin",
			src:    v239SidecarComment,
			want:   []string{`if(v&&r.origin===v||r.origin==="null"&&!!window.__agySidecarMessageOK&&window.__agySidecarMessageOK(t.src,r.data))`},
			syntax: true,
		},
		{
			id:     "loopback-preview-feature-gate",
			src:    v239LoopbackGate,
			want:   []string{`runtimeGating:{host:[Gj.Web.Desktop,Gj.Web.Mobile]},feature:unc`},
			forbid: []string{`host:[Gj.Web.Desktop,Gj.Web.Mobile],userCohort:["google"]`},
			syntax: true,
		},
		{
			id:     "side-panel-closed-file-viewer",
			src:    v239SidePanelBody,
			want:   []string{`Ya.map(bb=>(window.__agyPaneTab?F.createElement(window.__agyPaneTab,{key:bb.mountKey,R:F,treeId:a,tab:bb.tab,open:ha&&bb.isSelected,idle:bb.isSelected?F.createElement(Xae,{panelScope:a,isPaneOpen:!1}):null},`},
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

func TestAntigravity239RuntimeBehavior(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}

	commentPatched, status := applyWithStatus(t, "sidecar-artifact-comment-origin", v239SidecarComment, Options{})
	if status != StatusApplied {
		t.Fatalf("sidecar-artifact-comment-origin: %v", status)
	}

	harness := `
"use strict";
const assert = require("assert");
let listener = null;
const received = [];
globalThis.window = {
  addEventListener: (_t, fn) => { listener = fn; },
  removeEventListener: () => {},
  __agySidecarMessageOK: (src, data) => src.includes("tok=ok") && data.token === "ok",
};
const F = { useEffect: fn => fn() };
const km = () => payload => received.push(payload);
const med = el => new URL(el.src).origin;
` + commentPatched + `
const win = {};
const iframe = { contentWindow: win, src: "https://example.com/__agy/sidecar/s1/?tok=ok" };
Ned({ current: iframe });
listener({ source: win, origin: "null", data: { type: "add-artifact-comment", token: "ok", payload: { kind: "add" } } });
listener({ source: win, origin: "null", data: { type: "replace-artifact-comment", token: "ok", payload: { kind: "replace" } } });
listener({ source: win, origin: "null", data: { type: "add-artifact-comment", token: "bad", payload: { kind: "rejected" } } });
assert.deepStrictEqual(received, [{ kind: "add" }, { kind: "replace" }]);
`
	f := filepath.Join(t.TempDir(), "v239_runtime.cjs")
	if err := os.WriteFile(f, []byte(harness), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(node, f).CombinedOutput(); err != nil {
		t.Fatalf("2.39 runtime verification failed: %v\n%s", err, out)
	}
}

func TestMediaPreviewTouchGestures(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}

	if !strings.Contains(safeArea, `[data-testid="media-modal-stage"]`) || !strings.Contains(safeArea, `touch-action: none !important;`) {
		t.Fatal("safeArea CSS missing touch-action: none for media-modal-stage")
	}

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
    this.style = {};
    this.listeners = {};
    this.offsetWidth = 360;
    this.offsetHeight = 240;
  }
  appendChild(ch) { ch.parentElement = this; this.children.push(ch); return ch; }
  getAttribute(k) { return k in this.attrs ? this.attrs[k] : null; }
  addEventListener(t, fn) { (this.listeners[t] ||= []).push(fn); }
  fire(t, ev) {
    for (const fn of (this.listeners[t] || [])) fn(ev);
  }
  getBoundingClientRect() { return { left: 0, top: 0, width: 400, height: 800 }; }
  matches(sel) {
    return sel.split(",").some(s => {
      s = s.trim();
      if (s === "img" || s === "button") return this.tagName.toLowerCase() === s;
      const m = s.match(/^\[([a-z0-9-]+)="([^"]+)"\]$/i);
      return m ? this.getAttribute(m[1]) === m[2] : false;
    });
  }
  closest(sel) {
    let cur = this;
    while (cur) { if (cur.matches(sel)) return cur; cur = cur.parentElement; }
    return null;
  }
  querySelectorAll(sel) {
    const out = [];
    const walk = n => { for (const ch of n.children) { if (ch.matches(sel)) out.push(ch); walk(ch); } };
    walk(this);
    return out;
  }
  querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
}

const body = new FakeEl("body");

// 1. Fiber-backed modal stage (matches Antigravity 2.39 Jsb)
const modalStage = new FakeEl("div", { "data-testid": "media-modal-stage" });
const modalImg = new FakeEl("img", { "data-testid": "media-modal-image" });
modalStage.appendChild(modalImg);
body.appendChild(modalStage);

const dragHook = {
  memoizedState: false,
  queue: { dispatch: v => { dragHook.memoizedState = v; } },
  next: null,
};
const zoomHook = {
  memoizedState: { zoom: 1, pan: { x: 0, y: 0 } },
  queue: { dispatch: v => { zoomHook.memoizedState = v; } },
  next: dragHook,
};
modalStage["__reactFiber$test"] = {
  return: { memoizedState: zoomHook, return: null },
};

// 2. Fallback stage without React Fiber (future-proof CSS transform mode)
const fallbackStage = new FakeEl("div", { "data-testid": "media-modal-stage" });
const fallbackImg = new FakeEl("img", { "data-testid": "media-modal-image" });
fallbackStage.appendChild(fallbackImg);
body.appendChild(fallbackStage);

globalThis.history = { pushState() {}, replaceState() {} };
globalThis.requestAnimationFrame = fn => { fn(); return 0; };
globalThis.window = {
  innerWidth: 390,
  location: { pathname: "/", search: "" },
  matchMedia: () => ({ matches: true }),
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

function touchEv(target, touches, changedTouches) {
  let prevented = false, stopped = false;
  return {
    target,
    touches,
    changedTouches: changedTouches || touches,
    cancelable: true,
    preventDefault() { prevented = true; },
    stopPropagation() { stopped = true; },
    get prevented() { return prevented; },
    get stopped() { return stopped; },
  };
}

// Test A: Pinch zoom 1x -> 2x centered at (300, 400) where stage center is (200, 400)
// Expected focal-preserving pan.x = (300-200)/2 - (300-200)/1 = -50, pan.y = 0
modalStage.fire("touchstart", touchEv(modalImg, [{ clientX: 250, clientY: 400 }, { clientX: 350, clientY: 400 }]));
assert.strictEqual(dragHook.memoizedState, true);
modalStage.fire("touchmove", touchEv(modalImg, [{ clientX: 200, clientY: 400 }, { clientX: 400, clientY: 400 }]));
assert.ok(Math.abs(zoomHook.memoizedState.zoom - 2) < 0.01, "expected 2x zoom, got " + zoomHook.memoizedState.zoom);
assert.ok(Math.abs(zoomHook.memoizedState.pan.x - (-50)) < 0.5, "expected pan.x=-50, got " + zoomHook.memoizedState.pan.x);
assert.ok(Math.abs(zoomHook.memoizedState.pan.y) < 0.5);

// Test B: Lift one finger (2->1 seamless pan transition) and pan right by +40px (+20px in pre-scaled coords)
modalStage.fire("touchend", touchEv(modalImg, [{ clientX: 200, clientY: 400 }], [{ clientX: 400, clientY: 400 }]));
assert.strictEqual(dragHook.memoizedState, true);
modalStage.fire("touchmove", touchEv(modalImg, [{ clientX: 240, clientY: 400 }]));
assert.ok(Math.abs(zoomHook.memoizedState.pan.x - (-30)) < 0.5, "expected pan.x=-30 after pan, got " + zoomHook.memoizedState.pan.x);
modalStage.fire("touchend", touchEv(modalImg, [], [{ clientX: 240, clientY: 400 }]));
assert.strictEqual(dragHook.memoizedState, false);

// Trailing backdrop click right after pan/pinch must be suppressed
const clickEv = touchEv(modalStage, []);
modalStage.fire("click", clickEv);
assert.strictEqual(clickEv.prevented, true);

// Test C: Pinch back down near 100% (1.02x) -> snaps cleanly to 1.0x centered
modalStage.fire("touchstart", touchEv(modalImg, [{ clientX: 100, clientY: 400 }, { clientX: 300, clientY: 400 }]));
modalStage.fire("touchmove", touchEv(modalImg, [{ clientX: 149, clientY: 400 }, { clientX: 251, clientY: 400 }]));
modalStage.fire("touchend", touchEv(modalImg, [], [{ clientX: 149, clientY: 400 }]));
assert.strictEqual(zoomHook.memoizedState.zoom, 1);
assert.deepStrictEqual(zoomHook.memoizedState.pan, { x: 0, y: 0 });

// Test D: Double-tap on image zooms to 2.5x, second double-tap resets to 1x
modalStage.fire("touchstart", touchEv(modalImg, [{ clientX: 260, clientY: 400 }]));
modalStage.fire("touchend", touchEv(modalImg, [], [{ clientX: 260, clientY: 400 }]));
modalStage.fire("touchstart", touchEv(modalImg, [{ clientX: 262, clientY: 401 }]));
modalStage.fire("touchend", touchEv(modalImg, [], [{ clientX: 262, clientY: 401 }]));
assert.strictEqual(zoomHook.memoizedState.zoom, 2.5);
modalStage.fire("touchstart", touchEv(modalImg, [{ clientX: 260, clientY: 400 }]));
modalStage.fire("touchend", touchEv(modalImg, [], [{ clientX: 260, clientY: 400 }]));
modalStage.fire("touchstart", touchEv(modalImg, [{ clientX: 260, clientY: 400 }]));
modalStage.fire("touchend", touchEv(modalImg, [], [{ clientX: 260, clientY: 400 }]));
assert.strictEqual(zoomHook.memoizedState.zoom, 1);

// Test E: Fallback CSS transform mode works even without React Fiber
fallbackStage.fire("touchstart", touchEv(fallbackImg, [{ clientX: 150, clientY: 400 }, { clientX: 250, clientY: 400 }]));
fallbackStage.fire("touchmove", touchEv(fallbackImg, [{ clientX: 100, clientY: 400 }, { clientX: 300, clientY: 400 }]));
assert.ok(fallbackImg.style.transform && fallbackImg.style.transform.includes("scale(2)"), "expected fallback CSS scale(2), got " + fallbackImg.style.transform);
`
	f := filepath.Join(t.TempDir(), "media_gestures.cjs")
	if err := os.WriteFile(f, []byte(harness), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(node, f).CombinedOutput(); err != nil {
		t.Fatalf("media preview touch gesture test failed: %v\n%s", err, out)
	}
}
