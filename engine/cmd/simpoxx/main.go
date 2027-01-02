package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/bloodpox/simpoxx/engine/analyzer"
	"github.com/bloodpox/simpoxx/engine/profile"
	"github.com/bloodpox/simpoxx/engine/server"
	"github.com/bloodpox/simpoxx/engine/spx1"
	"github.com/wowsims/forever/sim"
)

func init() {
	sim.RegisterAll()
}

func usage() {
	fmt.Fprintln(os.Stderr, `SimForever Engine CLI

Usage:
  simpoxx-engine analyze --infile <path> [--mode all|weights|upgrades] [--encounter baseline|wild_king|council|elder_minderel] [--sources raids,dungeons,quests,rep,pvp,crafted,vendor] [--iterations 1000] [--duration 0] [--calc-root ../calculator] [--out <path>]
  simpoxx-engine serve [--port 4173] [--web ../web] [--calc-root ../calculator] [--testdata ./testdata]
  simpoxx-engine decode-sf1 <SF1:... | SPX1:...>`)
}

func splitCSV(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if t := strings.TrimSpace(part); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "analyze":
		fs := flag.NewFlagSet("analyze", flag.ExitOnError)
		infile := fs.String("infile", "", "Path to SimForever JSON or SimC-Forever text profile")
		mode := fs.String("mode", "all", "Analysis mode: all, weights, or upgrades")
		encounter := fs.String("encounter", "baseline", "Encounter profile: baseline, wild_king, council, or elder_minderel")
		sources := fs.String("sources", "", "Comma-separated gear sources (raids,dungeons,quests,rep,pvp,crafted,vendor)")
		raids := fs.String("raids", "", "Legacy comma-separated raid sources (onyxia,barrow,hyjal)")
		iterations := fs.Int("iterations", 1000, "Simulation iterations")
		duration := fs.Float64("duration", 0, "Fight duration in seconds (0 uses encounter default)")
		calcRoot := fs.String("calc-root", "../calculator", "Path to WoWSims Forever checkout")
		outPath := fs.String("out", "", "Optional output file path for JSON result")
		_ = fs.Parse(os.Args[2:])

		if *infile == "" {
			fmt.Fprintln(os.Stderr, "ERROR: --infile is required")
			os.Exit(1)
		}
		raw, err := os.ReadFile(*infile)
		if err != nil {
			fmt.Fprintf(os.Stderr, "ERROR: read infile: %v\n", err)
			os.Exit(1)
		}
		inp, err := profile.Parse(raw)
		if err != nil {
			fmt.Fprintf(os.Stderr, "ERROR: parse profile: %v\n", err)
			os.Exit(1)
		}
		sourceKeys := splitCSV(*sources)
		raidKeys := splitCSV(*raids)
		res, err := analyzer.Analyze(inp, analyzer.Config{
			CalcRoot:    *calcRoot,
			Mode:        *mode,
			Encounter:   *encounter,
			Sources:     sourceKeys,
			RaidSources: raidKeys,
			Iterations:  int32(*iterations),
			Duration:    *duration,
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "ERROR: analyze: %v\n", err)
			os.Exit(1)
		}
		js, err := json.MarshalIndent(res, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "ERROR: marshal result: %v\n", err)
			os.Exit(1)
		}
		if *outPath != "" {
			if err := os.WriteFile(*outPath, js, 0644); err != nil {
				fmt.Fprintf(os.Stderr, "ERROR: write output: %v\n", err)
				os.Exit(1)
			}
		} else {
			fmt.Println(string(js))
		}

	case "serve":
		fs := flag.NewFlagSet("serve", flag.ExitOnError)
		port := fs.Int("port", 4173, "Local HTTP port")
		webDir := fs.String("web", "../web", "Path to static web calculator directory")
		calcRoot := fs.String("calc-root", "../calculator", "Path to WoWSims Forever checkout")
		dataDir := fs.String("testdata", "./testdata", "Path to sample profile fixtures")
		_ = fs.Parse(os.Args[2:])
		if err := server.ListenAndServe(*port, *webDir, *calcRoot, *dataDir); err != nil {
			fmt.Fprintf(os.Stderr, "ERROR: serve: %v\n", err)
			os.Exit(1)
		}

	case "decode-sf1", "decode-spx1":
		if len(os.Args) < 3 {
			fmt.Fprintln(os.Stderr, "ERROR: provide an SF1:... or SPX1:... string")
			os.Exit(1)
		}
		p, err := spx1.Decode(os.Args[2])
		if err != nil {
			fmt.Fprintf(os.Stderr, "ERROR: decode: %v\n", err)
			os.Exit(1)
		}
		js, _ := json.MarshalIndent(p, "", "  ")
		fmt.Println(string(js))

	default:
		usage()
		os.Exit(1)
	}
}
