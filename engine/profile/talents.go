package profile

import (
	"sort"
	"strings"

	"github.com/wowsims/forever/sim/core/proto"
	googleproto "google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// AllocatedTalent represents one talent node with >= 1 point allocated.
type AllocatedTalent struct {
	Name         string `json:"name"`
	Tree         string `json:"tree"`
	Points       int32  `json:"points"`
	MaxPoints    int32  `json:"maxPoints,omitempty"`
	SpellID      int32  `json:"spellId,omitempty"`
	DefinitionID int32  `json:"definitionId,omitempty"`
}

type classTalentMeta struct {
	newMsg    func() protoreflect.Message
	treeSizes [3]int
}

var classTalents = map[string]classTalentMeta{
	"warrior": {
		newMsg:    func() protoreflect.Message { return (&proto.WarriorTalents{}).ProtoReflect() },
		treeSizes: [3]int{17, 18, 18},
	},
	"paladin": {
		newMsg:    func() protoreflect.Message { return (&proto.PaladinTalents{}).ProtoReflect() },
		treeSizes: [3]int{17, 17, 17},
	},
	"hunter": {
		newMsg:    func() protoreflect.Message { return (&proto.HunterTalents{}).ProtoReflect() },
		treeSizes: [3]int{16, 16, 18},
	},
	"rogue": {
		newMsg:    func() protoreflect.Message { return (&proto.RogueTalents{}).ProtoReflect() },
		treeSizes: [3]int{17, 19, 18},
	},
	"priest": {
		newMsg:    func() protoreflect.Message { return (&proto.PriestTalents{}).ProtoReflect() },
		treeSizes: [3]int{18, 17, 18},
	},
	"shaman": {
		newMsg:    func() protoreflect.Message { return (&proto.ShamanTalents{}).ProtoReflect() },
		treeSizes: [3]int{16, 18, 16},
	},
	"mage": {
		newMsg:    func() protoreflect.Message { return (&proto.MageTalents{}).ProtoReflect() },
		treeSizes: [3]int{18, 17, 18},
	},
	"warlock": {
		newMsg:    func() protoreflect.Message { return (&proto.WarlockTalents{}).ProtoReflect() },
		treeSizes: [3]int{17, 19, 16},
	},
	"druid": {
		newMsg:    func() protoreflect.Message { return (&proto.DruidTalents{}).ProtoReflect() },
		treeSizes: [3]int{16, 20, 16},
	},
}

// TreeNamesForClass returns the 3 talent tree display names for a class.
func TreeNamesForClass(className string) [3]string {
	if info, ok := classTalentInfoMap[strings.ToLower(strings.TrimSpace(className))]; ok {
		return info.TreeNames
	}
	return [3]string{"Tree 1", "Tree 2", "Tree 3"}
}

// ResolveTalentsFromInput resolves talentDefinitions (rank-invariant), talentSpells, allocatedTalents,
// or a raw WoWSims talent string into a canonical talents string, tree point totals, and allocated list.
func ResolveTalentsFromInput(
	className string,
	defs map[int32]int32,
	spells map[int32]int32,
	allocated []AllocatedTalent,
	rawTalents string,
) (talentsStr string, treePoints [3]int, outAllocated []AllocatedTalent, matched int) {
	cls := strings.ToLower(strings.TrimSpace(className))
	info, ok := classTalentInfoMap[cls]
	if !ok {
		pts := TreePointsFromString(rawTalents)
		return rawTalents, pts, allocated, len(allocated)
	}

	byDef := make(map[int32]TalentDef, len(info.Defs))
	bySpell := make(map[int32]TalentDef, len(info.Defs))
	byName := make(map[string]TalentDef, len(info.Defs))
	for _, d := range info.Defs {
		if d.DefinitionID > 0 {
			byDef[d.DefinitionID] = d
		}
		if d.SpellID > 0 {
			bySpell[d.SpellID] = d
		}
		byName[strings.ToLower(d.Name)] = d
	}

	var grid [3][]int32
	for t := 0; t < 3; t++ {
		grid[t] = make([]int32, info.TreeSizes[t])
	}
	var extras []AllocatedTalent

	applyMatch := func(d TalentDef, rank int32) {
		if rank <= 0 || d.Tree < 0 || d.Tree > 2 || d.Index < 0 || d.Index >= len(grid[d.Tree]) {
			return
		}
		if d.MaxPoints > 0 && rank > d.MaxPoints {
			rank = d.MaxPoints
		}
		if rank > 9 {
			rank = 9
		}
		if rank > grid[d.Tree][d.Index] {
			grid[d.Tree][d.Index] = rank
		}
	}

	hasStructured := len(defs) > 0 || len(spells) > 0 || len(allocated) > 0
	if hasStructured {
		// 1. Definition IDs (rank-invariant, highest priority)
		for defID, rank := range defs {
			if d, found := byDef[defID]; found {
				applyMatch(d, rank)
			}
		}
		// 2. Spell IDs
		for spellID, rank := range spells {
			if d, found := bySpell[spellID]; found {
				applyMatch(d, rank)
			}
		}
		// 3. Explicit allocatedTalents list (match by defId -> spellId -> name; preserve unmatched extras)
		for _, a := range allocated {
			if a.Points <= 0 {
				continue
			}
			var d TalentDef
			var found bool
			if a.DefinitionID > 0 {
				d, found = byDef[a.DefinitionID]
			}
			if !found && a.SpellID > 0 {
				d, found = bySpell[a.SpellID]
			}
			if !found && a.Name != "" {
				d, found = byName[strings.ToLower(strings.TrimSpace(a.Name))]
			}
			if found {
				applyMatch(d, a.Points)
			} else {
				extras = append(extras, a)
			}
		}
	} else if strings.TrimSpace(rawTalents) != "" {
		// Decode raw WoWSims talent string back into grid & human-readable allocatedTalents.
		parts := strings.Split(strings.TrimSpace(rawTalents), "-")
		for t := 0; t < len(parts) && t < 3; t++ {
			for i, ch := range parts[t] {
				if i >= len(grid[t]) {
					break
				}
				if ch >= '1' && ch <= '9' {
					grid[t][i] = int32(ch - '0')
				}
			}
		}
	}

	// Build output string, treePoints, and canonical allocatedTalents list
	var trees [3]string
	for t := 0; t < 3; t++ {
		var sb strings.Builder
		for _, r := range grid[t] {
			treePoints[t] += int(r)
			sb.WriteByte(byte('0' + r))
		}
		trees[t] = strings.TrimRight(sb.String(), "0")
	}

	for _, d := range info.Defs {
		if d.Tree >= 0 && d.Tree <= 2 && d.Index >= 0 && d.Index < len(grid[d.Tree]) {
			r := grid[d.Tree][d.Index]
			if r > 0 {
				outAllocated = append(outAllocated, AllocatedTalent{
					Name:         d.Name,
					Tree:         info.TreeNames[d.Tree],
					Points:       r,
					MaxPoints:    d.MaxPoints,
					SpellID:      d.SpellID,
					DefinitionID: d.DefinitionID,
				})
				matched++
			}
		}
	}
	if len(extras) > 0 {
		sort.Slice(extras, func(i, j int) bool {
			if extras[i].Tree != extras[j].Tree {
				return extras[i].Tree < extras[j].Tree
			}
			return extras[i].Name < extras[j].Name
		})
		outAllocated = append(outAllocated, extras...)
	}

	joined := trees[0] + "-" + trees[1] + "-" + trees[2]
	if joined == "--" {
		joined = strings.TrimSpace(rawTalents)
	}
	if treePoints[0]+treePoints[1]+treePoints[2] == 0 && strings.TrimSpace(rawTalents) != "" {
		treePoints = TreePointsFromString(rawTalents)
	}
	return joined, treePoints, outAllocated, matched
}

// BuildTalentsStringFromSpells converts a map of talent spellID -> rank (from WoW Forever's C_Traits API)
// into a WoWSims Forever talents string ("tree1-tree2-tree3"), along with points per tree and matched count.
func BuildTalentsStringFromSpells(className string, spellRanks map[int32]int32) (talentsStr string, treePoints [3]int, matched int) {
	meta, ok := classTalents[strings.ToLower(strings.TrimSpace(className))]
	if !ok || len(spellRanks) == 0 {
		return "", treePoints, 0
	}
	fds := meta.newMsg().Descriptor().Fields()
	var trees [3]string
	offset := 0
	for treeIdx, size := range meta.treeSizes {
		var sb strings.Builder
		for i := 0; i < size; i++ {
			fd := fds.ByNumber(protowire.Number(offset + i + 1))
			if fd == nil {
				sb.WriteByte('0')
				continue
			}
			spellID, _ := googleproto.GetExtension(fd.Options(), proto.E_TalentSpellId).(int32)
			rank := spellRanks[spellID]
			if rank < 0 {
				rank = 0
			}
			if rank > 0 {
				if fd.Kind() == protoreflect.BoolKind {
					rank = 1
				} else if maxRank, _ := googleproto.GetExtension(fd.Options(), proto.E_TalentMaxRank).(int32); maxRank > 0 && rank > maxRank {
					rank = maxRank
				}
				if rank > 9 {
					rank = 9
				}
				treePoints[treeIdx] += int(rank)
				matched++
			}
			sb.WriteByte(byte('0' + rank))
		}
		trees[treeIdx] = strings.TrimRight(sb.String(), "0")
		offset += size
	}
	return trees[0] + "-" + trees[1] + "-" + trees[2], treePoints, matched
}

// TreePointsFromString sums the point digits in each of the 3 dash-separated trees.
func TreePointsFromString(talentsStr string) (pts [3]int) {
	parts := strings.Split(strings.TrimSpace(talentsStr), "-")
	for i := 0; i < len(parts) && i < 3; i++ {
		for _, ch := range parts[i] {
			if ch >= '0' && ch <= '9' {
				pts[i] += int(ch - '0')
			}
		}
	}
	return pts
}

// InferSpecFromTreePoints determines the canonical SimForever spec key from talent points per tree.
func InferSpecFromTreePoints(className string, pts [3]int) string {
	if pts[0]+pts[1]+pts[2] == 0 {
		return ""
	}
	best := 0
	if pts[1] > pts[best] {
		best = 1
	}
	if pts[2] > pts[best] {
		best = 2
	}

	switch strings.ToLower(strings.TrimSpace(className)) {
	case "warlock":
		return [3]string{"affliction", "demonology", "destruction"}[best]
	case "warrior":
		return [3]string{"arms", "fury", "protwarrior"}[best]
	case "mage":
		return [3]string{"arcane", "fire", "frost"}[best]
	case "hunter":
		return [3]string{"bm", "mm", "sv"}[best]
	case "paladin":
		if best == 1 {
			return "protpaladin"
		}
		return "retribution"
	case "shaman":
		if best == 0 {
			return "elemental"
		}
		return "enhancement"
	case "rogue":
		return [3]string{"assassination", "combat", "subtlety"}[best]
	case "priest":
		return "shadow"
	case "druid":
		if best == 1 {
			return "feralcat"
		}
		return "balance"
	default:
		return ""
	}
}
