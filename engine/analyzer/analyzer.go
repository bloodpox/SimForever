package analyzer

import (
	"fmt"
	"math"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/bloodpox/simpoxx/engine/catalog"
	"github.com/bloodpox/simpoxx/engine/profile"
	"github.com/bloodpox/simpoxx/engine/spx1"
	"github.com/wowsims/forever/sim/core"
	"github.com/wowsims/forever/sim/core/bulk"
	"github.com/wowsims/forever/sim/core/proto"
	"github.com/wowsims/forever/sim/core/stats"
	_ "github.com/wowsims/forever/sim/encounters"
)

const (
	ForeverMeleeHitCap = 8.0
	ForeverSpellHitCap = 17.0
)

// Config controls an Analyze run.
type Config struct {
	CalcRoot    string
	Mode        string   // "all", "weights", or "upgrades"
	Encounter   string   // "baseline", "wild_king", "council", or "elder_minderel"
	Sources     []string // subset of ["raids", "dungeons", "quests", "rep", "pvp"] (or legacy raid sub-keys)
	RaidSources []string // legacy fallback if Sources is empty
	Iterations  int32
	RandomSeed  int64
	Duration    float64
}

// UpgradeDetail captures exact swap metadata (not encoded inside SF1 to keep strings compact).
type UpgradeDetail struct {
	ItemID     int32 `json:"itemId"`
	Slot       int32 `json:"slot"`
	ReplacesID int32 `json:"replacesId,omitempty"`
	MovedID    int32 `json:"movedId,omitempty"`
	MovedTo    int32 `json:"movedTo,omitempty"`
}

// Result holds both the human/API JSON output and the encoded SF1 string.
type Result struct {
	Payload        spx1.Payload      `json:"payload"`
	SF1            string            `json:"sf1"`
	SPX1           string            `json:"spx1"`
	Encounter      EncounterMeta     `json:"encounter"`
	Upgrades       []spx1.UpgradeRow `json:"upgrades,omitempty"`
	Details        []UpgradeDetail   `json:"details,omitempty"`
	Sources        []string          `json:"sources,omitempty"`
	RaidSources    []string          `json:"raidSources,omitempty"`
	CandidateCount int               `json:"candidateCount,omitempty"`
}

func defaultEncounter(duration float64) *proto.Encounter {
	if duration <= 0 {
		duration = 180
	}
	target := core.GetPresetTargetWithPath("Default/Raid Target").TunedConfig()
	target.Stats[stats.BlockValue] = 54
	return &proto.Encounter{
		Duration:             duration,
		DurationVariation:    5,
		ExecuteProportion_20: 0.2,
		ExecuteProportion_35: 0.35,
		ZoneId:               16597,
		AreaTypes:            []proto.AreaType{proto.AreaType_AreaTypeForestGrassland, proto.AreaType_AreaTypeMountainous},
		Targets:              []*proto.Target{target},
	}
}

func defaultRaidBuffs(isCaster bool) (*proto.RaidBuffs, *proto.PartyBuffs, *proto.Debuffs) {
	raid := &proto.RaidBuffs{
		ArcaneIntellect:    true,
		PrayerOfSpirit:     true,
		MarkOfTheWild:      true,
		PowerWordFortitude: true,
		LeaderOfThePack:    !isCaster,
		MoonkinAura:        isCaster,
		BattleShout:        1,
		TrueshotAura:       !isCaster,
		WindfuryTotem:      !isCaster,
	}
	party := &proto.PartyBuffs{}
	debuffs := &proto.Debuffs{
		SunderArmor:            !isCaster,
		FaerieFire:             true,
		CurseOfRecklessness:    !isCaster,
		CurseOfElements:        isCaster,
		JudgementOfWisdom:      true,
		JudgementOfTheCrusader: proto.TristateEffect_TristateEffectRegular,
	}
	return raid, party, debuffs
}

var statToKey = []struct {
	stat proto.Stat
	key  string
}{
	{proto.Stat_StatStrength, "str"},
	{proto.Stat_StatAgility, "agi"},
	{proto.Stat_StatStamina, "sta"},
	{proto.Stat_StatIntellect, "int"},
	{proto.Stat_StatSpirit, "spi"},
	{proto.Stat_StatAttackPower, "ap"},
	{proto.Stat_StatRangedAttackPower, "rap"},
	{proto.Stat_StatFeralAttackPower, "fap"},
	{proto.Stat_StatSpellDamage, "sp"},
	{proto.Stat_StatHealingPower, "heal"},
	{proto.Stat_StatArcaneDamage, "arc"},
	{proto.Stat_StatFireDamage, "fir"},
	{proto.Stat_StatFrostDamage, "fro"},
	{proto.Stat_StatHolyDamage, "hol"},
	{proto.Stat_StatNatureDamage, "nat"},
	{proto.Stat_StatShadowDamage, "sha"},
	{proto.Stat_StatSpellPiercing, "pierce"},
	{proto.Stat_StatHitRating, "hit"},
	{proto.Stat_StatCritRating, "crit"},
	{proto.Stat_StatHasteRating, "haste"},
	{proto.Stat_StatArmorPenetration, "arp"},
	{proto.Stat_StatExpertiseRating, "exp"},
	{proto.Stat_StatMP5, "mp5"},
}

var pseudoToKey = []struct {
	pstat proto.PseudoStat
	key   string
}{
	{proto.PseudoStat_PseudoStatMainHandDps, "mhDps"},
	{proto.PseudoStat_PseudoStatOffHandDps, "ohDps"},
	{proto.PseudoStat_PseudoStatRangedDps, "rngDps"},
}

func engineTag(calcRoot string) string {
	if runtime.GOOS == "js" || calcRoot == "" {
		return "wowsims-forever@b13a5478e9"
	}
	cmd := exec.Command("git", "-C", calcRoot, "rev-parse", "--short", "HEAD")
	if out, err := cmd.Output(); err == nil {
		sha := strings.TrimSpace(string(out))
		if sha != "" {
			return "wowsims-forever@" + sha
		}
	}
	return "wowsims-forever@b13a5478e9"
}

func diffEquipmentSwap(base, cand *proto.EquipmentSpec, candidateIDs map[int32]bool) UpgradeDetail {
	baseItems := base.GetItems()
	candItems := cand.GetItems()
	baseSet := map[int32]bool{}
	for i := 0; i < len(baseItems) && i < 17; i++ {
		if baseItems[i] != nil && baseItems[i].Id > 0 {
			baseSet[baseItems[i].Id] = true
		}
	}

	type slotChange struct {
		slot   int32
		baseID int32
		candID int32
	}
	var changes []slotChange
	for i := 0; i < len(candItems) && i < 17; i++ {
		var bID, cID int32
		if i < len(baseItems) && baseItems[i] != nil {
			bID = baseItems[i].Id
		}
		if candItems[i] != nil {
			cID = candItems[i].Id
		}
		if cID != bID {
			changes = append(changes, slotChange{slot: int32(i), baseID: bID, candID: cID})
		}
	}

	if len(changes) == 0 {
		return UpgradeDetail{}
	}

	// Prefer the slot that received a candidate item (handles MH+OH weapon shuffles cleanly).
	primaryIdx := 0
	for i, ch := range changes {
		if ch.candID > 0 && candidateIDs[ch.candID] && !baseSet[ch.candID] {
			primaryIdx = i
			break
		}
	}
	if primaryIdx == 0 && changes[0].candID > 0 && !candidateIDs[changes[0].candID] {
		for i, ch := range changes {
			if ch.candID > 0 && candidateIDs[ch.candID] {
				primaryIdx = i
				break
			}
		}
	}

	primary := changes[primaryIdx]
	det := UpgradeDetail{
		ItemID:     primary.candID,
		Slot:       primary.slot,
		ReplacesID: primary.baseID,
	}

	// If a second slot also changed (e.g., worn MH shifted to OH), record that move clearly.
	for i, ch := range changes {
		if i == primaryIdx {
			continue
		}
		if ch.candID > 0 && baseSet[ch.candID] {
			det.MovedID = ch.candID
			det.MovedTo = ch.slot
			// In a weapon shuffle, the item actually removed from the player's gear is the displaced slot's baseID.
			if ch.baseID > 0 && ch.baseID != det.ItemID {
				det.ReplacesID = ch.baseID
			}
			break
		}
	}
	return det
}

func effectiveHitPercent(final *proto.UnitStats, meta profile.SpecPresetMeta) float64 {
	if final == nil {
		return 0
	}
	var pstat proto.PseudoStat
	if meta.IsCaster {
		switch meta.Key {
		case "affliction", "demonology", "shadow":
			pstat = proto.PseudoStat_PseudoStatSchoolHitPercentShadow
		case "fire", "destruction":
			pstat = proto.PseudoStat_PseudoStatSchoolHitPercentFire
		case "frost":
			pstat = proto.PseudoStat_PseudoStatSchoolHitPercentFrost
		case "arcane":
			pstat = proto.PseudoStat_PseudoStatSchoolHitPercentArcane
		case "elemental", "balance":
			pstat = proto.PseudoStat_PseudoStatSchoolHitPercentNature
		default:
			pstat = proto.PseudoStat_PseudoStatSpellHitPercent
		}
	} else if meta.Class == proto.Class_ClassHunter {
		pstat = proto.PseudoStat_PseudoStatRangedHitPercent
	} else {
		pstat = proto.PseudoStat_PseudoStatMeleeHitPercent
	}

	ps := final.GetPseudoStats()
	if idx := int(pstat); idx < len(ps) {
		return ps[idx]
	}
	if len(final.Stats) > int(proto.Stat_StatHitRating) {
		return final.Stats[int(proto.Stat_StatHitRating)] / core.HitRatingPerHitPercent
	}
	return 0
}

// Analyze runs baseline DPS, stat weights, and/or gear upgrade sims for the given profile.
func Analyze(inp *profile.InputProfile, cfg Config) (*Result, error) {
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

	// 1. Compute stats snapshot for hit caps
	csRes := core.ComputeStats(&proto.ComputeStatsRequest{
		Raid:      raid,
		Encounter: encounter,
	})
	if csRes.GetErrorResult() != "" {
		return nil, fmt.Errorf("ComputeStats error: %s", csRes.ErrorResult)
	}
	var curHit float64
	if ps := csRes.GetRaidStats().GetParties(); len(ps) > 0 && len(ps[0].GetPlayers()) > 0 {
		final := ps[0].Players[0].GetFinalStats()
		curHit = effectiveHitPercent(final, meta)
	}
	activeCap := ForeverMeleeHitCap
	if meta.IsCaster {
		activeCap = ForeverSpellHitCap
	}
	hitNeeded := math.Max(0, activeCap-curHit)

	// 2. Baseline DPS sim
	baseReq := &proto.RaidSimRequest{
		Raid:       raid,
		Encounter:  encounter,
		SimOptions: simOpts,
		Type:       proto.SimType_SimTypeIndividual,
	}
	baseRes := core.RunRaidSimConcurrent(baseReq)
	if baseRes.GetError().GetMessage() != "" {
		return nil, fmt.Errorf("baseline RaidSim error: %s", baseRes.Error.Message)
	}
	baseDps := baseRes.GetRaidMetrics().GetParties()[0].GetPlayers()[0].GetDps().GetAvg()

	weights := map[string]float64{}
	// 3. Stat weights
	if cfg.Mode == "all" || cfg.Mode == "weights" {
		swReq := buildStatWeightRequest(player, meta, raidBuffs, partyBuffs, debuffs, encounter, raid, simOpts)
		swRes := core.StatWeights(swReq)
		if swRes.GetError().GetMessage() != "" {
			return nil, fmt.Errorf("StatWeights error: %s", swRes.Error.Message)
		}
		weights = extractWeightsMap(swRes, meta)
	}

	// 4. Ranked single-change upgrades from enabled WoW Forever Phase 1 gear sources
	// (Raids, Dungeons, Quests, Reputation, PvP).
	var upgrades []spx1.UpgradeRow
	var details []UpgradeDetail
	var activeSources []string
	var activeRaids []string
	candidateCount := 0
	if cfg.Mode == "all" || cfg.Mode == "upgrades" {
		sourceInput := cfg.Sources
		if len(sourceInput) == 0 {
			sourceInput = cfg.RaidSources
		}
		_, raidSubs := catalog.NormalizeSourceKeys(sourceInput)
		activeRaids = raidSubs

		candItems, resolvedSources := catalog.SelectCandidates(player, meta, weights, sourceInput, 5)
		activeSources = resolvedSources
		candidateCount = len(candItems)
		candIDs := map[int32]bool{}
		for _, ci := range candItems {
			if ci != nil && ci.Id > 0 {
				candIDs[ci.Id] = true
			}
		}
		if len(candItems) > 0 {
			bulkSettings := &proto.BulkSettings{
				Items:        candItems,
				SingleChange: true,
			}
			candRes := bulk.BulkCandidates(&proto.BulkCandidatesRequest{
				BaseRequest:  baseReq,
				BulkSettings: bulkSettings,
			})
			if candRes.GetError().GetMessage() != "" {
				return nil, fmt.Errorf("BulkCandidates error: %s", candRes.Error.Message)
			}
			if len(candRes.Candidates) > 0 {
				progress := make(chan *proto.ProgressMetrics, 128)
				bulkReq := &proto.BulkSimRequest{
					BaseRequest:    baseReq,
					Candidates:     candRes.Candidates,
					BulkSettings:   bulkSettings,
					RankToBaseline: true,
					AllResults:     true,
				}
				bulk.BulkSimAsync(bulkReq, progress, "simforever-bulk")
				var bulkRes *proto.BulkSimResult
				for pm := range progress {
					if pm.FinalBulkSimResult != nil {
						bulkRes = pm.FinalBulkSimResult
					}
				}
				if bulkRes == nil {
					return nil, fmt.Errorf("BulkSimAsync returned no result")
				}
				if bulkRes.GetError().GetMessage() != "" {
					return nil, fmt.Errorf("BulkSimAsync error: %s", bulkRes.Error.Message)
				}
				refDps := baseDps
				if b := bulkRes.GetBaseline().GetDpsMetrics().GetAvg(); b > 0 {
					refDps = b
				}
				for _, tr := range bulkRes.GetTopResults() {
					det := diffEquipmentSwap(player.Equipment, tr.Gear, candIDs)
					info := catalog.Lookup(det.ItemID)
					dps := tr.GetDpsMetrics().GetAvg()
					diff := tr.GetPairedDiffToBaseline()
					if diff == 0 && refDps > 0 {
						diff = dps - refDps
					}
					pct := 0.0
					errPct := 0.0
					if refDps > 0 {
						pct = (diff / refDps) * 100.0
						errPct = (tr.GetPairedErrorToBaseline() / refDps) * 100.0
					}
					upgrades = append(upgrades, spx1.UpgradeRow{
						ID:     det.ItemID,
						Name:   info.Name,
						Slot:   det.Slot,
						DPS:    spx1.RoundTo(dps, 1),
						Pct:    spx1.RoundTo(pct, 2),
						Err:    spx1.RoundTo(errPct, 2),
						Tie:    tr.TieGroup,
						Cat:    info.SourceCategory,
						Source: info.FormattedSource(),
						Unique: info.Unique,
					})
					details = append(details, det)
				}
			}
		}
	}

	// Keep the encoded SF1: string compact (upgrades + near-ties, capped at 40 entries).
	var compactUp []spx1.UpgradeRow
	for _, u := range upgrades {
		if u.Pct >= -0.25 && len(compactUp) < 40 {
			compactUp = append(compactUp, u)
		}
	}

	payload := spx1.Payload{
		V:    spx1.Version,
		TS:   time.Now().Unix(),
		Eng:  engineTag(cfg.CalcRoot),
		Cls:  profile.ClassToken(meta.Class),
		Spec: meta.Key,
		Enc:  encMeta.ID,
		DPS:  spx1.RoundTo(baseDps, 1),
		Ref:  meta.RefStatKey,
		Caps: spx1.Caps{
			MeleeHit:  ForeverMeleeHitCap,
			SpellHit:  ForeverSpellHitCap,
			CurHit:    spx1.RoundTo(curHit, 2),
			HitNeeded: spx1.RoundTo(hitNeeded, 2),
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
		Encounter:      encMeta,
		Upgrades:       upgrades,
		Details:        details,
		Sources:        activeSources,
		RaidSources:    activeRaids,
		CandidateCount: candidateCount,
	}, nil
}

func buildStatWeightRequest(
	player *proto.Player,
	meta profile.SpecPresetMeta,
	raidBuffs *proto.RaidBuffs,
	partyBuffs *proto.PartyBuffs,
	debuffs *proto.Debuffs,
	encounter *proto.Encounter,
	raid *proto.Raid,
	simOpts *proto.SimOptions,
) *proto.StatWeightsRequest {
	var statsToWeigh []proto.Stat
	var pseudoToWeigh []proto.PseudoStat
	if meta.IsCaster {
		statsToWeigh = []proto.Stat{
			proto.Stat_StatIntellect,
			proto.Stat_StatSpirit,
			proto.Stat_StatSpellDamage,
			proto.Stat_StatHitRating,
			proto.Stat_StatCritRating,
			proto.Stat_StatHasteRating,
			proto.Stat_StatSpellPiercing,
			proto.Stat_StatMP5,
		}
		switch meta.Key {
		case "affliction", "shadow":
			statsToWeigh = append(statsToWeigh, proto.Stat_StatShadowDamage)
		case "demonology":
			statsToWeigh = append(statsToWeigh, proto.Stat_StatShadowDamage, proto.Stat_StatFireDamage)
		case "destruction":
			statsToWeigh = append(statsToWeigh, proto.Stat_StatFireDamage, proto.Stat_StatShadowDamage)
		case "fire":
			statsToWeigh = append(statsToWeigh, proto.Stat_StatFireDamage)
		case "frost":
			statsToWeigh = append(statsToWeigh, proto.Stat_StatFrostDamage)
		case "arcane":
			statsToWeigh = append(statsToWeigh, proto.Stat_StatArcaneDamage)
		case "elemental":
			statsToWeigh = append(statsToWeigh, proto.Stat_StatNatureDamage, proto.Stat_StatFireDamage)
		case "balance":
			statsToWeigh = append(statsToWeigh, proto.Stat_StatNatureDamage, proto.Stat_StatArcaneDamage)
		}
	} else {
		statsToWeigh = []proto.Stat{
			proto.Stat_StatStrength,
			proto.Stat_StatAgility,
			proto.Stat_StatAttackPower,
			proto.Stat_StatHitRating,
			proto.Stat_StatCritRating,
			proto.Stat_StatHasteRating,
			proto.Stat_StatArmorPenetration,
			proto.Stat_StatExpertiseRating,
		}
		if meta.Class == proto.Class_ClassHunter {
			statsToWeigh = append(statsToWeigh, proto.Stat_StatRangedAttackPower)
			pseudoToWeigh = []proto.PseudoStat{proto.PseudoStat_PseudoStatRangedDps}
		} else if meta.Key == "feralcat" || meta.Key == "feralbear" {
			statsToWeigh = append(statsToWeigh, proto.Stat_StatFeralAttackPower)
		} else {
			pseudoToWeigh = []proto.PseudoStat{
				proto.PseudoStat_PseudoStatMainHandDps,
				proto.PseudoStat_PseudoStatOffHandDps,
			}
		}
	}

	return &proto.StatWeightsRequest{
		Player:             player,
		RaidBuffs:          raidBuffs,
		PartyBuffs:         partyBuffs,
		Debuffs:            debuffs,
		Encounter:          encounter,
		SimOptions:         simOpts,
		StatsToWeigh:       statsToWeigh,
		PseudoStatsToWeigh: pseudoToWeigh,
		EpReferenceStat:    meta.RefStat,
		HpsReferenceStat:   meta.RefStat,
		Raid:               raid,
	}
}

func extractWeightsMap(swRes *proto.StatWeightsResult, meta profile.SpecPresetMeta) map[string]float64 {
	weights := map[string]float64{}
	ep := swRes.GetDps().GetEpValues()
	if ep == nil {
		return weights
	}
	for _, m := range statToKey {
		idx := int(m.stat)
		if idx < len(ep.Stats) {
			val := spx1.RoundTo(ep.Stats[idx], 3)
			if math.Abs(val) >= 0.001 || m.key == meta.RefStatKey {
				weights[m.key] = val
			}
		}
	}
	for _, m := range pseudoToKey {
		idx := int(m.pstat)
		if idx < len(ep.PseudoStats) {
			val := spx1.RoundTo(ep.PseudoStats[idx], 3)
			if math.Abs(val) >= 0.001 {
				weights[m.key] = val
			}
		}
	}
	return weights
}
