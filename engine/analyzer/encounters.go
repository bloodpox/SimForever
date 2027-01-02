package analyzer

import (
	"fmt"
	"strings"

	"github.com/wowsims/forever/sim/core"
	"github.com/wowsims/forever/sim/core/proto"
	"github.com/wowsims/forever/sim/core/stats"
	googleproto "google.golang.org/protobuf/proto"
)

// EncounterMeta describes a selectable raid encounter simulation profile.
type EncounterMeta struct {
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	ShortName       string  `json:"shortName"`
	Style           string  `json:"style"`
	Zone            string  `json:"zone"`
	DefaultDuration float64 `json:"defaultDuration"`
	Description     string  `json:"description"`
	TargetCount     int     `json:"targetCount"`
}

var encounterRegistry = []EncounterMeta{
	{
		ID:              "baseline",
		Name:            "Baseline — Raid Target",
		ShortName:       "Baseline (1T)",
		Style:           "Single-Target",
		Zone:            "Hyjal Summit",
		DefaultDuration: 180,
		Description:     "Standard Patchwerk-style Level 63 single-target raid boss (3731 armor, 180s).",
		TargetCount:     1,
	},
	{
		ID:              "wild_king",
		Name:            "The Wild King",
		ShortName:       "Wild King (1T + Add)",
		Style:           "ST + Periodic Add",
		Zone:            "Hyjal Summit",
		DefaultDuration: 180,
		Description:     "Hyjal Summit — Valdrus Blackthorne (~92% single-target with a periodic Wild Spirit add every 42s for 12s).",
		TargetCount:     2,
	},
	{
		ID:              "council",
		Name:            "Council of Thorns",
		ShortName:       "Council (4T Cleave)",
		Style:           "4-Target Cleave",
		Zone:            "Hyjal Summit",
		DefaultDuration: 150,
		Description:     "Hyjal Summit — 4 simultaneous Level 63 bosses active for the full fight (sustained cleave & multi-DoT).",
		TargetCount:     4,
	},
	{
		ID:              "elder_minderel",
		Name:            "Elder Minderel",
		ShortName:       "Minderel (1+3 Adds)",
		Style:           "Add-Heavy Waves",
		Zone:            "Hyjal Summit",
		DefaultDuration: 180,
		Description:     "Hyjal Summit — Elder Minderel (~55% boss / ~45% recurring 3-add waves lasting 25s every 40s for AoE & cleave).",
		TargetCount:     4,
	},
}

// ListEncounters returns the ordered list of supported encounter profiles.
func ListEncounters() []EncounterMeta {
	out := make([]EncounterMeta, len(encounterRegistry))
	copy(out, encounterRegistry)
	return out
}

// ResolveEncounterMeta resolves an encounter ID (or friendly alias) to its metadata.
func ResolveEncounterMeta(id string) (EncounterMeta, error) {
	norm := strings.ToLower(strings.TrimSpace(id))
	switch norm {
	case "", "baseline", "default", "patchwerk", "raid_target", "raid-target":
		norm = "baseline"
	case "wild_king", "wildking", "wild-king", "valdrus":
		norm = "wild_king"
	case "council", "council_of_thorns", "council-of-thorns", "cleave":
		norm = "council"
	case "elder_minderel", "elder-minderel", "minderel", "adds":
		norm = "elder_minderel"
	}
	for _, meta := range encounterRegistry {
		if meta.ID == norm {
			return meta, nil
		}
	}
	return EncounterMeta{}, fmt.Errorf("unknown encounter %q (expected baseline, wild_king, council, or elder_minderel)", id)
}

func clonePresetTarget(path string) (*proto.Target, error) {
	pt := core.GetPresetTargetWithPath(path)
	if pt == nil {
		return nil, fmt.Errorf("missing WoWSims preset target %q", path)
	}
	return googleproto.Clone(pt.TunedConfig()).(*proto.Target), nil
}

func setTargetArmorAndBlock(t *proto.Target, armor, block float64) {
	if len(t.Stats) <= int(stats.BlockValue) {
		grown := make([]float64, int(stats.BlockValue)+1)
		copy(grown, t.Stats)
		t.Stats = grown
	}
	t.Stats[stats.Armor] = armor
	t.Stats[stats.BlockValue] = block
}

// BuildEncounter constructs a WoWSims proto.Encounter for the requested profile ID and duration.
// If duration <= 0, the encounter's calibrated DefaultDuration is used.
func BuildEncounter(id string, duration float64) (*proto.Encounter, EncounterMeta, error) {
	meta, err := ResolveEncounterMeta(id)
	if err != nil {
		return nil, EncounterMeta{}, err
	}
	if duration <= 0 {
		duration = meta.DefaultDuration
	}

	var targets []*proto.Target
	switch meta.ID {
	case "baseline":
		t, err := clonePresetTarget("Default/Raid Target")
		if err != nil {
			return nil, EncounterMeta{}, err
		}
		setTargetArmorAndBlock(t, 3731, 54)
		targets = []*proto.Target{t}

	case "wild_king":
		// Preserve Id 99999 / 99998 so WoWSims binds DynamicAddsAI correctly.
		boss, err := clonePresetTarget("Default/Dynamic Boss")
		if err != nil {
			return nil, EncounterMeta{}, err
		}
		boss.Name = "Valdrus Blackthorne"
		boss.Level = 63
		boss.MobType = proto.MobType_MobTypeHumanoid
		setTargetArmorAndBlock(boss, 3731, 54)
		if len(boss.TargetInputs) >= 7 {
			boss.TargetInputs[0].NumberValue = 30 // Respawn Time (s)
			boss.TargetInputs[1].NumberValue = 12 // Lifetime (s)
			boss.TargetInputs[2].NumberValue = 20 // Spawn Delay (s)
			boss.TargetInputs[3].NumberValue = 20 // Kill Share %
			boss.TargetInputs[4].BoolValue = false
			boss.TargetInputs[5].NumberValue = 2 // Debuff Delay (s)
			boss.TargetInputs[6].NumberValue = 1 // Debuff Jitter (s)
		}

		add, err := clonePresetTarget("Default/Dynamic Add")
		if err != nil {
			return nil, EncounterMeta{}, err
		}
		add.Name = "Wild Spirit"
		add.Level = 62
		add.MobType = proto.MobType_MobTypeBeast
		add.TankIndex = 1
		setTargetArmorAndBlock(add, 3400, 54)
		targets = []*proto.Target{boss, add}

	case "council":
		names := []string{
			"Lady Starsong",
			"Mave Whisperwind",
			"Baelin Ashleaf",
			"Elder Sendariel",
		}
		targets = make([]*proto.Target, 0, len(names))
		for i, name := range names {
			t, err := clonePresetTarget("Default/Raid Target")
			if err != nil {
				return nil, EncounterMeta{}, err
			}
			t.Name = name
			t.Level = 63
			t.MobType = proto.MobType_MobTypeHumanoid
			t.TankIndex = int32(i)
			setTargetArmorAndBlock(t, 3731, 54)
			targets = append(targets, t)
		}

	case "elder_minderel":
		// Preserve Id 99999 / 99998 so WoWSims binds DynamicAddsAI correctly.
		boss, err := clonePresetTarget("Default/Dynamic Boss")
		if err != nil {
			return nil, EncounterMeta{}, err
		}
		boss.Name = "Elder Minderel"
		boss.Level = 63
		boss.MobType = proto.MobType_MobTypeHumanoid
		setTargetArmorAndBlock(boss, 3731, 54)
		if len(boss.TargetInputs) >= 7 {
			boss.TargetInputs[0].NumberValue = 15 // Respawn Time (s)
			boss.TargetInputs[1].NumberValue = 25 // Lifetime (s)
			boss.TargetInputs[2].NumberValue = 10 // Spawn Delay (s)
			boss.TargetInputs[3].NumberValue = 20 // Kill Share %
			boss.TargetInputs[4].BoolValue = true
			boss.TargetInputs[5].NumberValue = 3 // Debuff Delay (s)
			boss.TargetInputs[6].NumberValue = 1 // Debuff Jitter (s)
		}

		addNames := []string{
			"Huntress Aelandra",
			"Druid of the Talon",
			"Blackthorne Sentinel",
		}
		targets = make([]*proto.Target, 0, 1+len(addNames))
		targets = append(targets, boss)
		for _, addName := range addNames {
			add, err := clonePresetTarget("Default/Dynamic Add")
			if err != nil {
				return nil, EncounterMeta{}, err
			}
			add.Name = addName
			add.Level = 62
			add.MobType = proto.MobType_MobTypeHumanoid
			add.TankIndex = 1
			setTargetArmorAndBlock(add, 3400, 54)
			targets = append(targets, add)
		}
	}

	return &proto.Encounter{
		Duration:             duration,
		DurationVariation:    5,
		ExecuteProportion_20: 0.2,
		ExecuteProportion_35: 0.35,
		ZoneId:               16597,
		AreaTypes:            []proto.AreaType{proto.AreaType_AreaTypeForestGrassland, proto.AreaType_AreaTypeMountainous},
		Targets:              targets,
	}, meta, nil
}
