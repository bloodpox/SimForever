package profile

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/bloodpox/simpoxx/engine/presetsdata"
	"github.com/wowsims/forever/sim/core/proto"
	"github.com/wowsims/forever/sim/siml"
	"google.golang.org/protobuf/encoding/protojson"
)

func readPresetBytes(calcRoot, relPath string) ([]byte, error) {
	slashPath := strings.ReplaceAll(relPath, "\\", "/")
	if calcRoot != "" {
		fullPath := filepath.Join(calcRoot, filepath.FromSlash(slashPath))
		if b, err := os.ReadFile(fullPath); err == nil {
			return b, nil
		}
	}
	return presetsdata.FS.ReadFile(slashPath)
}

func readSimlPreset(calcRoot, relPath string) (*siml.File, error) {
	slashPath := strings.ReplaceAll(relPath, "\\", "/")
	if calcRoot != "" {
		fullPath := filepath.Join(calcRoot, filepath.FromSlash(slashPath))
		if _, err := os.Stat(fullPath); err == nil {
			return siml.ReadFile(fullPath)
		}
	}
	src, err := presetsdata.FS.ReadFile(slashPath)
	if err != nil {
		return nil, err
	}
	names, noTable := siml.DefaultNames()
	if noTable != nil {
		names = &siml.Names{}
	}
	opener := func(incPath string) ([]byte, error) {
		return presetsdata.FS.ReadFile(path.Clean(strings.ReplaceAll(incPath, "\\", "/")))
	}
	return siml.Parse(slashPath, src, names, opener)
}

// ItemEntry represents an item with optional permanent enchant ID.
type ItemEntry struct {
	ID      int32 `json:"id"`
	Enchant int32 `json:"enchant,omitempty"`
}

// UnmarshalJSON accepts empty Lua table serializations ("[]", "{}") and "null" as empty slots.
func (e *ItemEntry) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "" || s == "null" || s == "[]" || s == "{}" {
		*e = ItemEntry{}
		return nil
	}
	type alias ItemEntry
	var a alias
	if err := json.Unmarshal(b, &a); err != nil {
		return err
	}
	*e = ItemEntry(a)
	return nil
}

// ProfessionEntry represents a profession name and skill level.
type ProfessionEntry struct {
	Name  string `json:"name"`
	Level int32  `json:"level"`
}

// InputProfile is the normalized character + candidate bags profile parsed from JSON or SimC text.
type InputProfile struct {
	Name             string
	ClassName        string
	SpecKey          string
	RaceName         string
	Level            int32
	Talents          string
	TreePoints       [3]int
	AllocatedTalents []AllocatedTalent
	TalentCount      int
	Professions      []ProfessionEntry
	Equipped         [17]*ItemEntry
	Bags             []ItemEntry
}

// jsonProfile matches docs/spx1-format.md section 1.1.
type jsonProfile struct {
	Flavor            string            `json:"flavor"`
	Version           string            `json:"version"`
	Name              string            `json:"name"`
	Class             string            `json:"class"`
	Spec              string            `json:"spec"`
	Race              string            `json:"race"`
	Level             int32             `json:"level"`
	Talents           string            `json:"talents"`
	TreePoints        []int             `json:"treePoints,omitempty"`
	AllocatedTalents  []AllocatedTalent `json:"allocatedTalents,omitempty"`
	TalentDefinitions map[string]int32  `json:"talentDefinitions,omitempty"`
	TalentSpells      map[string]int32  `json:"talentSpells,omitempty"`
	Professions       []ProfessionEntry `json:"professions"`
	Gear              struct {
		Items []*ItemEntry `json:"items"`
	} `json:"gear"`
	Bags []ItemEntry `json:"bags"`
}

var simcSlotToItemSlot = map[string]int{
	"head":      int(proto.ItemSlot_ItemSlotHead),
	"neck":      int(proto.ItemSlot_ItemSlotNeck),
	"shoulder":  int(proto.ItemSlot_ItemSlotShoulder),
	"shoulders": int(proto.ItemSlot_ItemSlotShoulder),
	"back":      int(proto.ItemSlot_ItemSlotBack),
	"chest":     int(proto.ItemSlot_ItemSlotChest),
	"wrist":     int(proto.ItemSlot_ItemSlotWrist),
	"wrists":    int(proto.ItemSlot_ItemSlotWrist),
	"hands":     int(proto.ItemSlot_ItemSlotHands),
	"waist":     int(proto.ItemSlot_ItemSlotWaist),
	"legs":      int(proto.ItemSlot_ItemSlotLegs),
	"feet":      int(proto.ItemSlot_ItemSlotFeet),
	"finger1":   int(proto.ItemSlot_ItemSlotFinger1),
	"finger2":   int(proto.ItemSlot_ItemSlotFinger2),
	"trinket1":  int(proto.ItemSlot_ItemSlotTrinket1),
	"trinket2":  int(proto.ItemSlot_ItemSlotTrinket2),
	"main_hand": int(proto.ItemSlot_ItemSlotMainHand),
	"off_hand":  int(proto.ItemSlot_ItemSlotOffHand),
	"ranged":    int(proto.ItemSlot_ItemSlotRanged),
}

var classTokens = map[string]bool{
	"warrior": true, "paladin": true, "hunter": true,
	"rogue": true, "priest": true, "shaman": true,
	"mage": true, "warlock": true, "druid": true,
}

// Parse auto-detects SimPoxx JSON vs SimC-Forever text and returns a normalized InputProfile.
func Parse(raw []byte) (*InputProfile, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return nil, fmt.Errorf("empty profile input")
	}
	if strings.HasPrefix(trimmed, "{") {
		return parseJSON([]byte(trimmed))
	}
	return parseSimC(trimmed)
}

func parseJSON(data []byte) (*InputProfile, error) {
	var jp jsonProfile
	if err := json.Unmarshal(data, &jp); err != nil {
		return nil, fmt.Errorf("parse JSON profile: %w", err)
	}
	if jp.Class == "" {
		return nil, fmt.Errorf("JSON profile missing 'class'")
	}
	p := &InputProfile{
		Name:        jp.Name,
		ClassName:   strings.ToLower(strings.TrimSpace(jp.Class)),
		SpecKey:     strings.ToLower(strings.TrimSpace(jp.Spec)),
		RaceName:    strings.ToLower(strings.TrimSpace(jp.Race)),
		Level:       jp.Level,
		Talents:     strings.TrimSpace(jp.Talents),
		Professions: jp.Professions,
		Bags:        jp.Bags,
	}
	if p.Level == 0 {
		p.Level = 60
	}
	defMap := make(map[int32]int32, len(jp.TalentDefinitions))
	for k, v := range jp.TalentDefinitions {
		if id, err := strconv.Atoi(strings.TrimSpace(k)); err == nil && id > 0 && v > 0 {
			defMap[int32(id)] = v
		}
	}
	spellMap := make(map[int32]int32, len(jp.TalentSpells))
	for k, v := range jp.TalentSpells {
		if id, err := strconv.Atoi(strings.TrimSpace(k)); err == nil && id > 0 && v > 0 {
			spellMap[int32(id)] = v
		}
	}
	if len(defMap) > 0 || len(spellMap) > 0 || len(jp.AllocatedTalents) > 0 || p.Talents != "" {
		ts, pts, allocList, matched := ResolveTalentsFromInput(p.ClassName, defMap, spellMap, jp.AllocatedTalents, p.Talents)
		if ts != "" {
			p.Talents = ts
		}
		p.TreePoints = pts
		p.AllocatedTalents = allocList
		p.TalentCount = matched
	}
	if p.TreePoints == ([3]int{}) && len(jp.TreePoints) >= 3 {
		p.TreePoints = [3]int{jp.TreePoints[0], jp.TreePoints[1], jp.TreePoints[2]}
	}
	if p.SpecKey == "" || p.SpecKey == "unknown" {
		if inferred := InferSpecFromTreePoints(p.ClassName, p.TreePoints); inferred != "" {
			p.SpecKey = inferred
		}
	}
	for i := 0; i < len(jp.Gear.Items) && i < 17; i++ {
		if jp.Gear.Items[i] != nil && jp.Gear.Items[i].ID > 0 {
			it := *jp.Gear.Items[i]
			p.Equipped[i] = &it
		}
	}
	return p, nil
}

func parseSimCItem(rhs string) *ItemEntry {
	var item ItemEntry
	for _, part := range strings.Split(rhs, ",") {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(part, "id=") {
			if v, err := strconv.Atoi(strings.TrimPrefix(part, "id=")); err == nil {
				item.ID = int32(v)
			}
		} else if strings.HasPrefix(part, "enchant_id=") {
			if v, err := strconv.Atoi(strings.TrimPrefix(part, "enchant_id=")); err == nil {
				item.Enchant = int32(v)
			}
		}
	}
	if item.ID <= 0 {
		return nil
	}
	return &item
}

func parseSimC(text string) (*InputProfile, error) {
	p := &InputProfile{Level: 60}
	inBags := false

	for _, rawLine := range strings.Split(text, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#") {
			uncomment := strings.TrimSpace(strings.TrimLeft(line, "#"))
			if strings.Contains(strings.ToLower(uncomment), "bag") || strings.Contains(strings.ToLower(uncomment), "inventory") {
				inBags = true
			}
			// Parse commented bag slot items like `# main_hand=,id=17068,enchant_id=1900`
			if eq := strings.IndexByte(uncomment, '='); eq > 0 {
				slot := strings.ToLower(strings.TrimSpace(uncomment[:eq]))
				if _, ok := simcSlotToItemSlot[slot]; ok {
					if it := parseSimCItem(uncomment[eq+1:]); it != nil {
						_ = inBags
						p.Bags = append(p.Bags, *it)
					}
				}
			}
			continue
		}

		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:eq]))
		val := strings.Trim(strings.TrimSpace(line[eq+1:]), `"`)

		if classTokens[key] {
			p.ClassName = key
			p.Name = val
			continue
		}
		switch key {
		case "level":
			if v, err := strconv.Atoi(val); err == nil {
				p.Level = int32(v)
			}
		case "race":
			p.RaceName = strings.ToLower(val)
		case "spec":
			if strings.ToLower(val) != "unknown" {
				p.SpecKey = strings.ToLower(val)
			}
		case "talents":
			p.Talents = val
		case "professions":
			for _, tok := range strings.Split(val, "/") {
				parts := strings.Split(tok, "=")
				if len(parts) == 2 {
					lvl, _ := strconv.Atoi(parts[1])
					p.Professions = append(p.Professions, ProfessionEntry{
						Name:  strings.TrimSpace(parts[0]),
						Level: int32(lvl),
					})
				}
			}
		default:
			if idx, ok := simcSlotToItemSlot[key]; ok {
				if it := parseSimCItem(val); it != nil {
					p.Equipped[idx] = it
				}
			}
		}
	}

	if p.ClassName == "" {
		return nil, fmt.Errorf("SimC profile missing class declaration (e.g., warrior=\"Name\")")
	}
	if p.Talents != "" {
		p.TreePoints = TreePointsFromString(p.Talents)
		if p.SpecKey == "" || p.SpecKey == "unknown" {
			if inferred := InferSpecFromTreePoints(p.ClassName, p.TreePoints); inferred != "" {
				p.SpecKey = inferred
			}
		}
	}
	return p, nil
}

// ClassEnum maps a lowercase class name to proto.Class.
func ClassEnum(name string) proto.Class {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "warrior":
		return proto.Class_ClassWarrior
	case "paladin":
		return proto.Class_ClassPaladin
	case "hunter":
		return proto.Class_ClassHunter
	case "rogue":
		return proto.Class_ClassRogue
	case "priest":
		return proto.Class_ClassPriest
	case "shaman":
		return proto.Class_ClassShaman
	case "mage":
		return proto.Class_ClassMage
	case "warlock":
		return proto.Class_ClassWarlock
	case "druid":
		return proto.Class_ClassDruid
	default:
		return proto.Class_ClassUnknown
	}
}

// ClassToken returns the uppercase WoW class token.
func ClassToken(c proto.Class) string {
	switch c {
	case proto.Class_ClassWarrior:
		return "WARRIOR"
	case proto.Class_ClassPaladin:
		return "PALADIN"
	case proto.Class_ClassHunter:
		return "HUNTER"
	case proto.Class_ClassRogue:
		return "ROGUE"
	case proto.Class_ClassPriest:
		return "PRIEST"
	case proto.Class_ClassShaman:
		return "SHAMAN"
	case proto.Class_ClassMage:
		return "MAGE"
	case proto.Class_ClassWarlock:
		return "WARLOCK"
	case proto.Class_ClassDruid:
		return "DRUID"
	default:
		return "UNKNOWN"
	}
}

// RaceEnum maps a race name to proto.Race.
func RaceEnum(name string) proto.Race {
	norm := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(name), "_", ""), " ", ""))
	switch norm {
	case "human":
		return proto.Race_RaceHuman
	case "orc":
		return proto.Race_RaceOrc
	case "dwarf":
		return proto.Race_RaceDwarf
	case "nightelf":
		return proto.Race_RaceNightElf
	case "undead", "scourge":
		return proto.Race_RaceUndead
	case "tauren":
		return proto.Race_RaceTauren
	case "gnome":
		return proto.Race_RaceGnome
	case "troll":
		return proto.Race_RaceTroll
	case "bloodelf":
		return proto.Race_RaceBloodElf
	case "highorderskyborne", "highorder":
		return proto.Race_RaceHighOrderSkyborne
	case "windshaperskyborne", "windshaper", "skyborne":
		return proto.Race_RaceWindshaperSkyborne
	default:
		return proto.Race_RaceUnknown
	}
}

// ProfessionEnum maps a profession name to proto.Profession.
func ProfessionEnum(name string) proto.Profession {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "alchemy":
		return proto.Profession_Alchemy
	case "blacksmithing":
		return proto.Profession_Blacksmithing
	case "enchanting":
		return proto.Profession_Enchanting
	case "engineering":
		return proto.Profession_Engineering
	case "herbalism":
		return proto.Profession_Herbalism
	case "leatherworking":
		return proto.Profession_Leatherworking
	case "mining":
		return proto.Profession_Mining
	case "skinning":
		return proto.Profession_Skinning
	case "tailoring":
		return proto.Profession_Tailoring
	default:
		return proto.Profession_ProfessionUnknown
	}
}

// SpecPresetMeta defines default WoWSims preset wiring for a canonical spec key.
type SpecPresetMeta struct {
	Key        string
	Class      proto.Class
	IsCaster   bool
	RefStat    proto.Stat
	RefStatKey string
	Kind       string // "apl", "aplsiml", "build", "siml"
	Path       string
	APLPath    string // Optional compiled APL override when a preset uses TypeSimple rotation.
	Talents    string
	Race       proto.Race
	Distance   float64
}

// BuiltPreset holds the complete WoWSims simulation configuration built from a profile and preset.
type BuiltPreset struct {
	Player     *proto.Player
	Meta       SpecPresetMeta
	RaidBuffs  *proto.RaidBuffs
	PartyBuffs *proto.PartyBuffs
	Debuffs    *proto.Debuffs
	Bags       []*proto.ItemSpec
}

var specRegistry = map[string]SpecPresetMeta{
	"warrior:fury":        {Key: "fury", Class: proto.Class_ClassWarrior, RefStat: proto.Stat_StatAttackPower, RefStatKey: "ap", Kind: "apl", Path: "ui/specs/warrior/dps/apls/fury.apl.json", Talents: "30303213102-050530035122100231", Race: proto.Race_RaceOrc, Distance: 25},
	"warrior:arms":        {Key: "arms", Class: proto.Class_ClassWarrior, RefStat: proto.Stat_StatAttackPower, RefStatKey: "ap", Kind: "apl", Path: "ui/specs/warrior/dps/apls/arms.apl.json", Talents: "30303213132215201-05050005012-1", Race: proto.Race_RaceHuman, Distance: 25},
	"warrior:protection":  {Key: "protwarrior", Class: proto.Class_ClassWarrior, RefStat: proto.Stat_StatAttackPower, RefStatKey: "ap", Kind: "apl", Path: "ui/specs/warrior/protection/apls/default.apl.json", Talents: "30303000102-05000005000-50230110530210051", Race: proto.Race_RaceHuman},
	"mage:fire":           {Key: "fire", Class: proto.Class_ClassMage, IsCaster: true, RefStat: proto.Stat_StatSpellDamage, RefStatKey: "sp", Kind: "apl", Path: "ui/specs/mage/dps/apls/deepFire.apl.json", Talents: "0502052001001-55500001230133031-003", Race: proto.Race_RaceGnome, Distance: 20},
	"mage:arcane":         {Key: "arcane", Class: proto.Class_ClassMage, IsCaster: true, RefStat: proto.Stat_StatSpellDamage, RefStatKey: "sp", Kind: "apl", Path: "ui/specs/mage/dps/apls/arcane.apl.json", Talents: "050205223101311531-5500003-003", Race: proto.Race_RaceGnome, Distance: 20},
	"mage:frost":          {Key: "frost", Class: proto.Class_ClassMage, IsCaster: true, RefStat: proto.Stat_StatSpellDamage, RefStatKey: "sp", Kind: "apl", Path: "ui/specs/mage/dps/apls/frost.apl.json", Talents: "2032250100003--053500001121331251", Race: proto.Race_RaceGnome, Distance: 20},
	"rogue:combat":        {Key: "combat", Class: proto.Class_ClassRogue, RefStat: proto.Stat_StatAttackPower, RefStatKey: "ap", Kind: "apl", Path: "ui/specs/rogue/dps/apls/default.apl.json", Talents: "00530320201-3200132202012321551", Race: proto.Race_RaceHuman, Distance: 5},
	"rogue:assassination": {Key: "assassination", Class: proto.Class_ClassRogue, RefStat: proto.Stat_StatAttackPower, RefStatKey: "ap", Kind: "apl", Path: "ui/specs/rogue/dps/apls/default.apl.json", Talents: "00530311231251031-32030302020103-001", Race: proto.Race_RaceHuman, Distance: 5},
	"rogue:subtlety":      {Key: "subtlety", Class: proto.Class_ClassRogue, RefStat: proto.Stat_StatAttackPower, RefStatKey: "ap", Kind: "apl", Path: "ui/specs/rogue/dps/apls/default.apl.json", Talents: "005303012-320001-025210231321101151", Race: proto.Race_RaceHuman, Distance: 5},
	"warlock:affliction":  {Key: "affliction", Class: proto.Class_ClassWarlock, IsCaster: true, RefStat: proto.Stat_StatSpellDamage, RefStatKey: "sp", Kind: "build", Path: "ui/specs/warlock/dps/builds/aff_wrack.build.json", Race: proto.Race_RaceOrc, Distance: 20},
	"warlock:demonology":  {Key: "demonology", Class: proto.Class_ClassWarlock, IsCaster: true, RefStat: proto.Stat_StatSpellDamage, RefStatKey: "sp", Kind: "build", Path: "ui/specs/warlock/dps/builds/demo_fire_brand.build.json", Race: proto.Race_RaceOrc, Distance: 20},
	"warlock:destruction": {Key: "destruction", Class: proto.Class_ClassWarlock, IsCaster: true, RefStat: proto.Stat_StatSpellDamage, RefStatKey: "sp", Kind: "build", Path: "ui/specs/warlock/dps/builds/destro.build.json", Race: proto.Race_RaceOrc, Distance: 20},
	"hunter:bm":           {Key: "bm", Class: proto.Class_ClassHunter, RefStat: proto.Stat_StatRangedAttackPower, RefStatKey: "rap", Kind: "siml", Path: "ui/specs/hunter/dps/builds/bm.siml", Race: proto.Race_RaceOrc, Distance: 25},
	"hunter:mm":           {Key: "mm", Class: proto.Class_ClassHunter, RefStat: proto.Stat_StatRangedAttackPower, RefStatKey: "rap", Kind: "siml", Path: "ui/specs/hunter/dps/builds/mm.siml", Race: proto.Race_RaceOrc, Distance: 25},
	"hunter:sv":           {Key: "sv", Class: proto.Class_ClassHunter, RefStat: proto.Stat_StatRangedAttackPower, RefStatKey: "rap", Kind: "siml", Path: "ui/specs/hunter/dps/builds/sv_weave.siml", Race: proto.Race_RaceOrc, Distance: 25},
	"druid:balance":       {Key: "balance", Class: proto.Class_ClassDruid, IsCaster: true, RefStat: proto.Stat_StatSpellDamage, RefStatKey: "sp", Kind: "siml", Path: "ui/specs/druid/balance/defaults.siml", Race: proto.Race_RaceWindshaperSkyborne, Distance: 20},
	"druid:feralcat":      {Key: "feralcat", Class: proto.Class_ClassDruid, RefStat: proto.Stat_StatAttackPower, RefStatKey: "ap", Kind: "aplsiml", Path: "ui/specs/druid/feralcat/apls/adaptive.apl.siml", Talents: "050021-53200032123012125001-055", Race: proto.Race_RaceNightElf},
	"druid:feralbear":     {Key: "feralbear", Class: proto.Class_ClassDruid, RefStat: proto.Stat_StatAttackPower, RefStatKey: "ap", Kind: "aplsiml", Path: "ui/specs/druid/feralbear/apls/adaptive.apl.siml", Talents: "-50230332123110125511-055", Race: proto.Race_RaceTauren},
	"priest:shadow":       {Key: "shadow", Class: proto.Class_ClassPriest, IsCaster: true, RefStat: proto.Stat_StatSpellDamage, RefStatKey: "sp", Kind: "siml", Path: "ui/specs/priest/dps/defaults.siml", Race: proto.Race_RaceUndead, Distance: 20},
	"paladin:retribution": {Key: "retribution", Class: proto.Class_ClassPaladin, RefStat: proto.Stat_StatAttackPower, RefStatKey: "ap", Kind: "siml", Path: "ui/specs/paladin/retribution/defaults.siml", APLPath: "ui/specs/paladin/retribution/apls/default.apl.siml", Race: proto.Race_RaceHuman},
	"paladin:protection":  {Key: "protpaladin", Class: proto.Class_ClassPaladin, RefStat: proto.Stat_StatAttackPower, RefStatKey: "ap", Kind: "siml", Path: "ui/specs/paladin/protection/defaults.siml", Race: proto.Race_RaceHuman},
	"shaman:elemental":    {Key: "elemental", Class: proto.Class_ClassShaman, IsCaster: true, RefStat: proto.Stat_StatSpellDamage, RefStatKey: "sp", Kind: "siml", Path: "ui/specs/shaman/elemental/defaults.siml", Race: proto.Race_RaceOrc, Distance: 20},
	"shaman:enhancement":  {Key: "enhancement", Class: proto.Class_ClassShaman, RefStat: proto.Stat_StatAttackPower, RefStatKey: "ap", Kind: "siml", Path: "ui/specs/shaman/enhancement/defaults.siml", Race: proto.Race_RaceOrc},
}

var defaultSpecByClass = map[string]string{
	"warrior": "warrior:fury",
	"mage":    "mage:fire",
	"rogue":   "rogue:combat",
	"warlock": "warlock:destruction",
	"hunter":  "hunter:mm",
	"druid":   "druid:balance",
	"priest":  "priest:shadow",
	"paladin": "paladin:retribution",
	"shaman":  "shaman:enhancement",
}

// ResolveSpecPreset returns the matching preset metadata for a class/spec pair.
func ResolveSpecPreset(className, specKey string) (SpecPresetMeta, error) {
	c := strings.ToLower(strings.TrimSpace(className))
	s := strings.ToLower(strings.TrimSpace(specKey))
	// Aliases
	switch s {
	case "beastmastery", "beast_mastery":
		s = "bm"
	case "marksmanship":
		s = "mm"
	case "survival":
		s = "sv"
	case "asn", "assn", "muti", "mutilate":
		s = "assassination"
	case "sub", "hemo", "deathmark":
		s = "subtlety"
	case "protwarrior", "prot":
		if c == "warrior" {
			s = "protection"
		} else if c == "paladin" {
			s = "protection"
		}
	case "protpaladin":
		s = "protection"
	case "ret":
		s = "retribution"
	case "ele":
		s = "elemental"
	case "enh":
		s = "enhancement"
	case "destro":
		s = "destruction"
	case "aff":
		s = "affliction"
	case "demo":
		s = "demonology"
	case "feral", "cat":
		s = "feralcat"
	case "bear", "guardian":
		s = "feralbear"
	}
	if m, ok := specRegistry[c+":"+s]; ok {
		return m, nil
	}
	if def, ok := defaultSpecByClass[c]; ok {
		return specRegistry[def], nil
	}
	return SpecPresetMeta{}, fmt.Errorf("unsupported class %q", className)
}

func attachDefaultSpecOneof(player *proto.Player, meta SpecPresetMeta) {
	switch meta.Class {
	case proto.Class_ClassWarrior:
		if meta.Key == "protwarrior" {
			player.Spec = &proto.Player_ProtectionWarrior{ProtectionWarrior: &proto.ProtectionWarrior{Options: &proto.ProtectionWarrior_Options{ClassOptions: &proto.WarriorOptions{}}}}
		} else {
			player.Spec = &proto.Player_DpsWarrior{DpsWarrior: &proto.DpsWarrior{Options: &proto.DpsWarrior_Options{ClassOptions: &proto.WarriorOptions{
				QueueDelay:     250,
				StartingRage:   50,
				UseBattleShout: true,
				DefaultStance:  proto.WarriorStance_WarriorStanceBerserker,
				StanceSnapshot: true,
			}}}}
		}
	case proto.Class_ClassMage:
		player.Spec = &proto.Player_Mage{Mage: &proto.Mage{Options: &proto.Mage_Options{ClassOptions: &proto.MageOptions{DefaultMageArmor: proto.MageArmor_MageArmorMageArmor}}}}
	case proto.Class_ClassRogue:
		player.Spec = &proto.Player_Rogue{Rogue: &proto.Rogue{Options: &proto.Rogue_Options{ClassOptions: &proto.RogueOptions{}}}}
	case proto.Class_ClassWarlock:
		player.Spec = &proto.Player_Warlock{Warlock: &proto.Warlock{Options: &proto.Warlock_Options{ClassOptions: &proto.WarlockOptions{}}}}
	case proto.Class_ClassHunter:
		player.Spec = &proto.Player_Hunter{Hunter: &proto.Hunter{Options: &proto.Hunter_Options{ClassOptions: &proto.HunterOptions{}}}}
	case proto.Class_ClassDruid:
		switch meta.Key {
		case "feralcat":
			player.Spec = &proto.Player_FeralCatDruid{FeralCatDruid: &proto.FeralCatDruid{Options: &proto.FeralCatDruid_Options{ClassOptions: &proto.DruidOptions{}, AssumeBleedActive: true}}}
		case "feralbear":
			player.Spec = &proto.Player_FeralBearDruid{FeralBearDruid: &proto.FeralBearDruid{Options: &proto.FeralBearDruid_Options{ClassOptions: &proto.DruidOptions{}, AssumeBleedActive: true}}}
		default:
			player.Spec = &proto.Player_BalanceDruid{BalanceDruid: &proto.BalanceDruid{Options: &proto.BalanceDruid_Options{ClassOptions: &proto.DruidOptions{}}}}
		}
	case proto.Class_ClassPriest:
		player.Spec = &proto.Player_DpsPriest{DpsPriest: &proto.DpsPriest{Options: &proto.DpsPriest_Options{ClassOptions: &proto.PriestOptions{}}}}
	case proto.Class_ClassPaladin:
		if meta.Key == "protpaladin" {
			player.Spec = &proto.Player_ProtectionPaladin{ProtectionPaladin: &proto.ProtectionPaladin{Options: &proto.ProtectionPaladin_Options{ClassOptions: &proto.PaladinOptions{}}}}
		} else {
			player.Spec = &proto.Player_RetributionPaladin{RetributionPaladin: &proto.RetributionPaladin{Options: &proto.RetributionPaladin_Options{ClassOptions: &proto.PaladinOptions{}}}}
		}
	case proto.Class_ClassShaman:
		if meta.Key == "elemental" {
			player.Spec = &proto.Player_ElementalShaman{ElementalShaman: &proto.ElementalShaman{Options: &proto.ElementalShaman_Options{ClassOptions: &proto.ShamanOptions{}}}}
		} else {
			player.Spec = &proto.Player_EnhancementShaman{EnhancementShaman: &proto.EnhancementShaman{Options: &proto.EnhancementShaman_Options{ClassOptions: &proto.ShamanOptions{}}}}
		}
	}
}

func defaultPresetBuffsAndConsumes(meta SpecPresetMeta) (*proto.RaidBuffs, *proto.PartyBuffs, *proto.Debuffs, *proto.IndividualBuffs, *proto.ConsumesSpec) {
	switch meta.Class {
	case proto.Class_ClassWarrior:
		ohImbue := int32(18262)
		if meta.Key == "arms" {
			ohImbue = 0
		}
		return &proto.RaidBuffs{
				PowerWordFortitude:   true,
				MarkOfTheWild:        true,
				StrengthOfEarthTotem: 1,
				WindfuryTotem:        true,
				GraceOfAirTotem:      1,
				LeaderOfThePack:      true,
				BattleShout:          1,
			},
			&proto.PartyBuffs{},
			&proto.Debuffs{
				GiftOfArthas:        true,
				ExposeArmor:         true,
				FaerieFire:          true,
				SunderArmor:         true,
				CurseOfRecklessness: true,
				CurseOfElements:     true,
				JudgementOfWisdom:   true,
			},
			&proto.IndividualBuffs{
				GreaterBlessingOfKings: true,
				GreaterBlessingOfMight: 1,
			},
			&proto.ConsumesSpec{
				FlaskId:       274274, // Flask of Natural Aggression
				FoodId:        20452,  // Smoked Desert Dumplings
				ExplosiveId:   260814, // SAFT Clever Dynamite
				MhImbueId:     18262,  // Elemental Sharpening Stone
				OhImbueId:     ohImbue,
				ElixirIds:     []int32{13452},
				ExtraIds:      []int32{10646, 12451, 12460, 5206, 8410, 12217},
				ResourcePotId: 13442, // Mighty Rage Potion
			}

	case proto.Class_ClassRogue:
		mhPoison := int32(8985) // Deadly Poison IV (DP_MH_Settings for Combat/Subtlety)
		ohPoison := int32(8928) // Instant Poison VI
		if meta.Key == "assassination" {
			mhPoison = 8928 // Instant Poison VI (IP_MH_Settings for Assassination)
			ohPoison = 8985 // Deadly Poison IV
		}
		return &proto.RaidBuffs{
				PowerWordFortitude:   true,
				MarkOfTheWild:        true,
				StrengthOfEarthTotem: 1,
				WindfuryTotem:        true,
				GraceOfAirTotem:      1,
				LeaderOfThePack:      true,
				BattleShout:          1,
			},
			&proto.PartyBuffs{},
			&proto.Debuffs{
				GiftOfArthas:        true,
				ExposeArmor:         true,
				FaerieFire:          true,
				SunderArmor:         true,
				CurseOfRecklessness: true,
				CurseOfElements:     true,
				JudgementOfWisdom:   true,
			},
			&proto.IndividualBuffs{
				GreaterBlessingOfKings: true,
				GreaterBlessingOfMight: 1,
			},
			&proto.ConsumesSpec{
				FlaskId:         274275, // Flask of Natural Precision
				FoodId:          250072, // Swiftstrike Steak
				MhImbueId:       18262,  // Elemental Sharpening Stone
				OhImbueId:       18262,
				MhWeaponImbueId: mhPoison,
				OhWeaponImbueId: ohPoison,
				ConjuredId:      7676,   // Thistle Tea
				OffensivePotId:  250943, // Major Frenzy Potion
				ElixirIds:       []int32{13452, 250335, 247755},
				ExtraIds:        []int32{12460, 12451, 8412, 12217},
			}

	case proto.Class_ClassHunter:
		return &proto.RaidBuffs{
				ArcaneIntellect:      true,
				PrayerOfSpirit:       true,
				MarkOfTheWild:        true,
				PowerWordFortitude:   true,
				StrengthOfEarthTotem: 1,
				GraceOfAirTotem:      1,
				WindfuryTotem:        true,
				BattleShout:          1,
				LeaderOfThePack:      true,
				TrueshotAura:         true,
			},
			&proto.PartyBuffs{},
			&proto.Debuffs{
				HuntersMark:         true,
				JudgementOfLight:    true,
				JudgementOfWisdom:   true,
				CurseOfElements:     true,
				CurseOfRecklessness: true,
				FaerieFire:          true,
				ExposeArmor:         true,
				SunderArmor:         true,
				GiftOfArthas:        true,
				InsectSwarm:         true,
			},
			&proto.IndividualBuffs{
				GreaterBlessingOfKings:  true,
				GreaterBlessingOfMight:  1,
				GreaterBlessingOfWisdom: 1,
			},
			&proto.ConsumesSpec{
				FlaskId:        274274, // Flask of Natural Aggression
				FoodId:         250072, // Swiftstrike Steak
				ConjuredId:     12662,  // Demonic Rune
				ExplosiveId:    18588,  // EZ-Thro Dynamite II
				MhImbueId:      12404,  // Dense Sharpening Stone
				ExtraIds:       []int32{10646, 12460, 12217, 8412},
				ElixirIds:      []int32{13452, 9206, 250341},
				ResourcePotId:  13444,  // Major Mana Potion
				OffensivePotId: 250943, // Major Frenzy Potion
			}

	case proto.Class_ClassMage:
		return &proto.RaidBuffs{
				PrayerOfSpirit:     true,
				ArcaneIntellect:    true,
				MarkOfTheWild:      true,
				PowerWordFortitude: true,
				MoonkinAura:        true,
			},
			&proto.PartyBuffs{
				ManaSpringTotem: 2,
				ManaTideTotems:  1,
				DarkInspiration: 5,
			},
			&proto.Debuffs{
				CurseOfElements:   true,
				JudgementOfWisdom: true,
			},
			&proto.IndividualBuffs{
				GreaterBlessingOfKings:  true,
				GreaterBlessingOfWisdom: 1,
			},
			&proto.ConsumesSpec{
				FlaskId:         13512,  // Flask of Supreme Power
				FoodId:          13933,  // Lobster Stew
				MhImbueId:       20750,  // Wizard Oil
				MhWeaponImbueId: 277502, // Scroll of Imbue Precision
				ResourcePotId:   13444,  // Major Mana Potion
				ElixirIds:       []int32{13454, 250348, 250341, 250329},
			}

	case proto.Class_ClassDruid:
		if meta.Key == "feralcat" {
			return &proto.RaidBuffs{
					PowerWordFortitude:   true,
					MarkOfTheWild:        true,
					StrengthOfEarthTotem: 1,
					WindfuryTotem:        true,
					GraceOfAirTotem:      1,
					LeaderOfThePack:      true,
					BattleShout:          1,
				},
				&proto.PartyBuffs{},
				&proto.Debuffs{
					GiftOfArthas:        true,
					ExposeArmor:         true,
					FaerieFire:          true,
					SunderArmor:         true,
					CurseOfRecklessness: true,
					CurseOfElements:     true,
					JudgementOfWisdom:   true,
				},
				&proto.IndividualBuffs{
					GreaterBlessingOfKings: true,
					GreaterBlessingOfMight: 1,
				},
				&proto.ConsumesSpec{
					FlaskId:        274274, // Flask of Natural Aggression
					FoodId:         250072, // Swiftstrike Steak
					ConjuredId:     12662,  // Demonic Rune
					ExplosiveId:    260817, // EZ-Thro Dark Bomb
					MhImbueId:      12643,  // Dense Weightstone
					SwapMhImbueId:  12643,  // Dense Weightstone
					ResourcePotId:  13444,  // Major Mana Potion
					OffensivePotId: 13442,  // Mighty Rage Potion
					ElixirIds:      []int32{13452, 250329, 250341, 9088, 247755, 13454, 6373},
					ExtraIds:       []int32{12460, 8412, 10646, 12451, 21151, 12217},
				}
		}
		if meta.Key == "feralbear" {
			return &proto.RaidBuffs{
					ArcaneIntellect:      true,
					PrayerOfSpirit:       true,
					MarkOfTheWild:        true,
					PowerWordFortitude:   true,
					StrengthOfEarthTotem: 1,
					GraceOfAirTotem:      1,
					WindfuryTotem:        true,
					BattleShout:          1,
				},
				&proto.PartyBuffs{},
				&proto.Debuffs{
					FaerieFire:          true,
					SunderArmor:         true,
					CurseOfRecklessness: true,
					GiftOfArthas:        true,
				},
				&proto.IndividualBuffs{
					GreaterBlessingOfKings: true,
					GreaterBlessingOfMight: 1,
				},
				&proto.ConsumesSpec{
					FlaskId:        274275, // Flask of Natural Precision
					FoodId:         250068, // Savory Turtle Stew
					DefensivePotId: 13455,  // Greater Stoneshield Potion
					OffensivePotId: 13442,  // Mighty Rage Potion
					ElixirIds:      []int32{250329, 13452},
					ExtraIds:       []int32{12460, 12451},
				}
		}
	}

	if meta.IsCaster {
		return &proto.RaidBuffs{
				ArcaneIntellect:    true,
				PrayerOfSpirit:     true,
				MarkOfTheWild:      true,
				PowerWordFortitude: true,
				MoonkinAura:        true,
			},
			&proto.PartyBuffs{ManaSpringTotem: 1},
			&proto.Debuffs{
				CurseOfElements:   true,
				JudgementOfWisdom: true,
			},
			&proto.IndividualBuffs{
				GreaterBlessingOfKings:  true,
				GreaterBlessingOfWisdom: 1,
			},
			nil
	}
	return &proto.RaidBuffs{
			PowerWordFortitude:   true,
			MarkOfTheWild:        true,
			StrengthOfEarthTotem: 1,
			WindfuryTotem:        true,
			GraceOfAirTotem:      1,
			LeaderOfThePack:      true,
			BattleShout:          1,
		},
		&proto.PartyBuffs{},
		&proto.Debuffs{
			FaerieFire:          true,
			SunderArmor:         true,
			CurseOfRecklessness: true,
			GiftOfArthas:        true,
		},
		&proto.IndividualBuffs{
			GreaterBlessingOfKings: true,
			GreaterBlessingOfMight: 1,
		},
		nil
}

// BuildPreset builds a full WoWSims BuiltPreset (player, raid/party buffs, debuffs, consumables) from calcRoot.
func (p *InputProfile) BuildPreset(calcRoot string) (*BuiltPreset, error) {
	meta, err := ResolveSpecPreset(p.ClassName, p.SpecKey)
	if err != nil {
		return nil, err
	}

	var player *proto.Player
	var raidBuffs *proto.RaidBuffs
	var partyBuffs *proto.PartyBuffs
	var debuffs *proto.Debuffs

	switch meta.Kind {
	case "apl":
		aplBytes, err := readPresetBytes(calcRoot, meta.Path)
		if err != nil {
			return nil, fmt.Errorf("read APL %s: %w", meta.Path, err)
		}
		rot := &proto.APLRotation{}
		if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(aplBytes, rot); err != nil {
			return nil, fmt.Errorf("unmarshal APL %s: %w", meta.Path, err)
		}
		player = &proto.Player{
			Name:               p.Name,
			Class:              meta.Class,
			Race:               meta.Race,
			TalentsString:      meta.Talents,
			Rotation:           rot,
			DistanceFromTarget: meta.Distance,
			ReactionTimeMs:     150,
			ReactionTimeMaxMs:  350,
		}
		attachDefaultSpecOneof(player, meta)

	case "aplsiml":
		f, err := readSimlPreset(calcRoot, meta.Path)
		if err != nil {
			return nil, fmt.Errorf("load APL SIML %s: %w", meta.Path, err)
		}
		rot, ok := f.Message().(*proto.APLRotation)
		if !ok {
			return nil, fmt.Errorf("APL SIML %s returned %T, expected *proto.APLRotation", meta.Path, f.Message())
		}
		player = &proto.Player{
			Name:               p.Name,
			Class:              meta.Class,
			Race:               meta.Race,
			TalentsString:      meta.Talents,
			Rotation:           rot,
			DistanceFromTarget: meta.Distance,
			ReactionTimeMs:     150,
			ReactionTimeMaxMs:  350,
		}
		attachDefaultSpecOneof(player, meta)

	case "build":
		b, err := readPresetBytes(calcRoot, meta.Path)
		if err != nil {
			return nil, fmt.Errorf("read build %s: %w", meta.Path, err)
		}
		settings := &proto.IndividualSimSettings{}
		if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(b, settings); err != nil {
			return nil, fmt.Errorf("unmarshal build %s: %w", meta.Path, err)
		}
		player = settings.GetPlayer()
		if player == nil {
			return nil, fmt.Errorf("build %s missing player", meta.Path)
		}
		raidBuffs = settings.GetRaidBuffs()
		partyBuffs = settings.GetPartyBuffs()
		debuffs = settings.GetDebuffs()

	case "siml":
		f, err := readSimlPreset(calcRoot, meta.Path)
		if err != nil {
			return nil, fmt.Errorf("load SIML %s: %w", meta.Path, err)
		}
		settings := siml.SettingsOf(f.Message())
		if settings.GetPlayer() == nil {
			return nil, fmt.Errorf("SIML %s did not yield IndividualSimSettings player", meta.Path)
		}
		player = settings.GetPlayer()
		raidBuffs = settings.GetRaidBuffs()
		partyBuffs = settings.GetPartyBuffs()
		debuffs = settings.GetDebuffs()

	default:
		return nil, fmt.Errorf("unknown preset kind %q", meta.Kind)
	}

	if meta.APLPath != "" && (player.Rotation == nil || player.Rotation.Type == proto.APLRotation_TypeSimple) {
		af, err := readSimlPreset(calcRoot, meta.APLPath)
		if err != nil {
			return nil, fmt.Errorf("load APL override %s: %w", meta.APLPath, err)
		}
		rot, ok := af.Message().(*proto.APLRotation)
		if !ok {
			return nil, fmt.Errorf("APL override %s returned %T, expected *proto.APLRotation", meta.APLPath, af.Message())
		}
		player.Rotation = rot
	}

	defRaid, defParty, defDebuffs, defInd, defConsumes := defaultPresetBuffsAndConsumes(meta)
	if raidBuffs == nil {
		raidBuffs = defRaid
	}
	if partyBuffs == nil {
		partyBuffs = defParty
	}
	if debuffs == nil {
		debuffs = defDebuffs
	}
	if player.Buffs == nil {
		player.Buffs = defInd
	}
	if player.Consumables == nil {
		player.Consumables = defConsumes
	}

	if p.Name != "" {
		player.Name = p.Name
	}
	if r := RaceEnum(p.RaceName); r != proto.Race_RaceUnknown {
		player.Race = r
	}
	if p.Talents != "" {
		player.TalentsString = p.Talents
	}
	if len(p.Professions) >= 1 {
		player.Profession1 = ProfessionEnum(p.Professions[0].Name)
		player.Prof1Rank = p.Professions[0].Level
	}
	if len(p.Professions) >= 2 {
		player.Profession2 = ProfessionEnum(p.Professions[1].Name)
		player.Prof2Rank = p.Professions[1].Level
	}

	eqItems := make([]*proto.ItemSpec, 17)
	for i := 0; i < 17; i++ {
		if p.Equipped[i] != nil && p.Equipped[i].ID > 0 {
			eqItems[i] = &proto.ItemSpec{
				Id:      p.Equipped[i].ID,
				Enchant: p.Equipped[i].Enchant,
			}
		} else {
			eqItems[i] = &proto.ItemSpec{}
		}
	}
	player.Equipment = &proto.EquipmentSpec{Items: eqItems}

	bagSpecs := make([]*proto.ItemSpec, 0, len(p.Bags))
	for _, b := range p.Bags {
		if b.ID > 0 {
			bagSpecs = append(bagSpecs, &proto.ItemSpec{
				Id:      b.ID,
				Enchant: b.Enchant,
			})
		}
	}

	return &BuiltPreset{
		Player:     player,
		Meta:       meta,
		RaidBuffs:  raidBuffs,
		PartyBuffs: partyBuffs,
		Debuffs:    debuffs,
		Bags:       bagSpecs,
	}, nil
}

// BuildPlayerProto builds a WoWSims proto.Player + SpecPresetMeta using defaults from calcRoot.
func (p *InputProfile) BuildPlayerProto(calcRoot string) (*proto.Player, SpecPresetMeta, []*proto.ItemSpec, error) {
	bp, err := p.BuildPreset(calcRoot)
	if err != nil {
		return nil, SpecPresetMeta{}, nil, err
	}
	return bp.Player, bp.Meta, bp.Bags, nil
}
