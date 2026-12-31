package catalog

import (
	"github.com/aconeshana/easy-session/internal/core"
	"github.com/aconeshana/easy-session/internal/store"
	"os"
	"testing"
)

func TestAgentLinks(t *testing.T) {
	home := t.TempDir()
	dir := home + "/.gemini/antigravity"
	core.Must(os.MkdirAll(dir, 0700))
	db := store.DB(dir+"/conversation_summaries.db", false)
	_, err := db.Exec(`create table conversation_summaries(conversation_id text,parent_conversation_id text,nesting_depth integer,agent_name text,status text,app_data_dir text);
 insert into conversation_summaries values ('child','parent',1,'Scout','ok','antigravity'),('parent',null,0,null,null,'antigravity'),('unknown',null,2,null,null,'antigravity'),('cli','parent',1,'Other','ok','antigravity-cli')`)
	core.Must(err)
	core.Must(db.Close())
	links := agentLinks(home)
	if len(links) != 1 || links["child"].S("parentID") != "parent" || links["child"].N("agentDepth") != 1 {
		t.Fatal(links)
	}
}

func TestAppMetadata(t *testing.T) {
	home := t.TempDir()
	dir := home + "/.gemini/antigravity"
	core.Must(os.MkdirAll(dir, 0700))
	db := store.DB(dir+"/conversation_summaries.db", false)
	_, err := db.Exec(`create table conversation_summaries(conversation_id text,project_id text,app_data_dir text);
 insert into conversation_summaries values ('one','outside-of-project','antigravity'),('two','outside-of-project-more','antigravity'),('three',null,'antigravity');
 create table conversations_fts(conversation_id text,archived int);
 insert into conversations_fts values ('one',0),('one',1),('two',0),('three',null)`)
	core.Must(err)
	core.Must(db.Close())
	m := appMetadata(home)
	if !m["one"].B("outside") || !m["one"].B("appArchived") || m["two"].B("outside") || m["two"]["appArchived"] != false || m["three"]["appArchived"] != nil {
		t.Fatal(m)
	}
}

func TestAgentGraph(t *testing.T) {
	makeRow := func(id, parent string, d int) core.M {
		return core.M{"src": "AG App", "id": id, "parentID": parent, "agentDepth": d, "cwd": "/a/demo", "bucket": "active"}
	}
	root := makeRow("a", "", 0).Merge(core.M{"appArchived": true})
	child := makeRow("b", "a", 1)
	leaf := makeRow("c", "b", 2)
	missing := makeRow("d", "absent", 1)
	different := makeRow("e", "a", 1).Merge(core.M{"cwd": "/b/demo"})
	active := makeRow("f", "a", 1).Merge(core.M{"appArchived": false})
	x, y := makeRow("x", "y", 2), makeRow("y", "x", 1)
	rows := []core.M{leaf, child, root, missing, different, active, x, y}
	arrangeAgents(rows)
	if !leaf.B("archiveGroup") || leaf["appArchived"] != nil || leaf.S("treeParent") != "AG App/b" || child.S("treeParent") != "AG App/a" {
		t.Fatal(rows)
	}
	for _, r := range []core.M{missing, different, active, y} {
		if r.S("treeParent") != "" || r.B("archiveGroup") {
			t.Fatal(r)
		}
	}
	root["bucket"] = "trash"
	arrangeAgents(rows)
	if child.S("treeParent") != "" || child.B("archiveGroup") || leaf.B("archiveGroup") || leaf.S("treeParent") == "" {
		t.Fatal(rows)
	}
}
