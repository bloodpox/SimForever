package catalog

import (
	"slices"
	"testing"

	"github.com/bloodpox/simpoxx/engine/profile"
	"github.com/wowsims/forever/sim/core/proto"
)

func TestCatalogIndexesAllFiveSources(t *testing.T) {
	n := RaidItemCount()
	if n < 400 {
		t.Fatalf("expected >400 raid items across Onyxia/Barrow/Hyjal, got %d", n)
	}
	counts := SourceCategoryCounts()
	for _, cat := range DefaultSourceKeys {
		if counts[cat] == 0 {
			t.Errorf("expected Phase 1 items indexed for category %q, got counts %v", cat, counts)
		}
	}

	db := Lookup(17068)
	if db.Name != "Deathbringer" || db.Quality != 4 || db.SourceKey != "onyxia" || db.SourceCategory != "raids" {
		t.Fatalf("unexpected Deathbringer metadata: %+v", db)
	}
	band := Lookup(280212)
	if band.Name != "Band of Fallen Ambition" || !band.Unique || band.SourceKey != "hyjal" || band.SourceCategory != "raids" {
		t.Fatalf("unexpected Band metadata: %+v", band)
	}
}

func TestSelectCandidatesAllSourcesAndFactionFilter(t *testing.T) {
	meta, err := profile.ResolveSpecPreset("warrior", "fury")
	if err != nil {
		t.Fatalf("ResolveSpecPreset: %v", err)
	}
	player := &proto.Player{
		Class:     proto.Class_ClassWarrior,
		Race:      proto.Race_RaceOrc,
		Equipment: &proto.EquipmentSpec{Items: make([]*proto.ItemSpec, 17)},
	}
	cands, active := SelectCandidates(player, meta, nil, DefaultSourceKeys, 5)
	if len(active) != 7 {
		t.Fatalf("expected 7 active categories, got %v", active)
	}
	if len(cands) == 0 || len(cands) > 88 {
		t.Fatalf("unexpected candidate count: %d", len(cands))
	}
	catHits := map[string]int{}
	for _, c := range cands {
		if c.Id == 20041 {
			t.Fatalf("Alliance-only item Highlander's Plate Girdle (20041) must not be selected for Orc")
		}
		info := Lookup(c.Id)
		for _, cat := range info.SourceCategories {
			catHits[cat]++
		}
	}
	for _, cat := range DefaultSourceKeys {
		if catHits[cat] == 0 {
			t.Errorf("expected at least one Orc Fury candidate in category %q, got %v", cat, catHits)
		}
	}
}

func TestSelectSingleCategoryFiltersStrictly(t *testing.T) {
	meta, err := profile.ResolveSpecPreset("warrior", "fury")
	if err != nil {
		t.Fatalf("ResolveSpecPreset: %v", err)
	}
	player := &proto.Player{
		Class:     proto.Class_ClassWarrior,
		Race:      proto.Race_RaceHuman,
		Equipment: &proto.EquipmentSpec{Items: make([]*proto.ItemSpec, 17)},
	}
	for _, cat := range DefaultSourceKeys {
		cands, active := SelectCandidates(player, meta, nil, []string{cat}, 4)
		if len(active) != 1 || active[0] != cat {
			t.Fatalf("expected active=[%s], got %v", cat, active)
		}
		if len(cands) == 0 {
			t.Fatalf("expected >0 candidates for category %q", cat)
		}
		for _, c := range cands {
			info := Lookup(c.Id)
			if !slices.Contains(info.SourceCategories, cat) {
				t.Errorf("category %q filter leaked item %d (%s) with categories %v", cat, c.Id, info.Name, info.SourceCategories)
			}
		}
	}
}

func TestSelectRaidCandidatesLegacyWrapper(t *testing.T) {
	meta, err := profile.ResolveSpecPreset("warrior", "fury")
	if err != nil {
		t.Fatalf("ResolveSpecPreset: %v", err)
	}
	player := &proto.Player{
		Class:     proto.Class_ClassWarrior,
		Equipment: &proto.EquipmentSpec{Items: make([]*proto.ItemSpec, 17)},
	}
	cands, active := SelectRaidCandidates(player, meta, nil, DefaultRaidKeys, 4)
	if len(active) != 3 {
		t.Fatalf("expected 3 active raid keys, got %v", active)
	}
	zones := map[string]int{}
	for _, c := range cands {
		info := Lookup(c.Id)
		zones[info.SourceKey]++
	}
	for _, k := range DefaultRaidKeys {
		if zones[k] == 0 {
			t.Errorf("expected at least one Fury candidate from raid %q, got zone counts %v", k, zones)
		}
	}
}

func TestSelectCandidatesAfflictionWarlockIncludesBiS(t *testing.T) {
	meta, err := profile.ResolveSpecPreset("warlock", "affliction")
	if err != nil {
		t.Fatalf("ResolveSpecPreset: %v", err)
	}
	eq := make([]*proto.ItemSpec, 17)
	wornIDs := []int32{
		18727, // Crimson Felt Hat / placeholder Head
		12103, // Star of Mystaria
		14106, // Felcloth Shoulders
		18496, // Arcanoweave Cloak
		14153, // Robe of the Void
		18497, // Netherpearl Cuffs
		22077, // Deathmist Wraps
		18405, // Belt of the Archmage / placeholder Waist
		16699, // Dreadmist Leggings
		16803, // Felheart/Demonheart Boots
		18345, // Tracker's Signet of Brilliance (placeholder if id differs)
		12543, // Songstone of Ironforge
		18467, // Royal Seal of Eldre'Thalas
		18469, // Abyss Shard
		13937, // Headmaster's Charge
		0,
		13938, // Bonecreeper Stylus
	}
	for i, id := range wornIDs {
		if id > 0 {
			eq[i] = &proto.ItemSpec{Id: id}
		}
	}
	player := &proto.Player{
		Class:     proto.Class_ClassWarlock,
		Race:      proto.Race_RaceOrc,
		Equipment: &proto.EquipmentSpec{Items: eq},
	}
	cands, _ := SelectCandidates(player, meta, nil, DefaultSourceKeys, 5)
	got := map[int32]bool{}
	for _, c := range cands {
		got[c.Id] = true
	}
	wantBiS := map[int32]string{
		278539: "Astral Veil (Back)",
		278971: "Gloves of Distant Self (Hands)",
		279495: "Leggings of Overwhelming Power (Legs)",
		278463: "Shriekstep Slippers (Feet)",
		275982: "Warden's Signet of Brilliance (Finger)",
		278981: "Signet of Darkhallow (Finger)",
	}
	for id, label := range wantBiS {
		if !got[id] {
			t.Errorf("missing expected BiS candidate %d (%s); total candidates=%d", id, label, len(cands))
		}
	}
	trinketFound := got[278975] || got[278304] || got[12930] || got[13968] || got[272438]
	if !trinketFound {
		t.Errorf("expected at least one genuine caster trinket in candidates")
	}
	for id, label := range map[int32]string{
		272438: "Weakness Analyzer (vendor)",
		19595:  "Dryad's Wrist Bindings (vendor)",
		18405:  "Belt of the Archmage (crafted)",
	} {
		info := Lookup(id)
		if info.Name == "" || len(info.SourceCategories) == 0 {
			t.Errorf("expected catalog metadata for %d (%s), got %+v", id, label, info)
		}
	}
}

func TestSetBonusPriorityBoostsMatchingSetPiece(t *testing.T) {
	c := getCatalog()
	meta, err := profile.ResolveSpecPreset("warlock", "affliction")
	if err != nil {
		t.Fatalf("ResolveSpecPreset: %v", err)
	}
	// Demonheart Boots (273943) belongs to a Warlock tier set; verify matching SetId boosts score.
	var sampleSetItem *proto.UIItem
	for _, it := range c.itemsByID {
		if it.SetId > 0 && it.Type == proto.ItemType_ItemTypeHands && it.ArmorType == proto.ArmorType_ArmorTypeCloth && it.Phase == int32(proto.ContentPhase_ContentPhase1) {
			sampleSetItem = it
			break
		}
	}
	if sampleSetItem == nil {
		t.Skip("no Phase 1 cloth set hands item found")
	}
	info := Lookup(sampleSetItem.Id)
	baseScore := preScoreItem(sampleSetItem, info, meta, nil, map[int32]int{})
	boostScore := preScoreItem(sampleSetItem, info, meta, nil, map[int32]int{sampleSetItem.SetId: 2})
	if boostScore-baseScore < 17.9 {
		t.Fatalf("expected set-bonus boost >=18 points, got base=%.1f boosted=%.1f", baseScore, boostScore)
	}
}
