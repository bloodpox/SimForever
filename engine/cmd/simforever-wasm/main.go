//go:build js && wasm

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"strings"
	"sync"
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

var (
	cacheMu          sync.Mutex
	cachedRunID      string
	cachedSess       *analyzer.PreparedSession
	cachedWeightsSig string
)

func init() {
	// Never let WoWSims log.Printf hit syscall.fsCall (os.Stderr) inside browser WASM.
	log.SetOutput(io.Discard)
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

func runAsync(cb js.Value, fn func() string) {
	go func() {
		var out string
		defer func() {
			if rec := recover(); rec != nil {
				out = errJSON(fmt.Sprintf("simulation error: %v", rec))
			}
			cb.Invoke(out)
		}()
		out = fn()
	}()
}

func getCachedSession(runID string) (*analyzer.PreparedSession, error) {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	if cachedSess == nil {
		return nil, fmt.Errorf("no prepared session cached in worker")
	}
	if runID != "" && cachedRunID != runID {
		return nil, fmt.Errorf("cached session mismatch (have %q, want %q)", cachedRunID, runID)
	}
	return cachedSess, nil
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

func jsPrepare(_ js.Value, args []js.Value) any {
	if len(args) < 2 {
		return js.Undefined()
	}
	reqStr := args[0].String()
	cb := args[1]
	runAsync(cb, func() string {
		var req struct {
			RunID       string   `json:"runId"`
			ProfileText string   `json:"profileText"`
			Spec        string   `json:"spec"`
			Encounter   string   `json:"encounter"`
			Mode        string   `json:"mode"`
			Sources     []string `json:"sources"`
			RaidSources []string `json:"raidSources"`
			Iterations  int32    `json:"iterations"`
			Duration    float64  `json:"duration"`
			Seed        int64    `json:"seed"`
		}
		if err := json.Unmarshal([]byte(reqStr), &req); err != nil {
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
		seed := req.Seed
		if seed == 0 {
			seed = 12345
		}

		sess, err := analyzer.PrepareSession(inp, analyzer.Config{
			CalcRoot:    "",
			Mode:        mode,
			Encounter:   req.Encounter,
			Sources:     req.Sources,
			RaidSources: req.RaidSources,
			Iterations:  iterations,
			RandomSeed:  seed,
			Duration:    duration,
		})
		if err != nil {
			return errJSON(err.Error())
		}

		cacheMu.Lock()
		cachedRunID = req.RunID
		cachedSess = sess
		cachedWeightsSig = ""
		cacheMu.Unlock()

		return toJSON(map[string]any{
			"ok":              true,
			"runId":           req.RunID,
			"chunks":          analyzer.BaselineChunkPlan(iterations),
			"weightLaneCount": len(sess.WeightLanes),
			"encounter":       sess.EncMeta,
			"spec":            sess.Meta.Key,
			"refStat":         sess.Meta.RefStatKey,
			"curHit":          sess.CurHit,
			"hitNeeded":       sess.HitNeeded,
			"engine":          engineVersion,
		})
	})
	return js.Undefined()
}

func jsRunBaselineChunk(_ js.Value, args []js.Value) any {
	if len(args) < 2 {
		return js.Undefined()
	}
	reqStr := args[0].String()
	cb := args[1]
	runAsync(cb, func() string {
		var req struct {
			RunID     string `json:"runId"`
			StartIter int32  `json:"startIter"`
			Count     int32  `json:"count"`
		}
		if err := json.Unmarshal([]byte(reqStr), &req); err != nil {
			return errJSON(fmt.Sprintf("invalid JSON: %v", err))
		}
		sess, err := getCachedSession(req.RunID)
		if err != nil {
			return errJSON(err.Error())
		}
		vals, err := analyzer.RunBaselineChunk(sess, req.StartIter, req.Count)
		if err != nil {
			return errJSON(err.Error())
		}
		return toJSON(map[string]any{
			"ok":        true,
			"startIter": req.StartIter,
			"values":    vals,
		})
	})
	return js.Undefined()
}

func jsRunWeightLane(_ js.Value, args []js.Value) any {
	if len(args) < 2 {
		return js.Undefined()
	}
	reqStr := args[0].String()
	cb := args[1]
	runAsync(cb, func() string {
		var req struct {
			RunID   string `json:"runId"`
			LaneIdx int    `json:"laneIdx"`
		}
		if err := json.Unmarshal([]byte(reqStr), &req); err != nil {
			return errJSON(fmt.Sprintf("invalid JSON: %v", err))
		}
		sess, err := getCachedSession(req.RunID)
		if err != nil {
			return errJSON(err.Error())
		}
		out, err := analyzer.RunWeightLane(sess, req.LaneIdx)
		if err != nil {
			return errJSON(err.Error())
		}
		return toJSON(map[string]any{
			"ok":     true,
			"output": out,
		})
	})
	return js.Undefined()
}

func jsFinishWeights(_ js.Value, args []js.Value) any {
	if len(args) < 2 {
		return js.Undefined()
	}
	reqStr := args[0].String()
	cb := args[1]
	runAsync(cb, func() string {
		var req struct {
			RunID   string                      `json:"runId"`
			Outputs []analyzer.WeightLaneOutput `json:"outputs"`
		}
		if err := json.Unmarshal([]byte(reqStr), &req); err != nil {
			return errJSON(fmt.Sprintf("invalid JSON: %v", err))
		}
		sess, err := getCachedSession(req.RunID)
		if err != nil {
			return errJSON(err.Error())
		}
		weights, err := analyzer.FinishWeights(sess, req.Outputs)
		if err != nil {
			return errJSON(err.Error())
		}
		return toJSON(map[string]any{
			"ok":      true,
			"weights": weights,
		})
	})
	return js.Undefined()
}

func ensureUpgradesPlanned(runID string, weights map[string]float64) (*analyzer.PreparedSession, error) {
	sess, err := getCachedSession(runID)
	if err != nil {
		return nil, err
	}
	wb, _ := json.Marshal(weights)
	sig := runID + "|" + string(wb)

	cacheMu.Lock()
	already := cachedWeightsSig == sig && (sess.CandidateGear != nil || sess.CandidateCount == 0 && len(sess.ActiveSources) > 0)
	cacheMu.Unlock()
	if already {
		return sess, nil
	}

	if err := analyzer.PlanUpgrades(sess, weights); err != nil {
		return nil, err
	}
	cacheMu.Lock()
	cachedWeightsSig = sig
	cacheMu.Unlock()
	return sess, nil
}

func jsPlanUpgrades(_ js.Value, args []js.Value) any {
	if len(args) < 2 {
		return js.Undefined()
	}
	reqStr := args[0].String()
	cb := args[1]
	runAsync(cb, func() string {
		var req struct {
			RunID   string             `json:"runId"`
			Weights map[string]float64 `json:"weights"`
		}
		if err := json.Unmarshal([]byte(reqStr), &req); err != nil {
			return errJSON(fmt.Sprintf("invalid JSON: %v", err))
		}
		sess, err := ensureUpgradesPlanned(req.RunID, req.Weights)
		if err != nil {
			return errJSON(err.Error())
		}
		return toJSON(map[string]any{
			"ok":                true,
			"candidateCount":    len(sess.CandidateGear),
			"rawCandidateCount": sess.CandidateCount,
			"sources":           sess.ActiveSources,
			"raidSources":       sess.ActiveRaids,
		})
	})
	return js.Undefined()
}

func jsRunUpgradeCandidate(_ js.Value, args []js.Value) any {
	if len(args) < 2 {
		return js.Undefined()
	}
	reqStr := args[0].String()
	cb := args[1]
	runAsync(cb, func() string {
		var req struct {
			RunID      string             `json:"runId"`
			Weights    map[string]float64 `json:"weights"`
			CandIdx    int                `json:"candIdx"`
			StartIter  int32              `json:"startIter"`
			Count      int32              `json:"count"`
			BaseValues []float64          `json:"baseValues"`
		}
		if err := json.Unmarshal([]byte(reqStr), &req); err != nil {
			return errJSON(fmt.Sprintf("invalid JSON: %v", err))
		}
		sess, err := ensureUpgradesPlanned(req.RunID, req.Weights)
		if err != nil {
			return errJSON(err.Error())
		}
		st, err := analyzer.RunUpgradeCandidate(sess, req.CandIdx, req.StartIter, req.Count, req.BaseValues)
		if err != nil {
			return errJSON(err.Error())
		}
		return toJSON(map[string]any{
			"ok":    true,
			"stats": st,
		})
	})
	return js.Undefined()
}

func jsSelectRefine(_ js.Value, args []js.Value) any {
	if len(args) < 2 {
		return js.Undefined()
	}
	reqStr := args[0].String()
	cb := args[1]
	runAsync(cb, func() string {
		var req struct {
			RunID       string                    `json:"runId"`
			ScreenStats []analyzer.CandidateStats `json:"screenStats"`
			MaxRefine   int                       `json:"maxRefine"`
		}
		if err := json.Unmarshal([]byte(reqStr), &req); err != nil {
			return errJSON(fmt.Sprintf("invalid JSON: %v", err))
		}
		sess, err := getCachedSession(req.RunID)
		if err != nil {
			return errJSON(err.Error())
		}
		indices := analyzer.SelectRefineCandidates(sess, req.ScreenStats, req.MaxRefine)
		return toJSON(map[string]any{
			"ok":      true,
			"indices": indices,
		})
	})
	return js.Undefined()
}

func buildResultJSON(sess *analyzer.PreparedSession, res *analyzer.Result) string {
	inp := sess.Input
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

func jsFinishAnalyze(_ js.Value, args []js.Value) any {
	if len(args) < 2 {
		return js.Undefined()
	}
	reqStr := args[0].String()
	cb := args[1]
	runAsync(cb, func() string {
		var req struct {
			RunID      string                    `json:"runId"`
			BaseValues []float64                 `json:"baseValues"`
			Weights    map[string]float64        `json:"weights"`
			AllStats   []analyzer.CandidateStats `json:"allStats"`
		}
		if err := json.Unmarshal([]byte(reqStr), &req); err != nil {
			return errJSON(fmt.Sprintf("invalid JSON: %v", err))
		}
		sess, err := getCachedSession(req.RunID)
		if err != nil {
			return errJSON(err.Error())
		}
		res, err := analyzer.FinishAnalyze(sess, req.BaseValues, req.Weights, req.AllStats)
		if err != nil {
			return errJSON(err.Error())
		}
		return buildResultJSON(sess, res)
	})
	return js.Undefined()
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
	g.Set("sfDecodeSF1", js.FuncOf(jsDecodeSF1))
	g.Set("sfPrepare", js.FuncOf(jsPrepare))
	g.Set("sfRunBaselineChunk", js.FuncOf(jsRunBaselineChunk))
	g.Set("sfRunWeightLane", js.FuncOf(jsRunWeightLane))
	g.Set("sfFinishWeights", js.FuncOf(jsFinishWeights))
	g.Set("sfPlanUpgrades", js.FuncOf(jsPlanUpgrades))
	g.Set("sfRunUpgradeCandidate", js.FuncOf(jsRunUpgradeCandidate))
	g.Set("sfSelectRefine", js.FuncOf(jsSelectRefine))
	g.Set("sfFinishAnalyze", js.FuncOf(jsFinishAnalyze))
	g.Call("sfWasmReady")
	select {}
}
