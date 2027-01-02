package catalog

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/bloodpox/simpoxx/engine/profile"
	"github.com/bloodpox/simpoxx/engine/spx1"
	"github.com/wowsims/forever/assets/database"
	"github.com/wowsims/forever/sim/core"
	"github.com/wowsims/forever/sim/core/proto"
)

// DefaultSourceKeys lists all supported WoW Forever Phase 1 gear source categories.
var DefaultSourceKeys = []string{"raids", "dungeons", "quests", "rep", "pvp", "crafted", "vendor"}

// DefaultRaidKeys lists the current WoW Forever Phase 1 raid content keys.
var DefaultRaidKeys = []string{"onyxia", "barrow", "hyjal"}

// RaidKeyToZoneID maps canonical raid keys to WoW Forever zone IDs in assets/database.
var RaidKeyToZoneID = map[string]int32{
	"onyxia": 2159,  // Onyxia's Lair
	"barrow": 16871, // The Barrow Deeps
	"hyjal":  16597, // Hyjal Summit
}

var zoneIDToRaidKey = map[int32]string{
	2159:  "onyxia",
	16871: "barrow",
	16597: "hyjal",
}

var categoryPriority = map[string]int{
	"raids":    1,
	"pvp":      2,
	"rep":      3,
	"vendor":   4,
	"crafted":  5,
	"dungeons": 6,
	"quests":   7,
}

var validSourceSet = map[string]bool{
	"raids":    true,
	"dungeons": true,
	"quests":   true,
	"rep":      true,
	"pvp":      true,
	"crafted":  true,
	"vendor":   true,
}

// ItemInfo holds rich WoWSims UIDatabase metadata for display and upgrade filtering.
type ItemInfo struct {
	ID               int32    `json:"id"`
	Name             string   `json:"name"`
	Quality          int32    `json:"quality"`
	Ilvl             int32    `json:"ilvl,omitempty"`
	Slot             int32    `json:"slot"`
	Unique           bool     `json:"unique,omitempty"`
	LimitCategory    int32    `json:"limitCategory,omitempty"`
	LimitQuantity    int32    `json:"limitQuantity,omitempty"`
	SetName          string   `json:"setName,omitempty"`
	SourceCategory   string   `json:"sourceCategory,omitempty"`
	SourceCategories []string `json:"sourceCategories,omitempty"`
	SourceZone       string   `json:"sourceZone,omitempty"`
	SourceBoss       string   `json:"sourceBoss,omitempty"`
	SourceKey        string   `json:"sourceKey,omitempty"`
	DPS              float64  `json:"dps,omitempty"`
	SwingSpeed       float64  `json:"swingSpeed,omitempty"`
}

// FormattedSource returns a compact human-readable source label for UI and SF1 strings.
func (info ItemInfo) FormattedSource() string {
	if info.SourceZone == "" {
		return info.SourceBoss
	}
	if info.SourceBoss == "" {
		return info.SourceZone
	}
	if info.SourceCategory == "rep" {
		return fmt.Sprintf("%s (%s)", info.SourceZone, info.SourceBoss)
	}
	return fmt.Sprintf("%s · %s", info.SourceZone, info.SourceBoss)
}

type sourceTag struct {
	category string // "raids" | "dungeons" | "quests" | "rep" | "pvp"
	subKey   string // e.g. "onyxia" | "barrow" | "hyjal" for raids
	zone     string
	detail   string
	faction  proto.Faction
}

type catalogEntry struct {
	item *proto.UIItem
	info ItemInfo
	tags []sourceTag
}

type zoneMeta struct {
	name         string
	instanceType proto.InstanceType
}

type loadedCatalog struct {
	zonesByID    map[int32]zoneMeta
	npcsByID     map[int32]string
	factionsByID map[int32]string
	itemsByID    map[int32]*proto.UIItem
	infoByID     map[int32]ItemInfo
	entries      []catalogEntry
	raidCount    int
	catCounts    map[string]int
}

var (
	catOnce sync.Once
	catData *loadedCatalog
)

func repLevelName(lvl proto.RepLevel) string {
	switch lvl {
	case proto.RepLevel_RepLevelHated:
		return "Hated"
	case proto.RepLevel_RepLevelHostile:
		return "Hostile"
	case proto.RepLevel_RepLevelUnfriendly:
		return "Unfriendly"
	case proto.RepLevel_RepLevelNeutral:
		return "Neutral"
	case proto.RepLevel_RepLevelFriendly:
		return "Friendly"
	case proto.RepLevel_RepLevelHonored:
		return "Honored"
	case proto.RepLevel_RepLevelRevered:
		return "Revered"
	case proto.RepLevel_RepLevelExalted:
		return "Exalted"
	default:
		return ""
	}
}

func itemIlvl(it *proto.UIItem) int32 {
	if sc := it.GetScalingOptions()[0]; sc != nil {
		return sc.Ilvl
	}
	return 0
}

func getCatalog() *loadedCatalog {
	catOnce.Do(func() {
		db := database.Load()
		c := &loadedCatalog{
			zonesByID:    make(map[int32]zoneMeta, len(db.Zones)),
			npcsByID:     make(map[int32]string, len(db.Npcs)),
			factionsByID: make(map[int32]string, len(db.Factions)),
			itemsByID:    make(map[int32]*proto.UIItem, len(db.Items)),
			infoByID:     make(map[int32]ItemInfo, len(db.Items)),
			catCounts:    map[string]int{},
		}
		for _, z := range db.Zones {
			c.zonesByID[z.Id] = zoneMeta{name: z.Name, instanceType: z.InstanceType}
		}
		for _, n := range db.Npcs {
			c.npcsByID[n.Id] = n.Name
		}
		for _, f := range db.Factions {
			c.factionsByID[f.Id] = f.Name
		}
		for _, it := range db.Items {
			c.itemsByID[it.Id] = it
			tags := extractSources(it, c.zonesByID, c.npcsByID, c.factionsByID)
			primary := pickPrimaryTag(tags)
			cats := uniqueCategories(tags)
			info := buildItemInfo(it, primary, cats)
			c.infoByID[it.Id] = info
			if len(tags) > 0 && it.Type != proto.ItemType_ItemTypeUnknown {
				c.entries = append(c.entries, catalogEntry{
					item: it,
					info: info,
					tags: tags,
				})
				seenCat := map[string]bool{}
				for _, t := range tags {
					if !seenCat[t.category] {
						seenCat[t.category] = true
						c.catCounts[t.category]++
					}
				}
				if seenCat["raids"] {
					c.raidCount++
				}
			}
		}
		catData = c
	})
	return catData
}

func extractSources(it *proto.UIItem, zones map[int32]zoneMeta, npcs, factions map[int32]string) []sourceTag {
	// Strictly keep Phase 1 Forever items so unreleased Vanilla Phase 2-6 items never leak in.
	if it.Phase != int32(proto.ContentPhase_ContentPhase1) {
		return nil
	}
	ilvl := itemIlvl(it)
	var tags []sourceTag

	for _, s := range it.GetSources() {
		switch src := s.GetSource().(type) {
		case *proto.UIItemSource_Drop:
			d := src.Drop
			if rk, ok := zoneIDToRaidKey[d.ZoneId]; ok {
				b := npcs[d.NpcId]
				if b == "" {
					b = d.OtherName
				}
				tags = append(tags, sourceTag{
					category: "raids",
					subKey:   rk,
					zone:     zones[d.ZoneId].name,
					detail:   b,
					faction:  proto.Faction_Unknown,
				})
			} else if z, ok := zones[d.ZoneId]; ok && z.instanceType == proto.InstanceType_InstanceTypeDungeon && ilvl >= 50 {
				b := npcs[d.NpcId]
				if b == "" {
					b = d.OtherName
				}
				tags = append(tags, sourceTag{
					category: "dungeons",
					zone:     z.name,
					detail:   b,
					faction:  proto.Faction_Unknown,
				})
			}

		case *proto.UIItemSource_Quest:
			q := src.Quest
			if rk, ok := zoneIDToRaidKey[q.ZoneId]; ok {
				tags = append(tags, sourceTag{
					category: "raids",
					subKey:   rk,
					zone:     zones[q.ZoneId].name,
					detail:   q.Name,
					faction:  q.Faction,
				})
			} else if ilvl >= 50 {
				zName := "Quest"
				if z, ok := zones[q.ZoneId]; ok && z.name != "" {
					zName = z.name
				}
				tags = append(tags, sourceTag{
					category: "quests",
					zone:     zName,
					detail:   q.Name,
					faction:  q.Faction,
				})
			}

		case *proto.UIItemSource_Rep:
			if ilvl >= 50 {
				r := src.Rep
				fName := factions[r.RepFactionId]
				if fName == "" {
					fName = "Reputation"
				}
				tags = append(tags, sourceTag{
					category: "rep",
					zone:     fName,
					detail:   repLevelName(r.RepLevel),
					faction:  r.FactionId,
				})
			}

		case *proto.UIItemSource_Pvp:
			if ilvl >= 50 {
				p := src.Pvp
				detail := "Quartermaster"
				if p.RankGear {
					detail = "Rank Gear"
				}
				tags = append(tags, sourceTag{
					category: "pvp",
					zone:     "PvP",
					detail:   detail,
					faction:  p.Faction,
				})
			}

		case *proto.UIItemSource_Crafted:
			if ilvl >= 50 {
				cr := src.Crafted
				tags = append(tags, sourceTag{
					category: "crafted",
					zone:     "Crafted",
					detail:   professionName(cr.Profession),
					faction:  proto.Faction_Unknown,
				})
			}

		case *proto.UIItemSource_SoldBy:
			if ilvl >= 50 {
				sb := src.SoldBy
				zName := "Vendor"
				if z, ok := zones[sb.ZoneId]; ok && z.name != "" {
					zName = z.name
				}
				tags = append(tags, sourceTag{
					category: "vendor",
					zone:     zName,
					detail:   sb.NpcName,
					faction:  sb.Faction,
				})
			}
		}
	}
	return tags
}

func professionName(p proto.Profession) string {
	switch p {
	case proto.Profession_Alchemy:
		return "Alchemy"
	case proto.Profession_Blacksmithing:
		return "Blacksmithing"
	case proto.Profession_Enchanting:
		return "Enchanting"
	case proto.Profession_Engineering:
		return "Engineering"
	case proto.Profession_Herbalism:
		return "Herbalism"
	case proto.Profession_Inscription:
		return "Inscription"
	case proto.Profession_Leatherworking:
		return "Leatherworking"
	case proto.Profession_Mining:
		return "Mining"
	case proto.Profession_Skinning:
		return "Skinning"
	case proto.Profession_Tailoring:
		return "Tailoring"
	default:
		return ""
	}
}

func pickPrimaryTag(tags []sourceTag) sourceTag {
	if len(tags) == 0 {
		return sourceTag{}
	}
	best := tags[0]
	bestPrio := categoryPriority[best.category]
	for _, t := range tags[1:] {
		p := categoryPriority[t.category]
		if p < bestPrio {
			best = t
			bestPrio = p
		}
	}
	return best
}

func uniqueCategories(tags []sourceTag) []string {
	if len(tags) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, t := range tags {
		if !seen[t.category] {
			seen[t.category] = true
			out = append(out, t.category)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return categoryPriority[out[i]] < categoryPriority[out[j]]
	})
	return out
}

func buildItemInfo(it *proto.UIItem, primary sourceTag, cats []string) ItemInfo {
	var ilvl int32
	var dps float64
	if sc := it.GetScalingOptions()[0]; sc != nil {
		ilvl = sc.Ilvl
		if it.WeaponSpeed > 0 && sc.WeaponDamageMax > 0 {
			dps = spx1.RoundTo(((sc.WeaponDamageMin+sc.WeaponDamageMax)/2.0)/it.WeaponSpeed, 1)
		} else if sc.UnroundedDps > 0 {
			dps = spx1.RoundTo(float64(sc.UnroundedDps), 1)
		}
	}
	return ItemInfo{
		ID:               it.Id,
		Name:             it.Name,
		Quality:          int32(it.Quality),
		Ilvl:             ilvl,
		Slot:             int32(core.ItemTypeToSlot(it.Type)),
		Unique:           it.Unique,
		LimitCategory:    it.LimitCategory,
		LimitQuantity:    it.LimitQuantity,
		SetName:          it.SetName,
		SourceCategory:   primary.category,
		SourceCategories: cats,
		SourceZone:       primary.zone,
		SourceBoss:       primary.detail,
		SourceKey:        primary.subKey,
		DPS:              dps,
		SwingSpeed:       it.WeaponSpeed,
	}
}

// NormalizeSourceKeys validates/normalizes requested source categories and optional legacy raid sub-keys.
func NormalizeSourceKeys(keys []string) (sourceKeys []string, raidSubKeys []string) {
	if len(keys) == 0 {
		return append([]string(nil), DefaultSourceKeys...), append([]string(nil), DefaultRaidKeys...)
	}
	seenSrc := map[string]bool{}
	seenRaid := map[string]bool{}
	for _, raw := range keys {
		k := strings.ToLower(strings.TrimSpace(raw))
		switch k {
		case "raid", "raids":
			if !seenSrc["raids"] {
				seenSrc["raids"] = true
				sourceKeys = append(sourceKeys, "raids")
			}
		case "dungeon", "dungeons":
			if !seenSrc["dungeons"] {
				seenSrc["dungeons"] = true
				sourceKeys = append(sourceKeys, "dungeons")
			}
		case "quest", "quests":
			if !seenSrc["quests"] {
				seenSrc["quests"] = true
				sourceKeys = append(sourceKeys, "quests")
			}
		case "rep", "reputation":
			if !seenSrc["rep"] {
				seenSrc["rep"] = true
				sourceKeys = append(sourceKeys, "rep")
			}
		case "pvp":
			if !seenSrc["pvp"] {
				seenSrc["pvp"] = true
				sourceKeys = append(sourceKeys, "pvp")
			}
		case "crafted", "crafting", "professions":
			if !seenSrc["crafted"] {
				seenSrc["crafted"] = true
				sourceKeys = append(sourceKeys, "crafted")
			}
		case "vendor", "soldby", "badge":
			if !seenSrc["vendor"] {
				seenSrc["vendor"] = true
				sourceKeys = append(sourceKeys, "vendor")
			}
		default:
			if _, ok := RaidKeyToZoneID[k]; ok {
				if !seenSrc["raids"] {
					seenSrc["raids"] = true
					sourceKeys = append(sourceKeys, "raids")
				}
				if !seenRaid[k] {
					seenRaid[k] = true
					raidSubKeys = append(raidSubKeys, k)
				}
			}
		}
	}
	if len(sourceKeys) == 0 {
		return append([]string(nil), DefaultSourceKeys...), append([]string(nil), DefaultRaidKeys...)
	}
	if seenSrc["raids"] && len(raidSubKeys) == 0 {
		raidSubKeys = append([]string(nil), DefaultRaidKeys...)
	}
	return sourceKeys, raidSubKeys
}

// NormalizeRaidKeys validates/normalizes legacy raid keys, defaulting to all 3 Forever raids.
func NormalizeRaidKeys(keys []string) []string {
	if len(keys) == 0 {
		return append([]string(nil), DefaultRaidKeys...)
	}
	var out []string
	seen := map[string]bool{}
	for _, raw := range keys {
		k := strings.ToLower(strings.TrimSpace(raw))
		if _, ok := RaidKeyToZoneID[k]; ok && !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	if len(out) == 0 {
		return append([]string(nil), DefaultRaidKeys...)
	}
	return out
}

// Lookup returns ItemInfo from the embedded WoWSims UIDatabase (never panics).
func Lookup(id int32) ItemInfo {
	if id <= 0 {
		return ItemInfo{ID: id}
	}
	c := getCatalog()
	if info, ok := c.infoByID[id]; ok {
		return info
	}
	return ItemInfo{
		ID:      id,
		Name:    fmt.Sprintf("Item #%d", id),
		Quality: 1,
		Slot:    -1,
	}
}

// RaidItemCount returns the total number of raid items indexed across the 3 Forever Phase 1 raids.
func RaidItemCount() int {
	return getCatalog().raidCount
}

// SourceCategoryCounts returns the number of Phase 1 items indexed per source category.
func SourceCategoryCounts() map[string]int {
	c := getCatalog()
	out := make(map[string]int, len(c.catCounts))
	for k, v := range c.catCounts {
		out[k] = v
	}
	return out
}

func raceFaction(r proto.Race) proto.Faction {
	switch r {
	case proto.Race_RaceHuman,
		proto.Race_RaceDwarf,
		proto.Race_RaceNightElf,
		proto.Race_RaceGnome,
		proto.Race_RaceHighOrderSkyborne:
		return proto.Faction_Alliance
	case proto.Race_RaceOrc,
		proto.Race_RaceUndead,
		proto.Race_RaceTauren,
		proto.Race_RaceTroll,
		proto.Race_RaceBloodElf,
		proto.Race_RaceWindshaperSkyborne:
		return proto.Faction_Horde
	default:
		return proto.Faction_Unknown
	}
}

func isBackItem(it *proto.UIItem) bool {
	return it.Type == proto.ItemType_ItemTypeBack
}

func armorAllowed(it *proto.UIItem, meta profile.SpecPresetMeta) bool {
	if it.ArmorType == proto.ArmorType_ArmorTypeUnknown || isBackItem(it) {
		return true
	}
	if it.Type == proto.ItemType_ItemTypeWeapon && it.HandType == proto.HandType_HandTypeOffHand {
		return meta.IsCaster
	}
	switch meta.Class {
	case proto.Class_ClassMage, proto.Class_ClassPriest, proto.Class_ClassWarlock:
		return it.ArmorType == proto.ArmorType_ArmorTypeCloth
	case proto.Class_ClassRogue:
		return it.ArmorType == proto.ArmorType_ArmorTypeLeather
	case proto.Class_ClassDruid:
		if meta.IsCaster {
			return it.ArmorType == proto.ArmorType_ArmorTypeCloth || it.ArmorType == proto.ArmorType_ArmorTypeLeather
		}
		return it.ArmorType == proto.ArmorType_ArmorTypeLeather
	case proto.Class_ClassHunter:
		return it.ArmorType == proto.ArmorType_ArmorTypeLeather || it.ArmorType == proto.ArmorType_ArmorTypeMail
	case proto.Class_ClassShaman:
		if meta.IsCaster {
			return it.ArmorType == proto.ArmorType_ArmorTypeCloth || it.ArmorType == proto.ArmorType_ArmorTypeLeather || it.ArmorType == proto.ArmorType_ArmorTypeMail
		}
		return it.ArmorType == proto.ArmorType_ArmorTypeLeather || it.ArmorType == proto.ArmorType_ArmorTypeMail
	case proto.Class_ClassWarrior, proto.Class_ClassPaladin:
		if meta.Key == "retribution" || meta.Key == "fury" || meta.Key == "arms" {
			return it.ArmorType == proto.ArmorType_ArmorTypeLeather || it.ArmorType == proto.ArmorType_ArmorTypeMail || it.ArmorType == proto.ArmorType_ArmorTypePlate
		}
		return it.ArmorType == proto.ArmorType_ArmorTypeMail || it.ArmorType == proto.ArmorType_ArmorTypePlate
	}
	return true
}

func weaponAllowed(it *proto.UIItem, meta profile.SpecPresetMeta) bool {
	if it.Type == proto.ItemType_ItemTypeRanged {
		r := it.RangedWeaponType
		switch meta.Class {
		case proto.Class_ClassMage, proto.Class_ClassPriest, proto.Class_ClassWarlock:
			return r == proto.RangedWeaponType_RangedWeaponTypeWand
		case proto.Class_ClassWarrior, proto.Class_ClassRogue, proto.Class_ClassHunter:
			return r == proto.RangedWeaponType_RangedWeaponTypeBow ||
				r == proto.RangedWeaponType_RangedWeaponTypeGun ||
				r == proto.RangedWeaponType_RangedWeaponTypeCrossbow ||
				r == proto.RangedWeaponType_RangedWeaponTypeThrown
		case proto.Class_ClassDruid:
			return r == proto.RangedWeaponType_RangedWeaponTypeIdol
		case proto.Class_ClassPaladin:
			return r == proto.RangedWeaponType_RangedWeaponTypeLibram
		case proto.Class_ClassShaman:
			return r == proto.RangedWeaponType_RangedWeaponTypeTotem
		}
		return false
	}
	if it.Type != proto.ItemType_ItemTypeWeapon {
		return true
	}
	if it.HandType == proto.HandType_HandTypeOffHand && it.WeaponType == proto.WeaponType_WeaponTypeOffHand {
		return meta.IsCaster
	}
	if it.WeaponType == proto.WeaponType_WeaponTypeShield {
		return meta.Key == "protwarrior" || meta.Key == "protpaladin" || meta.Key == "elemental"
	}
	wt := it.WeaponType
	switch meta.Class {
	case proto.Class_ClassRogue:
		if it.HandType == proto.HandType_HandTypeTwoHand {
			return false
		}
		return wt == proto.WeaponType_WeaponTypeDagger || wt == proto.WeaponType_WeaponTypeSword ||
			wt == proto.WeaponType_WeaponTypeMace || wt == proto.WeaponType_WeaponTypeFist
	case proto.Class_ClassMage, proto.Class_ClassWarlock:
		return wt == proto.WeaponType_WeaponTypeDagger || wt == proto.WeaponType_WeaponTypeSword ||
			wt == proto.WeaponType_WeaponTypeStaff || wt == proto.WeaponType_WeaponTypeOffHand
	case proto.Class_ClassPriest, proto.Class_ClassDruid:
		if meta.Key == "feralcat" || meta.Key == "feralbear" {
			return wt == proto.WeaponType_WeaponTypeMace || wt == proto.WeaponType_WeaponTypeStaff ||
				wt == proto.WeaponType_WeaponTypePolearm || wt == proto.WeaponType_WeaponTypeDagger ||
				wt == proto.WeaponType_WeaponTypeFist
		}
		return wt == proto.WeaponType_WeaponTypeDagger || wt == proto.WeaponType_WeaponTypeMace ||
			wt == proto.WeaponType_WeaponTypeStaff || wt == proto.WeaponType_WeaponTypeOffHand
	case proto.Class_ClassPaladin:
		return wt == proto.WeaponType_WeaponTypeSword || wt == proto.WeaponType_WeaponTypeMace ||
			wt == proto.WeaponType_WeaponTypeAxe || wt == proto.WeaponType_WeaponTypePolearm ||
			wt == proto.WeaponType_WeaponTypeOffHand
	case proto.Class_ClassShaman:
		return wt == proto.WeaponType_WeaponTypeAxe || wt == proto.WeaponType_WeaponTypeMace ||
			wt == proto.WeaponType_WeaponTypeDagger || wt == proto.WeaponType_WeaponTypeFist ||
			wt == proto.WeaponType_WeaponTypeStaff || wt == proto.WeaponType_WeaponTypeOffHand
	case proto.Class_ClassHunter:
		return wt == proto.WeaponType_WeaponTypeAxe || wt == proto.WeaponType_WeaponTypeSword ||
			wt == proto.WeaponType_WeaponTypeDagger || wt == proto.WeaponType_WeaponTypeFist ||
			wt == proto.WeaponType_WeaponTypePolearm || wt == proto.WeaponType_WeaponTypeStaff
	case proto.Class_ClassWarrior:
		if meta.Key == "fury" && it.HandType == proto.HandType_HandTypeTwoHand {
			return false
		}
		if meta.Key == "arms" && it.HandType != proto.HandType_HandTypeTwoHand {
			return false
		}
		if meta.Key == "protwarrior" && it.HandType == proto.HandType_HandTypeTwoHand {
			return false
		}
		return wt != proto.WeaponType_WeaponTypeStaff && wt != proto.WeaponType_WeaponTypeOffHand
	}
	return true
}

func itemStatVal(it *proto.UIItem, s proto.Stat) float64 {
	if sc := it.GetScalingOptions()[0]; sc != nil {
		if v, ok := sc.Stats[int32(s)]; ok {
			return v
		}
	}
	idx := int(s)
	if idx < len(it.Stats) {
		return it.Stats[idx]
	}
	return 0
}

type schoolSpec struct {
	stat proto.Stat
	key  string
	mult float64 // fallback multiplier relative to SP weight when w[key] == 0
}

func schoolStatsForMeta(meta profile.SpecPresetMeta) []schoolSpec {
	switch meta.Class {
	case proto.Class_ClassWarlock:
		if meta.Key == "destruction" {
			return []schoolSpec{
				{proto.Stat_StatFireDamage, "fir", 1.0},
				{proto.Stat_StatShadowDamage, "sha", 0.7},
			}
		}
		if meta.Key == "demonology" {
			return []schoolSpec{
				{proto.Stat_StatShadowDamage, "sha", 1.0},
				{proto.Stat_StatFireDamage, "fir", 0.7},
			}
		}
		return []schoolSpec{
			{proto.Stat_StatShadowDamage, "sha", 1.0},
		}
	case proto.Class_ClassPriest:
		return []schoolSpec{
			{proto.Stat_StatShadowDamage, "sha", 1.0},
		}
	case proto.Class_ClassMage:
		switch meta.Key {
		case "arcane":
			return []schoolSpec{{proto.Stat_StatArcaneDamage, "arc", 1.0}}
		case "frost":
			return []schoolSpec{{proto.Stat_StatFrostDamage, "fro", 1.0}}
		default:
			return []schoolSpec{{proto.Stat_StatFireDamage, "fir", 1.0}}
		}
	case proto.Class_ClassShaman:
		if meta.Key == "elemental" {
			return []schoolSpec{
				{proto.Stat_StatNatureDamage, "nat", 1.0},
				{proto.Stat_StatFireDamage, "fir", 0.7},
			}
		}
	case proto.Class_ClassDruid:
		if meta.Key == "balance" {
			return []schoolSpec{
				{proto.Stat_StatNatureDamage, "nat", 1.0},
				{proto.Stat_StatArcaneDamage, "arc", 0.7},
			}
		}
	}
	return nil
}

func relevantSchoolDamage(it *proto.UIItem, meta profile.SpecPresetMeta) float64 {
	sum := 0.0
	for _, sc := range schoolStatsForMeta(meta) {
		sum += itemStatVal(it, sc.stat)
	}
	return sum
}

func isDefensiveOrNonOffensiveStat(s proto.Stat) bool {
	switch s {
	case proto.Stat_StatStamina,
		proto.Stat_StatSpirit,
		proto.Stat_StatArmor,
		proto.Stat_StatBonusArmor,
		proto.Stat_StatArmorNoMods,
		proto.Stat_StatDefenseRating,
		proto.Stat_StatDodgeRating,
		proto.Stat_StatParryRating,
		proto.Stat_StatBlockRating,
		proto.Stat_StatBlockValue,
		proto.Stat_StatHealingPower,
		proto.Stat_StatMP5,
		proto.Stat_StatHP5,
		proto.Stat_StatHealth,
		proto.Stat_StatMana,
		proto.Stat_StatArcaneResistance,
		proto.Stat_StatFireResistance,
		proto.Stat_StatFrostResistance,
		proto.Stat_StatNatureResistance,
		proto.Stat_StatShadowResistance:
		return true
	}
	return false
}

func hasNonDefensiveEffectStats(it *proto.UIItem) (hasAnyStats bool, hasOffensive bool) {
	for _, eff := range it.GetItemEffects() {
		if eff == nil {
			continue
		}
		sc := eff.GetScalingOptions()[0]
		if sc == nil || len(sc.Stats) == 0 {
			continue
		}
		hasAnyStats = true
		for statID, val := range sc.Stats {
			if val <= 0 {
				continue
			}
			if !isDefensiveOrNonOffensiveStat(proto.Stat(statID)) {
				hasOffensive = true
				return hasAnyStats, hasOffensive
			}
		}
	}
	return hasAnyStats, hasOffensive
}

func isRoleAppropriate(it *proto.UIItem, meta profile.SpecPresetMeta) bool {
	str := itemStatVal(it, proto.Stat_StatStrength)
	agi := itemStatVal(it, proto.Stat_StatAgility)
	ap := itemStatVal(it, proto.Stat_StatAttackPower)
	rap := itemStatVal(it, proto.Stat_StatRangedAttackPower)
	arp := itemStatVal(it, proto.Stat_StatArmorPenetration)
	exp := itemStatVal(it, proto.Stat_StatExpertiseRating)
	phys := str + agi + ap + rap + arp + exp

	tank := itemStatVal(it, proto.Stat_StatDefenseRating) +
		itemStatVal(it, proto.Stat_StatDodgeRating) +
		itemStatVal(it, proto.Stat_StatParryRating) +
		itemStatVal(it, proto.Stat_StatBlockRating) +
		itemStatVal(it, proto.Stat_StatBlockValue)

	sp := itemStatVal(it, proto.Stat_StatSpellDamage)
	schoolSp := relevantSchoolDamage(it, meta)
	totalSchoolSp := itemStatVal(it, proto.Stat_StatArcaneDamage) +
		itemStatVal(it, proto.Stat_StatFireDamage) +
		itemStatVal(it, proto.Stat_StatFrostDamage) +
		itemStatVal(it, proto.Stat_StatShadowDamage) +
		itemStatVal(it, proto.Stat_StatNatureDamage) +
		itemStatVal(it, proto.Stat_StatHolyDamage)
	unusedSchoolSp := totalSchoolSp - schoolSp
	heal := itemStatVal(it, proto.Stat_StatHealingPower)
	intel := itemStatVal(it, proto.Stat_StatIntellect)
	spi := itemStatVal(it, proto.Stat_StatSpirit)
	mp5 := itemStatVal(it, proto.Stat_StatMP5)
	shared := itemStatVal(it, proto.Stat_StatHitRating) + itemStatVal(it, proto.Stat_StatCritRating) + itemStatVal(it, proto.Stat_StatHasteRating)
	isTank := meta.Key == "protwarrior" || meta.Key == "protpaladin"

	if it.Type == proto.ItemType_ItemTypeTrinket {
		if meta.IsCaster {
			if (phys+tank) > 0 && (sp+schoolSp+intel+shared) == 0 {
				return false
			}
			if heal > 0 && (sp+schoolSp) == 0 {
				return false
			}
			if (sp + schoolSp + shared) == 0 {
				if len(it.ItemEffects) == 0 {
					return false
				}
				hasAnyStats, hasOffensive := hasNonDefensiveEffectStats(it)
				if hasAnyStats && !hasOffensive {
					return false
				}
			}
			return true
		}
		if !isTank {
			if (sp+schoolSp+heal+mp5+intel+tank) > 0 && (phys+shared) == 0 {
				return false
			}
			if (phys + shared) == 0 {
				if len(it.ItemEffects) == 0 {
					return false
				}
				hasAnyStats, hasOffensive := hasNonDefensiveEffectStats(it)
				if hasAnyStats && !hasOffensive {
					return false
				}
			}
		}
		return true
	}

	if meta.IsCaster {
		if (phys+tank) > 0 && (sp+schoolSp) == 0 && shared == 0 {
			return false
		}
		if heal > 0 && (sp+schoolSp) == 0 && it.Type != proto.ItemType_ItemTypeRanged {
			return false
		}
		if unusedSchoolSp > 0 && (sp+schoolSp) == 0 {
			return false
		}
		return (sp+schoolSp+shared) > 0 || (intel > 0 && len(it.ItemEffects) > 0 && (it.Type == proto.ItemType_ItemTypeWeapon || it.Type == proto.ItemType_ItemTypeRanged))
	}

	if (sp+totalSchoolSp+heal+intel+spi+mp5) > 0 && (phys+shared) == 0 {
		if it.Type != proto.ItemType_ItemTypeWeapon && it.Type != proto.ItemType_ItemTypeRanged {
			return false
		}
	}
	return (phys+shared) > 0 || it.Type == proto.ItemType_ItemTypeWeapon || it.Type == proto.ItemType_ItemTypeRanged
}

func preScoreItem(it *proto.UIItem, info ItemInfo, meta profile.SpecPresetMeta, weights map[string]float64, wornSetCounts map[int32]int) float64 {
	w := weights
	if len(w) == 0 {
		if meta.IsCaster {
			w = map[string]float64{"sp": 1.0, "int": 0.35, "hit": 1.8, "crit": 0.9, "haste": 1.0, "pierce": 0.25, "mp5": 0.2}
		} else if meta.Class == proto.Class_ClassHunter {
			w = map[string]float64{"agi": 2.1, "ap": 1.0, "rap": 1.0, "hit": 3.2, "crit": 2.5, "haste": 1.8, "rngDps": 11.5}
		} else {
			w = map[string]float64{"str": 2.1, "agi": 1.6, "ap": 1.0, "hit": 3.2, "crit": 2.6, "haste": 2.1, "exp": 2.0, "arp": 0.4, "mhDps": 11.0}
		}
	}

	spWeight := math.Max(w["sp"], 1.0)
	weightFor := func(s proto.Stat) float64 {
		switch s {
		case proto.Stat_StatStrength:
			return w["str"]
		case proto.Stat_StatAgility:
			return w["agi"]
		case proto.Stat_StatIntellect:
			return w["int"]
		case proto.Stat_StatSpirit:
			return w["spi"]
		case proto.Stat_StatAttackPower:
			return w["ap"]
		case proto.Stat_StatRangedAttackPower:
			return w["rap"]
		case proto.Stat_StatSpellDamage:
			return w["sp"]
		case proto.Stat_StatHitRating:
			return w["hit"]
		case proto.Stat_StatCritRating:
			return w["crit"]
		case proto.Stat_StatHasteRating:
			return w["haste"]
		case proto.Stat_StatArmorPenetration:
			return w["arp"]
		case proto.Stat_StatExpertiseRating:
			return w["exp"]
		case proto.Stat_StatSpellPiercing:
			return w["pierce"]
		case proto.Stat_StatMP5:
			return w["mp5"]
		}
		for _, sc := range schoolStatsForMeta(meta) {
			if sc.stat == s {
				if wt := w[sc.key]; wt > 0 {
					return wt
				}
				return spWeight * sc.mult
			}
		}
		return 0
	}

	score := 0.0
	add := func(s proto.Stat) {
		if wt := weightFor(s); wt > 0 {
			score += itemStatVal(it, s) * wt
		}
	}
	add(proto.Stat_StatStrength)
	add(proto.Stat_StatAgility)
	add(proto.Stat_StatIntellect)
	add(proto.Stat_StatSpirit)
	add(proto.Stat_StatAttackPower)
	add(proto.Stat_StatRangedAttackPower)
	add(proto.Stat_StatSpellDamage)
	add(proto.Stat_StatHitRating)
	add(proto.Stat_StatCritRating)
	add(proto.Stat_StatHasteRating)
	add(proto.Stat_StatArmorPenetration)
	add(proto.Stat_StatExpertiseRating)
	add(proto.Stat_StatSpellPiercing)
	add(proto.Stat_StatMP5)
	for _, sc := range schoolStatsForMeta(meta) {
		add(sc.stat)
	}

	if info.DPS > 0 {
		if it.Type == proto.ItemType_ItemTypeRanged {
			if meta.Class == proto.Class_ClassHunter {
				score += info.DPS * math.Max(w["rngDps"], 8)
			}
		} else if meta.IsCaster {
			score += info.DPS * 0.1
		} else {
			score += info.DPS * math.Max(w["mhDps"], 8)
		}
	}

	// Calibrated effect scoring so proc/on-use trinkets stay competitive without
	// drowning out pure-stat BiS items in Back/Hands/Legs/Feet/Finger slots.
	if it.Type == proto.ItemType_ItemTypeTrinket {
		opaqueBonusApplied := false
		for _, eff := range it.GetItemEffects() {
			if eff == nil {
				continue
			}
			sc := eff.GetScalingOptions()[0]
			if sc != nil && len(sc.Stats) > 0 {
				for statID, val := range sc.Stats {
					if wt := weightFor(proto.Stat(statID)); wt > 0 && val > 0 {
						score += val * wt * 0.25
					}
				}
			} else if !opaqueBonusApplied {
				score += 16
				opaqueBonusApplied = true
			}
		}
	} else if len(it.ItemEffects) > 0 {
		if it.Type == proto.ItemType_ItemTypeWeapon {
			score += 10
		} else {
			score += 6
		}
	}
	if it.SetId > 0 {
		if wornSetCounts[it.SetId] > 0 {
			// Boost items that can complete or advance a set bonus on currently worn gear.
			score += 22
		} else {
			score += 4
		}
	}
	if it.Quality >= proto.ItemQuality_ItemQualityEpic {
		score += 3
	}
	score += float64(info.Ilvl) * 0.25
	return score
}

func poolSlot(it *proto.UIItem) proto.ItemSlot {
	s := core.ItemTypeToSlot(it.Type)
	if s == proto.ItemSlot_ItemSlotFinger2 {
		return proto.ItemSlot_ItemSlotFinger1
	}
	if s == proto.ItemSlot_ItemSlotTrinket2 {
		return proto.ItemSlot_ItemSlotTrinket1
	}
	if s == proto.ItemSlot_ItemSlotOffHand && it.HandType == proto.HandType_HandTypeOneHand {
		return proto.ItemSlot_ItemSlotMainHand
	}
	return s
}

func matchEntry(tags []sourceTag, enabledCats map[string]bool, enabledRaids map[string]bool, playerFaction proto.Faction) (matchedCats []string, matchedRaids []string) {
	seenCat := map[string]bool{}
	seenRaid := map[string]bool{}
	for _, t := range tags {
		if !enabledCats[t.category] {
			continue
		}
		if t.category == "raids" && len(enabledRaids) > 0 && !enabledRaids[t.subKey] {
			continue
		}
		if t.faction != proto.Faction_Unknown && playerFaction != proto.Faction_Unknown && t.faction != playerFaction {
			continue
		}
		if !seenCat[t.category] {
			seenCat[t.category] = true
			matchedCats = append(matchedCats, t.category)
		}
		if t.category == "raids" && t.subKey != "" && !seenRaid[t.subKey] {
			seenRaid[t.subKey] = true
			matchedRaids = append(matchedRaids, t.subKey)
		}
	}
	return matchedCats, matchedRaids
}

// SelectCandidates picks the top eligible WoW Forever Phase 1 items across enabled source categories
// (raids, dungeons, quests, rep, pvp), respecting class, armor, weapon, role, and faction filters.
func SelectCandidates(player *proto.Player, meta profile.SpecPresetMeta, weights map[string]float64, sourceKeys []string, maxPerSlot int) ([]*proto.ItemSpec, []string) {
	c := getCatalog()
	activeCats, activeRaids := NormalizeSourceKeys(sourceKeys)
	enabledCats := map[string]bool{}
	for _, k := range activeCats {
		if validSourceSet[k] {
			enabledCats[k] = true
		}
	}
	enabledRaids := map[string]bool{}
	for _, r := range activeRaids {
		enabledRaids[r] = true
	}
	if maxPerSlot <= 0 {
		maxPerSlot = 5
	}

	pFaction := raceFaction(player.GetRace())
	wornIDs := map[int32]bool{}
	wornSetCounts := map[int32]int{}
	for _, it := range player.GetEquipment().GetItems() {
		if it != nil && it.Id > 0 {
			wornIDs[it.Id] = true
			if metaIt, ok := c.itemsByID[it.Id]; ok && metaIt.SetId > 0 {
				wornSetCounts[metaIt.SetId]++
			}
		}
	}

	type scored struct {
		id     int32
		slot   proto.ItemSlot
		score  float64
		ilvl   int32
		cats   []string
		raids  []string
	}
	bySlot := map[proto.ItemSlot][]scored{}
	byCat := map[string][]scored{}
	byRaid := map[string][]scored{}

	for _, entry := range c.entries {
		it := entry.item
		if wornIDs[it.Id] {
			continue
		}
		matchedCats, matchedRaids := matchEntry(entry.tags, enabledCats, enabledRaids, pFaction)
		if len(matchedCats) == 0 {
			continue
		}
		if len(it.ClassAllowlist) > 0 && !slices.Contains(it.ClassAllowlist, meta.Class) {
			continue
		}
		if !armorAllowed(it, meta) || !weaponAllowed(it, meta) {
			continue
		}
		if !isRoleAppropriate(it, meta) {
			continue
		}
		ps := poolSlot(it)
		if ps < 0 || ps > proto.ItemSlot_ItemSlotRanged {
			continue
		}
		sc := scored{
			id:    it.Id,
			slot:  ps,
			score: preScoreItem(it, entry.info, meta, weights, wornSetCounts),
			ilvl:  entry.info.Ilvl,
			cats:  matchedCats,
			raids: matchedRaids,
		}
		bySlot[ps] = append(bySlot[ps], sc)
		for _, cat := range matchedCats {
			byCat[cat] = append(byCat[cat], sc)
		}
		for _, rk := range matchedRaids {
			byRaid[rk] = append(byRaid[rk], sc)
		}
	}

	sortScored := func(list []scored) {
		sort.Slice(list, func(i, j int) bool {
			if list[i].score != list[j].score {
				return list[i].score > list[j].score
			}
			if list[i].ilvl != list[j].ilvl {
				return list[i].ilvl > list[j].ilvl
			}
			return list[i].id < list[j].id
		})
	}

	const maxTotal = 88
	const minPerCat = 2
	const minPerRaid = 2

	slotsPresent := make([]proto.ItemSlot, 0, len(bySlot))
	for ps, list := range bySlot {
		sortScored(list)
		limit := maxPerSlot
		if ps == proto.ItemSlot_ItemSlotFinger1 || ps == proto.ItemSlot_ItemSlotTrinket1 || ps == proto.ItemSlot_ItemSlotMainHand {
			limit = maxPerSlot + 2
		}
		if len(list) > limit {
			list = list[:limit]
		}
		bySlot[ps] = list
		slotsPresent = append(slotsPresent, ps)
	}
	sort.Slice(slotsPresent, func(i, j int) bool { return slotsPresent[i] < slotsPresent[j] })

	var all []scored
	seen := map[int32]bool{}
	push := func(sc scored) {
		if seen[sc.id] || len(all) >= maxTotal {
			return
		}
		seen[sc.id] = true
		all = append(all, sc)
	}

	// 1. Guarantee top 3 items in EVERY slot first so no slot is ever starved.
	for rank := 0; rank < 3 && len(all) < maxTotal; rank++ {
		for _, ps := range slotsPresent {
			list := bySlot[ps]
			if rank < len(list) {
				push(list[rank])
				if len(all) >= maxTotal {
					break
				}
			}
		}
	}

	// 2. Reserve top items from each enabled Forever Phase 1 raid and source category.
	if enabledCats["raids"] {
		for _, rk := range activeRaids {
			rlist := byRaid[rk]
			sortScored(rlist)
			for i := 0; i < len(rlist) && i < minPerRaid; i++ {
				push(rlist[i])
			}
		}
	}
	for _, cat := range activeCats {
		clist := byCat[cat]
		sortScored(clist)
		for i := 0; i < len(clist) && i < minPerCat; i++ {
			push(clist[i])
		}
	}

	// 3. Continue round-robin across slots up to maxTotal.
	for rank := 3; len(all) < maxTotal; rank++ {
		added := false
		for _, ps := range slotsPresent {
			list := bySlot[ps]
			if rank < len(list) {
				push(list[rank])
				added = true
				if len(all) >= maxTotal {
					break
				}
			}
		}
		if !added {
			break
		}
	}

	out := make([]*proto.ItemSpec, 0, len(all))
	for _, s := range all {
		out = append(out, &proto.ItemSpec{Id: s.id})
	}
	return out, activeCats
}

// SelectRaidCandidates is a backwards-compatible wrapper filtering to Forever Phase 1 raids.
func SelectRaidCandidates(player *proto.Player, meta profile.SpecPresetMeta, weights map[string]float64, raidKeys []string, maxPerSlot int) ([]*proto.ItemSpec, []string) {
	keys := NormalizeRaidKeys(raidKeys)
	_, activeRaids := NormalizeSourceKeys(keys)
	out, _ := SelectCandidates(player, meta, weights, keys, maxPerSlot)
	return out, activeRaids
}
