package profile

import "testing"

func TestParseSimCWithBags(t *testing.T) {
	simc := `
warrior="Bloodpox"
level=60
race=orc
spec=fury
talents=30303213102-050530035122100231

head=,id=12640,enchant_id=2543
main_hand=,id=17068,enchant_id=1900

### Gear from Bags
# head=,id=278488
# off_hand=,id=22384,enchant_id=1900
`
	p, err := Parse([]byte(simc))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if p.ClassName != "warrior" || p.SpecKey != "fury" || p.Name != "Bloodpox" {
		t.Fatalf("unexpected header: %+v", p)
	}
	if p.Equipped[0] == nil || p.Equipped[0].ID != 12640 || p.Equipped[0].Enchant != 2543 {
		t.Fatalf("unexpected head: %+v", p.Equipped[0])
	}
	if len(p.Bags) != 2 || p.Bags[0].ID != 278488 || p.Bags[1].ID != 22384 {
		t.Fatalf("unexpected bags: %+v", p.Bags)
	}
}

func TestParseJSONWithBags(t *testing.T) {
	raw := `{
		"flavor": "forever",
		"name": "Tester",
		"class": "Mage",
		"spec": "fire",
		"race": "Gnome",
		"gear": { "items": [ { "id": 278615, "enchant": 2544 } ] },
		"bags": [ { "id": 19325 } ]
	}`
	p, err := Parse([]byte(raw))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if p.ClassName != "mage" || p.SpecKey != "fire" || len(p.Bags) != 1 || p.Bags[0].ID != 19325 {
		t.Fatalf("unexpected parsed JSON: %+v", p)
	}
}

func TestParseJSONEmptySlotVariants(t *testing.T) {
	variants := []string{`[]`, `null`, `{}`, `{"id":0}`}
	for _, slot15 := range variants {
		raw := `{
			"flavor": "forever",
			"name": "TwoHander",
			"class": "Warrior",
			"spec": "arms",
			"race": "Orc",
			"gear": { "items": [
				{"id":12640},{},{},{},{},{},{},{},{},{},{},{},{},{},{"id":17076},` + slot15 + `,{}
			] }
		}`
		p, err := Parse([]byte(raw))
		if err != nil {
			t.Fatalf("Parse failed for slot 15 = %s: %v", slot15, err)
		}
		if p.Equipped[14] == nil || p.Equipped[14].ID != 17076 {
			t.Fatalf("expected main hand 17076 for slot 15 = %s, got %+v", slot15, p.Equipped[14])
		}
		if p.Equipped[15] != nil {
			t.Fatalf("expected nil off hand for slot 15 = %s, got %+v", slot15, p.Equipped[15])
		}
	}
}

func TestParseJSONTalentSpellsAfflictionWarlock(t *testing.T) {
	raw := `{
		"flavor": "forever",
		"name": "AffLock",
		"class": "Warlock",
		"spec": "",
		"race": "Orc",
		"talentSpells": {
			"18174": 5,
			"17810": 5,
			"1310949": 5,
			"18271": 5,
			"1316697": 1,
			"17793": 5
		},
		"gear": { "items": [] }
	}`
	p, err := Parse([]byte(raw))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if p.SpecKey != "affliction" {
		t.Fatalf("expected inferred spec 'affliction', got %q", p.SpecKey)
	}
	if p.TreePoints != [3]int{21, 0, 5} {
		t.Fatalf("expected tree points [21 0 5], got %v", p.TreePoints)
	}
	if len(p.Talents) == 0 {
		t.Fatalf("expected non-empty talents string")
	}
	aff := p.Talents[:17]
	if aff[1] != '5' {
		t.Fatalf("expected Suppression (index 1) = '5', got talents=%q", p.Talents)
	}
	if aff[16] != '1' {
		t.Fatalf("expected Wrack (index 16) = '1', got talents=%q", p.Talents)
	}
}

func TestParseJSONTalentDefinitionsAndAllocatedTalents(t *testing.T) {
	raw := `{
		"flavor": "forever",
		"name": "DefLock",
		"class": "Warlock",
		"spec": "",
		"race": "Orc",
		"talentDefinitions": {
			"135456": 5,
			"135455": 5
		},
		"talentSpells": {
			"18178": 5,
			"99999": 5
		},
		"allocatedTalents": [
			{ "name": "Suppression", "tree": "Affliction", "points": 5, "maxPoints": 5, "definitionId": 135456, "spellId": 18178 },
			{ "name": "Improved Corruption", "tree": "Affliction", "points": 5, "maxPoints": 5, "definitionId": 135455, "spellId": 99999 },
			{ "name": "Wrack", "tree": "Affliction", "points": 1, "maxPoints": 1, "spellId": 1316697 },
			{ "name": "Improved Shadow Bolt", "tree": "Destruction", "points": 5, "maxPoints": 5, "spellId": 17793 }
		],
		"gear": { "items": [] }
	}`
	p, err := Parse([]byte(raw))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if p.SpecKey != "affliction" {
		t.Fatalf("expected spec 'affliction', got %q", p.SpecKey)
	}
	if p.TreePoints != [3]int{11, 0, 5} {
		t.Fatalf("expected treePoints [11 0 5], got %v", p.TreePoints)
	}
	if len(p.AllocatedTalents) != 4 {
		t.Fatalf("expected 4 allocatedTalents, got %d (%+v)", len(p.AllocatedTalents), p.AllocatedTalents)
	}
	if p.AllocatedTalents[0].Name != "Suppression" || p.AllocatedTalents[0].Points != 5 {
		t.Fatalf("unexpected first allocated talent: %+v", p.AllocatedTalents[0])
	}
}
