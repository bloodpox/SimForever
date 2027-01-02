package server

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/bloodpox/simpoxx/engine/analyzer"
	"github.com/bloodpox/simpoxx/engine/catalog"
	"github.com/bloodpox/simpoxx/engine/profile"
	"github.com/bloodpox/simpoxx/engine/spx1"
	"github.com/wowsims/forever/sim/core/proto"
)

// ItemMeta aliases catalog.ItemInfo for HTTP JSON responses.
type ItemMeta = catalog.ItemInfo

// EquippedSlotMeta represents one worn slot (`0..16`).
type EquippedSlotMeta struct {
	Slot    int32 `json:"slot"`
	ID      int32 `json:"id"`
	Enchant int32 `json:"enchant,omitempty"`
}

type Server struct {
	calcRoot string
	webDir   string
	dataDir  string
	engine   string
	simMu    sync.Mutex // Serialize heavy concurrent sims to keep RAM/CPU predictable.
}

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

func engineTag(calcRoot string) string {
	cmd := exec.Command("git", "-C", calcRoot, "rev-parse", "--short", "HEAD")
	if out, err := cmd.Output(); err == nil {
		if sha := strings.TrimSpace(string(out)); sha != "" {
			return "wowsims-forever@" + sha
		}
	}
	return "wowsims-forever"
}

// LookupItemMeta safely reads rich item metadata (quality, unique, source) from the UIDatabase catalog.
func LookupItemMeta(id int32) ItemMeta {
	return catalog.Lookup(id)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"ok": false, "error": msg})
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"engine":     s.engine,
		"specs":      supportedSpecs,
		"encounters": analyzer.ListEncounters(),
	})
}

func (s *Server) handleSample(w http.ResponseWriter, r *http.Request) {
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	if format == "" {
		format = "json"
	}
	var filename string
	switch format {
	case "json":
		filename = "fury_sample.json"
	case "simc":
		filename = "fury_sample.simc"
	default:
		writeErr(w, http.StatusBadRequest, "format must be 'json' or 'simc'")
		return
	}
	fullPath := filepath.Join(s.dataDir, filename)
	raw, err := os.ReadFile(fullPath)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, fmt.Sprintf("read sample %s: %v", filename, err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"format":      format,
		"profileText": string(raw),
	})
}

type inspectRequest struct {
	ProfileText string `json:"profileText"`
}

func (s *Server) handleInspect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "failed to read request body")
		return
	}
	var req inspectRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("invalid JSON: %v", err))
		return
	}
	if strings.TrimSpace(req.ProfileText) == "" {
		writeErr(w, http.StatusBadRequest, "profileText is required")
		return
	}
	inp, err := profile.Parse([]byte(req.ProfileText))
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("parse profile: %v", err))
		return
	}
	eqCount := 0
	for i := 0; i < 17; i++ {
		if inp.Equipped[i] != nil && inp.Equipped[i].ID > 0 {
			eqCount++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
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

type analyzeRequest struct {
	ProfileText string   `json:"profileText"`
	Spec        string   `json:"spec"`
	Encounter   string   `json:"encounter"`
	Mode        string   `json:"mode"`
	Sources     []string `json:"sources"`
	RaidSources []string `json:"raidSources"`
	Iterations  int32    `json:"iterations"`
	Duration    float64  `json:"duration"`
}

func (s *Server) handleAnalyze(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "failed to read request body")
		return
	}
	var req analyzeRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("invalid JSON: %v", err))
		return
	}
	if strings.TrimSpace(req.ProfileText) == "" {
		writeErr(w, http.StatusBadRequest, "profileText is required")
		return
	}
	inp, err := profile.Parse([]byte(req.ProfileText))
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("parse profile: %v", err))
		return
	}
	if strings.TrimSpace(req.Spec) != "" {
		inp.SpecKey = strings.TrimSpace(req.Spec)
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	switch mode {
	case "", "all", "weights", "upgrades":
		if mode == "" {
			mode = "all"
		}
	default:
		writeErr(w, http.StatusBadRequest, "mode must be 'all', 'weights', or 'upgrades'")
		return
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

	var res *analyzer.Result
	func() {
		s.simMu.Lock()
		defer s.simMu.Unlock()
		defer func() {
			if rec := recover(); rec != nil {
				err = fmt.Errorf("simulation error: %v", rec)
			}
		}()
		res, err = analyzer.Analyze(inp, analyzer.Config{
			CalcRoot:    s.calcRoot,
			Mode:        mode,
			Encounter:   req.Encounter,
			Sources:     req.Sources,
			RaidSources: req.RaidSources,
			Iterations:  iterations,
			Duration:    duration,
		})
	}()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	items := map[string]ItemMeta{}
	equipped := make([]EquippedSlotMeta, 0, 17)
	for slot := int32(0); slot < 17; slot++ {
		if inp.Equipped[slot] != nil && inp.Equipped[slot].ID > 0 {
			id := inp.Equipped[slot].ID
			equipped = append(equipped, EquippedSlotMeta{
				Slot:    slot,
				ID:      id,
				Enchant: inp.Equipped[slot].Enchant,
			})
			key := fmt.Sprintf("%d", id)
			if _, ok := items[key]; !ok {
				items[key] = LookupItemMeta(id)
			}
		} else {
			equipped = append(equipped, EquippedSlotMeta{Slot: slot, ID: 0})
		}
	}
	for _, up := range res.Upgrades {
		key := fmt.Sprintf("%d", up.ID)
		if _, ok := items[key]; !ok {
			items[key] = LookupItemMeta(up.ID)
		}
	}
	for _, det := range res.Details {
		for _, id := range []int32{det.ItemID, det.ReplacesID, det.MovedID} {
			if id <= 0 {
				continue
			}
			key := fmt.Sprintf("%d", id)
			if _, ok := items[key]; !ok {
				items[key] = LookupItemMeta(id)
			}
		}
	}

	_ = proto.ItemSlot_ItemSlotHead

	writeJSON(w, http.StatusOK, map[string]any{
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

type decodeRequest struct {
	SF1  string `json:"sf1"`
	SPX1 string `json:"spx1"`
}

func (s *Server) handleDecodeSF1(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "failed to read request body")
		return
	}
	var req decodeRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("invalid JSON: %v", err))
		return
	}
	rawStr := req.SF1
	if strings.TrimSpace(rawStr) == "" {
		rawStr = req.SPX1
	}
	payload, err := spx1.Decode(rawStr)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	items := map[string]ItemMeta{}
	for _, up := range payload.Up {
		key := fmt.Sprintf("%d", up.ID)
		if _, ok := items[key]; !ok {
			items[key] = LookupItemMeta(up.ID)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"payload": payload,
		"items":   items,
	})
}

// ListenAndServe starts the local SimForever Web Calculator HTTP server.
func ListenAndServe(port int, webDir, calcRoot, dataDir string) error {
	s := &Server{
		calcRoot: calcRoot,
		webDir:   webDir,
		dataDir:  dataDir,
		engine:   engineTag(calcRoot),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", s.handleHealth)
	mux.HandleFunc("/api/sample", s.handleSample)
	mux.HandleFunc("/api/inspect", s.handleInspect)
	mux.HandleFunc("/api/analyze", s.handleAnalyze)
	mux.HandleFunc("/api/decode-sf1", s.handleDecodeSF1)
	mux.HandleFunc("/api/decode-spx1", s.handleDecodeSF1)
	fsHandler := http.FileServer(http.Dir(webDir))
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		fsHandler.ServeHTTP(w, r)
	}))

	addr := fmt.Sprintf("127.0.0.1:%d", port)
	log.Printf("SimForever Web Calculator listening on http://%s (engine=%s, web=%s)", addr, s.engine, webDir)
	return http.ListenAndServe(addr, mux)
}
