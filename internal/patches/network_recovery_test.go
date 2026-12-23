package patches

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestNetworkRecoveryPatches242(t *testing.T) {
	v242Liveness := `function $bc(a,b){a.probeAwaitingPong=!0;try{b.send(JSON.stringify({streamId:ig(),type:"ping"}))}catch{acc(a,b,b.readyState!==WebSocket.OPEN?"closed":"ping send failed");return}if(!NP(a,b)){var c=a.inboundFrameSeq;a.probeTimer=setTimeout(()=>{if(!NP(a,b))if(a.inboundFrameSeq!==c)bcc(a,b)?ccc(a,b):OP(a);else{var d=bcc(a,b);OP(a);b.close();acc(a,b,"liveness probe timed out");d&&a.options.recordError?.(bh.WEBSOCKET_LIVENESS_PROBE_FAILED,Error("no frames for 7000ms and ping unanswered; closing socket"))}},5E3)}}`
	v242AgentSleep := `function Qda(a){return Math.min(3E4,1E3*2**Math.min(Math.max(0,a-1),30))}function Rda(a,b){return b.aborted?Promise.resolve():new Promise(c=>{var d=()=>{clearTimeout(f);c()},f=setTimeout(()=>{b.removeEventListener("abort",d);c()},a);b.addEventListener("abort",d,{once:!0})})}`
	v242SubSleep := `function Koa(a,b){return b.aborted?Promise.resolve():new Promise(c=>{var d=()=>{clearTimeout(f);c()},f=setTimeout(()=>{b.removeEventListener("abort",d);c()},a);b.addEventListener("abort",d,{once:!0})})}` + "\n" + `async function rj(a){var b=e,c=e;try{let {createStream:d,onMessage:f,abort:g,onDisconnect:h,onError:k,retryTimeoutMs:l=1E3,maxRetryTimeoutMs:m}=a;return l}finally{b()}}`
	v242UserStatus := `function LJc(){(0,I.useEffect)(()=>{var y=pMb(b),A=!1,C=()=>A;YW({agentService:c,store:b,geminiModelsOnly:k,onTelemetrySettingChanged:l,isDisposed:C,onStatusUnavailable:m,ifFetchFails:"clearStatus",onRefreshLocalModelQuota:n});var z=setInterval(()=>{YW({agentService:c,store:b,geminiModelsOnly:k,onTelemetrySettingChanged:l,isDisposed:C,onStatusUnavailable:m,ifFetchFails:"keepStatus",onRefreshLocalModelQuota:n})},6E5),B=E=>{};y.runForceRefresh=B;r.current=aG();var D=$F(()=>{});return()=>{A=!0;y.runForceRefresh===B&&(y.runForceRefresh=void 0);clearInterval(z);D()}},[]);return null}`
	v242LoopbackFallback := `function makeTransport(a,b,k){var f;if(typeof window!=="undefined"&&u5e()){let n=new URL(b,typeof window!=="undefined"?window.location.href:"http://127.0.0.1"),p=n.protocol==="https:";f=new lcc({url:` + "`${p?\"wss:\":\"ws:\"}//${n.host}/connect-websocket`" + `,dialTimeoutMs:4E3});a=p?new p4e(f,k(),a.onWebSocketFallback):f}f={overwrittenClient:!0};k=null;return a}`

	src := strings.Join([]string{
		v242Liveness,
		v242AgentSleep,
		v242SubSleep,
		v242UserStatus,
		v242LoopbackFallback,
	}, "\n")

	outBytes, report := Apply(MainJS, []byte(src), Options{})
	out := string(outBytes)

	statusByID := map[string]Status{}
	for _, r := range report {
		statusByID[r.ID] = r.Status
	}

	wantApplied := []string{
		"websocket-liveness-probe-relax",
		"agent-state-stream-wake-on-network",
		"subscription-stream-wake-on-network",
		"user-status-wake-on-network-242",
		"loopback-http-unary-fallback",
	}
	for _, id := range wantApplied {
		if statusByID[id] != StatusApplied {
			t.Errorf("%s: got status %s, want applied", id, statusByID[id])
		}
	}
	if statusByID["user-status-keep-on-error"] != StatusNotNeeded {
		t.Errorf("user-status-keep-on-error: got status %s, want not needed on 2.42", statusByID["user-status-keep-on-error"])
	}
	if !strings.Contains(out, `Math.max(3E4,5E3)`) {
		t.Errorf("2.42 liveness probe not relaxed:\n%s", out)
	}

	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}

	dir := t.TempDir()
	patchedFile := filepath.Join(dir, "patched.js")
	harnessFile := filepath.Join(dir, "harness.cjs")
	if err := os.WriteFile(patchedFile, []byte(out), 0600); err != nil {
		t.Fatal(err)
	}

	harness := `
const assert = require("assert");
const fs = require("fs");
const vm = require("vm");

const patched = fs.readFileSync(process.argv[2], "utf8");

(async () => {
  const winListeners = new Map();
  const docListeners = new Map();
  const fakeWindow = {
    location: { href: "http://127.0.0.1:18765/conversation/abc" },
    addEventListener(type, fn) {
      if (!winListeners.has(type)) winListeners.set(type, new Set());
      winListeners.get(type).add(fn);
    },
    removeEventListener(type, fn) {
      winListeners.get(type)?.delete(fn);
    },
    dispatch(type) {
      for (const fn of [...(winListeners.get(type) || [])]) fn({ type });
    },
  };
  const fakeDocument = {
    visibilityState: "visible",
    addEventListener(type, fn) {
      if (!docListeners.has(type)) docListeners.set(type, new Set());
      docListeners.get(type).add(fn);
    },
    removeEventListener(type, fn) {
      docListeners.get(type)?.delete(fn);
    },
  };

  let effectCleanup = null;
  let ywCalls = [];
  let ywShouldSucceed = false;
  const stateObj = { inFlightCount: 0, lastFetchTimestamp: 0 };

  let wsUnaryFail = true;
  let wsUnaryCalls = 0;
  let wsStreamCalls = 0;
  let httpUnaryCalls = 0;
  let httpStreamCalls = 0;

  class FakeLcc {
    constructor(opts) { this.opts = opts; }
    async unary(x) {
      wsUnaryCalls++;
      if (wsUnaryFail) {
        const err = new Error("ws closed");
        err.diagnostics = { hadOpened: true };
        throw err;
      }
      return "ws:" + x;
    }
    stream(x) {
      wsStreamCalls++;
      return "ws-stream:" + x;
    }
  }
  class FakeP4e {
    constructor(ws, http, cb) { this.ws = ws; this.http = http; this.cb = cb; }
  }

  const sandbox = {
    window: fakeWindow,
    document: fakeDocument,
    URL,
    Promise,
    Math,
    Date,
    Error,
    JSON,
    WebSocket: { OPEN: 1 },
    setTimeout,
    clearTimeout,
    setInterval,
    clearInterval,
    I: { useEffect(fn) { effectCleanup = fn(); } },
    pMb: () => stateObj,
    YW: async (opts) => {
      ywCalls.push(opts.ifFetchFails);
      stateObj.inFlightCount++;
      try {
        await Promise.resolve();
        if (ywShouldSucceed) stateObj.lastFetchTimestamp = Date.now();
      } finally {
        stateObj.inFlightCount--;
      }
    },
    $F: () => () => {},
    aG: () => true,
    r: { current: true },
    b: {}, c: {}, k: false, l: null, m: null, n: null,
    u5e: () => true,
    lcc: FakeLcc,
    p4e: FakeP4e,
    e: () => {},
    ig: () => "1",
    NP: () => false,
    OP: () => {},
    acc: () => {},
    bcc: () => false,
    ccc: () => {},
    bh: { WEBSOCKET_LIVENESS_PROBE_FAILED: "x" },
  };
  vm.createContext(sandbox);
  vm.runInContext(patched, sandbox);

  // 1. Rda and Koa wake immediately on agy-network-recovered instead of sleeping 30s.
  const ac1 = new AbortController();
  const t0 = Date.now();
  const p1 = sandbox.Rda(30000, ac1.signal);
  const p2 = sandbox.Koa(30000, ac1.signal);
  setTimeout(() => fakeWindow.dispatch("agy-network-recovered"), 20);
  await Promise.all([p1, p2]);
  const elapsed = Date.now() - t0;
  assert.ok(elapsed < 1000, "expected <1000ms wake, got " + elapsed);
  assert.strictEqual(winListeners.get("online")?.size || 0, 0, "Rda/Koa cleaned online listeners");
  assert.strictEqual(winListeners.get("agy-network-recovered")?.size || 0, 0, "Rda/Koa cleaned recovery listeners");

  // 2. LJc (2.42) wakes immediately on agy-network-recovered with keepStatus and cleans up on unmount.
  sandbox.LJc();
  await new Promise(r => setTimeout(r, 15));
  assert.deepStrictEqual(ywCalls, ["keepStatus"], "initial call ran with keepStatus");
  assert.strictEqual(stateObj.lastFetchTimestamp, 0);

  ywShouldSucceed = true;
  fakeWindow.dispatch("agy-network-recovered");
  await new Promise(r => setTimeout(r, 15));
  assert.deepStrictEqual(ywCalls, ["keepStatus", "keepStatus"], "woke immediately on recovery");
  assert.ok(stateObj.lastFetchTimestamp > 0, "marked loaded after recovery");

  // Deduplicates online + agy-network-recovered fired back-to-back in the same burst.
  fakeWindow.dispatch("online");
  fakeWindow.dispatch("agy-network-recovered");
  await new Promise(r => setTimeout(r, 15));
  assert.strictEqual(ywCalls.length, 2, "debounced within 400ms burst");

  effectCleanup();
  assert.strictEqual(winListeners.get("online")?.size || 0, 0, "unmount removed online listener");
  assert.strictEqual(winListeners.get("agy-network-recovered")?.size || 0, 0, "unmount removed recovery listener");
  assert.strictEqual(docListeners.get("visibilitychange")?.size || 0, 0, "unmount removed visibility listener");

  // 3. Loopback HTTP unary fallback: unary falls back to HTTP on Wbc error, streams stay on WS, HTTPS keeps p4e.
  const makeHttp = () => ({
    unary: async (x) => { httpUnaryCalls++; return "http:" + x; },
    stream: (x) => { httpStreamCalls++; return "http-stream:" + x; },
  });
  const loopbackT = sandbox.makeTransport({}, "http://127.0.0.1:18765", makeHttp);
  assert.strictEqual(await loopbackT.unary("a"), "http:a");
  assert.strictEqual(wsUnaryCalls, 1);
  assert.strictEqual(httpUnaryCalls, 1);
  assert.strictEqual(loopbackT.stream("s"), "ws-stream:s");
  assert.strictEqual(wsStreamCalls, 1);
  assert.strictEqual(httpStreamCalls, 0, "streams never downgrade to HTTP/1.1");

  // Once WS is healthy again, unary goes right back to WS (not permanently stuck on HTTP).
  wsUnaryFail = false;
  assert.strictEqual(await loopbackT.unary("b"), "ws:b");
  assert.strictEqual(wsUnaryCalls, 2);
  assert.strictEqual(httpUnaryCalls, 1);

  // HTTPS still uses native p4e.
  const httpsT = sandbox.makeTransport({}, "https://example.com", makeHttp);
  assert.ok(httpsT instanceof FakeP4e, "HTTPS preserves native p4e");
})().catch(err => {
  console.error(err);
  process.exit(1);
});
`
	if err := os.WriteFile(harnessFile, []byte(harness), 0600); err != nil {
		t.Fatal(err)
	}
	if cmdOut, err := exec.Command(node, harnessFile, patchedFile).CombinedOutput(); err != nil {
		t.Fatalf("2.42 network recovery runtime test failed: %v\n%s", err, cmdOut)
	}
}
