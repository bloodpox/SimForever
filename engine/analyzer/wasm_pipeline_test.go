package analyzer

import (
	"math"
	"os"
	"testing"

	"github.com/bloodpox/simpoxx/engine/profile"
	"github.com/bloodpox/simpoxx/engine/spx1"
)

func TestWasmPipelineMatchesAnalyze(t *testing.T) {
	raw, err := os.ReadFile("../testdata/fury_sample.json")
	if err != nil {
		t.Fatalf("read fury_sample.json: %v", err)
	}
	inp, err := profile.Parse(raw)
	if err != nil {
		t.Fatalf("parse fury_sample.json: %v", err)
	}

	cfg := Config{
		CalcRoot:   "../../calculator",
		Mode:       "all",
		Encounter:  "baseline",
		Sources:    []string{"raids"},
		Iterations: 500,
		RandomSeed: 12345,
		Duration:   180,
	}

	ref, err := Analyze(inp, cfg)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}

	inp2, err := profile.Parse(raw)
	if err != nil {
		t.Fatalf("parse fury_sample.json (2): %v", err)
	}
	sess, err := PrepareSession(inp2, cfg)
	if err != nil {
		t.Fatalf("PrepareSession: %v", err)
	}

	// 1. Baseline chunks
	chunks := BaselineChunkPlan(cfg.Iterations)
	var baseValues []float64
	for _, ch := range chunks {
		vals, err := RunBaselineChunk(sess, ch.StartIter, ch.Count)
		if err != nil {
			t.Fatalf("RunBaselineChunk(%d,%d): %v", ch.StartIter, ch.Count, err)
		}
		baseValues = append(baseValues, vals...)
	}
	if len(baseValues) != int(cfg.Iterations) {
		t.Fatalf("expected %d baseline values, got %d", cfg.Iterations, len(baseValues))
	}

	// 2. Weight lanes
	outputs := make([]WeightLaneOutput, 0, len(sess.WeightLanes))
	for i := range sess.WeightLanes {
		out, err := RunWeightLane(sess, i)
		if err != nil {
			t.Fatalf("RunWeightLane(%d): %v", i, err)
		}
		outputs = append(outputs, out)
	}
	weights, err := FinishWeights(sess, outputs)
	if err != nil {
		t.Fatalf("FinishWeights: %v", err)
	}

	// 3. Plan upgrades + Round 1 screen + Round 2 refine
	if err := PlanUpgrades(sess, weights); err != nil {
		t.Fatalf("PlanUpgrades: %v", err)
	}
	if len(sess.CandidateGear) == 0 {
		t.Fatalf("expected non-empty CandidateGear for fury raids")
	}

	screenCount := chunks[0].Count
	screenBase := baseValues[:screenCount]
	screenStats := make([]CandidateStats, 0, len(sess.CandidateGear))
	for idx := range sess.CandidateGear {
		st, err := RunUpgradeCandidate(sess, idx, 0, screenCount, screenBase)
		if err != nil {
			t.Fatalf("RunUpgradeCandidate screen %d: %v", idx, err)
		}
		screenStats = append(screenStats, st)
	}

	allStats := append([]CandidateStats{}, screenStats...)
	if len(chunks) > 1 {
		refineIdxs := SelectRefineCandidates(sess, screenStats, 28)
		for _, idx := range refineIdxs {
			for _, ch := range chunks[1:] {
				end := int(ch.StartIter + ch.Count)
				st, err := RunUpgradeCandidate(sess, idx, ch.StartIter, ch.Count, baseValues[ch.StartIter:end])
				if err != nil {
					t.Fatalf("RunUpgradeCandidate refine %d (%d,%d): %v", idx, ch.StartIter, ch.Count, err)
				}
				allStats = append(allStats, st)
			}
		}
	}

	got, err := FinishAnalyze(sess, baseValues, weights, allStats)
	if err != nil {
		t.Fatalf("FinishAnalyze: %v", err)
	}

	// Parity checks
	dpsRelDiff := math.Abs(got.Payload.DPS-ref.Payload.DPS) / math.Max(1, ref.Payload.DPS)
	if dpsRelDiff > 0.005 {
		t.Fatalf("baseline DPS mismatch: got %.2f vs ref %.2f (rel diff %.4f)", got.Payload.DPS, ref.Payload.DPS, dpsRelDiff)
	}

	if math.Abs(got.Payload.W["ap"]-1.0) > 0.001 {
		t.Fatalf("expected ap=1.0, got %.4f", got.Payload.W["ap"])
	}
	for _, k := range []string{"str", "crit", "hit"} {
		if got.Payload.W[k] <= 0 {
			t.Fatalf("expected positive weight for %s, got %.3f", k, got.Payload.W[k])
		}
		diff := math.Abs(got.Payload.W[k] - ref.Payload.W[k])
		rel := diff / math.Max(0.1, math.Abs(ref.Payload.W[k]))
		if rel > 0.05 && diff > 0.05 {
			t.Fatalf("weight %s diverged: got %.3f vs ref %.3f (diff %.3f, rel %.3f)", k, got.Payload.W[k], ref.Payload.W[k], diff, rel)
		}
	}

	if len(got.Upgrades) == 0 {
		t.Fatalf("expected non-empty upgrades")
	}
	if got.Upgrades[0].Pct <= 0 {
		t.Fatalf("expected positive top upgrade pct, got %.2f%% (%s)", got.Upgrades[0].Pct, got.Upgrades[0].Name)
	}

	decoded, err := spx1.Decode(got.SF1)
	if err != nil {
		t.Fatalf("spx1.Decode(got.SF1): %v", err)
	}
	if decoded.Spec != "fury" || decoded.DPS != got.Payload.DPS {
		t.Fatalf("decoded SF1 mismatch: %+v", decoded)
	}
}
