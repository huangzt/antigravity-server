(function () {
  "use strict";
  if (window.__agyPowertoolsEffects) return;

  var STORAGE_KEY = "agy_pt_effects_v1";

  var DEFAULT_OPTS = {
    composerWorkingBeam: true,
    composerWorkingBeamPalette: "gemini", // gemini | aurora | colorful | neon | accent | quota
    composerWorkingBeamSpeed: 100,        // 25..200 (100 = 1.0x)
    composerQuotaHalo: true,
    composerQuotaHaloWindow: "auto",      // auto | 5h | weekly
    composerQuotaHaloTone: "semantic",    // semantic | monochrome
    sidebarRunningBeam: true,
    sidebarRunningBeamStyle: "sweep",     // sweep | pulse-inner | pulse-outside
    sidebarRunningBeamPalette: "sync",    // sync | gemini | aurora | colorful | neon | accent
    sidebarRunningBeamSpeed: 100,         // 25..200
    sidebarHideNativeSpinner: true
  };

  var BEAM_PALETTES = {
    gemini: [
      [0.26, 0.52, 0.96, 1],
      [0.61, 0.45, 0.80, 1],
      [0.92, 0.26, 0.21, 1],
      [0.98, 0.55, 0.20, 1],
      [0.98, 0.74, 0.02, 1],
      [0.20, 0.66, 0.33, 1]
    ],
    aurora: [
      [0.16, 0.88, 0.62, 1],
      [0.15, 0.74, 0.98, 1],
      [0.46, 0.38, 0.98, 1],
      [0.86, 0.44, 0.98, 1]
    ],
    colorful: [
      [0.20, 0.82, 0.44, 1],
      [0.18, 0.58, 0.95, 1],
      [0.68, 0.34, 0.95, 1],
      [0.98, 0.34, 0.64, 1],
      [0.98, 0.62, 0.22, 1]
    ],
    neon: [
      [0.00, 0.84, 0.98, 1],
      [0.28, 0.40, 1.00, 1],
      [0.82, 0.20, 0.98, 1],
      [0.98, 0.20, 0.58, 1]
    ]
  };

  var BEAM_QUOTA_PALETTES = {
    ok: [[0.05, 0.58, 0.53, 0.45], [0.06, 0.73, 0.51, 1], [0.20, 0.83, 0.60, 1], [0.06, 0.73, 0.51, 0.45]],
    warning: [[0.85, 0.47, 0.02, 0.45], [0.96, 0.62, 0.04, 1], [0.98, 0.75, 0.14, 1], [0.96, 0.62, 0.04, 0.45]],
    critical: [[0.86, 0.15, 0.15, 0.45], [0.94, 0.27, 0.27, 1], [0.97, 0.44, 0.44, 1], [0.94, 0.27, 0.27, 0.45]]
  };

  var SB_PALETTE_DEFS = {
    gemini: ["#4285F4", "#9B72CB", "#EB4335", "#FA8C33", "#FABC05", "#34A853"],
    aurora: ["#29E09E", "#26BDFA", "#7561FA", "#DB70FA"],
    colorful: ["#33D170", "#2E94F2", "#AD57F2", "#FA57A3", "#FA9E38"],
    neon: ["#00D6FA", "#4766FF", "#D133FA", "#FA3394"],
    accent: ["var(--primary,#4285F4)", "color-mix(in srgb,var(--primary,#4285F4) 72%,white)", "var(--primary,#4285F4)"],
    quota: ["#0D9488", "#10B981", "#34D399", "#34D399", "#10B981", "#0D9488"]
  };

  var SB_QUOTA_TONE_DEFS = {
    ok: ["#0D9488", "#10B981", "#34D399", "#34D399", "#10B981", "#0D9488"],
    warning: ["#D97706", "#F59E0B", "#FBBF24", "#FBBF24", "#F59E0B", "#D97706"],
    critical: ["#DC2626", "#EF4444", "#F87171", "#F87171", "#EF4444", "#DC2626"]
  };

  var BEAM_VERT_SRC = "attribute vec2 a_pos;void main(){gl_Position=vec4(a_pos,0.0,1.0);}";
  var BEAM_FRAG_SRC = [
    "precision highp float;",
    "const float PI = 3.14159265359;",
    "uniform vec2 u_res;",
    "uniform float u_dpr;",
    "uniform vec2 u_size;",
    "uniform float u_pad;",
    "uniform float u_radius;",
    "uniform float u_phase;",
    "uniform float u_arc;",
    "uniform float u_glow;",
    "uniform float u_intensity;",
    "uniform float u_fade;",
    "uniform float u_dark;",
    "uniform vec4 u_colors[8];",
    "uniform int u_count;",
    "float sdRoundedBox(vec2 p, vec2 hs, float r) {",
    "  vec2 q = abs(p) - (hs - r);",
    "  return length(max(q, vec2(0.0))) + min(max(q.x, q.y), 0.0) - r;",
    "}",
    "float perimeterParam(vec2 p, vec2 hs, float r) {",
    "  vec2 ih = max(hs - r, vec2(0.0));",
    "  float q = PI * r * 0.5;",
    "  float L = 4.0 * ih.x + 4.0 * ih.y + 4.0 * q;",
    "  float baseBL = ih.y + q + 2.0 * ih.x;",
    "  float baseL = baseBL + q;",
    "  float baseTL = baseL + 2.0 * ih.y;",
    "  float baseTR = baseTL + q + 2.0 * ih.x;",
    "  vec2 ap = abs(p);",
    "  float s;",
    "  if (ap.x > ih.x && ap.y > ih.y) {",
    "    vec2 v = ap - ih;",
    "    float ang = atan(v.y, v.x);",
    "    if (p.x >= 0.0 && p.y >= 0.0) s = ih.y + r * ang;",
    "    else if (p.x < 0.0 && p.y >= 0.0) s = baseBL + r * (PI * 0.5 - ang);",
    "    else if (p.x < 0.0) s = baseTL + r * ang;",
    "    else s = baseTR + r * (PI * 0.5 - ang);",
    "  } else if ((hs.x - ap.x) < (hs.y - ap.y)) {",
    "    if (p.x >= 0.0) s = p.y >= 0.0 ? p.y : L + p.y;",
    "    else s = baseL + (ih.y - p.y);",
    "  } else {",
    "    if (p.y >= 0.0) s = ih.y + q + (ih.x - p.x);",
    "    else s = baseTL + q + (p.x + ih.x);",
    "  }",
    "  return fract(s / max(L, 0.001));",
    "}",
    "vec4 getColor(int idx) {",
    "  if (idx <= 0) return u_colors[0];",
    "  if (idx == 1) return u_colors[1];",
    "  if (idx == 2) return u_colors[2];",
    "  if (idx == 3) return u_colors[3];",
    "  if (idx == 4) return u_colors[4];",
    "  if (idx == 5) return u_colors[5];",
    "  if (idx == 6) return u_colors[6];",
    "  return u_colors[7];",
    "}",
    "vec4 samplePalette(float t) {",
    "  if (u_count <= 1) return u_colors[0];",
    "  float x = clamp(t, 0.0, 1.0) * float(u_count - 1);",
    "  int i = int(floor(x));",
    "  if (i > u_count - 2) i = u_count - 2;",
    "  float f = x - float(i);",
    "  return mix(getColor(i), getColor(i + 1), f);",
    "}",
    "vec2 boundaryPoint(float s, vec2 hs, float r) {",
    "  vec2 ih = max(hs - r, vec2(0.0));",
    "  float q = PI * r * 0.5;",
    "  float L = 4.0 * ih.x + 4.0 * ih.y + 4.0 * q;",
    "  float rr = max(r, 0.001);",
    "  s = s - L * floor(s / max(L, 0.001));",
    "  float l = ih.y;",
    "  if (s < l) return vec2(hs.x, s); s -= l;",
    "  l = q; if (s < l) { float a = s / rr; return vec2(ih.x, ih.y) + r * vec2(cos(a), sin(a)); } s -= l;",
    "  l = 2.0 * ih.x; if (s < l) return vec2(ih.x - s, hs.y); s -= l;",
    "  l = q; if (s < l) { float a = PI * 0.5 + s / rr; return vec2(-ih.x, ih.y) + r * vec2(cos(a), sin(a)); } s -= l;",
    "  l = 2.0 * ih.y; if (s < l) return vec2(-hs.x, ih.y - s); s -= l;",
    "  l = q; if (s < l) { float a = PI + s / rr; return vec2(-ih.x, -ih.y) + r * vec2(cos(a), sin(a)); } s -= l;",
    "  l = 2.0 * ih.x; if (s < l) return vec2(-ih.x + s, -hs.y); s -= l;",
    "  l = q; if (s < l) { float a = PI * 1.5 + s / rr; return vec2(ih.x, -ih.y) + r * vec2(cos(a), sin(a)); } s -= l;",
    "  return vec2(hs.x, -ih.y + s);",
    "}",
    "vec4 orbitGlowBlobs(vec2 p, float distIn, vec2 hs, float r, float sigmaBase) {",
    "  vec2 ih = max(hs - r, vec2(0.0));",
    "  float q = PI * r * 0.5;",
    "  float L = 4.0 * ih.x + 4.0 * ih.y + 4.0 * q;",
    "  float delta = u_arc * L / 48.0;",
    "  float sigma = max(sigmaBase, 0.72 * delta);",
    "  if (distIn > 3.0 * sigma) return vec4(0.0);",
    "  float inv2s2 = 0.5 / (sigma * sigma);",
    "  float norm = delta / (sigma * 2.50663);",
    "  float start = 1.0 - u_arc;",
    "  vec4 acc = vec4(0.0);",
    "  for (int k = 0; k < 48; k++) {",
    "    float t = (float(k) + 0.5) / 48.0;",
    "    float sp = fract(start + t * u_arc + u_phase);",
    "    vec2 pt = boundaryPoint(sp * L, hs, r);",
    "    vec2 dv = p - pt;",
    "    float g = exp(-dot(dv, dv) * inv2s2);",
    "    if (g < 0.003) continue;",
    "    float bell = pow(sin(PI * t), 1.6);",
    "    vec4 c4 = samplePalette(t);",
    "    float v = g * norm * bell * clamp(c4.a, 0.0, 1.0);",
    "    acc += vec4(c4.rgb * v, v);",
    "  }",
    "  return acc;",
    "}",
    "void main() {",
    "  if (u_fade <= 0.001) { gl_FragColor = vec4(0.0); return; }",
    "  vec2 pos = vec2(gl_FragCoord.x, u_res.y - gl_FragCoord.y) / u_dpr;",
    "  vec2 hs = u_size * 0.5;",
    "  float r = min(u_radius, min(hs.x, hs.y));",
    "  vec2 p = pos - (vec2(u_pad) + hs);",
    "  float sd = sdRoundedBox(p, hs, r);",
    "  if (sd > u_pad) { gl_FragColor = vec4(0.0); return; }",
    "  float distIn = max(0.0, -sd);",
    "  float outsideMask = 1.0 - smoothstep(0.0, 4.4, max(0.0, sd));",
    "  float insideMask = smoothstep(2.4, -0.4, sd);",
    "  vec4 acc = vec4(0.0);",
    "  float aParam = perimeterParam(p, hs, r);",
    "  float tt = (fract(aParam - u_phase) - (1.0 - u_arc)) / u_arc;",
    "  if (tt >= 0.0) {",
    "    float profile = pow(sin(PI * clamp(tt, 0.0, 1.0)), 1.2);",
    "    float crispBoost = mix(1.12, 1.0, u_dark);",
    "    float crisp = crispBoost * (1.0 - smoothstep(0.45, 2.05, abs(sd))) * smoothstep(2.1, -0.2, sd);",
    "    float haloWt = mix(0.46, 0.62, u_dark);",
    "    float halo = haloWt * exp(-distIn / max(u_glow * 0.14, 0.7)) * outsideMask;",
    "    vec4 c4 = samplePalette(tt);",
    "    float w = (crisp + halo) * profile * clamp(c4.a, 0.0, 1.0);",
    "    acc += vec4(c4.rgb * w, w);",
    "  }",
    "  vec4 blobs = orbitGlowBlobs(p, distIn, hs, r, max(u_glow, 0.001) * 0.72);",
    "  float blobGain = mix(0.32, 0.54, u_dark) * max(insideMask, 0.24 * outsideMask);",
    "  acc += blobGain * blobs;",
    "  float total = acc.a;",
    "  if (total <= 0.0001) { gl_FragColor = vec4(0.0); return; }",
    "  vec3 rgb = acc.rgb / total;",
    "  float alpha = clamp(total * u_intensity * u_fade, 0.0, 1.0);",
    "  gl_FragColor = vec4(rgb * alpha, alpha);",
    "}"
  ].join("\n");

  function loadOptions() {
    var out = Object.assign({}, DEFAULT_OPTS);
    try {
      var raw = localStorage.getItem(STORAGE_KEY);
      if (raw) {
        var parsed = JSON.parse(raw);
        if (parsed && typeof parsed === "object") {
          for (var k in DEFAULT_OPTS) {
            if (Object.prototype.hasOwnProperty.call(parsed, k)) out[k] = parsed[k];
          }
        }
      }
    } catch (e) {}
    return out;
  }

  var opts = loadOptions();
  var beamPreview = false;
  var sidebarPreview = false;
  var quotaResolver = null; // function(windowMode, modelLabel) -> { fraction, window } | null
  var listeners = [];
  var activeComposerState = { conversationId: "", running: false, anchorEl: null };

  function saveOptions() {
    try { localStorage.setItem(STORAGE_KEY, JSON.stringify(opts)); } catch (e) {}
  }

  function emit() {
    syncAll();
    for (var i = 0; i < listeners.length; i++) {
      try { listeners[i](getState()); } catch (e) {}
    }
  }

  function getState() {
    return Object.assign({}, opts, {
      beamPreview: beamPreview,
      sidebarPreview: sidebarPreview
    });
  }

  function setOptions(patch) {
    if (!patch || typeof patch !== "object") return;
    for (var k in patch) {
      if (Object.prototype.hasOwnProperty.call(DEFAULT_OPTS, k)) {
        opts[k] = patch[k];
      }
    }
    saveOptions();
    emit();
  }

  function setBeamPreview(on) {
    beamPreview = !!on;
    emit();
  }

  function setSidebarPreview(on) {
    sidebarPreview = !!on;
    emit();
  }

  function subscribe(fn) {
    if (typeof fn !== "function") return function () {};
    listeners.push(fn);
    return function () {
      var idx = listeners.indexOf(fn);
      if (idx >= 0) listeners.splice(idx, 1);
    };
  }

  function setQuotaResolver(fn) {
    quotaResolver = typeof fn === "function" ? fn : null;
    syncAll();
  }

  function setComposerState(conversationId, running, anchorEl) {
    var nextId = String(conversationId || "");
    var nextRun = Boolean(running);
    var changed = activeComposerState.conversationId !== nextId
      || activeComposerState.running !== nextRun
      || activeComposerState.anchorEl !== (anchorEl || null);
    activeComposerState.conversationId = nextId;
    activeComposerState.running = nextRun;
    activeComposerState.anchorEl = anchorEl || null;
    if (changed) syncComposerEffects();
  }

  // 1. Build Stylesheet (exact Powertools Composer Halo + Beam + Sidebar Glow CSS)
  function expandPaletteStops(colors) {
    var list = Array.isArray(colors) && colors.length ? colors : SB_PALETTE_DEFS.gemini;
    if (list.length === 1) return [list[0], list[0], list[0], list[0], list[0], list[0]];
    var out = [];
    for (var i = 0; i < 6; i++) {
      var pos = (i * (list.length - 1)) / 5;
      var lo = Math.floor(pos);
      var hi = Math.min(list.length - 1, lo + 1);
      var frac = pos - lo;
      if (lo === hi || frac < 0.001) out.push(list[lo]);
      else if (frac > 0.999) out.push(list[hi]);
      else {
        var hiPct = Math.round(frac * 100);
        out.push("color-mix(in srgb," + list[lo] + " " + (100 - hiPct) + "%," + list[hi] + " " + hiPct + "%)");
      }
    }
    return out;
  }

  function formatStopVars(colors) {
    return expandPaletteStops(colors).map(function (c, i) { return "--agy-stop-" + i + ":" + c; }).join(";");
  }

  function injectStyles() {
    if (document.getElementById("agy-pt-effects-style")) return;
    var paletteRules = Object.keys(SB_PALETTE_DEFS).map(function (key) {
      return 'html[data-agy-sb-palette="' + key + '"]{' + formatStopVars(SB_PALETTE_DEFS[key]) + "}";
    }).join("\n");
    var quotaRules = Object.keys(SB_QUOTA_TONE_DEFS).map(function (tone) {
      return 'html[data-agy-sb-palette="quota"][data-agy-sb-quota-tone="' + tone + '"]{' + formatStopVars(SB_QUOTA_TONE_DEFS[tone]) + "}";
    }).join("\n");

    var css = [
      /* Composer Quota Halo & Working Beam */
      '.agy-quota-halo-root{position:absolute;inset:0;pointer-events:none;z-index:2;border-radius:inherit}',
      '.agy-quota-halo-svg{position:absolute;inset:-5px;width:calc(100% + 10px);height:calc(100% + 10px);pointer-events:none;overflow:visible;transition:opacity 320ms cubic-bezier(.22,1,.36,1)}',
      '.agy-quota-halo-svg[data-dimmed="true"]{opacity:0}',
      '.agy-quota-halo-glow{opacity:.24;filter:blur(2.8px);transition:stroke-dasharray 460ms cubic-bezier(.22,1,.36,1),stroke-dashoffset 460ms cubic-bezier(.22,1,.36,1),opacity 260ms ease}',
      '.dark .agy-quota-halo-glow{opacity:.42}',
      '.agy-quota-halo-stroke{opacity:.82;transition:stroke-dasharray 460ms cubic-bezier(.22,1,.36,1),stroke-dashoffset 460ms cubic-bezier(.22,1,.36,1),opacity 260ms ease}',
      '.dark .agy-quota-halo-stroke{opacity:.92}',
      '.agy-quota-halo-svg[data-halo-tone="monochrome"] .agy-quota-halo-glow{opacity:.32}',
      '.dark .agy-quota-halo-svg[data-halo-tone="monochrome"] .agy-quota-halo-glow{opacity:.46}',
      '.agy-quota-halo-svg[data-halo-tone="monochrome"] .agy-quota-halo-stroke{opacity:.92}',
      '.dark .agy-quota-halo-svg[data-halo-tone="monochrome"] .agy-quota-halo-stroke{opacity:1}',
      '.agy-beam-canvas{position:absolute;inset:-6px;width:calc(100% + 12px);height:calc(100% + 12px);pointer-events:none;display:block;z-index:3}',
      '.agy-beam-fallback-svg{position:absolute;inset:-5px;width:calc(100% + 10px);height:calc(100% + 10px);pointer-events:none;overflow:visible;z-index:3;opacity:0;filter:drop-shadow(0 0 6px rgba(96,165,250,0.55));transition:opacity 420ms ease}',
      '.agy-beam-fallback-svg[data-active="true"]{opacity:1}',
      '@keyframes agy-beam-dash{from{stroke-dashoffset:0}to{stroke-dashoffset:-100}}',
      '.agy-beam-fallback-arc{animation:agy-beam-dash calc(2.8s / var(--agy-beam-speed,1)) linear infinite}',
      '.agy-beam-fallback-svg:not([data-active="true"]) .agy-beam-fallback-arc{animation-play-state:paused}',

      /* Sidebar Running Conversation Glow (exact Powertools CSS) */
      paletteRules,
      quotaRules,
      '@keyframes agy-sb-sweep{0%{transform:translate3d(-56%,0,0);opacity:0}10%{opacity:1}90%{opacity:1}100%{transform:translate3d(104%,0,0);opacity:0}}',
      '[data-agy-sb-running="true"]:not(a.absolute){position:relative;isolation:isolate;border-radius:8px}',
      '[data-agy-sb-state="waiting"]{--agy-stop-0:#D97706;--agy-stop-1:#F59E0B;--agy-stop-2:#FCD34D;--agy-stop-3:#FCD34D;--agy-stop-4:#F59E0B;--agy-stop-5:#D97706}',
      '.agy-sb-beam-layer{position:absolute;inset:0;border-radius:inherit;pointer-events:none;overflow:hidden;z-index:20}',
      '.agy-sb-beam-glow{position:absolute;inset:0;border-radius:inherit;overflow:hidden;pointer-events:none}',
      '.agy-sb-beam-border{position:absolute;inset:0;border-radius:inherit;padding:1px;pointer-events:none;overflow:hidden;background:transparent;-webkit-mask:linear-gradient(#fff 0 0) content-box,linear-gradient(#fff 0 0);-webkit-mask-composite:xor;mask:linear-gradient(#fff 0 0) content-box,linear-gradient(#fff 0 0);mask-composite:exclude}',
      '.agy-sb-fade{position:absolute;inset:0;pointer-events:none;-webkit-mask-image:linear-gradient(90deg,transparent 0%,rgba(0,0,0,.42) 5%,#000 13%,#000 87%,rgba(0,0,0,.42) 95%,transparent 100%);mask-image:linear-gradient(90deg,transparent 0%,rgba(0,0,0,.42) 5%,#000 13%,#000 87%,rgba(0,0,0,.42) 95%,transparent 100%)}',
      '.agy-sb-slide{position:absolute;inset:0;pointer-events:none;transform:translate3d(22%,0,0);opacity:.88;will-change:transform,opacity;animation:agy-sb-sweep calc(2.8s / var(--agy-sb-beam-speed,1)) linear infinite}',
      '.agy-sb-plume,.agy-sb-edge{position:absolute;left:0;background:linear-gradient(90deg,transparent 0%,var(--agy-stop-0) 12%,var(--agy-stop-1) 28%,var(--agy-stop-2) 44%,var(--agy-stop-3) 60%,var(--agy-stop-4) 76%,var(--agy-stop-5) 88%,transparent 100%)}',
      '.agy-sb-plume{bottom:-9px;width:52%;min-width:96px;max-width:152px;height:18px;filter:blur(9px);opacity:.32}',
      '.agy-sb-edge{bottom:-1.5px;width:56%;min-width:104px;max-width:160px;height:4px;filter:blur(.45px);opacity:.92}',
      '.dark .agy-sb-plume{opacity:.48}',
      '.dark .agy-sb-edge{opacity:.98}',
      '.agy-sb-p1,.agy-sb-p2,.agy-sb-p3{display:none}',
      '@keyframes agy-sb-hue{0%{filter:hue-rotate(0deg)}100%{filter:hue-rotate(360deg)}}',
      '@keyframes agy-sb-p1{0%{transform:translate3d(-36%,-44%,0) scale(.78,.86);opacity:.08}24%{transform:translate3d(-8%,-46%,0) scale(1.2,1.1);opacity:.94}52%{transform:translate3d(26%,-40%,0) scale(.96,.94);opacity:.44}74%{transform:translate3d(12%,42%,0) scale(.76,.85);opacity:.06}100%{transform:translate3d(-36%,-44%,0) scale(.78,.86);opacity:.08}}',
      '@keyframes agy-sb-p2{0%{transform:translate3d(38%,44%,0) scale(.76,.86);opacity:.07}28%{transform:translate3d(12%,46%,0) scale(1.22,1.12);opacity:.96}58%{transform:translate3d(-28%,42%,0) scale(1.02,.96);opacity:.48}80%{transform:translate3d(-12%,-42%,0) scale(.75,.85);opacity:.06}100%{transform:translate3d(38%,44%,0) scale(.76,.86);opacity:.07}}',
      '@keyframes agy-sb-p3{0%{transform:translate3d(44%,-26%,0) scale(.78,.88);opacity:.06}22%{transform:translate3d(32%,-44%,0) scale(1.16,1.08);opacity:.92}46%{transform:translate3d(42%,32%,0) scale(.88,.94);opacity:.22}68%{transform:translate3d(-34%,44%,0) scale(1.18,1.1);opacity:.88}88%{transform:translate3d(-44%,-22%,0) scale(.8,.86);opacity:.12}100%{transform:translate3d(44%,-26%,0) scale(.78,.88);opacity:.06}}',
      'html[data-agy-sb-style="pulse-inner"] [data-agy-sb-running="true"] .agy-sb-slide,html[data-agy-sb-style="pulse-outside"] [data-agy-sb-running="true"] .agy-sb-slide{transform:none;opacity:1;animation:agy-sb-hue calc(10s / var(--agy-sb-beam-speed,1)) linear infinite;will-change:filter}',
      'html[data-agy-sb-style="pulse-inner"] [data-agy-sb-running="true"] .agy-sb-beam-border .agy-sb-fade,html[data-agy-sb-style="pulse-outside"] [data-agy-sb-running="true"] .agy-sb-beam-border .agy-sb-fade{-webkit-mask-image:none;mask-image:none}',
      'html[data-agy-sb-style="pulse-inner"] [data-agy-sb-running="true"] .agy-sb-edge,html[data-agy-sb-style="pulse-outside"] [data-agy-sb-running="true"] .agy-sb-edge{inset:0;width:auto;min-width:0;max-width:none;height:auto;background:none;filter:saturate(1.4) brightness(.9);opacity:.96}',
      'html[data-agy-sb-style="pulse-inner"] [data-agy-sb-running="true"] .agy-sb-p1,html[data-agy-sb-style="pulse-inner"] [data-agy-sb-running="true"] .agy-sb-p2,html[data-agy-sb-style="pulse-inner"] [data-agy-sb-running="true"] .agy-sb-p3,html[data-agy-sb-style="pulse-outside"] [data-agy-sb-running="true"] .agy-sb-p1,html[data-agy-sb-style="pulse-outside"] [data-agy-sb-running="true"] .agy-sb-p2,html[data-agy-sb-style="pulse-outside"] [data-agy-sb-running="true"] .agy-sb-p3{display:block;position:absolute;inset:0;pointer-events:none;background:var(--agy-spot-bg);will-change:transform,opacity}',
      'html[data-agy-sb-style="pulse-inner"] [data-agy-sb-running="true"] .agy-sb-p1,html[data-agy-sb-style="pulse-outside"] [data-agy-sb-running="true"] .agy-sb-p1{--agy-spot-bg:radial-gradient(ellipse 32% 64% at 50% 50%,var(--agy-stop-0) 0%,color-mix(in srgb,var(--agy-stop-1) 46%,transparent) 42%,transparent 74%);animation:agy-sb-p1 calc(4.1s / var(--agy-sb-beam-speed,1)) ease-in-out infinite}',
      'html[data-agy-sb-style="pulse-inner"] [data-agy-sb-running="true"] .agy-sb-p2,html[data-agy-sb-style="pulse-outside"] [data-agy-sb-running="true"] .agy-sb-p2{--agy-spot-bg:radial-gradient(ellipse 34% 64% at 50% 50%,var(--agy-stop-2) 0%,color-mix(in srgb,var(--agy-stop-3) 46%,transparent) 42%,transparent 74%);animation:agy-sb-p2 calc(5.7s / var(--agy-sb-beam-speed,1)) ease-in-out calc(-1.9s / var(--agy-sb-beam-speed,1)) infinite}',
      'html[data-agy-sb-style="pulse-inner"] [data-agy-sb-running="true"] .agy-sb-p3,html[data-agy-sb-style="pulse-outside"] [data-agy-sb-running="true"] .agy-sb-p3{--agy-spot-bg:radial-gradient(ellipse 30% 66% at 50% 50%,var(--agy-stop-4) 0%,color-mix(in srgb,var(--agy-stop-5) 46%,transparent) 42%,transparent 74%);animation:agy-sb-p3 calc(7.3s / var(--agy-sb-beam-speed,1)) ease-in-out calc(-3.8s / var(--agy-sb-beam-speed,1)) infinite}',
      'html[data-agy-sb-style="pulse-inner"] [data-agy-sb-running="true"] .agy-sb-beam-glow .agy-sb-fade{-webkit-mask-image:linear-gradient(to bottom,#fff 0%,transparent 10px,transparent calc(100% - 10px),#fff 100%),linear-gradient(to right,#fff 0%,transparent 16px,transparent calc(100% - 16px),#fff 100%);-webkit-mask-composite:source-over;mask-image:linear-gradient(to bottom,#fff 0%,transparent 10px,transparent calc(100% - 10px),#fff 100%),linear-gradient(to right,#fff 0%,transparent 16px,transparent calc(100% - 16px),#fff 100%);mask-composite:add}',
      'html[data-agy-sb-style="pulse-inner"] [data-agy-sb-running="true"] .agy-sb-plume{inset:0;width:auto;min-width:0;max-width:none;height:auto;background:none;filter:blur(7px) saturate(1.3);opacity:.32}',
      'html.dark[data-agy-sb-style="pulse-inner"] [data-agy-sb-running="true"] .agy-sb-plume,html[data-agy-sb-style="pulse-inner"] .dark [data-agy-sb-running="true"] .agy-sb-plume{opacity:.4}',
      'html.dark[data-agy-sb-style="pulse-inner"] [data-agy-sb-running="true"] .agy-sb-edge,html[data-agy-sb-style="pulse-inner"] .dark [data-agy-sb-running="true"] .agy-sb-edge,html.dark[data-agy-sb-style="pulse-outside"] [data-agy-sb-running="true"] .agy-sb-edge,html[data-agy-sb-style="pulse-outside"] .dark [data-agy-sb-running="true"] .agy-sb-edge{filter:saturate(1.25) brightness(1.12);opacity:.98}',
      'html[data-agy-sb-style="pulse-outside"] [data-agy-sb-running="true"]{overflow:visible!important}',
      'html[data-agy-sb-style="pulse-outside"] [data-agy-sb-running="true"] .agy-sb-beam-layer{overflow:visible;z-index:auto}',
      'html[data-agy-sb-style="pulse-outside"] [data-agy-sb-running="true"] .agy-sb-beam-border{z-index:20}',
      'html[data-agy-sb-style="pulse-outside"] [data-agy-sb-running="true"] .agy-sb-beam-glow{inset:-4px -3px;padding:4px 3px;border-radius:11px / 12px;overflow:visible;z-index:-1;-webkit-mask:linear-gradient(#fff 0 0) content-box,linear-gradient(#fff 0 0);-webkit-mask-composite:xor;mask:linear-gradient(#fff 0 0) content-box,linear-gradient(#fff 0 0);mask-composite:exclude}',
      'html[data-agy-sb-style="pulse-outside"] [data-agy-sb-running="true"] .agy-sb-beam-glow .agy-sb-fade{-webkit-mask-image:linear-gradient(to bottom,transparent 0%,#000 3.5px,#000 calc(100% - 3.5px),transparent 100%),linear-gradient(to right,transparent 0%,#000 2.5px,#000 calc(100% - 2.5px),transparent 100%);-webkit-mask-composite:source-in;mask-image:linear-gradient(to bottom,transparent 0%,#000 3.5px,#000 calc(100% - 3.5px),transparent 100%),linear-gradient(to right,transparent 0%,#000 2.5px,#000 calc(100% - 2.5px),transparent 100%);mask-composite:intersect}',
      'html[data-agy-sb-style="pulse-outside"] [data-agy-sb-running="true"] .agy-sb-plume{inset:4px 3px;width:auto;min-width:0;max-width:none;height:auto;background:none;overflow:visible;filter:blur(5px) saturate(1.25);opacity:.55}',
      'html[data-agy-sb-style="pulse-inner"][data-agy-sb-palette="accent"] [data-agy-sb-running="true"] .agy-sb-slide,html[data-agy-sb-style="pulse-outside"][data-agy-sb-palette="accent"] [data-agy-sb-running="true"] .agy-sb-slide,html[data-agy-sb-style="pulse-inner"][data-agy-sb-palette="quota"] [data-agy-sb-running="true"] .agy-sb-slide,html[data-agy-sb-style="pulse-outside"][data-agy-sb-palette="quota"] [data-agy-sb-running="true"] .agy-sb-slide,html[data-agy-sb-style="pulse-inner"] [data-agy-sb-running="true"][data-agy-sb-state="waiting"] .agy-sb-slide,html[data-agy-sb-style="pulse-outside"] [data-agy-sb-running="true"][data-agy-sb-state="waiting"] .agy-sb-slide{animation:none;filter:none}',
      'html[data-agy-sb-hide-spinner="true"] [data-agy-sb-running="true"] [data-agy-sb-native-spinner="true"]{display:none!important}'
    ].join("\n");

    var el = document.createElement("style");
    el.id = "agy-pt-effects-style";
    el.textContent = css;
    (document.head || document.documentElement).appendChild(el);
  }

  // 2. Accent RGB & Palette Helpers
  var cachedAccentProbe = null;
  function resolveAccentRgb() {
    try {
      if (!cachedAccentProbe) {
        var c = document.createElement("canvas");
        c.width = 1; c.height = 1;
        cachedAccentProbe = c.getContext && c.getContext("2d", { willReadFrequently: true });
      }
      var probe = document.createElement("span");
      probe.style.cssText = "position:fixed;left:-9999px;color:var(--primary,#4285F4);pointer-events:none";
      if (document.body) document.body.appendChild(probe);
      var cssColor = getComputedStyle(probe).color;
      if (probe.parentNode) probe.parentNode.removeChild(probe);
      if (cachedAccentProbe && cssColor) {
        cachedAccentProbe.clearRect(0, 0, 1, 1);
        cachedAccentProbe.fillStyle = cssColor;
        cachedAccentProbe.fillRect(0, 0, 1, 1);
        var d = cachedAccentProbe.getImageData(0, 0, 1, 1).data;
        if (d[3] > 0) return [d[0] / 255, d[1] / 255, d[2] / 255];
      }
    } catch (e) {}
    return [0.26, 0.52, 0.96];
  }

  function resolveBeamColors(paletteKey, quotaTone) {
    if (paletteKey === "quota" && quotaTone && BEAM_QUOTA_PALETTES[quotaTone]) {
      return BEAM_QUOTA_PALETTES[quotaTone];
    }
    if (paletteKey === "accent" || (paletteKey === "quota" && !quotaTone)) {
      var rgb = resolveAccentRgb();
      var hi = [Math.min(1, rgb[0] * 1.18 + 0.12), Math.min(1, rgb[1] * 1.18 + 0.12), Math.min(1, rgb[2] * 1.18 + 0.12)];
      return [[rgb[0], rgb[1], rgb[2], 0.32], [rgb[0], rgb[1], rgb[2], 1], [hi[0], hi[1], hi[2], 1], [rgb[0], rgb[1], rgb[2], 0.32]];
    }
    return BEAM_PALETTES[paletteKey] || BEAM_PALETTES.gemini;
  }

  function resolveQuotaInfo(card) {
    if (!quotaResolver) return null;
    var label = "";
    try {
      var modelEl = card && card.querySelector('[data-testid="model-selector-trigger"], button[aria-label*="Model"], button[aria-label*="模型"]');
      if (modelEl && modelEl.textContent) label = modelEl.textContent.trim();
    } catch (e) {}
    try {
      return quotaResolver(opts.composerQuotaHaloWindow || "auto", label);
    } catch (e) {
      return null;
    }
  }

  function currentPathConversationId() {
    var m = String(location.pathname || "").match(/^\/c\/([A-Za-z0-9_-]+)/);
    return m ? m[1] : "";
  }

  function isSidebarShowingCurrentRunning(convId) {
    if (!convId) return false;
    try {
      var rows = document.querySelectorAll('a[href^="/c/' + convId + '"]');
      for (var i = 0; i < rows.length; i++) {
        var r = rows[i];
        if (r.closest("#agy-pt-backdrop")) continue;
        if (r.getAttribute("data-agy-sb-running") === "true" || findNativeSpinner(r)) return true;
        var parentRow = r.closest(".agy-sidebar-row");
        if (parentRow && (parentRow.getAttribute("data-agy-sb-running") === "true" || findNativeSpinner(parentRow))) return true;
      }
    } catch (e) {}
    return false;
  }

  function hasComposerCancelButton(card) {
    if (!card) return false;
    var stopSel = '[data-testid="input-cancel-button"], button[aria-label*="Stop" i], button[aria-label*="Cancel" i], button[aria-label*="停止"], button[aria-label*="取消生成"], [data-testid*="stop-button"], [data-testid="stop-generating-button"], [data-testid="cancel-button"]';
    if (card.querySelector(stopSel)) return true;
    var btns = card.querySelectorAll("button");
    for (var i = 0; i < btns.length; i++) {
      var b = btns[i];
      var lbl = ((b.getAttribute("aria-label") || "") + " " + (b.getAttribute("title") || "") + " " + (b.getAttribute("data-agy-original-aria-label") || "")).toLowerCase();
      if (lbl.indexOf("stop") >= 0 || lbl.indexOf("cancel") >= 0 || lbl.indexOf("停止") >= 0 || lbl.indexOf("中止") >= 0 || lbl.indexOf("중지") >= 0 || lbl.indexOf("arrêter") >= 0) {
        return true;
      }
    }
    return false;
  }

  function isComposerWorking(card) {
    if (!card) return false;
    // Side-question panel composer only reflects its own cancel button, never main's running state
    if (card.closest && card.closest('[data-testid="side-question-tab-conversation"]')) {
      return hasComposerCancelButton(card);
    }
    var pathId = currentPathConversationId();
    // 1. Primary source: live Redux + Fiber execution state (exact agy-powertools parity including active subagents)
    var execVerdict = null;
    if (window.__agyPowertoolsExec && typeof window.__agyPowertoolsExec.evalComposerRunning === "function") {
      try {
        execVerdict = window.__agyPowertoolsExec.evalComposerRunning(pathId, card);
      } catch (e) {}
    }
    if (execVerdict === true) return true;
    if (execVerdict === false) {
      // Authoritative idle/side-question-only verdict: still allow immediate DOM cancel button right after clicking Send
      return hasComposerCancelButton(card);
    }
    // 2. Fallback when Redux/Fiber isn't mounted yet: bridged composer state
    if (activeComposerState.running && (!pathId || !activeComposerState.conversationId || activeComposerState.conversationId === pathId)) {
      if (!activeComposerState.anchorEl || card.contains(activeComposerState.anchorEl) || !activeComposerState.anchorEl.isConnected) {
        return true;
      }
    }
    // 3. Fallback: active conversation is running in the sidebar monitor
    if (pathId && isSidebarShowingCurrentRunning(pathId)) {
      return true;
    }
    // 4. Tertiary source: DOM stop/cancel button inside composer
    return hasComposerCancelButton(card);
  }

  function initBeamGl(canvas) {
    var gl = null;
    try {
      var attrs = { alpha: true, antialias: false, premultipliedAlpha: true, depth: false, stencil: false, preserveDrawingBuffer: false };
      gl = canvas.getContext("webgl", attrs) || canvas.getContext("experimental-webgl", attrs);
    } catch (e) {}
    if (!gl) return null;
    function compile(type, src) {
      var sh = gl.createShader(type);
      gl.shaderSource(sh, src);
      gl.compileShader(sh);
      if (!gl.getShaderParameter(sh, gl.COMPILE_STATUS)) { gl.deleteShader(sh); return null; }
      return sh;
    }
    var vs = compile(gl.VERTEX_SHADER, BEAM_VERT_SRC);
    var fs = compile(gl.FRAGMENT_SHADER, BEAM_FRAG_SRC);
    if (!vs || !fs) { if (vs) gl.deleteShader(vs); if (fs) gl.deleteShader(fs); return null; }
    var prog = gl.createProgram();
    gl.attachShader(prog, vs);
    gl.attachShader(prog, fs);
    gl.linkProgram(prog);
    gl.deleteShader(vs);
    gl.deleteShader(fs);
    if (!gl.getProgramParameter(prog, gl.LINK_STATUS)) { gl.deleteProgram(prog); return null; }
    var buf = gl.createBuffer();
    gl.bindBuffer(gl.ARRAY_BUFFER, buf);
    gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 1, -1, -1, 1, 1, 1]), gl.STATIC_DRAW);
    var locPos = gl.getAttribLocation(prog, "a_pos");
    gl.enableVertexAttribArray(locPos);
    gl.vertexAttribPointer(locPos, 2, gl.FLOAT, false, 0, 0);
    gl.useProgram(prog);
    function u(name) { return gl.getUniformLocation(prog, name); }
    return {
      gl: gl, prog: prog, buf: buf,
      loc: {
        res: u("u_res"), dpr: u("u_dpr"), size: u("u_size"), pad: u("u_pad"), radius: u("u_radius"),
        phase: u("u_phase"), arc: u("u_arc"), glow: u("u_glow"), intensity: u("u_intensity"),
        fade: u("u_fade"), dark: u("u_dark"), colors: u("u_colors[0]"), count: u("u_count")
      }
    };
  }

  // 3. Composer Halo + Working Beam Controller per Composer Card
  var cardStates = new Map(); // HTMLElement -> state
  var haloIdSeq = 0;

  function findComposerCardFromAnchor(anchor) {
    if (!anchor || !anchor.isConnected) return null;
    var card = anchor.closest && anchor.closest(".surface-composer-card");
    if (card) return card;
    // Walk up to find the rounded bordered composer container on mobile/desktop
    var cur = anchor.parentElement;
    for (var depth = 0; cur && depth < 10; depth++, cur = cur.parentElement) {
      if (cur === document.body || cur === document.documentElement) break;
      try {
        var cs = getComputedStyle(cur);
        var r = parseFloat(cs.borderRadius) || 0;
        var rect = cur.getBoundingClientRect();
        if (r >= 10 && rect.width >= 200 && rect.height >= 44 && rect.height <= 420 && cur.querySelector('textarea, [contenteditable="true"], [role="textbox"]')) {
          return cur;
        }
      } catch (e) {}
    }
    return null;
  }

  function findComposerCards() {
    var set = [];
    var seen = new Set();
    var cards = document.querySelectorAll(".surface-composer-card");
    for (var i = 0; i < cards.length; i++) {
      if (!seen.has(cards[i])) { seen.add(cards[i]); set.push(cards[i]); }
    }
    if (activeComposerState.anchorEl) {
      var fromAnchor = findComposerCardFromAnchor(activeComposerState.anchorEl);
      if (fromAnchor && !seen.has(fromAnchor)) { seen.add(fromAnchor); set.push(fromAnchor); }
    }
    if (!set.length) {
      var triggers = document.querySelectorAll('[data-testid="model-selector-trigger"], [data-testid="agy-pt-quota-trigger"], .agy-pt-composer-group');
      for (var j = 0; j < triggers.length; j++) {
        var el = findComposerCardFromAnchor(triggers[j]);
        if (el && !seen.has(el)) { seen.add(el); set.push(el); }
      }
    }
    return set;
  }

  function destroyCardState(card, st) {
    if (st.raf) { cancelAnimationFrame(st.raf); st.raf = 0; }
    if (st.blurTimer) { clearTimeout(st.blurTimer); st.blurTimer = 0; }
    if (st.ro) { try { st.ro.disconnect(); } catch (e) {} st.ro = null; }
    if (st.io) { try { st.io.disconnect(); } catch (e) {} st.io = null; }
    if (st.glState) {
      try {
        var gl = st.glState.gl;
        gl.deleteBuffer(st.glState.buf);
        gl.deleteProgram(st.glState.prog);
        var ext = gl.getExtension && gl.getExtension("WEBGL_lose_context");
        if (ext) ext.loseContext();
      } catch (e) {}
      st.glState = null;
    }
    if (st.root && st.root.parentNode) st.root.parentNode.removeChild(st.root);
    cardStates.delete(card);
  }

  function ensureCardState(card) {
    var st = cardStates.get(card);
    if (st && st.root && st.root.isConnected) return st;
    if (st) destroyCardState(card, st);

    // Ensure card establishes positioning context
    try {
      var pos = getComputedStyle(card).position;
      if (pos === "static") card.style.position = "relative";
    } catch (e) {}

    var root = document.createElement("div");
    root.className = "agy-quota-halo-root";
    root.setAttribute("data-agy-powertools-root", "quota-halo");
    root.setAttribute("aria-hidden", "true");
    card.insertBefore(root, card.firstChild);

    st = {
      card: card,
      root: root,
      haloSvg: null,
      beamCanvas: null,
      beamFallbackSvg: null,
      gradId: "agy-halo-g-" + (++haloIdSeq),
      box: { w: 0, h: 0, r: 20 },
      phase: 0.62,
      fade: 0,
      lastTs: 0,
      raf: 0,
      blurTimer: 0,
      glState: null,
      glFailed: false,
      active: false,
      inViewport: true,
      paletteKey: "gemini",
      quotaTone: "",
      speedScale: 1,
      ro: null,
      io: null,
      lastHaloSig: ""
    };

    function measure() {
      var rect = card.getBoundingClientRect ? card.getBoundingClientRect() : null;
      if (!rect || rect.width < 20 || rect.height < 20) return;
      var radius = parseFloat(getComputedStyle(card).borderRadius) || 20;
      if (Math.abs(st.box.w - rect.width) >= 0.5 || Math.abs(st.box.h - rect.height) >= 0.5 || Math.abs(st.box.r - radius) >= 0.5) {
        st.box = { w: rect.width, h: rect.height, r: radius };
        updateCardVisuals(st);
      }
    }
    measure();
    if (typeof ResizeObserver === "function") {
      st.ro = new ResizeObserver(measure);
      st.ro.observe(card);
    }
    if (typeof IntersectionObserver === "function") {
      st.io = new IntersectionObserver(function (entries) {
        var entry = entries && entries.length ? entries[entries.length - 1] : null;
        if (!entry) return;
        st.inViewport = Boolean(entry.isIntersecting);
        if (st.inViewport && (st.active || st.fade > 0.001) && opts.composerWorkingBeam && !st.glFailed) {
          startBeamLoop(st);
        }
      });
      st.io.observe(card);
    }

    cardStates.set(card, st);
    return st;
  }

  function isDarkMode() {
    var html = document.documentElement;
    if (html && html.classList && html.classList.contains("dark")) return true;
    if (document.body && document.body.classList && document.body.classList.contains("dark")) return true;
    try {
      var bg = getComputedStyle(document.body || html).backgroundColor || "";
      var m = bg.match(/\d+/g);
      if (m && m.length >= 3) return (Number(m[0]) + Number(m[1]) + Number(m[2])) / 3 < 128;
    } catch (e) {}
    return true;
  }

  function renderQuotaHaloSvg(st, quotaInfo, beamActive) {
    if (!opts.composerQuotaHalo || !quotaInfo || st.box.w < 20 || st.box.h < 20) {
      if (st.haloSvg && st.haloSvg.parentNode) st.haloSvg.parentNode.removeChild(st.haloSvg);
      st.haloSvg = null;
      st.lastHaloSig = "";
      return;
    }
    var pct = Math.max(0, Math.min(100, quotaInfo.fraction * 100));
    var tone = pct < 20 ? "critical" : pct < 50 ? "warning" : "ok";
    var isMono = opts.composerQuotaHaloTone === "monochrome";
    var sig = [st.box.w.toFixed(1), st.box.h.toFixed(1), st.box.r.toFixed(1), pct.toFixed(1), tone, isMono ? 1 : 0, beamActive ? 1 : 0].join("|");
    if (sig === st.lastHaloSig && st.haloSvg) return;
    st.lastHaloSig = sig;

    var pad = 5;
    var w = st.box.w, hPx = st.box.h;
    var inset = 0.5;
    var r = Math.max(4, Math.min(st.box.r, (w - inset * 2) / 2, (hPx - inset * 2) / 2));
    var left = pad + inset, top = pad + inset, right = pad + w - inset, bottom = pad + hPx - inset;
    var openPath = "M " + (left + r) + " " + top + " H " + (right - r) + " A " + r + " " + r + " 0 0 1 " + right + " " + (top + r) + " V " + (bottom - r) + " A " + r + " " + r + " 0 0 1 " + (right - r) + " " + bottom + " H " + (left + r) + " A " + r + " " + r + " 0 0 1 " + left + " " + (bottom - r) + " V " + (top + r) + " A " + r + " " + r + " 0 0 1 " + (left + r) + " " + top;
    var full = pct >= 99.8, empty = pct <= 0.4;
    var d = (full || empty) ? (openPath + " Z") : openPath;
    var stops = tone === "critical" ? ["#DC2626", "#EF4444", "#F87171"]
      : tone === "warning" ? ["#D97706", "#F59E0B", "#FBBF24"]
      : ["#0D9488", "#10B981", "#34D399"];
    var glowStroke = isMono ? "color-mix(in srgb, var(--foreground,#fff) 22%, transparent)" : "url(#" + st.gradId + ")";
    var arcStroke = isMono ? "color-mix(in srgb, var(--foreground,#fff) 40%, transparent)" : "url(#" + st.gradId + ")";
    var dashAttr = full ? "" : empty ? ' stroke-dasharray="0.01 100"' : ' stroke-dasharray="' + pct.toFixed(2) + ' 100" stroke-dashoffset="' + (-(100 - pct)).toFixed(2) + '"';
    var strokeDashAttr = full ? "" : empty ? ' stroke-dasharray="4 4"' : dashAttr;

    var svgHtml =
      '<svg class="agy-quota-halo-svg" data-testid="agy-composer-quota-halo" data-tone="' + tone + '" data-halo-tone="' + (isMono ? "monochrome" : "semantic") + '" data-percent="' + Math.round(pct) + '"' + (beamActive ? ' data-dimmed="true"' : "") + ' viewBox="0 0 ' + (w + pad * 2).toFixed(1) + " " + (hPx + pad * 2).toFixed(1) + '" preserveAspectRatio="none" fill="none" aria-hidden="true">' +
      (!isMono ? '<defs><linearGradient id="' + st.gradId + '" x1="0%" y1="0%" x2="100%" y2="100%"><stop offset="0%" stop-color="' + stops[0] + '"/><stop offset="55%" stop-color="' + stops[1] + '"/><stop offset="100%" stop-color="' + stops[2] + '"/></linearGradient></defs>' : "") +
      (!empty ? '<path class="agy-quota-halo-glow" d="' + d + '" pathLength="100" stroke="' + glowStroke + '" stroke-width="4.2" stroke-linecap="round"' + dashAttr + "/>" : "") +
      '<path class="agy-quota-halo-stroke" d="' + d + '" pathLength="100" stroke="' + arcStroke + '" stroke-width="1.65" stroke-linecap="round"' + strokeDashAttr + "/>" +
      "</svg>";

    var wrap = document.createElement("div");
    wrap.innerHTML = svgHtml;
    var nextSvg = wrap.firstChild;
    if (st.haloSvg && st.haloSvg.parentNode) st.haloSvg.parentNode.replaceChild(nextSvg, st.haloSvg);
    else st.root.insertBefore(nextSvg, st.root.firstChild);
    st.haloSvg = nextSvg;
  }

  function renderFallbackBeamSvg(st) {
    var pad = 5, inset = 0.5;
    var w = st.box.w, hPx = st.box.h;
    var r = Math.max(4, Math.min(st.box.r, (w - inset * 2) / 2, (hPx - inset * 2) / 2));
    var left = pad + inset, top = pad + inset, right = pad + w - inset, bottom = pad + hPx - inset;
    var d = "M " + (left + r) + " " + top + " H " + (right - r) + " A " + r + " " + r + " 0 0 1 " + right + " " + (top + r) + " V " + (bottom - r) + " A " + r + " " + r + " 0 0 1 " + (right - r) + " " + bottom + " H " + (left + r) + " A " + r + " " + r + " 0 0 1 " + left + " " + (bottom - r) + " V " + (top + r) + " A " + r + " " + r + " 0 0 1 " + (left + r) + " " + top + " Z";
    var cols = resolveBeamColors(st.paletteKey, st.quotaTone);
    function toRgb(c) { return "rgb(" + Math.round(c[0] * 255) + "," + Math.round(c[1] * 255) + "," + Math.round(c[2] * 255) + ")"; }
    var gid = st.gradId + "-fb";
    var html =
      '<svg class="agy-beam-fallback-svg" data-testid="agy-composer-working-beam" data-active="' + (st.active ? "true" : "false") + '" style="--agy-beam-speed:' + st.speedScale + '" viewBox="0 0 ' + (w + pad * 2).toFixed(1) + " " + (hPx + pad * 2).toFixed(1) + '" preserveAspectRatio="none" fill="none" aria-hidden="true">' +
      '<defs><linearGradient id="' + gid + '" x1="0%" y1="0%" x2="100%" y2="100%"><stop offset="0%" stop-color="' + toRgb(cols[0]) + '"/><stop offset="50%" stop-color="' + toRgb(cols[Math.floor(cols.length / 2)]) + '"/><stop offset="100%" stop-color="' + toRgb(cols[cols.length - 1]) + '"/></linearGradient></defs>' +
      '<path class="agy-beam-fallback-arc" d="' + d + '" pathLength="100" stroke="url(#' + gid + ')" stroke-width="2" stroke-linecap="round" stroke-dasharray="32 68"/>' +
      "</svg>";
    var wrap = document.createElement("div");
    wrap.innerHTML = html;
    var nextSvg = wrap.firstChild;
    if (st.beamFallbackSvg && st.beamFallbackSvg.parentNode) st.beamFallbackSvg.parentNode.replaceChild(nextSvg, st.beamFallbackSvg);
    else st.root.appendChild(nextSvg);
    st.beamFallbackSvg = nextSvg;
  }

  function isBeamTargetVisible(st) {
    if (document.hidden || !st || !st.card || !st.card.isConnected) return false;
    if (st.inViewport === false) return false;
    if (typeof st.card.checkVisibility === "function") {
      try {
        if (!st.card.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true })) return false;
      } catch (e) {}
    }
    var rect = st.card.getBoundingClientRect ? st.card.getBoundingClientRect() : null;
    if (rect) {
      if (rect.width < 20 || rect.height < 20) return false;
      var vw = window.innerWidth || (document.documentElement && document.documentElement.clientWidth) || 0;
      var vh = window.innerHeight || (document.documentElement && document.documentElement.clientHeight) || 0;
      if (vw > 0 && vh > 0 && isFinite(rect.top) && isFinite(rect.left) && isFinite(rect.bottom) && isFinite(rect.right) && (rect.bottom <= 0 || rect.right <= 0 || rect.top >= vh || rect.left >= vw)) {
        return false;
      }
    }
    return true;
  }

  function startBeamLoop(st) {
    if (st.glFailed) {
      renderFallbackBeamSvg(st);
      return;
    }
    if (!opts.composerWorkingBeam || st.box.w < 20 || st.box.h < 20) {
      if (st.raf) { cancelAnimationFrame(st.raf); st.raf = 0; }
      if (st.blurTimer) { clearTimeout(st.blurTimer); st.blurTimer = 0; }
      return;
    }
    if (!st.active && st.fade <= 0.001) return;
    if (!isBeamTargetVisible(st)) {
      if (st.raf) { cancelAnimationFrame(st.raf); st.raf = 0; }
      if (st.blurTimer) { clearTimeout(st.blurTimer); st.blurTimer = 0; }
      st.lastTs = 0;
      return;
    }
    if (!st.beamCanvas || !st.beamCanvas.isConnected) {
      var canvas = document.createElement("canvas");
      canvas.className = "agy-beam-canvas";
      canvas.setAttribute("data-testid", "agy-composer-working-beam");
      canvas.setAttribute("aria-hidden", "true");
      st.root.appendChild(canvas);
      st.beamCanvas = canvas;
    }
    if (!st.glState) {
      st.glState = initBeamGl(st.beamCanvas);
      if (!st.glState) {
        st.glFailed = true;
        if (st.beamCanvas && st.beamCanvas.parentNode) st.beamCanvas.parentNode.removeChild(st.beamCanvas);
        st.beamCanvas = null;
        renderFallbackBeamSvg(st);
        return;
      }
    }
    if (st.raf || st.blurTimer) return;

    var BLUR_FRAME_MS = 50;
    var pad = 6;
    var flat = new Float32Array(32);
    function scheduleNext() {
      if (!isBeamTargetVisible(st) || !(st.active || st.fade > 0.001)) {
        st.lastTs = 0;
        return;
      }
      var focused = typeof document.hasFocus !== "function" || document.hasFocus() !== false;
      if (focused) {
        st.raf = requestAnimationFrame(draw);
      } else {
        st.blurTimer = setTimeout(function () {
          st.blurTimer = 0;
          if (!isBeamTargetVisible(st)) { st.lastTs = 0; return; }
          st.raf = requestAnimationFrame(draw);
        }, BLUR_FRAME_MS);
      }
    }
    function draw(now) {
      st.raf = 0;
      if (!isBeamTargetVisible(st)) { st.lastTs = 0; return; }
      var dt = st.lastTs ? Math.min(0.05, Math.max(0, (now - st.lastTs) / 1000)) : 0.016;
      st.lastTs = now;
      if (st.active) st.fade = Math.min(1, st.fade + dt / 0.32);
      else st.fade = Math.max(0, st.fade - dt / 0.55);
      st.phase = (st.phase + (dt * (st.speedScale || 1)) / 2.8) % 1;

      var glState = st.glState;
      if (!glState || !st.beamCanvas) return;
      var gl = glState.gl, loc = glState.loc;
      var dpr = Math.min(2, Math.max(1, window.devicePixelRatio || 1));
      var pxW = Math.max(1, Math.round((st.box.w + pad * 2) * dpr));
      var pxH = Math.max(1, Math.round((st.box.h + pad * 2) * dpr));
      if (st.beamCanvas.width !== pxW || st.beamCanvas.height !== pxH) {
        st.beamCanvas.width = pxW;
        st.beamCanvas.height = pxH;
        gl.viewport(0, 0, pxW, pxH);
      }
      if (st.fade <= 0.001) {
        gl.clearColor(0, 0, 0, 0);
        gl.clear(gl.COLOR_BUFFER_BIT);
        st.lastTs = 0;
        return;
      }
      var dark = isDarkMode();
      var colors = resolveBeamColors(st.paletteKey, st.quotaTone);
      var count = Math.min(8, colors.length);
      for (var i = 0; i < count; i++) {
        flat[i * 4] = colors[i][0];
        flat[i * 4 + 1] = colors[i][1];
        flat[i * 4 + 2] = colors[i][2];
        flat[i * 4 + 3] = colors[i][3] != null ? colors[i][3] : 1;
      }
      var easedFade = st.fade * st.fade * (3 - 2 * st.fade);
      gl.useProgram(glState.prog);
      gl.uniform2f(loc.res, pxW, pxH);
      gl.uniform1f(loc.dpr, dpr);
      gl.uniform2f(loc.size, st.box.w, st.box.h);
      gl.uniform1f(loc.pad, pad);
      gl.uniform1f(loc.radius, Math.max(4, Math.min(st.box.r, st.box.w / 2, st.box.h / 2)));
      gl.uniform1f(loc.phase, st.phase);
      gl.uniform1f(loc.arc, 0.34);
      gl.uniform1f(loc.glow, dark ? 12.5 : 9.0);
      gl.uniform1f(loc.intensity, dark ? 0.96 : 0.90);
      gl.uniform1f(loc.fade, easedFade);
      gl.uniform1f(loc.dark, dark ? 1.0 : 0.0);
      gl.uniform4fv(loc.colors, flat);
      gl.uniform1i(loc.count, count);
      gl.clearColor(0, 0, 0, 0);
      gl.clear(gl.COLOR_BUFFER_BIT);
      gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);

      if (st.active || st.fade > 0.001) scheduleNext();
      else st.lastTs = 0;
    }
    scheduleNext();
  }

  function updateCardVisuals(st) {
    var quotaInfo = resolveQuotaInfo(st.card);
    var pct = quotaInfo ? Math.max(0, Math.min(100, quotaInfo.fraction * 100)) : null;
    var tone = pct == null ? "" : pct < 20 ? "critical" : pct < 50 ? "warning" : "ok";
    var working = Boolean(opts.composerWorkingBeam && (beamPreview || isComposerWorking(st.card)));
    st.active = working;
    st.paletteKey = opts.composerWorkingBeamPalette || "gemini";
    st.quotaTone = tone;
    st.speedScale = Math.max(0.25, Math.min(2, (Number(opts.composerWorkingBeamSpeed) || 100) / 100));

    renderQuotaHaloSvg(st, quotaInfo, working);
    if (opts.composerWorkingBeam) {
      if (st.beamCanvas) st.beamCanvas.setAttribute("data-active", working ? "true" : "false");
      if (st.glFailed) renderFallbackBeamSvg(st);
      else if (working || st.fade > 0.001) startBeamLoop(st);
    } else {
      if (st.raf) { cancelAnimationFrame(st.raf); st.raf = 0; }
      if (st.blurTimer) { clearTimeout(st.blurTimer); st.blurTimer = 0; }
      if (st.beamCanvas && st.beamCanvas.parentNode) st.beamCanvas.parentNode.removeChild(st.beamCanvas);
      st.beamCanvas = null;
      if (st.beamFallbackSvg && st.beamFallbackSvg.parentNode) st.beamFallbackSvg.parentNode.removeChild(st.beamFallbackSvg);
      st.beamFallbackSvg = null;
      if (st.glState) {
        try { st.glState.gl.clearColor(0, 0, 0, 0); st.glState.gl.clear(st.glState.gl.COLOR_BUFFER_BIT); } catch (e) {}
      }
      st.fade = 0;
    }
  }

  function syncComposerEffects() {
    var cards = findComposerCards();
    var liveSet = new Set(cards);
    cardStates.forEach(function (st, card) {
      if (!liveSet.has(card) || !card.isConnected || (!opts.composerQuotaHalo && !opts.composerWorkingBeam)) {
        destroyCardState(card, st);
      }
    });
    if (!opts.composerQuotaHalo && !opts.composerWorkingBeam) return;
    for (var i = 0; i < cards.length; i++) {
      var st = ensureCardState(cards[i]);
      updateCardVisuals(st);
    }
  }

  // 4. Sidebar Running Conversation Glow
  function isInteractiveEl(el) {
    if (!el) return false;
    var tag = String(el.tagName || "").toUpperCase();
    if (tag === "BUTTON" || tag === "INPUT" || tag === "SELECT" || tag === "TEXTAREA") return true;
    if (el.getAttribute && el.getAttribute("role") === "button") return true;
    return Boolean(el.closest && el.closest('button,[role="button"]'));
  }

  function findNativeSpinner(row) {
    if (!row || typeof row.querySelectorAll !== "function") return null;
    var candidates = row.querySelectorAll("*");
    for (var i = candidates.length - 1; i >= 0; i--) {
      var el = candidates[i];
      if (!el || el === row) continue;
      if (el.closest && el.closest("[data-agy-powertools-root]")) continue;
      if (isInteractiveEl(el)) continue;
      var tag = String(el.tagName || "").toUpperCase();
      if (tag === "A" || tag === "PATH" || tag === "CIRCLE" || tag === "RECT" || tag === "G" || tag === "DEFS") continue;
      if (el.querySelector && el.querySelector('button,[role="button"],a[href]')) continue;
      var text = String(el.textContent || "").trim();
      if (text) continue;
      if (tag === "SVG") {
        var dots = el.querySelectorAll ? el.querySelectorAll("circle,rect,ellipse") : [];
        if (dots.length >= 4) {
          var rect = el.getBoundingClientRect ? el.getBoundingClientRect() : null;
          if (!rect || (rect.width <= 32 && rect.height <= 32)) return el;
        }
        continue;
      }
      var kids = el.children || [];
      if (kids.length === 4) {
        var allDots = true;
        for (var k = 0; k < 4; k++) {
          if (String(kids[k].textContent || "").trim() || isInteractiveEl(kids[k])) { allDots = false; break; }
        }
        if (allDots) {
          var r2 = el.getBoundingClientRect ? el.getBoundingClientRect() : null;
          if (!r2 || (r2.width <= 32 && r2.height <= 32)) return el;
        }
      }
      var marker = (el.getAttribute("data-testid") || "") + " " + (el.getAttribute("aria-label") || "") + " " + (typeof el.className === "string" ? el.className : "");
      if (/(?:dot[-_ ]?spinner|loading[-_ ]?dots|running[-_ ]?indicator|status[-_ ]?spinner|four[-_ ]?dots|animate-spin)/i.test(marker)) {
        return el;
      }
    }
    return null;
  }

  function detectWaitingState(row) {
    if (!row) return false;
    var els = row.querySelectorAll("[aria-label],[data-testid],[title]");
    for (var i = 0; i < els.length; i++) {
      var m = ((els[i].getAttribute("aria-label") || "") + " " + (els[i].getAttribute("data-testid") || "") + " " + (els[i].getAttribute("title") || "")).toLowerCase();
      if (/(?:waiting|approval|needs[-_ ]?input|待确认|待確認|確認待ち)/i.test(m)) return true;
    }
    return false;
  }

  function buildSidebarBeamMarkup() {
    return (
      '<span class="agy-sb-beam-layer" data-agy-powertools-root="sidebar-beam" aria-hidden="true">' +
      '<span class="agy-sb-beam-glow"><span class="agy-sb-fade"><span class="agy-sb-slide"><span class="agy-sb-plume"><span class="agy-sb-p1"></span><span class="agy-sb-p2"></span><span class="agy-sb-p3"></span></span></span></span></span>' +
      '<span class="agy-sb-beam-border"><span class="agy-sb-fade"><span class="agy-sb-slide"><span class="agy-sb-edge"><span class="agy-sb-p1"></span><span class="agy-sb-p2"></span><span class="agy-sb-p3"></span></span></span></span></span>' +
      "</span>"
    );
  }

  function applySidebarRow(row, status, hideSpinner) {
    row.setAttribute("data-agy-sb-running", "true");
    row.setAttribute("data-agy-sb-state", status || "running");
    if (!row.querySelector('[data-agy-powertools-root="sidebar-beam"]')) {
      var wrap = document.createElement("div");
      wrap.innerHTML = buildSidebarBeamMarkup();
      row.insertBefore(wrap.firstChild, row.firstChild);
    }
    if (hideSpinner) {
      if (!row.querySelector('[data-agy-sb-native-spinner="true"]')) {
        var sp = findNativeSpinner(row);
        if (sp) sp.setAttribute("data-agy-sb-native-spinner", "true");
      }
    } else {
      var hidden = row.querySelectorAll("[data-agy-sb-native-spinner]");
      for (var i = 0; i < hidden.length; i++) hidden[i].removeAttribute("data-agy-sb-native-spinner");
    }
  }

  function clearSidebarRow(row) {
    row.removeAttribute("data-agy-sb-running");
    row.removeAttribute("data-agy-sb-state");
    var layers = row.querySelectorAll('[data-agy-powertools-root="sidebar-beam"]');
    for (var i = 0; i < layers.length; i++) layers[i].remove();
    var hidden = row.querySelectorAll("[data-agy-sb-native-spinner]");
    for (var j = 0; j < hidden.length; j++) hidden[j].removeAttribute("data-agy-sb-native-spinner");
  }

  function effectiveSidebarPalette() {
    var choice = opts.sidebarRunningBeamPalette || "sync";
    if (choice === "sync") {
      var synced = opts.composerWorkingBeamPalette || "gemini";
      return SB_PALETTE_DEFS[synced] ? synced : "gemini";
    }
    return SB_PALETTE_DEFS[choice] ? choice : "gemini";
  }

  function syncSidebarDocAttributes() {
    var html = document.documentElement;
    if (!html) return;
    var on = Boolean(opts.sidebarRunningBeam);
    var pal = effectiveSidebarPalette();
    var st = opts.sidebarRunningBeamStyle || "sweep";
    var spd = Math.max(0.25, Math.min(2, (Number(opts.sidebarRunningBeamSpeed) || 100) / 100));
    html.setAttribute("data-agy-sb-palette", pal);
    html.setAttribute("data-agy-sb-style", st);
    html.style.setProperty("--agy-sb-beam-speed", String(spd));
    if (pal === "quota") {
      var q = quotaResolver ? quotaResolver(opts.composerQuotaHaloWindow || "auto", "") : null;
      var tone = !q ? "ok" : q.fraction < 0.2 ? "critical" : q.fraction < 0.5 ? "warning" : "ok";
      html.setAttribute("data-agy-sb-quota-tone", tone);
    } else {
      html.removeAttribute("data-agy-sb-quota-tone");
    }
    if (on && opts.sidebarHideNativeSpinner) html.setAttribute("data-agy-sb-hide-spinner", "true");
    else html.removeAttribute("data-agy-sb-hide-spinner");
  }

  function findSidebarRows() {
    var seen = new Set();
    var out = [];
    var rowSelectors = ['.agy-sidebar-row', '[data-testid^="conversation-row-"]'];
    for (var s = 0; s < rowSelectors.length; s++) {
      var nodes = document.querySelectorAll(rowSelectors[s]);
      for (var i = 0; i < nodes.length; i++) {
        var el = nodes[i];
        if (el.closest && el.closest("#agy-pt-backdrop")) continue;
        if (!seen.has(el)) { seen.add(el); out.push(el); }
      }
    }
    // Fallback for older/alternate DOMs where the row itself is an <a href="/c/..."> (not an absolute overlay inside a row)
    var linkSelectors = ['nav a[href^="/c/"]', 'aside a[href^="/c/"]', '[data-testid*="conversation-list"] a[href^="/c/"]'];
    for (var ls = 0; ls < linkSelectors.length; ls++) {
      var links = document.querySelectorAll(linkSelectors[ls]);
      for (var li = 0; li < links.length; li++) {
        var a = links[li];
        if (a.closest && a.closest("#agy-pt-backdrop")) continue;
        var hostRow = a.closest && a.closest('.agy-sidebar-row, [data-testid^="conversation-row-"]');
        if (hostRow) {
          // Never apply sidebar beam to the inner overlay <a class="absolute inset-0"> — clean it if stale.
          if (a.getAttribute && a.getAttribute("data-agy-sb-running")) clearSidebarRow(a);
          if (!seen.has(hostRow)) { seen.add(hostRow); out.push(hostRow); }
          continue;
        }
        try {
          if (getComputedStyle(a).position === "absolute") continue;
        } catch (e) {}
        if (!seen.has(a)) { seen.add(a); out.push(a); }
      }
    }
    return out;
  }

  function extractSidebarRowConvId(row) {
    if (!row) return "";
    var cid = (row.getAttribute && row.getAttribute("data-cascade-id")) || "";
    if (cid) return String(cid).trim();
    var href = (row.getAttribute && row.getAttribute("href")) || "";
    if (!href && row.querySelector) {
      var a = row.querySelector('a[href^="/c/"]');
      if (a) href = a.getAttribute("href") || "";
    }
    var m = String(href).match(/^\/c\/([A-Za-z0-9_-]+)/);
    return m ? m[1] : "";
  }

  function syncSidebarEffects() {
    syncSidebarDocAttributes();
    var rows = findSidebarRows();
    if (!opts.sidebarRunningBeam) {
      for (var i = 0; i < rows.length; i++) clearSidebarRow(rows[i]);
      return;
    }
    var hideSp = Boolean(opts.sidebarHideNativeSpinner);
    var litCount = 0;
    var execSidebarFn = (window.__agyPowertoolsExec && typeof window.__agyPowertoolsExec.runningSidebarStatus === "function")
      ? window.__agyPowertoolsExec.runningSidebarStatus
      : null;
    for (var j = 0; j < rows.length; j++) {
      var row = rows[j];
      var isWait = detectWaitingState(row);
      var hasSp = Boolean(findNativeSpinner(row));
      var reduxSt = "";
      if (execSidebarFn) {
        var cid = extractSidebarRowConvId(row);
        if (cid) {
          try { reduxSt = execSidebarFn(cid) || ""; } catch (e) {}
        }
      }
      if (isWait || reduxSt === "waiting" || hasSp || reduxSt === "running") {
        applySidebarRow(row, (isWait || reduxSt === "waiting") ? "waiting" : "running", hideSp);
        litCount++;
      } else if (!sidebarPreview) {
        clearSidebarRow(row);
      }
    }
    if (sidebarPreview && rows.length > 0 && litCount === 0) {
      // Illuminate active conversation row (or first row) during preview
      var target = rows.find(function (r) { return r.getAttribute("aria-current") === "page"; }) || rows[0];
      for (var k = 0; k < rows.length; k++) {
        if (rows[k] === target) applySidebarRow(rows[k], "running", false);
        else clearSidebarRow(rows[k]);
      }
    }
  }

  var syncScheduled = false;
  function scheduleSync() {
    if (syncScheduled) return;
    syncScheduled = true;
    requestAnimationFrame(function () {
      syncScheduled = false;
      syncAll();
    });
  }

  function syncAll() {
    injectStyles();
    syncComposerEffects();
    syncSidebarEffects();
  }

  function bootEffects() {
    injectStyles();
    syncAll();
    if (typeof MutationObserver === "function" && document.body) {
      var mo = new MutationObserver(scheduleSync);
      mo.observe(document.body, { childList: true, subtree: true, attributes: true, attributeFilter: ["aria-label", "class", "data-testid"] });
    }
    document.addEventListener("visibilitychange", function () {
      if (!document.hidden) syncAll();
    });
    window.addEventListener("focus", function () {
      if (!document.hidden) syncAll();
    });
    window.addEventListener("resize", scheduleSync);
    setInterval(function () {
      if (!document.hidden) syncAll();
    }, 1500);
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", bootEffects, { once: true });
  } else {
    bootEffects();
  }

  window.__agyPowertoolsEffects = {
    getState: getState,
    setOptions: setOptions,
    setBeamPreview: setBeamPreview,
    setSidebarPreview: setSidebarPreview,
    subscribe: subscribe,
    setQuotaResolver: setQuotaResolver,
    setComposerState: setComposerState,
    buildSidebarBeamMarkup: buildSidebarBeamMarkup,
    sync: syncAll
  };
})();
