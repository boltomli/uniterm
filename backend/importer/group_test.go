package importer

import (
	"testing"
	"time"

	"github.com/ys-ll/uniterm/backend/session"
)

func TestEnsureGroupPathReusesSamePath(t *testing.T) {
	pathMap := map[string]string{}
	var groups []session.ConnectionGroup
	a := ensureGroupPath([]string{"prod", "web"}, pathMap, &groups, newGroupID)
	b := ensureGroupPath([]string{"prod", "web"}, pathMap, &groups, newGroupID)
	if a == nil || b == nil || *a != *b {
		t.Fatalf("same path should reuse group: %v vs %v", a, b)
	}
	if len(groups) != 2 { // prod + web
		t.Fatalf("expected 2 groups, got %d", len(groups))
	}
}

func TestMergeImportedReusesExistingByPath(t *testing.T) {
	existing := session.ConnectionStoreData{
		Groups: []session.ConnectionGroup{{ID: "g1", Name: "prod"}},
	}
	imported := session.ConnectionStoreData{
		Groups: []session.ConnectionGroup{
			{ID: "ig1", Name: "prod"},
			{ID: "ig2", Name: "web", ParentId: strptr("ig1")},
		},
		Connections: []session.ConnectionConfig{
			{ID: "c1", Name: "srv", Type: "ssh", Host: "10.0.0.1", Port: 22, GroupId: strptr("ig2")},
		},
	}
	merged := MergeImported(existing, imported)
	if len(merged.Groups) != 2 { // prod reused, web added
		t.Fatalf("expected 2 groups, got %d: %+v", len(merged.Groups), merged.Groups)
	}
	c := merged.Connections[0]
	if c.GroupId == nil || *c.GroupId != "ig2" {
		t.Fatalf("connection groupId should stay on imported web group, got %v", c.GroupId)
	}
	var web session.ConnectionGroup
	for _, g := range merged.Groups {
		if g.Name == "web" {
			web = g
		}
	}
	if web.ParentId == nil || *web.ParentId != "g1" {
		t.Fatalf("web parent should be g1, got %v", web.ParentId)
	}
}

func strptr(s string) *string { return &s }

// TestGroupPathForCycle 回归 F-de3987ea13：ParentId 成环的导入文件不能让
// 路径回溯死循环（旧实现在这里无限 append）。
func TestGroupPathForCycle(t *testing.T) {
	groups := []session.ConnectionGroup{
		{ID: "a", Name: "a", ParentId: strptr("b")},
		{ID: "b", Name: "b", ParentId: strptr("a")},
	}
	done := make(chan string, 1)
	go func() { done <- groupPathFor(groups, "a") }()
	select {
	case got := <-done:
		if got == "" {
			t.Fatalf("groupPathFor(cycle) returned empty path")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("groupPathFor(cycle) did not terminate")
	}
}

// TestMergeImportedCycle 同一份成环导入经 MergeImported 也必须终止。
func TestMergeImportedCycle(t *testing.T) {
	imported := session.ConnectionStoreData{Groups: []session.ConnectionGroup{
		{ID: "x", Name: "x", ParentId: strptr("x")},
	}}
	done := make(chan struct{})
	go func() {
		MergeImported(session.ConnectionStoreData{}, imported)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("MergeImported(cycle) did not terminate")
	}
}
