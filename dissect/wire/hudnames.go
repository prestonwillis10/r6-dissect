package wire

// HUDName is a HUD field or class id with the name it stands for.
type HUDName struct {
	ID          [4]byte // wire order
	Name        string
	Class       bool   // a class id; false for a field id
	Origin      string // where the name came from
	ConfirmedBy string // the test that shows the behaviour the name implies
}

// Origins of the names below.
const (
	originHashes     = "r6-rec-reverse data/hashes.csv at 4a3e4cb; replay statistics"
	originExecutable = "the executable, per the r6-rec-reverse notes at 4a3e4cb; replay statistics"
)

// The tests that confirm a name's behaviour on our fixtures.
const (
	byHUDPlayers = "TestHUDPlayers_Fixtures"
	byBehaviour  = "TestHUDNames_Behaviour"
)

// Named HUD ids, in wire order.
var (
	ClassPlayerViewModel     = ClassID{0x27, 0x59, 0xe8, 0x97}
	FieldOnlinePlayerID      = FieldID{0xee, 0xd4, 0x45, 0xc8}
	FieldReplayUserName      = FieldID{0x07, 0x94, 0x9b, 0xdc}
	FieldPlayerLifeVM        = FieldID{0x41, 0x54, 0xdc, 0xc4}
	ClassPlayerLifeViewModel = ClassID{0x0c, 0x98, 0xc6, 0x3f}
	FieldHealth              = FieldID{0x25, 0x26, 0x76, 0xc9}
	FieldMaxHealth           = FieldID{0x11, 0x49, 0xa6, 0x72}
	FieldPlayerLifeState     = FieldID{0xe7, 0x88, 0xf6, 0xa5} // the CRC also matches TopBannedWeights
	FieldDamageTakenEvent    = FieldID{0x99, 0xfc, 0x61, 0xd9}
	FieldPlayerLoadoutVM     = FieldID{0xe8, 0xd1, 0xe5, 0x39}
	FieldPrimaryWeaponVM     = FieldID{0x93, 0x27, 0xa1, 0x2b}
	FieldSecondaryWeaponVM   = FieldID{0x03, 0x99, 0x40, 0x83}
	FieldOperatorAbilityVM   = FieldID{0x4c, 0xd6, 0xa0, 0xc7}
	FieldSecondaryGadgetVM   = FieldID{0xd8, 0x90, 0xb5, 0xf7}
	FieldPrimaryAmmoVM       = FieldID{0x1e, 0xd1, 0x7f, 0xd6}
	ClassWeaponAmmoViewModel = ClassID{0xaf, 0x99, 0xe1, 0x0b}
	FieldAmmoInWeapon        = FieldID{0x77, 0xca, 0x96, 0xde}
	FieldAmmoLeft            = FieldID{0x6d, 0x5b, 0x6d, 0x3e} // the CRC also matches ShowTegulated
	FieldTotalAmmo           = FieldID{0x40, 0x0a, 0xc8, 0x29}
	FieldMagazineSize        = FieldID{0x56, 0xf5, 0x44, 0x0a}
	FieldIsReloading         = FieldID{0xf8, 0x88, 0x5f, 0xd5}
	FieldAmmo                = FieldID{0x14, 0xd1, 0xbd, 0x4f}
	FieldMaxAmmo             = FieldID{0x3e, 0xb2, 0x43, 0xdc}
	FieldTeam0RoundState     = FieldID{0x31, 0xb1, 0xad, 0xa0}
	FieldTeam1RoundState     = FieldID{0xf1, 0x6e, 0x23, 0x61}
)

// HUDNames is every HUD id this package names.
//
// Decision 1 of the rec-extract design: a name is used only when the CRC-32 (IEEE) of the name
// equals the id AND a test on our fixtures shows the behaviour the name implies. A CRC match alone
// is no name: 40 ids of the reference's table match two different names. An id that passes only the
// CRC check stays a number with a comment where it is used (977DEC49, ED2C6469, AF9899CA).
var HUDNames = []HUDName{
	{ID: ClassPlayerViewModel, Name: "PlayerViewModel", Class: true, Origin: originHashes, ConfirmedBy: byHUDPlayers},
	{ID: FieldOnlinePlayerID, Name: "OnlinePlayerID", Origin: originHashes, ConfirmedBy: byHUDPlayers},
	{ID: FieldReplayUserName, Name: "ReplayUserName", Origin: originHashes, ConfirmedBy: byHUDPlayers},
	{ID: FieldPlayerLifeVM, Name: "PlayerLifeVM", Origin: originHashes, ConfirmedBy: byBehaviour},
	{ID: ClassPlayerLifeViewModel, Name: "PlayerLifeViewModel", Class: true, Origin: originHashes, ConfirmedBy: byBehaviour},
	{ID: FieldHealth, Name: "Health", Origin: originHashes, ConfirmedBy: byBehaviour},
	{ID: FieldMaxHealth, Name: "MaxHealth", Origin: originHashes, ConfirmedBy: byBehaviour},
	{ID: FieldPlayerLifeState, Name: "PlayerLifeState", Origin: originHashes, ConfirmedBy: byBehaviour},
	{ID: FieldDamageTakenEvent, Name: "DamageTakenEvent", Origin: originHashes, ConfirmedBy: byBehaviour},
	{ID: FieldPlayerLoadoutVM, Name: "PlayerLoadoutVM", Origin: originHashes, ConfirmedBy: byBehaviour},
	{ID: FieldPrimaryWeaponVM, Name: "PrimaryWeaponVM", Origin: originHashes, ConfirmedBy: byBehaviour},
	{ID: FieldSecondaryWeaponVM, Name: "SecondaryWeaponVM", Origin: originHashes, ConfirmedBy: byBehaviour},
	{ID: FieldOperatorAbilityVM, Name: "OperatorAbilityVM", Origin: originHashes, ConfirmedBy: byBehaviour},
	{ID: FieldSecondaryGadgetVM, Name: "SecondaryGadgetVM", Origin: originHashes, ConfirmedBy: byBehaviour},
	{ID: FieldPrimaryAmmoVM, Name: "PrimaryAmmoVM", Origin: originHashes, ConfirmedBy: byBehaviour},
	{ID: ClassWeaponAmmoViewModel, Name: "WeaponAmmoViewModel", Class: true, Origin: originHashes, ConfirmedBy: byBehaviour},
	{ID: FieldAmmoInWeapon, Name: "AmmoInWeapon", Origin: originHashes, ConfirmedBy: byBehaviour},
	{ID: FieldAmmoLeft, Name: "AmmoLeft", Origin: originHashes, ConfirmedBy: byBehaviour},
	{ID: FieldTotalAmmo, Name: "TotalAmmo", Origin: originHashes, ConfirmedBy: byBehaviour},
	{ID: FieldMagazineSize, Name: "MagazineSize", Origin: originHashes, ConfirmedBy: byBehaviour},
	{ID: FieldIsReloading, Name: "IsReloading", Origin: originHashes, ConfirmedBy: byBehaviour},
	{ID: FieldAmmo, Name: "Ammo", Origin: originHashes, ConfirmedBy: byBehaviour},
	{ID: FieldMaxAmmo, Name: "MaxAmmo", Origin: originHashes, ConfirmedBy: byBehaviour},
	{ID: FieldTeam0RoundState, Name: "Team0RoundState", Origin: originExecutable, ConfirmedBy: byBehaviour},
	{ID: FieldTeam1RoundState, Name: "Team1RoundState", Origin: originExecutable, ConfirmedBy: byBehaviour},
}

// HUDNameByName returns the entry of HUDNames called name.
func HUDNameByName(name string) (HUDName, bool) {
	for _, n := range HUDNames {
		if n.Name == name {
			return n, true
		}
	}
	return HUDName{}, false
}
