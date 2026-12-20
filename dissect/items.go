package dissect

import (
	"bufio"
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/redraskal/r6-dissect/dissect/data"
)

// Item is a named asset in the replay item catalog.
type Item struct {
	ID             uint64
	Name, Category string
}

var itemTable = sync.OnceValue(func() map[uint64]Item {
	items, err := parseItems(data.Items)
	if err != nil {
		return nil
	}
	return items
})

// LookupItem returns the catalog entry for an asset ID if one is available.
func LookupItem(id uint64) (Item, bool) {
	item, ok := itemTable()[id]
	return item, ok
}

func parseItems(b []byte) (map[uint64]Item, error) {
	items := make(map[uint64]Item)
	scanner := bufio.NewScanner(bytes.NewReader(bytes.TrimPrefix(b, []byte("\ufeff"))))
	for lineNumber := 1; scanner.Scan(); lineNumber++ {
		line := scanner.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		columns := strings.Split(line, "\t")
		if len(columns) != 3 {
			return nil, fmt.Errorf("item table line %d: expected three columns", lineNumber)
		}
		id, err := strconv.ParseUint(columns[0], 10, 64)
		if err != nil || id == 0 {
			return nil, fmt.Errorf("item table line %d: invalid id %q", lineNumber, columns[0])
		}
		if strings.TrimSpace(columns[1]) == "" || strings.TrimSpace(columns[2]) == "" {
			return nil, fmt.Errorf("item table line %d: missing name or category", lineNumber)
		}
		if _, exists := items[id]; exists {
			return nil, fmt.Errorf("item table line %d: duplicate id %d", lineNumber, id)
		}
		items[id] = Item{ID: id, Name: columns[1], Category: columns[2]}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

// LoadoutNames contains the catalog names for the known items in a player's loadout.
type LoadoutNames struct {
	Primary   string `json:"primary,omitempty"`
	Secondary string `json:"secondary,omitempty"`
	Gadget    string `json:"gadget,omitempty"`
	Ability   string `json:"ability,omitempty"`
}

// Names returns the known slot names, or nil if the loadout has no named items.
func (l *Loadout) Names() *LoadoutNames {
	if l == nil {
		return nil
	}
	primary, _ := LookupItem(l.Primary)
	secondary, _ := LookupItem(l.Secondary)
	gadget, _ := LookupItem(l.Gadget)
	ability, _ := LookupItem(l.Ability)
	names := LoadoutNames{Primary: primary.Name, Secondary: secondary.Name, Gadget: gadget.Name, Ability: ability.Name}
	if names == (LoadoutNames{}) {
		return nil
	}
	return &names
}
