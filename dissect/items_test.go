package dissect

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestItemsTable(t *testing.T) {
	const table = "# fixture\n1\tAlpha\tar\n2\tBravo\tgadget\n"
	want := map[uint64]Item{
		1: {ID: 1, Name: "Alpha", Category: "ar"},
		2: {ID: 2, Name: "Bravo", Category: "gadget"},
	}
	for _, input := range []string{table, "\ufeff" + strings.ReplaceAll(table, "\n", "\r\n")} {
		got, err := parseItems([]byte(input))
		if err != nil || !maps.Equal(got, want) {
			t.Fatalf("parseItems(%q) = %v, %v, want %v", input, got, err, want)
		}
	}
	for _, invalid := range []string{
		"1\t\tar\n",
		"1\tAlpha\tar\n1\tBravo\tgadget\n",
		"0\tAlpha\tar\n",
		"0x1\tAlpha\tar\n",
		"1\tAlpha\n",
		"1\tAlpha\tar\textra\n",
		"1\tAlpha\t\n",
	} {
		if _, err := parseItems([]byte(invalid)); err == nil {
			t.Errorf("parseItems accepted %q", invalid)
		}
	}

	b, err := os.ReadFile("data/items.tsv")
	if err != nil {
		t.Fatal(err)
	}
	items, err := parseItems(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 216 {
		t.Errorf("table has %d rows, want 216", len(items))
	}
	var previous uint64
	for _, row := range strings.Split(string(b), "\n") {
		if row == "" || strings.HasPrefix(row, "#") {
			continue
		}
		column, _, _ := strings.Cut(row, "\t")
		id, err := strconv.ParseUint(column, 10, 64)
		if err != nil || id <= previous {
			t.Fatalf("id %q after %d is out of order", column, previous)
		}
		previous = id
	}

	for _, id := range []uint64{0, 386098331518, 70077334926, 133651070300, 420075303436} {
		if _, ok := LookupItem(id); ok {
			t.Errorf("LookupItem(%d) returned a disputed or zero id", id)
		}
		if _, ok := items[id]; ok {
			t.Errorf("id %d is in the table", id)
		}
	}
	for _, want := range []Item{
		{ID: 1366019496, Name: "P12", Category: "pistol"},
		{ID: 133651070288, Name: "Stun Grenade", Category: "gadget"},
		{ID: 133651069198, Name: "G52-Tactical Shield", Category: "shield"},
	} {
		if got, ok := LookupItem(want.ID); !ok || got != want {
			t.Errorf("LookupItem(%d) = %v, %v, want %v", want.ID, got, ok, want)
		}
	}
}

func TestDataProvenance(t *testing.T) {
	testNames := make(map[string]bool)
	if err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" || d.Name() == "vendor") && path != ".." {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			if f, ok := decl.(*ast.FuncDecl); ok && f.Recv == nil && strings.HasPrefix(f.Name.Name, "Test") {
				testNames[f.Name.Name] = true
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	checked := map[string]bool{}
	if err := filepath.WalkDir("data", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path == filepath.Join("data", "embed.go") {
			return err
		}
		checked[d.Name()] = true
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		header := make(map[string]string)
		for _, line := range strings.Split(string(b), "\n") {
			if !strings.HasPrefix(line, "# ") {
				break
			}
			key, value, ok := strings.Cut(strings.TrimPrefix(line, "# "), ":")
			if ok {
				header[key] = strings.TrimSpace(value)
			}
		}
		for _, key := range []string{"Source", "Licence", "Checked by"} {
			if header[key] == "" {
				t.Errorf("%s is missing a %q header", path, key)
			}
		}
		if name := header["Checked by"]; name != "" && !testNames[name] {
			t.Errorf("%s names unknown test %q", path, name)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"items.tsv", "room_cells.txt", "floors.tsv", "sites.tsv"} {
		if !checked[name] {
			t.Errorf("data/%s is missing", name)
		}
	}
}

func FuzzParseItems(f *testing.F) {
	f.Add([]byte("1\tAlpha\tar\n2\tBravo\tgadget\n"))
	f.Add([]byte("\ufeff# comment\r\n2\tBravo\tgadget\r\n"))
	f.Add([]byte("0\tAlpha\tar\n"))
	f.Fuzz(func(t *testing.T, b []byte) {
		items, err := parseItems(b)
		if err != nil {
			return
		}
		for id, item := range items {
			if id == 0 || item.ID != id || strings.TrimSpace(item.Name) == "" || strings.TrimSpace(item.Category) == "" {
				t.Fatalf("invalid parsed item: %v", item)
			}
		}
	})
}
func TestLoadoutNames(t *testing.T) {
	loadout := &Loadout{Primary: 133651069198, Secondary: 1366019496, Gadget: 133651070288}
	want := LoadoutNames{Primary: "G52-Tactical Shield", Secondary: "P12", Gadget: "Stun Grenade"}
	if got := loadout.Names(); got == nil || *got != want {
		t.Fatalf("loadout names = %v, want %v", got, want)
	}
	for _, empty := range []*Loadout{nil, {}, {Primary: 1, Gadget: 386098331518}} {
		if got := empty.Names(); got != nil {
			t.Errorf("loadout %v has names %v, want nil", empty, got)
		}
	}

	r := &Reader{
		Header: Header{Players: []Player{{Username: "P1", Loadout: loadout}}},
		MatchFeedback: []MatchUpdate{
			{Type: Kill, Username: "P1", WeaponID: 133651070294},
			{Type: Kill, Username: "P2", WeaponID: 133651070294},
			{Type: Kill, Username: "P1", WeaponID: 1},
			{Type: Kill, Username: "P1", WeaponID: 1366019496},
			{Type: Kill, Username: "P1"},
			{Type: Death, Username: "P1", WeaponID: 1366019496},
		},
	}
	r.classifyKillWeapons()
	wantNames := []string{"Nitro Cell", "Nitro Cell", "", "P12", "", ""}
	wantSlots := []WeaponSlot{"", "", "", SecondarySlot, "", ""}
	for i, update := range r.MatchFeedback {
		if update.WeaponName != wantNames[i] || update.WeaponSlot != wantSlots[i] {
			t.Errorf("event %d has weapon name %q and slot %q, want %q and %q",
				i, update.WeaponName, update.WeaponSlot, wantNames[i], wantSlots[i])
		}
	}
}
