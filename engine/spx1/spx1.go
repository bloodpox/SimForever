package spx1

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
)

const (
	Prefix       = "SF1:"
	LegacyPrefix = "SPX1:"
	Version      = 1
)

// Caps holds the Forever raid hit caps and the character's current hit rating snapshot.
type Caps struct {
	MeleeHit  float64 `json:"meleeHit"`
	SpellHit  float64 `json:"spellHit"`
	CurHit    float64 `json:"curHit"`
	HitNeeded float64 `json:"hitNeeded"`
}

// UpgradeRow represents a single candidate item simulated against the currently equipped set.
type UpgradeRow struct {
	ID     int32   `json:"id"`
	Name   string  `json:"n,omitempty"`
	Slot   int32   `json:"slot"`
	DPS    float64 `json:"dps"`
	Pct    float64 `json:"pct"`
	Err    float64 `json:"err"`
	Tie    int32   `json:"tie"`
	Cat    string  `json:"cat,omitempty"` // "raids" | "dungeons" | "quests" | "rep" | "pvp"
	Source string  `json:"src,omitempty"` // e.g. "Onyxia's Lair · Onyxia", "PvP · Rank Gear"
	Unique bool    `json:"u,omitempty"`
}

// Payload is the canonical JSON schema carried inside an SF1: (or legacy SPX1:) string.
type Payload struct {
	V    int                `json:"v"`
	TS   int64              `json:"ts"`
	Eng  string             `json:"eng"`
	Cls  string             `json:"cls"`
	Spec string             `json:"spec"`
	Enc  string             `json:"enc,omitempty"`
	DPS  float64            `json:"dps"`
	Ref  string             `json:"ref"`
	Caps Caps               `json:"caps"`
	W    map[string]float64 `json:"w"`
	Up   []UpgradeRow       `json:"up,omitempty"`
}

// RoundTo rounds v to the specified number of decimal places.
func RoundTo(v float64, decimals int) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	pow := math.Pow(10, float64(decimals))
	return math.Round(v*pow) / pow
}

// Encode serializes p to an SF1:<base64url-no-padding> string.
func Encode(p Payload) (string, error) {
	if p.V == 0 {
		p.V = Version
	}
	if p.V != Version {
		return "", fmt.Errorf("unsupported SF1 version %d", p.V)
	}
	if p.Cls == "" {
		return "", errors.New("SF1 payload missing cls")
	}
	if p.W == nil {
		p.W = map[string]float64{}
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return "", fmt.Errorf("marshal SF1 payload: %w", err)
	}
	return Prefix + base64.RawURLEncoding.EncodeToString(raw), nil
}

// Decode parses an SF1: (or legacy SPX1:) <base64url-no-padding> string back into a Payload.
func Decode(s string) (Payload, error) {
	var p Payload
	trimmed := strings.TrimSpace(s)
	var encoded string
	switch {
	case strings.HasPrefix(trimmed, Prefix):
		encoded = strings.TrimPrefix(trimmed, Prefix)
	case strings.HasPrefix(trimmed, LegacyPrefix):
		encoded = strings.TrimPrefix(trimmed, LegacyPrefix)
	default:
		return p, fmt.Errorf("invalid prefix (expected %q or legacy %q)", Prefix, LegacyPrefix)
	}
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return p, fmt.Errorf("decode SF1 base64url: %w", err)
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return p, fmt.Errorf("unmarshal SF1 JSON: %w", err)
	}
	if p.V != Version {
		return p, fmt.Errorf("unsupported SF1 version %d", p.V)
	}
	return p, nil
}
