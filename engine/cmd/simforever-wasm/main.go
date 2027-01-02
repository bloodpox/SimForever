//go:build js && wasm

package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"syscall/js"

	"github.com/bloodpox/simpoxx/engine/analyzer"
	"github.com/bloodpox/simpoxx/engine/catalog"
	"github.com/bloodpox/simpoxx/engine/presetsdata"
	"github.com/bloodpox/simpoxx/engine/profile"
	"github.com/bloodpox/simpoxx/engine/spx1"
	"github.com/wowsims/forever/sim"
	"github.com/wowsims/forever/sim/core"
)

const engineVersion = "wowsims-forever@b13a5478e9"

var supportedSpecs = map[string][]string{
	"warrior": {"fury", "arms", "protwarrior"},
	"paladin": {"retribution", "protpaladin"},
	"hunter":  {"bm", "mm", "sv"},
	"rogue":   {"combat", "assassination", "subtlety"},
	"priest":  {"shadow"},
	"shaman":  {"enhancement", "elemental"},
	"mage":    {"fire", "arcane", "frost"},
	"warlock": {"destruction", "affliction", "demonology"},
	"druid":   {"balance", "feralcat", "feralbear"},
}

type equippedSlotMeta struct {
	Slot    int32 `json:"slot"`
	ID      int32 `json:"id"`
	Enchant int32 `json:"enchant,omitempty"`
}

func init() {
	core.SetRunningInWasm()
	sim.RegisterAll()
}

func toJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf(`{"ok":false,"error":%q}`, err.Error())
	}
	return string(b)
}

func errJSON(msg string) string {
	return toJSON(map[string]any{"ok": false, "error": msg})
}

func jsHealth(_ js.Value, _ []js.Value) any {
	return toJSON(map[string]any{
		"ok":         true,
		"engine":     engineVersion,
		"mode":       "wasm",
		"specs":      supportedSpecs,
		"encounters": analyzer.ListEncounters(),
	})
}

func jsSample(_ js.Value, args []js.Value) any {
	format := "json"
	if len(args) > 0 {
		if f := strings.ToLower(strings.TrimSpace(args[0].String())); f != "" {
			format = f
		}
	}
	var file string
	switch format {
	case "json":
		file = "testdata/fury_sample.json"
	case "simc":
		file = "testdata/fury_sample.simc"
	default:
		return errJSON("format must be 'json' or 'simc'")
	}
	raw, err := presetsdata.FS.ReadFile(file)
	if err != nil {
		return errJSON(fmt.Sprintf("read embedded sample %s: %v", file, err))
	}
	return toJSON(map[string]any{
		"ok":          true,
		"format":      format,
		"profileText": string(raw),
	})
}

func jsInspect(_ js.Value, args []js.Value) any {
	if len(args) == 0 {
		return errJSON("request JSON required")
	}
	var req struct {
		ProfileText string `json:"profileText"`
	}
	if err := json.Unmarshal([]byte(args[0].String()), &req); err != nil {
		return errJSON(fmt.Sprintf("invalid JSON: %v", err))
	}
	if strings.TrimSpace(req.ProfileText) == "" {
		return errJSON("profileText is required")
	}
	inp, err := profile.Parse([]byte(req.ProfileText))
	if err != nil {
		return errJSON(fmt.Sprintf("parse profile: %v", err))
	}
	eqCount := 0
	for i := 0; i < 17; i++ {
		if inp.Equipped[i] != nil && inp.Equipped[i].ID > 0 {
			eqCount++
		}
	}
	return toJSON(map[string]any{
		"ok":               true,
		"name":             inp.Name,
		"class":            inp.ClassName,
		"race":             inp.RaceName,
		"spec":             inp.SpecKey,
		"talents":          inp.Talents,
		"treePoints":       inp.TreePoints,
		"treeNames":        profile.TreeNamesForClass(inp.ClassName),
		"allocatedTalents": inp.AllocatedTalents,
		"talentCount":      inp.TalentCount,
		"equippedCount":    eqCount,
	})
}

func jsAnalyze(_ js.Value, args []js.Value) (ret any) {
	defer func() {
		if rec := recover(); rec != nil {
			ret = errJSON(fmt.Sprintf("simulation error: %v", rec))
		}
	}()
	if len(args) == 0 {
		return errJSON("request JSON required")
	}
	var req struct {
		ProfileText string   `json:"profileText"`
		Spec        string   `json:"spec"`
		Encounter   string   `json:"encounter"`
		Mode        string   `json:"mode"`
		Sources     []string `json:"sources"`
		RaidSources []string `json:"raidSources"`
		Iterations  int32    `json:"iterations"`
		Duration    float64  `json:"duration"`
	}
	if err := json.Unmarshal([]byte(args[0].String()), &req); err != nil {
		return errJSON(fmt.Sprintf("invalid JSON: %v", err))
	}
	if strings.TrimSpace(req.ProfileText) == "" {
		return errJSON("profileText is required")
	}
	inp, err := profile.Parse([]byte(req.ProfileText))
	if err != nil {
		return errJSON(fmt.Sprintf("parse profile: %v", err))
	}
	if strings.TrimSpace(req.Spec) != "" {
		inp.SpecKey = strings.TrimSpace(req.Spec)
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = "all"
	}
	iterations := req.Iterations
	if iterations <= 0 {
		iterations = 1000
	}
	if iterations > 10000 {
		iterations = 10000
	}
	duration := req.Duration
	if duration > 1800 {
		duration = 1800
	}

	res, err := analyzer.Analyze(inp, analyzer.Config{
		CalcRoot:    "",
		Mode:        mode,
		Encounter:   req.Encounter,
		Sources:     req.Sources,
		RaidSources: req.RaidSources,
		Iterations:  iterations,
		Duration:    duration,
	})
	if err != nil {
		return errJSON(err.Error())
	}

	items := map[string]catalog.ItemInfo{}
	equipped := make([]equippedSlotMeta, 0, 17)
	for slot := int32(0); slot < 17; slot++ {
		if inp.Equipped[slot] != nil && inp.Equipped[slot].ID > 0 {
			id := inp.Equipped[slot].ID
			equipped = append(equipped, equippedSlotMeta{
				Slot:    slot,
				ID:      id,
				Enchant: inp.Equipped[slot].Enchant,
			})
			key := fmt.Sprintf("%d", id)
			if _, ok := items[key]; !ok {
				items[key] = catalog.Lookup(id)
			}
		} else {
			equipped = append(equipped, equippedSlotMeta{Slot: slot, ID: 0})
		}
	}
	for _, up := range res.Upgrades {
		key := fmt.Sprintf("%d", up.ID)
		if _, ok := items[key]; !ok {
			items[key] = catalog.Lookup(up.ID)
		}
	}
	for _, det := range res.Details {
		for _, id := range []int32{det.ItemID, det.ReplacesID, det.MovedID} {
			if id <= 0 {
				continue
			}
			key := fmt.Sprintf("%d", id)
			if _, ok := items[key]; !ok {
				items[key] = catalog.Lookup(id)
			}
		}
	}

	return toJSON(map[string]any{
		"ok":             true,
		"payload":        res.Payload,
		"sf1":            res.SF1,
		"spx1":           res.SPX1,
		"encounter":      res.Encounter,
		"upgrades":       res.Upgrades,
		"details":        res.Details,
		"sources":        res.Sources,
		"raidSources":    res.RaidSources,
		"candidateCount": res.CandidateCount,
		"equipped":       equipped,
		"items":          items,
	})
}

func jsDecodeSF1(_ js.Value, args []js.Value) any {
	if len(args) == 0 {
		return errJSON("request JSON required")
	}
	var req struct {
		SF1  string `json:"sf1"`
		SPX1 string `json:"spx1"`
	}
	if err := json.Unmarshal([]byte(args[0].String()), &req); err != nil {
		return errJSON(fmt.Sprintf("invalid JSON: %v", err))
	}
	rawStr := req.SF1
	if strings.TrimSpace(rawStr) == "" {
		rawStr = req.SPX1
	}
	payload, err := spx1.Decode(rawStr)
	if err != nil {
		return errJSON(err.Error())
	}
	items := map[string]catalog.ItemInfo{}
	for _, up := range payload.Up {
		key := fmt.Sprintf("%d", up.ID)
		if _, ok := items[key]; !ok {
			items[key] = catalog.Lookup(up.ID)
		}
	}
	return toJSON(map[string]any{
		"ok":      true,
		"payload": payload,
		"items":   items,
	})
}

func main() {
	g := js.Global()
	g.Set("sfHealth", js.FuncOf(jsHealth))
	g.Set("sfSample", js.FuncOf(jsSample))
	g.Set("sfInspect", js.FuncOf(jsInspect))
	g.Set("sfAnalyze", js.FuncOf(jsAnalyze))
	g.Set("sfDecodeSF1", js.FuncOf(jsDecodeSF1))
	g.Call("sfWasmReady")
	select {}
}
