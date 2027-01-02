package spx1

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func TestRoundTripSF1(t *testing.T) {
	in := Payload{
		V:    Version,
		TS:   1798700000,
		Eng:  "wowsims-forever@b13a5478e9",
		Cls:  "WARRIOR",
		Spec: "fury",
		DPS:  842.5,
		Ref:  "ap",
		Caps: Caps{MeleeHit: 8.0, SpellHit: 17.0, CurHit: 6.0, HitNeeded: 2.0},
		W:    map[string]float64{"str": 2.15, "ap": 1.0, "crit": 2.21, "hit": 4.85},
		Up: []UpgradeRow{
			{
				ID:     17068,
				Name:   "Deathbringer",
				Slot:   14,
				DPS:    879.2,
				Pct:    4.36,
				Err:    0.24,
				Tie:    1,
				Cat:    "raids",
				Source: "Onyxia's Lair · Onyxia",
				Unique: true,
			},
		},
	}
	enc, err := Encode(in)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if !strings.HasPrefix(enc, Prefix) {
		t.Fatalf("missing SF1 prefix: %s", enc)
	}
	if strings.Contains(enc, "=") {
		t.Fatalf("encoded string must not contain padding '='")
	}
	out, err := Decode(enc)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if out.Cls != in.Cls || out.Spec != in.Spec || out.DPS != in.DPS || len(out.Up) != 1 {
		t.Fatalf("round-trip mismatch: got %+v want %+v", out, in)
	}
	u := out.Up[0]
	if u.ID != 17068 || u.Name != "Deathbringer" || u.Cat != "raids" || u.Source != "Onyxia's Lair · Onyxia" || !u.Unique {
		t.Fatalf("upgrade metadata mismatch: got %+v", u)
	}
}

func TestDecodeLegacySPX1(t *testing.T) {
	legacy := Payload{
		V:    Version,
		TS:   1798700000,
		Eng:  "wowsims-forever@legacy",
		Cls:  "WARRIOR",
		Spec: "fury",
		DPS:  612.3,
		Ref:  "ap",
		Caps: Caps{MeleeHit: 8.0, SpellHit: 17.0, CurHit: 7.0, HitNeeded: 1.0},
		W:    map[string]float64{"ap": 1.0},
		Up:   []UpgradeRow{{ID: 17068, Slot: 14, DPS: 630.0, Pct: 2.89, Err: 0.2, Tie: 1}},
	}
	raw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	legacyStr := LegacyPrefix + base64.RawURLEncoding.EncodeToString(raw)
	out, err := Decode(legacyStr)
	if err != nil {
		t.Fatalf("Decode legacy SPX1 failed: %v", err)
	}
	if out.Cls != "WARRIOR" || out.DPS != 612.3 || len(out.Up) != 1 || out.Up[0].ID != 17068 {
		t.Fatalf("unexpected legacy decode: %+v", out)
	}
}

func TestDecodeInvalidPrefix(t *testing.T) {
	if _, err := Decode("BAD:abc"); err == nil {
		t.Fatal("expected error for invalid prefix")
	}
}
