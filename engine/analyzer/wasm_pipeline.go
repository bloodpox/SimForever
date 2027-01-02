package analyzer

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"time"

	"github.com/bloodpox/simpoxx/engine/catalog"
	"github.com/bloodpox/simpoxx/engine/profile"
	"github.com/bloodpox/simpoxx/engine/spx1"
	"github.com/wowsims/forever/sim/core"
	"github.com/wowsims/forever/sim/core/bulk"
	"github.com/wowsims/forever/sim/core/proto"
	"github.com/wowsims/forever/sim/core/rounds"
	googleProto "google.golang.org/protobuf/proto"
)

// IterChunk describes a contiguous iteration window [StartIter, StartIter+Count).
type IterChunk struct {
	StartIter int32 `json:"startIter"`
	Count     int32 `json:"count"`
}

// WeightLaneRef maps a flattened stat-weight lane index back to its StatSimRequests entry.
type WeightLaneRef struct {
	LaneIdx int  `json:"laneIdx"`
	StatIdx int  `json:"statIdx"` // -1 for baseline lane (0)
	IsLow   bool `json:"isLow"`
}

// WeightLaneOutput stores per-iteration metric vectors returned by one synchronous weight lane.
type WeightLaneOutput struct {
	LaneIdx       int       `json:"laneIdx"`
	Dps           []float64 `json:"dps"`
	Hps           []float64 `json:"hps,omitempty"`
	Tps           []float64 `json:"tps,omitempty"`
	Dtps          []float64 `json:"dtps,omitempty"`
	Tmi           []float64 `json:"tmi,omitempty"`
	ChanceOfDeath float64   `json:"chanceOfDeath,omitempty"`
}

// SumsJSON is a JSON-serializable mirror of rounds.Sums.
type SumsJSON struct {
	N     int32   `json:"n"`
	Sum   float64 `json:"sum"`
	SumSq float64 `json:"sumSq"`
}

// CandidateStats accumulates candidate DPS and paired-vs-baseline DPS difference sums.
type CandidateStats struct {
	CandIdx int      `json:"candIdx"`
	Cand    SumsJSON `json:"cand"`
	Diff    SumsJSON `json:"diff"`
}

// PreparedSession caches resolved WoWSims request objects across chunked WASM worker calls.
type PreparedSession struct {
	Input          *profile.InputProfile
	Cfg            Config
	Seed           int64
	Meta           profile.SpecPresetMeta
	Player         *proto.Player
	Raid           *proto.Raid
	Encounter      *proto.Encounter
	EncMeta        EncounterMeta
	BaseReq        *proto.RaidSimRequest
	CurHit         float64
	HitNeeded      float64
	WeightData     *proto.StatWeightRequestsData
	WeightLanes    []*proto.RaidSimRequest
	WeightLaneMap  []WeightLaneRef
	CandidateGear  []*proto.EquipmentSpec
	CandidateIDs   map[int32]bool
	ActiveSources  []string
	ActiveRaids    []string
	CandidateCount int
}

// PrepareSession builds the raid, encounter, hit-cap snapshot, and stat-weight lane list without running any sims.
func PrepareSession(inp *profile.InputProfile, cfg Config) (*PreparedSession, error) {
	if cfg.Mode == "" {
		cfg.Mode = "all"
	}
	if cfg.Iterations <= 0 {
		cfg.Iterations = 1000
	}
	if cfg.RandomSeed == 0 {
		cfg.RandomSeed = 12345
	}

	preset, err := inp.BuildPreset(cfg.CalcRoot)
	if err != nil {
		return nil, err
	}
	player := preset.Player
	meta := preset.Meta
	raidBuffs := preset.RaidBuffs
	partyBuffs := preset.PartyBuffs
	debuffs := preset.Debuffs
	if raidBuffs == nil || partyBuffs == nil || debuffs == nil {
		defR, defP, defD := defaultRaidBuffs(meta.IsCaster)
		if raidBuffs == nil {
			raidBuffs = defR
		}
		if partyBuffs == nil {
			partyBuffs = defP
		}
		if debuffs == nil {
			debuffs = defD
		}
	}

	encounter, encMeta, err := BuildEncounter(cfg.Encounter, cfg.Duration)
	if err != nil {
		return nil, err
	}
	raid := core.SinglePlayerRaidProto(player, partyBuffs, raidBuffs, debuffs)
	for len(raid.Parties) < 5 {
		raid.Parties = append(raid.Parties, &proto.Party{})
	}
	simOpts := &proto.SimOptions{
		Iterations: cfg.Iterations,
		RandomSeed: cfg.RandomSeed,
	}

	csRes := core.ComputeStats(&proto.ComputeStatsRequest{
		Raid:      raid,
		Encounter: encounter,
	})
	if csRes.GetErrorResult() != "" {
		return nil, fmt.Errorf("ComputeStats error: %s", csRes.ErrorResult)
	}
	var curHit float64
	if ps := csRes.GetRaidStats().GetParties(); len(ps) > 0 && len(ps[0].GetPlayers()) > 0 {
		curHit = effectiveHitPercent(ps[0].Players[0].GetFinalStats(), meta)
	}
	activeCap := ForeverMeleeHitCap
	if meta.IsCaster {
		activeCap = ForeverSpellHitCap
	}
	hitNeeded := math.Max(0, activeCap-curHit)

	baseReq := &proto.RaidSimRequest{
		Raid:       raid,
		Encounter:  encounter,
		SimOptions: simOpts,
		Type:       proto.SimType_SimTypeIndividual,
	}

	sess := &PreparedSession{
		Input:     inp,
		Cfg:       cfg,
		Seed:      cfg.RandomSeed,
		Meta:      meta,
		Player:    player,
		Raid:      raid,
		Encounter: encounter,
		EncMeta:   encMeta,
		BaseReq:   baseReq,
		CurHit:    curHit,
		HitNeeded: hitNeeded,
	}

	if cfg.Mode == "all" || cfg.Mode == "weights" {
		// Clone player, raid, and simOpts because StatWeightRequests mutates SimOptions (halving Iterations, etc.).
		swOpts := googleProto.Clone(simOpts).(*proto.SimOptions)
		swPlayer := googleProto.Clone(player).(*proto.Player)
		swRaid := googleProto.Clone(raid).(*proto.Raid)
		swReq := buildStatWeightRequest(swPlayer, meta, raidBuffs, partyBuffs, debuffs, encounter, swRaid, swOpts)
		swData := core.StatWeightRequests(swReq)
		if swData.GetError().GetMessage() != "" {
			return nil, fmt.Errorf("StatWeightRequests error: %s", swData.Error.Message)
		}
		sess.WeightData = swData
		sess.WeightLanes = append(sess.WeightLanes, swData.BaseRequest)
		sess.WeightLaneMap = append(sess.WeightLaneMap, WeightLaneRef{
			LaneIdx: 0,
			StatIdx: -1,
			IsLow:   false,
		})
		for i, sr := range swData.StatSimRequests {
			if sr.RequestLow != nil {
				idx := len(sess.WeightLanes)
				sess.WeightLanes = append(sess.WeightLanes, sr.RequestLow)
				sess.WeightLaneMap = append(sess.WeightLaneMap, WeightLaneRef{
					LaneIdx: idx,
					StatIdx: i,
					IsLow:   true,
				})
			}
			if sr.RequestHigh != nil {
				idx := len(sess.WeightLanes)
				sess.WeightLanes = append(sess.WeightLanes, sr.RequestHigh)
				sess.WeightLaneMap = append(sess.WeightLaneMap, WeightLaneRef{
					LaneIdx: idx,
					StatIdx: i,
					IsLow:   false,
				})
			}
		}
	}

	return sess, nil
}

// BaselineChunkPlan splits total iterations into chunk 0 (<=120 for Round 1 pairing) and balanced <=220 chunks thereafter.
func BaselineChunkPlan(iterations int32) []IterChunk {
	if iterations <= 0 {
		iterations = 1000
	}
	first := min(iterations, int32(120))
	chunks := []IterChunk{{StartIter: 0, Count: first}}
	remaining := iterations - first
	if remaining > 0 {
		n := (remaining + 219) / 220
		base := remaining / n
		extra := remaining % n
		start := first
		for i := int32(0); i < n; i++ {
			cnt := base
			if i < extra {
				cnt++
			}
			chunks = append(chunks, IterChunk{StartIter: start, Count: cnt})
			start += cnt
		}
	}
	return chunks
}

// RunBaselineChunk executes one synchronous, single-threaded chunk of the baseline sim.
func RunBaselineChunk(sess *PreparedSession, startIter, count int32) ([]float64, error) {
	if sess == nil || sess.BaseReq == nil {
		return nil, fmt.Errorf("session is not prepared")
	}
	req := googleProto.Clone(sess.BaseReq).(*proto.RaidSimRequest)
	req.SimOptions.Iterations = count
	req.SimOptions.RandomSeed = sess.Seed + int64(startIter)
	req.SimOptions.SaveAllValues = true
	req.SimOptions.DebugFirstIteration = false
	req.SimOptions.Debug = false

	res := core.RunRaidSim(req)
	if res.GetError().GetMessage() != "" {
		return nil, fmt.Errorf("baseline chunk error: %s", res.Error.Message)
	}
	parties := res.GetRaidMetrics().GetParties()
	if len(parties) == 0 || len(parties[0].GetPlayers()) == 0 {
		return nil, fmt.Errorf("baseline chunk returned empty player metrics")
	}
	return parties[0].Players[0].GetDps().GetAllValues(), nil
}

// RunWeightLane executes one synchronous stat-weight simulation lane.
func RunWeightLane(sess *PreparedSession, laneIdx int) (WeightLaneOutput, error) {
	if sess == nil || laneIdx < 0 || laneIdx >= len(sess.WeightLanes) {
		return WeightLaneOutput{}, fmt.Errorf("invalid weight lane index %d", laneIdx)
	}
	req := googleProto.Clone(sess.WeightLanes[laneIdx]).(*proto.RaidSimRequest)
	req.SimOptions.SaveAllValues = true
	req.SimOptions.DebugFirstIteration = false
	req.SimOptions.Debug = false

	res := core.RunRaidSim(req)
	if res.GetError().GetMessage() != "" {
		return WeightLaneOutput{}, fmt.Errorf("weight lane %d error: %s", laneIdx, res.Error.Message)
	}
	parties := res.GetRaidMetrics().GetParties()
	if len(parties) == 0 || len(parties[0].GetPlayers()) == 0 {
		return WeightLaneOutput{}, fmt.Errorf("weight lane %d returned empty player metrics", laneIdx)
	}
	p := parties[0].Players[0]
	return WeightLaneOutput{
		LaneIdx:       laneIdx,
		Dps:           p.GetDps().GetAllValues(),
		Hps:           p.GetHps().GetAllValues(),
		Tps:           p.GetThreat().GetAllValues(),
		Dtps:          p.GetDtps().GetAllValues(),
		Tmi:           p.GetTmi().GetAllValues(),
		ChanceOfDeath: p.GetChanceOfDeath(),
	}, nil
}

func makePairedSums(laneVals, baseVals []float64) *proto.StatWeightsPairedSums {
	var s rounds.Sums
	n := min(len(laneVals), len(baseVals))
	if n > 0 {
		s.AddDifferences(laneVals[:n], baseVals[:n])
	}
	return &proto.StatWeightsPairedSums{
		N:     s.N,
		Sum:   s.Sum,
		SumSq: s.SumSq,
	}
}

func makeSidePairs(out, base WeightLaneOutput) *proto.StatWeightsSidePairs {
	return &proto.StatWeightsSidePairs{
		Dps:           makePairedSums(out.Dps, base.Dps),
		Hps:           makePairedSums(out.Hps, base.Hps),
		Tps:           makePairedSums(out.Tps, base.Tps),
		Dtps:          makePairedSums(out.Dtps, base.Dtps),
		Tmi:           makePairedSums(out.Tmi, base.Tmi),
		ChanceOfDeath: out.ChanceOfDeath,
	}
}

// FinishWeights computes normalized EP weights from all completed stat-weight lane outputs.
func FinishWeights(sess *PreparedSession, outputs []WeightLaneOutput) (map[string]float64, error) {
	if sess == nil || sess.WeightData == nil {
		return map[string]float64{}, nil
	}
	byLane := make(map[int]WeightLaneOutput, len(outputs))
	for _, out := range outputs {
		byLane[out.LaneIdx] = out
	}
	baseOut, ok := byLane[0]
	if !ok {
		return nil, fmt.Errorf("missing baseline weight lane (0)")
	}

	lowLaneByStat := make(map[int]int)
	highLaneByStat := make(map[int]int)
	for _, ref := range sess.WeightLaneMap {
		if ref.StatIdx < 0 {
			continue
		}
		if ref.IsLow {
			lowLaneByStat[ref.StatIdx] = ref.LaneIdx
		} else {
			highLaneByStat[ref.StatIdx] = ref.LaneIdx
		}
	}

	statPairs := make([]*proto.StatWeightsStatPairs, 0, len(sess.WeightData.StatSimRequests))
	for i, sr := range sess.WeightData.StatSimRequests {
		hiIdx, ok := highLaneByStat[i]
		if !ok {
			return nil, fmt.Errorf("missing high lane mapping for stat %d", i)
		}
		hiOut, ok := byLane[hiIdx]
		if !ok {
			return nil, fmt.Errorf("missing high lane output %d for stat %d", hiIdx, i)
		}
		pair := &proto.StatWeightsStatPairs{
			StatData: sr.StatData,
			High:     makeSidePairs(hiOut, baseOut),
		}
		if loIdx, hasLo := lowLaneByStat[i]; hasLo {
			loOut, ok := byLane[loIdx]
			if !ok {
				return nil, fmt.Errorf("missing low lane output %d for stat %d", loIdx, i)
			}
			pair.Low = makeSidePairs(loOut, baseOut)
		}
		statPairs = append(statPairs, pair)
	}

	calcReq := &proto.StatWeightsCalcRequest{
		EpReferenceStat:    sess.WeightData.EpReferenceStat,
		HpsReferenceStat:   sess.WeightData.HpsReferenceStat,
		BaselineIterations: int32(len(baseOut.Dps)),
		BaseChanceOfDeath:  baseOut.ChanceOfDeath,
		StatPairs:          statPairs,
	}
	swRes := core.StatWeightCompute(calcReq)
	if swRes.GetError().GetMessage() != "" {
		return nil, fmt.Errorf("StatWeightCompute error: %s", swRes.Error.Message)
	}
	return extractWeightsMap(swRes, sess.Meta), nil
}

// PlanUpgrades selects candidate gear and expands single-change gear sets using bulk.BulkCandidates.
func PlanUpgrades(sess *PreparedSession, weights map[string]float64) error {
	if sess == nil {
		return fmt.Errorf("session is not prepared")
	}
	if db := sess.Player.GetDatabase(); db != nil {
		core.AddToDatabase(db)
	}

	sourceInput := sess.Cfg.Sources
	if len(sourceInput) == 0 {
		sourceInput = sess.Cfg.RaidSources
	}
	_, raidSubs := catalog.NormalizeSourceKeys(sourceInput)
	sess.ActiveRaids = raidSubs

	candItems, resolvedSources := catalog.SelectCandidates(sess.Player, sess.Meta, weights, sourceInput, 5)
	sess.ActiveSources = resolvedSources
	sess.CandidateCount = len(candItems)
	sess.CandidateIDs = make(map[int32]bool, len(candItems))
	sess.CandidateGear = nil

	for _, ci := range candItems {
		if ci != nil && ci.Id > 0 {
			sess.CandidateIDs[ci.Id] = true
		}
	}
	if len(candItems) == 0 {
		return nil
	}

	bulkSettings := &proto.BulkSettings{
		Items:        candItems,
		SingleChange: true,
	}
	candRes := bulk.BulkCandidates(&proto.BulkCandidatesRequest{
		BaseRequest:  sess.BaseReq,
		BulkSettings: bulkSettings,
	})
	if candRes.GetError().GetMessage() != "" {
		return fmt.Errorf("BulkCandidates error: %s", candRes.Error.Message)
	}
	sess.CandidateGear = make([]*proto.EquipmentSpec, 0, len(candRes.Candidates))
	for _, c := range candRes.Candidates {
		if c != nil && c.Gear != nil {
			sess.CandidateGear = append(sess.CandidateGear, c.Gear)
		}
	}
	return nil
}

func adjustWeaponImbue(imbueID int32, weapon *proto.ItemSpec) int32 {
	if imbueID != core.DenseSharpeningStoneID && imbueID != core.DenseWeightstoneID {
		return imbueID
	}
	if weapon == nil || weapon.Id == 0 {
		return 0
	}
	item := core.GetItemByID(weapon.Id)
	if item == nil {
		return 0
	}
	if slices.Contains(core.SharpWeaponTypes, item.WeaponType) {
		return core.DenseSharpeningStoneID
	}
	if slices.Contains(core.BluntWeaponTypes, item.WeaponType) {
		return core.DenseWeightstoneID
	}
	return 0
}

func adjustCandidateWeaponImbues(player *proto.Player) {
	consumables := player.GetConsumables()
	if consumables == nil || (consumables.MhImbueId == 0 && consumables.OhImbueId == 0) {
		return
	}
	items := player.GetEquipment().GetItems()
	var mhWeapon, ohWeapon *proto.ItemSpec
	if int(proto.ItemSlot_ItemSlotMainHand) < len(items) {
		mhWeapon = items[proto.ItemSlot_ItemSlotMainHand]
	}
	if int(proto.ItemSlot_ItemSlotOffHand) < len(items) {
		ohWeapon = items[proto.ItemSlot_ItemSlotOffHand]
	}
	consumables.MhImbueId = adjustWeaponImbue(consumables.MhImbueId, mhWeapon)
	consumables.OhImbueId = adjustWeaponImbue(consumables.OhImbueId, ohWeapon)
}

// RunUpgradeCandidate runs one synchronous chunk for a single candidate gear set and pairs it against baseValues.
func RunUpgradeCandidate(sess *PreparedSession, candIdx int, startIter, count int32, baseValues []float64) (CandidateStats, error) {
	if sess == nil || candIdx < 0 || candIdx >= len(sess.CandidateGear) {
		return CandidateStats{}, fmt.Errorf("invalid candidate index %d", candIdx)
	}
	req := googleProto.Clone(sess.BaseReq).(*proto.RaidSimRequest)
	req.SimOptions.Iterations = count
	req.SimOptions.RandomSeed = sess.Seed + int64(startIter)
	req.SimOptions.SaveAllValues = true
	req.SimOptions.DebugFirstIteration = false
	req.SimOptions.Debug = false

	player := req.Raid.Parties[0].Players[0]
	player.Equipment = googleProto.Clone(sess.CandidateGear[candIdx]).(*proto.EquipmentSpec)
	adjustCandidateWeaponImbues(player)

	res := core.RunRaidSim(req)
	if res.GetError().GetMessage() != "" {
		return CandidateStats{}, fmt.Errorf("candidate %d error: %s", candIdx, res.Error.Message)
	}
	parties := res.GetRaidMetrics().GetParties()
	if len(parties) == 0 || len(parties[0].GetPlayers()) == 0 {
		return CandidateStats{}, fmt.Errorf("candidate %d returned empty player metrics", candIdx)
	}
	vals := parties[0].Players[0].GetDps().GetAllValues()
	var candSums, diffSums rounds.Sums
	for _, v := range vals {
		candSums.Add(v)
	}
	n := min(len(vals), len(baseValues))
	if n > 0 {
		diffSums.AddDifferences(vals[:n], baseValues[:n])
	}
	return CandidateStats{
		CandIdx: candIdx,
		Cand: SumsJSON{
			N:     candSums.N,
			Sum:   candSums.Sum,
			SumSq: candSums.SumSq,
		},
		Diff: SumsJSON{
			N:     diffSums.N,
			Sum:   diffSums.Sum,
			SumSq: diffSums.SumSq,
		},
	}, nil
}

func mergeCandidateStats(allStats []CandidateStats) map[int]struct{ cand, diff rounds.Sums } {
	merged := make(map[int]struct{ cand, diff rounds.Sums }, len(allStats))
	for _, st := range allStats {
		cur := merged[st.CandIdx]
		cur.cand.N += st.Cand.N
		cur.cand.Sum += st.Cand.Sum
		cur.cand.SumSq += st.Cand.SumSq
		cur.diff.N += st.Diff.N
		cur.diff.Sum += st.Diff.Sum
		cur.diff.SumSq += st.Diff.SumSq
		merged[st.CandIdx] = cur
	}
	return merged
}

// SelectRefineCandidates picks the most promising and uncertain candidates for Round 2 refinement.
func SelectRefineCandidates(sess *PreparedSession, screenStats []CandidateStats, maxRefine int) []int {
	if sess == nil || len(screenStats) == 0 {
		return nil
	}
	if maxRefine <= 0 {
		maxRefine = 18
	}
	merged := mergeCandidateStats(screenStats)

	type scoredCand struct {
		idx      int
		slot     int32
		diffMean float64
		diffSE   float64
	}
	bySlot := make(map[int32][]scoredCand)
	all := make([]scoredCand, 0, len(merged))
	for idx, m := range merged {
		if idx < 0 || idx >= len(sess.CandidateGear) || m.diff.N == 0 {
			continue
		}
		det := diffEquipmentSwap(sess.Player.Equipment, sess.CandidateGear[idx], sess.CandidateIDs)
		sc := scoredCand{
			idx:      idx,
			slot:     det.Slot,
			diffMean: m.diff.Mean(),
			diffSE:   m.diff.HalfWidth(1),
		}
		bySlot[det.Slot] = append(bySlot[det.Slot], sc)
		all = append(all, sc)
	}

	sortDesc := func(list []scoredCand) {
		sort.Slice(list, func(i, j int) bool {
			if list[i].diffMean != list[j].diffMean {
				return list[i].diffMean > list[j].diffMean
			}
			return list[i].idx < list[j].idx
		})
	}

	selected := make([]int, 0, maxRefine)
	seen := make(map[int]bool, maxRefine)
	push := func(idx int) {
		if seen[idx] || len(selected) >= maxRefine {
			return
		}
		seen[idx] = true
		selected = append(selected, idx)
	}

	// 1. Top 2 highest-diffMean candidates per slot with upside (diffMean + 2.5*diffSE > 0).
	slots := make([]int32, 0, len(bySlot))
	for s, list := range bySlot {
		sortDesc(list)
		bySlot[s] = list
		slots = append(slots, s)
	}
	sort.Slice(slots, func(i, j int) bool { return slots[i] < slots[j] })
	for rank := 0; rank < 2 && len(selected) < maxRefine; rank++ {
		for _, s := range slots {
			list := bySlot[s]
			if rank < len(list) && list[rank].diffMean+2.5*list[rank].diffSE > 0 {
				push(list[rank].idx)
			}
		}
	}

	// 2. Remaining uncertain near-zero candidates (|diffMean| <= 2.5*diffSE), highest diffMean first.
	sortDesc(all)
	for _, sc := range all {
		if len(selected) >= maxRefine {
			break
		}
		if math.Abs(sc.diffMean) <= 2.5*sc.diffSE {
			push(sc.idx)
		}
	}

	return selected
}

// FinishAnalyze aggregates baseline chunks, weights, and candidate stats into the final Result + SF1 string.
func FinishAnalyze(sess *PreparedSession, baseValues []float64, weights map[string]float64, allStats []CandidateStats) (*Result, error) {
	if sess == nil {
		return nil, fmt.Errorf("session is not prepared")
	}
	var baseSums rounds.Sums
	for _, v := range baseValues {
		baseSums.Add(v)
	}
	if baseSums.N == 0 {
		return nil, fmt.Errorf("baseline values are empty")
	}
	baseDps := baseSums.Mean()

	if weights == nil {
		weights = map[string]float64{}
	}

	type rankedRow struct {
		up  spx1.UpgradeRow
		det UpgradeDetail
	}
	merged := mergeCandidateStats(allStats)
	rows := make([]rankedRow, 0, len(merged))
	for idx, m := range merged {
		if idx < 0 || idx >= len(sess.CandidateGear) || m.cand.N == 0 {
			continue
		}
		det := diffEquipmentSwap(sess.Player.Equipment, sess.CandidateGear[idx], sess.CandidateIDs)
		info := catalog.Lookup(det.ItemID)
		dps := m.cand.Mean()
		diff := 0.0
		errVal := 0.0
		if m.diff.N > 0 {
			diff = m.diff.Mean()
			errVal = m.diff.HalfWidth(1)
		} else if baseDps > 0 {
			diff = dps - baseDps
		}
		pct := 0.0
		errPct := 0.0
		if baseDps > 0 {
			pct = (diff / baseDps) * 100.0
			errPct = (errVal / baseDps) * 100.0
		}
		rows = append(rows, rankedRow{
			up: spx1.UpgradeRow{
				ID:     det.ItemID,
				Name:   info.Name,
				Slot:   det.Slot,
				DPS:    spx1.RoundTo(dps, 1),
				Pct:    spx1.RoundTo(pct, 2),
				Err:    spx1.RoundTo(errPct, 2),
				Cat:    info.SourceCategory,
				Source: info.FormattedSource(),
				Unique: info.Unique,
			},
			det: det,
		})
	}

	sort.Slice(rows, func(i, j int) bool {
		if rows[i].up.Pct != rows[j].up.Pct {
			return rows[i].up.Pct > rows[j].up.Pct
		}
		if rows[i].up.DPS != rows[j].up.DPS {
			return rows[i].up.DPS > rows[j].up.DPS
		}
		return rows[i].up.ID < rows[j].up.ID
	})

	upgrades := make([]spx1.UpgradeRow, 0, len(rows))
	details := make([]UpgradeDetail, 0, len(rows))
	leaderIdx := 0
	tieGroup := int32(0)
	for i := range rows {
		if i == 0 || (rows[leaderIdx].up.Pct-rows[i].up.Pct) > 3.0*math.Hypot(rows[leaderIdx].up.Err, rows[i].up.Err) {
			leaderIdx = i
			tieGroup++
		}
		rows[i].up.Tie = tieGroup
		upgrades = append(upgrades, rows[i].up)
		details = append(details, rows[i].det)
	}

	var compactUp []spx1.UpgradeRow
	for _, u := range upgrades {
		if u.Pct >= -0.25 && len(compactUp) < 40 {
			compactUp = append(compactUp, u)
		}
	}

	payload := spx1.Payload{
		V:    spx1.Version,
		TS:   time.Now().Unix(),
		Eng:  engineTag(sess.Cfg.CalcRoot),
		Cls:  profile.ClassToken(sess.Meta.Class),
		Spec: sess.Meta.Key,
		Enc:  sess.EncMeta.ID,
		DPS:  spx1.RoundTo(baseDps, 1),
		Ref:  sess.Meta.RefStatKey,
		Caps: spx1.Caps{
			MeleeHit:  ForeverMeleeHitCap,
			SpellHit:  ForeverSpellHitCap,
			CurHit:    spx1.RoundTo(sess.CurHit, 2),
			HitNeeded: spx1.RoundTo(sess.HitNeeded, 2),
		},
		W:  weights,
		Up: compactUp,
	}

	encoded, err := spx1.Encode(payload)
	if err != nil {
		return nil, err
	}
	return &Result{
		Payload:        payload,
		SF1:            encoded,
		SPX1:           encoded,
		Encounter:      sess.EncMeta,
		Upgrades:       upgrades,
		Details:        details,
		Sources:        sess.ActiveSources,
		RaidSources:    sess.ActiveRaids,
		CandidateCount: sess.CandidateCount,
	}, nil
}
