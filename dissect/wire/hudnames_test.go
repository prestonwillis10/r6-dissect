package wire

import (
	"encoding/binary"
	"hash/crc32"
	"testing"
)

func TestHUDNames_CRC(t *testing.T) {
	if len(HUDNames) != 25 {
		t.Fatalf("%d names, want 25", len(HUDNames))
	}
	vars := map[string][4]byte{
		"PlayerViewModel":     ClassPlayerViewModel,
		"OnlinePlayerID":      FieldOnlinePlayerID,
		"ReplayUserName":      FieldReplayUserName,
		"PlayerLifeVM":        FieldPlayerLifeVM,
		"PlayerLifeViewModel": ClassPlayerLifeViewModel,
		"Health":              FieldHealth,
		"MaxHealth":           FieldMaxHealth,
		"PlayerLifeState":     FieldPlayerLifeState,
		"DamageTakenEvent":    FieldDamageTakenEvent,
		"PlayerLoadoutVM":     FieldPlayerLoadoutVM,
		"PrimaryWeaponVM":     FieldPrimaryWeaponVM,
		"SecondaryWeaponVM":   FieldSecondaryWeaponVM,
		"OperatorAbilityVM":   FieldOperatorAbilityVM,
		"SecondaryGadgetVM":   FieldSecondaryGadgetVM,
		"PrimaryAmmoVM":       FieldPrimaryAmmoVM,
		"WeaponAmmoViewModel": ClassWeaponAmmoViewModel,
		"AmmoInWeapon":        FieldAmmoInWeapon,
		"AmmoLeft":            FieldAmmoLeft,
		"TotalAmmo":           FieldTotalAmmo,
		"MagazineSize":        FieldMagazineSize,
		"IsReloading":         FieldIsReloading,
		"Ammo":                FieldAmmo,
		"MaxAmmo":             FieldMaxAmmo,
		"Team0RoundState":     FieldTeam0RoundState,
		"Team1RoundState":     FieldTeam1RoundState,
	}
	classes := map[string]bool{"PlayerViewModel": true, "PlayerLifeViewModel": true, "WeaponAmmoViewModel": true}
	confirmers := map[string]bool{"TestHUDPlayers_Fixtures": true, "TestHUDNames_Behaviour": true}
	names, ids := map[string]bool{}, map[[4]byte]bool{}
	for _, n := range HUDNames {
		var want [4]byte
		binary.LittleEndian.PutUint32(want[:], crc32.ChecksumIEEE([]byte(n.Name)))
		if n.ID != want {
			t.Errorf("%s: id % x, CRC-32 of the name in wire order is % x", n.Name, n.ID, want)
		}
		if names[n.Name] || ids[n.ID] {
			t.Errorf("%s (% x) is listed twice", n.Name, n.ID)
		}
		names[n.Name], ids[n.ID] = true, true
		if v, ok := vars[n.Name]; !ok || v != n.ID {
			t.Errorf("%s: exported variable % x (present %v), want % x", n.Name, v, ok, n.ID)
		}
		if n.Class != classes[n.Name] {
			t.Errorf("%s: Class %v, want %v", n.Name, n.Class, classes[n.Name])
		}
		if n.Origin == "" || !confirmers[n.ConfirmedBy] {
			t.Errorf("%s: origin %q, confirmed by %q", n.Name, n.Origin, n.ConfirmedBy)
		}
		if got, ok := HUDNameByName(n.Name); !ok || got != n {
			t.Errorf("HUDNameByName(%q) = %+v, %v", n.Name, got, ok)
		}
	}
	if _, ok := HUDNameByName("ShowTegulated"); ok {
		t.Error("HUDNameByName found a name that is not in the table")
	}
}
