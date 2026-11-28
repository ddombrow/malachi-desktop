package main

import (
	"slices"
	"testing"

	"github.com/ddombrow/malachi-memory/memory"
)

// The panel's views: the open session's scope with global, or everything;
// adding and moving follow the session.
func TestMemoryPanelScopes(t *testing.T) {
	isolateAppData(t)
	chat, err := chatDir()
	if err != nil {
		t.Fatal(err)
	}
	if got := projectScope(chat); got != memory.GlobalScope {
		t.Fatalf("chat scope = %q", got)
	}
	a := &MalachiService{proc: &rpcProc{scope: "project:a"}}
	b := &MalachiService{proc: &rpcProc{scope: "project:b"}}
	none := &MalachiService{}

	inA, err := a.MemoryRemember("a fact", []string{"x"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.MemoryRemember("everywhere fact", []string{"x"}, true); err != nil {
		t.Fatal(err)
	}
	if _, err = b.MemoryRemember("b fact", nil, false); err != nil {
		t.Fatal(err)
	}
	texts := func(svc *MalachiService, view string) (out []string) {
		t.Helper()
		items, err := svc.MemoryList("", "", 50, view)
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range items {
			out = append(out, it.Text+"@"+it.Scope)
		}
		return out
	}
	for _, c := range []struct {
		svc  *MalachiService
		view string
		want []string
	}{
		{a, memoryViewSession, []string{"everywhere fact@global", "a fact@project:a"}},
		{b, memoryViewSession, []string{"b fact@project:b", "everywhere fact@global"}},
		{none, memoryViewSession, []string{"everywhere fact@global"}},
		{none, memoryViewAll, []string{"b fact@project:b", "everywhere fact@global", "a fact@project:a"}},
	} {
		if got := texts(c.svc, c.view); !slices.Equal(got, c.want) {
			t.Errorf("%s view in %s = %v, want %v", c.view, c.svc.sessionScope(), got, c.want)
		}
	}
	if topics, err := b.MemoryTopics(memoryViewSession); err != nil || len(topics) != 1 || topics[0] != (TopicCount{"x", "1"}) {
		t.Fatalf("b topics = %v, %v", topics, err)
	}
	if _, err := a.MemoryList("", "", 10, "bogus"); err == nil {
		t.Fatal("unknown view accepted")
	}

	// Moving goes to global or to the open project; with none open, only global.
	if err = a.MemoryMove(inA, true); err != nil {
		t.Fatal(err)
	}
	if got := texts(b, memoryViewSession); !slices.Contains(got, "a fact@global") {
		t.Fatalf("after making it global, b sees %v", got)
	}
	if err = none.MemoryMove(inA, false); err == nil {
		t.Fatal("moved to a project with none open")
	}
	if err = b.MemoryMove(inA, false); err != nil {
		t.Fatal(err)
	}
	if got := texts(a, memoryViewSession); slices.Contains(got, "a fact@project:b") || slices.Contains(got, "a fact@global") {
		t.Fatalf("a still sees the moved memory: %v", got)
	}
	// The panel can forget a memory in any scope.
	if err = none.MemoryForget(inA); err != nil {
		t.Fatal(err)
	}
	if got := texts(none, memoryViewAll); len(got) != 2 {
		t.Fatalf("after forget = %v", got)
	}
	if st, err := a.MemoryState(); err != nil || st.Scope != "project:a" {
		t.Fatalf("state = %+v, %v", st, err)
	}
}
