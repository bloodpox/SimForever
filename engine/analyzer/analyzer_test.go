package analyzer

import (
	"math"
	"testing"

	"github.com/bloodpox/simpoxx/engine/profile"
	"github.com/bloodpox/simpoxx/engine/spx1"
	"github.com/wowsims/forever/sim"
	"github.com/wowsims/forever/sim/core/proto"
)

func init() {
	sim.RegisterAll()
}

func TestAfflictionWarlockSuppressionHit(t *testing.T) {
	// With Suppression 5/5 (18174:5) and zero hit on gear -> 5.0% hit, need +12.0%
	withSupJSON := `{
		"flavor": "forever",
		"name": "SupLock",
		"class": "Warlock",
		"spec": "",
		"race": "Orc",
		"talentSpells": {
			"18174": 5,
			"17810": 5,
			"18271": 5,
			"1316697": 1
		},
		"gear": { "items": [] }
	}`
	inp, err := profile.Parse([]byte(withSupJSON))
	if err != nil {
		t.Fatalf("Parse with suppression: %v", err)
	}
	res, err := Analyze(inp, Config{
		CalcRoot:   "../../calculator",
		Mode:       "weights",
		Iterations: 100,
	})
	if err != nil {
		t.Fatalf("Analyze with suppression: %v", err)
	}
	if res.Payload.Spec != "affliction" {
		t.Fatalf("expected spec 'affliction', got %q", res.Payload.Spec)
	}
	if math.Abs(res.Payload.Caps.CurHit-5.0) > 0.01 {
		t.Fatalf("expected curHit=5.0 with Suppression 5/5, got %.2f", res.Payload.Caps.CurHit)
	}
	if math.Abs(res.Payload.Caps.HitNeeded-12.0) > 0.01 {
		t.Fatalf("expected hitNeeded=12.0 with Suppression 5/5, got %.2f", res.Payload.Caps.HitNeeded)
	}

	// Without Suppression -> 0.0% hit, need +17.0%
	noSupJSON := `{
		"flavor": "forever",
		"name": "NoSupLock",
		"class": "Warlock",
		"spec": "",
		"race": "Orc",
		"talentSpells": {
			"17810": 5,
			"18271": 5,
			"1316697": 1
		},
		"gear": { "items": [] }
	}`
	inp2, err := profile.Parse([]byte(noSupJSON))
	if err != nil {
		t.Fatalf("Parse without suppression: %v", err)
	}
	res2, err := Analyze(inp2, Config{
		CalcRoot:   "../../calculator",
		Mode:       "weights",
		Iterations: 100,
	})
	if err != nil {
		t.Fatalf("Analyze without suppression: %v", err)
	}
	if math.Abs(res2.Payload.Caps.CurHit-0.0) > 0.01 {
		t.Fatalf("expected curHit=0.0 without Suppression, got %.2f", res2.Payload.Caps.CurHit)
	}
	if math.Abs(res2.Payload.Caps.HitNeeded-17.0) > 0.01 {
		t.Fatalf("expected hitNeeded=17.0 without Suppression, got %.2f", res2.Payload.Caps.HitNeeded)
	}
}

func TestWarriorFuryAndDruidFeralCatPresetsRunCleanly(t *testing.T) {
	furyJSON := `{
		"flavor": "forever",
		"name": "FuryTest",
		"class": "Warrior",
		"spec": "fury",
		"race": "Orc",
		"gear": { "items": [
			{"id":12640},{},{},{},{},{},{},{},{},{},{},{},{},{},{"id":17068},{"id":17068},{}
		] }
	}`
	inp, err := profile.Parse([]byte(furyJSON))
	if err != nil {
		t.Fatalf("Parse fury: %v", err)
	}
	res, err := Analyze(inp, Config{CalcRoot: "../../calculator", Mode: "weights", Iterations: 100})
	if err != nil {
		t.Fatalf("Analyze fury: %v", err)
	}
	if res.Payload.DPS <= 0 {
		t.Fatalf("expected positive Fury DPS, got %.1f", res.Payload.DPS)
	}

	catJSON := `{
		"flavor": "forever",
		"name": "CatTest",
		"class": "Druid",
		"spec": "feralcat",
		"race": "NightElf",
		"gear": { "items": [
			{"id":8345},{},{},{},{},{},{},{},{},{},{},{},{},{},{"id":9449},{},{}
		] }
	}`
	inp2, err := profile.Parse([]byte(catJSON))
	if err != nil {
		t.Fatalf("Parse feralcat: %v", err)
	}
	res2, err := Analyze(inp2, Config{CalcRoot: "../../calculator", Mode: "weights", Iterations: 100})
	if err != nil {
		t.Fatalf("Analyze feralcat: %v", err)
	}
	if res2.Payload.Spec != "feralcat" || res2.Payload.DPS <= 0 {
		t.Fatalf("expected positive feralcat DPS, got spec=%q dps=%.1f", res2.Payload.Spec, res2.Payload.DPS)
	}
}

func TestRetributionPaladinAndHunterMMWeights(t *testing.T) {
	retJSON := `{
		"flavor": "forever",
		"name": "RetTest",
		"class": "Paladin",
		"spec": "retribution",
		"race": "Human",
		"gear": { "items": [
			{"id":12640},{},{},{},{},{},{},{},{},{},{},{},{},{},{"id":278661},{},{}
		] }
	}`
	inp, err := profile.Parse([]byte(retJSON))
	if err != nil {
		t.Fatalf("Parse retribution: %v", err)
	}
	res, err := Analyze(inp, Config{CalcRoot: "../../calculator", Mode: "weights", Iterations: 100})
	if err != nil {
		t.Fatalf("Analyze retribution: %v", err)
	}
	if res.Payload.DPS <= 0 {
		t.Fatalf("expected positive Retribution DPS, got %.1f", res.Payload.DPS)
	}
	if len(res.Payload.W) < 3 {
		t.Fatalf("expected >=3 Retribution weights, got %v", res.Payload.W)
	}

	mmJSON := `{
		"flavor": "forever",
		"name": "HunterTest",
		"class": "Hunter",
		"spec": "mm",
		"race": "Orc",
		"gear": { "items": [
			{},{},{},{},{},{},{},{},{},{},{},{},{},{},{"id":278614},{},{"id":278666}
		] }
	}`
	inp2, err := profile.Parse([]byte(mmJSON))
	if err != nil {
		t.Fatalf("Parse mm: %v", err)
	}
	res2, err := Analyze(inp2, Config{CalcRoot: "../../calculator", Mode: "weights", Iterations: 100})
	if err != nil {
		t.Fatalf("Analyze mm: %v", err)
	}
	if res2.Payload.DPS <= 0 {
		t.Fatalf("expected positive MM Hunter DPS, got %.1f", res2.Payload.DPS)
	}
	if res2.Payload.Ref != "rap" {
		t.Fatalf("expected MM Hunter ref='rap', got %q", res2.Payload.Ref)
	}
	if len(res2.Payload.W) < 3 {
		t.Fatalf("expected >=3 MM Hunter weights, got %v", res2.Payload.W)
	}
}

func TestRogueSpecsAndHunterSVWeaveAndWarriorOptions(t *testing.T) {
	// Verify Warrior Fury preset options from WoWSims defaults.
	wInp, err := profile.Parse([]byte(`{
		"flavor": "forever",
		"name": "FuryOpts",
		"class": "Warrior",
		"spec": "fury",
		"race": "Orc",
		"gear": { "items": [] }
	}`))
	if err != nil {
		t.Fatalf("Parse warrior fury: %v", err)
	}
	bp, err := wInp.BuildPreset("../../calculator")
	if err != nil {
		t.Fatalf("BuildPreset warrior fury: %v", err)
	}
	co := bp.Player.GetDpsWarrior().GetOptions().GetClassOptions()
	if co == nil {
		t.Fatalf("expected DpsWarrior ClassOptions to be set")
	}
	if co.StartingRage != 50 {
		t.Fatalf("expected StartingRage=50, got %.1f", co.StartingRage)
	}
	if co.DefaultStance != proto.WarriorStance_WarriorStanceBerserker {
		t.Fatalf("expected DefaultStance=Berserker, got %v", co.DefaultStance)
	}
	if co.QueueDelay != 250 {
		t.Fatalf("expected QueueDelay=250, got %d", co.QueueDelay)
	}
	if !co.UseBattleShout || !co.StanceSnapshot {
		t.Fatalf("expected UseBattleShout=true and StanceSnapshot=true, got %v / %v", co.UseBattleShout, co.StanceSnapshot)
	}
	if bp.Player.DistanceFromTarget != 25 {
		t.Fatalf("expected DistanceFromTarget=25, got %.1f", bp.Player.DistanceFromTarget)
	}

	// Verify all three Rogue specs simulate positive DPS and valid stat weights.
	for _, spec := range []string{"combat", "assassination", "subtlety"} {
		rogueJSON := `{
			"flavor": "forever",
			"name": "RogueTest",
			"class": "Rogue",
			"spec": "` + spec + `",
			"race": "Human",
			"gear": { "items": [
				{},{},{},{},{},{},{},{},{},{},{},{},{},{},{"id":278614},{"id":278614},{}
			] }
		}`
		rInp, err := profile.Parse([]byte(rogueJSON))
		if err != nil {
			t.Fatalf("Parse rogue %s: %v", spec, err)
		}
		res, err := Analyze(rInp, Config{CalcRoot: "../../calculator", Mode: "weights", Iterations: 100})
		if err != nil {
			t.Fatalf("Analyze rogue %s: %v", spec, err)
		}
		if res.Payload.Spec != spec {
			t.Fatalf("expected rogue spec %q, got %q", spec, res.Payload.Spec)
		}
		if res.Payload.DPS <= 0 {
			t.Fatalf("expected positive rogue %s DPS, got %.1f", spec, res.Payload.DPS)
		}
		if len(res.Payload.W) < 3 {
			t.Fatalf("expected >=3 rogue %s weights, got %v", spec, res.Payload.W)
		}
	}

	// Verify Hunter Survival melee-weave preset simulates positive DPS and rap weights.
	svJSON := `{
		"flavor": "forever",
		"name": "SvWeaveTest",
		"class": "Hunter",
		"spec": "sv",
		"race": "Orc",
		"gear": { "items": [
			{},{},{},{},{},{},{},{},{},{},{},{},{},{},{"id":278614},{},{"id":278666}
		] }
	}`
	svInp, err := profile.Parse([]byte(svJSON))
	if err != nil {
		t.Fatalf("Parse hunter sv: %v", err)
	}
	svRes, err := Analyze(svInp, Config{CalcRoot: "../../calculator", Mode: "weights", Iterations: 100})
	if err != nil {
		t.Fatalf("Analyze hunter sv: %v", err)
	}
	if svRes.Payload.Spec != "sv" || svRes.Payload.DPS <= 0 {
		t.Fatalf("expected positive hunter sv DPS, got spec=%q dps=%.1f", svRes.Payload.Spec, svRes.Payload.DPS)
	}
	if svRes.Payload.Ref != "rap" {
		t.Fatalf("expected hunter sv ref='rap', got %q", svRes.Payload.Ref)
	}
	if len(svRes.Payload.W) < 3 {
		t.Fatalf("expected >=3 hunter sv weights, got %v", svRes.Payload.W)
	}
}

func TestEncounterProfilesRunFullPipeline(t *testing.T) {
	furyJSON := `{
		"flavor": "forever",
		"name": "EncounterWarrior",
		"class": "Warrior",
		"spec": "fury",
		"race": "Orc",
		"gear": { "items": [
			{"id":12640},{},{},{},{},{},{},{},{},{},{},{},{},{},{"id":17068},{"id":17068},{}
		] }
	}`
	inp, err := profile.Parse([]byte(furyJSON))
	if err != nil {
		t.Fatalf("Parse fury: %v", err)
	}

	encIDs := []string{"baseline", "wild_king", "council", "elder_minderel"}
	dpsByEnc := make(map[string]float64, len(encIDs))

	for _, encID := range encIDs {
		res, err := Analyze(inp, Config{
			CalcRoot:   "../../calculator",
			Mode:       "all",
			Encounter:  encID,
			Sources:    []string{"raids"},
			Iterations: 100,
		})
		if err != nil {
			t.Fatalf("Analyze encounter %s: %v", encID, err)
		}
		if res.Payload.DPS <= 0 {
			t.Fatalf("encounter %s: expected positive DPS, got %.1f", encID, res.Payload.DPS)
		}
		if res.Payload.Enc != encID {
			t.Fatalf("encounter %s: expected Payload.Enc=%q, got %q", encID, encID, res.Payload.Enc)
		}
		if len(res.Payload.W) < 3 {
			t.Fatalf("encounter %s: expected >=3 weights, got %v", encID, res.Payload.W)
		}
		if len(res.Upgrades) == 0 {
			t.Fatalf("encounter %s: expected raid upgrades to be evaluated", encID)
		}
		decoded, err := spx1.Decode(res.SF1)
		if err != nil {
			t.Fatalf("encounter %s: spx1.Decode failed: %v", encID, err)
		}
		if decoded.Enc != encID {
			t.Fatalf("encounter %s: decoded Enc=%q, want %q", encID, decoded.Enc, encID)
		}
		dpsByEnc[encID] = res.Payload.DPS
		t.Logf("Encounter %-15s -> DPS=%.1f, weights=%d, upgrades=%d, defaultDur=%.0fs", encID, res.Payload.DPS, len(res.Payload.W), len(res.Upgrades), res.Encounter.DefaultDuration)
	}

	if dpsByEnc["council"] <= dpsByEnc["baseline"] {
		t.Fatalf("expected council DPS (%.1f) > baseline DPS (%.1f)", dpsByEnc["council"], dpsByEnc["baseline"])
	}
	if dpsByEnc["elder_minderel"] <= dpsByEnc["baseline"] {
		t.Fatalf("expected elder_minderel DPS (%.1f) > baseline DPS (%.1f)", dpsByEnc["elder_minderel"], dpsByEnc["baseline"])
	}
}

func TestEmbeddedPresetsWorkWithoutCalcRoot(t *testing.T) {
	for _, tc := range []struct {
		cls, spec string
	}{
		{"Warrior", "fury"},
		{"Warlock", "affliction"},
		{"Hunter", "sv"},
		{"Paladin", "retribution"},
		{"Druid", "feralcat"},
	} {
		raw := `{"flavor":"forever","name":"WasmTest","class":"` + tc.cls + `","spec":"` + tc.spec + `","gear":{"items":[]}}`
		inp, err := profile.Parse([]byte(raw))
		if err != nil {
			t.Fatalf("Parse %s/%s: %v", tc.cls, tc.spec, err)
		}
		res, err := Analyze(inp, Config{CalcRoot: "", Mode: "weights", Iterations: 100})
		if err != nil {
			t.Fatalf("Analyze embedded %s/%s: %v", tc.cls, tc.spec, err)
		}
		if res.Payload.DPS < 0 || len(res.Payload.W) == 0 {
			t.Fatalf("unexpected embedded result for %s/%s: dps=%.1f w=%v", tc.cls, tc.spec, res.Payload.DPS, res.Payload.W)
		}
	}
}
