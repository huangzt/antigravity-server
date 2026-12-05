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
