package patches

import (
	"strings"
	"testing"
)

const (
	v240ReactRuntimeBridge = `a=(C=k)=>{q.render(F.createElement(Tza.Provider,{value:g},F.createElement(hUe,{...A,featureManagerV2:C,routingConfig:p})))};L4("render");`
	v240CustomPlugins      = `return F.createElement(MT,{title:"Appearance"},F.createElement(lU,{screen:"Appearance"}),a?a():F.createElement(hxc,null),F.createElement(sU,{expanded:b}))`
	v240TitlebarDeleteHook = `{handleArchive:I,handleRestore:K,` + "\n" + `handleMarkAsRead:J,handleMarkAsUnread:M,handlePin:N,handleUnpin:O,isArchiveSupported:Q,handleShare:P,showShareModal:R,shareUrl:S,handleCloseShareModal:T,onShare:W,handleRename:Z}=q0(a??"")`
	v240TitlebarDeleteMod  = `b=bLd({cascadeId:a,paneId:b,includeRemoveFromSplit:!1});var ia=(0,F.useContext)(O1d);ia=a?[]:ia;var oa=c.length>0||b.length>0||ka||d;return ia.length>0||oa?F.createElement(F.Fragment,` + "\n" + `null,F.createElement(QK,null)):null`
	v240AutoscrollUnpin    = `var X=q.current;if(X){var Y=X.scrollTop,U=Math.max(0,X.scrollHeight-X.clientHeight),aa=U-Y<=a,ba=U<u.current&&Y>=U-1,ca=Y-v.current,da=nYb(X),ha=!1;if(ca<0&&t.current&&!ba&&!da){ha=X.clientWidth;var fa=ha!==x.current;x.current=ha;if(ha=fa||U<u.current)(fa=dN())&&fa.y?(ha=fa.target,ha=ha instanceof Node&&!lYb(X,ha)?fa.source==="key"&&ha.contains(X):!0):ha=!1,ha=!ha}fa=U-u.current;fa=da||ca>0&&fa>0&&ca<=fa+1||ca<0&&fa<0&&ca>=fa-1;var ea=t.current;y.current===null||ca===0||ba||fa||(y.current=null);ca<0&&!ba&&!ha&&!da?(t.current=!1,gN.delete(X)):ca>0&&aa&&!K.current&&!fa&&(t.current=!0);}`
	v240PagingTrimWaits    = `var $b=yb.startIndex,Ec=$b<Tc.startIndex;if(!Qb&&Bb(Kb,yb,Eb))kb(!Ec,!qb),(Ec||qb)&&Nb(g.timing.oppositeDirectionCooldownMs||g.timing.retryDelayMs);else{gb.current=!0}`
	v240SidecarComment     = `function fgd(a){var d=qm(),h=IO();(0,F.useEffect)(()=>{var r=t=>{var v=a.current;if(v?.contentWindow!=null&&t.source===v.contentWindow){var u=Efd(v);if(u&&t.origin===u){var x=Yfd(t.data);if(x){var y=h();if(x.kind!=="add")d(x)}}}};window.addEventListener("message",r);return()=>{window.removeEventListener("message",r)}},[a,d,h])}`
	v240ConversationNavTab = `var u=r??n,x=!f||v.sidePanel&&Es(v,u)?v.sidePanelV2.conversationPanes[u]?.activeTabId:void 0;`
)

func TestAntigravity240PatchShapes(t *testing.T) {
	opts := Options{MobileUX: true, WorkspaceRoot: "/srv/work"}
	for _, tc := range []struct {
		id, src string
		want    []string
		syntax  bool
	}{
		{
			id:     "react-runtime-bridge",
			src:    v240ReactRuntimeBridge,
			want:   []string{`q.render((window.__agyReact=F).createElement(Tza.Provider,`},
			syntax: true,
		},
		{
			id:     "custom-plugins-settings-section",
			src:    v240CustomPlugins,
			want:   []string{`a?a():F.createElement(hxc,null),window.__agyCustomPluginsSection?F.createElement(window.__agyCustomPluginsSection,{React:F}):null,`},
			syntax: false, // snippet starts with return
		},
		{
			id:     "mobile-titlebar-delete-hook",
			src:    v240TitlebarDeleteHook,
			want:   []string{`handleRestore:K,`, `handleMarkAsRead:J,handleMarkAsUnread:M`, `handleDelete:agyDel,showDeleteModal:agyShowDel`},
			syntax: false, // bare destructuring expression
		},
		{
			id:     "mobile-titlebar-delete-modal",
			src:    v240TitlebarDeleteMod,
			want:   []string{`window.__agyDeleteModal&&typeof agyShowDel!=="undefined"?F.createElement(window.__agyDeleteModal,`},
			syntax: false, // snippet starts with return
		},
		{
			id:     "autoscroll-unpin-needs-input",
			src:    v240AutoscrollUnpin,
			want:   []string{`window.__agyIsSpontaneousScroll?.(X)?X.scrollTo({top:X.scrollHeight,behavior:"instant"}):(t.current=!1,gN.delete(X))`},
			syntax: true,
		},
		{
			id:     "paging-trim-waits-for-still",
			src:    v240PagingTrimWaits,
			want:   []string{`else if(!(Ec||qb)&&yb.startIndex>Tc.startIndex&&window.__agyDeferTrim?.())Nb(250);else if(yb.startIndex<Tc.startIndex&&window.__agyDeferGrow?.())Nb(100);else{`},
			syntax: true,
		},
		{
			id:     "sidecar-artifact-comment-origin",
			src:    v240SidecarComment,
			want:   []string{`if(u&&t.origin===u||t.origin==="null"&&!!window.__agySidecarMessageOK&&window.__agySidecarMessageOK(v.src,t.data))`},
			syntax: true,
		},
		{
			id:     "conversation-nav-tab-open-pane",
			src:    v240ConversationNavTab,
			want:   []string{`x=v.sidePanel&&Es(v,u)?v.sidePanelV2.conversationPanes[u]?.activeTabId:void 0;`},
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
			if tc.syntax {
				checkSyntax(t, tc.id, got)
			}
		})
	}
}
