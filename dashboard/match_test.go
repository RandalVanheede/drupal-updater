package dashboard

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func site(name string) Hints { return Hints{Names: []Hint{{"Drupal site name", name}}} }

func TestResolve(t *testing.T) {
	projects := []Project{
		{ID: "1", Name: "Orbis Group", Customer: "Orbis Group"},
		{ID: "2", Name: "ARCV"},
		{ID: "3", Name: "ARCV Collection"},
		{ID: "4", Name: "QVL"},
		{ID: "5", Name: "Finvesta Academy", Customer: "Finvesta Academy"},
		{ID: "6", Name: "Lambert & Stone Compensation", Customer: "Lambert & Stone"},
		{ID: "7", Name: "Dynamate"},
		{ID: "8", Name: "Acme"},
		{ID: "9", Name: "Radiology Society", Customer: "BRSA"},
	}
	generic := site("Dynamate") // the company's own site name on several unrelated projects
	locals := []Local{
		{Name: "orbis", Hints: Hints{Names: []Hint{{"repository name", "orbis-website"}}, Groups: []string{"orbis"}}},
		{Name: "arcv"},
		{Name: "collection-qvl"},
		{Name: "finvesta-academy"},
		{Name: "lambertstone-multisite", Hints: Hints{Groups: []string{"lambert-stone"}}},
		{Name: "fairhall-a", Hints: generic},
		{Name: "fairhall-b", Hints: generic},
		{Name: "fairhall-c", Hints: generic},
		{Name: "acme-nl"},
		{Name: "acme-be"},
		{Name: "brsa", Hints: Hints{Groups: []string{"codecrew"}}},
		{Name: "pinned"},
	}
	m := NewMatcher(locals, projects)
	got := m.Resolve(map[string]string{"pinned": "Radiology Society"})

	want := map[string]struct {
		id   string
		auto bool
	}{
		"orbis":                  {"1", true},  // folder name inside the name, and the git group is the customer
		"arcv":                   {"2", false}, // identical name
		"finvesta-academy":       {"5", false},
		"lambertstone-multisite": {"6", true},  // git group equals the customer, who has just this project
		"pinned":                 {"9", false}, // set in the configuration
	}
	for name, w := range want {
		g, ok := got[name]
		if !ok || g.Project.ID != w.id || g.Auto != w.auto || g.Reason == "" {
			t.Errorf("%s: got %+v (found %v), want project %s auto=%v", name, g, ok, w.id, w.auto)
		}
	}
	for _, name := range []string{"collection-qvl", "acme-nl", "acme-be", "fairhall-a", "fairhall-b", "fairhall-c", "brsa"} {
		if g, ok := got[name]; ok {
			t.Errorf("%s must not be guessed (ambiguous or generic), got %s because %s", name, g.Project.Name, g.Reason)
		}
	}
	// the unmatched ones still get sensible suggestions
	var names []string
	for _, p := range m.Suggest("collection-qvl", map[string]bool{"2": true}, 3) {
		names = append(names, p.Name)
	}
	if len(names) == 0 || names[0] != "QVL" { // the dashboard name inside the folder name: worth suggesting, not worth guessing
		t.Errorf("suggestions for collection-qvl: %v", names)
	}
	if s := m.Suggest("zzz-qqq", nil, 3); len(s) != 0 {
		t.Errorf("nothing similar must suggest nothing: %v", s)
	}
}

func TestMatchByIDAndTypos(t *testing.T) {
	ps := []Project{{ID: "abc", Name: "My Trucks"}, {ID: "x1", Name: "Twin"}, {ID: "x2", Name: "twin"}}
	m := NewMatcher([]Local{{Name: "my-truks"}, {Name: "twin"}}, ps)
	got := m.Resolve(nil)
	if _, ok := got["twin"]; ok {
		t.Error("two dashboard projects with the same name must not be guessed")
	}
	if _, ok := got["my-truks"]; ok {
		t.Error("a typo is only suggested, never matched on its own")
	}
	if s := m.Suggest("my-truks", nil, 3); len(s) == 0 || s[0].ID != "abc" {
		t.Errorf("typo suggestion: %v", s)
	}
	if g := NewMatcher([]Local{{Name: "t"}}, ps).Resolve(map[string]string{"t": "x2"})["t"]; g.Project.ID != "x2" {
		t.Errorf("override by id: %+v", g)
	}
}

func TestReadHints(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(dir, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(body), 0o644)
	}
	write(".ddev/config.yaml", "name: orbis-orbis-website\ntype: drupal11\n")
	write(".git/config", "[core]\n\tbare = false\n[remote \"upstream\"]\n\turl = git@other:no/thanks.git\n[remote \"origin\"]\n\turl = git@gitlab.example.net:orbis/sub/orbis-website.git\n")
	write("config/sync/system.site.yml", "uuid: x\nname: 'Orbis Group'\nmail: a@b.c\n")
	h := ReadHints(dir)
	got := map[string]string{}
	for _, n := range h.Names {
		got[n.Kind] = n.Value
	}
	if got["DDEV project"] != "orbis-orbis-website" || got["repository name"] != "orbis-website" || got["Drupal site name"] != "Orbis Group" {
		t.Errorf("names: %v", got)
	}
	if !reflect.DeepEqual(h.Groups, []string{"orbis", "sub"}) {
		t.Errorf("groups: %v", h.Groups)
	}
	if h := ReadHints(t.TempDir()); len(h.Names) != 0 || len(h.Groups) != 0 {
		t.Errorf("an empty folder has no hints: %+v", h)
	}
}

func TestSplitRemote(t *testing.T) {
	for in, want := range map[string]string{
		"git@gitlab.com:codecrew/client-projects/drupal/8/brsa.git": "brsa|codecrew,client-projects,drupal,8",
		"https://gitlab.example.net/farm/barn.git":                  "barn|farm",
		"ssh://git@host.example:2222/team/app":                      "app|team",
		"":                                                          "|",
	} {
		repo, groups := splitRemote(in)
		if got := repo + "|" + strings.Join(groups, ","); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}
