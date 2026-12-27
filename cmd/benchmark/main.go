package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/adsrx222/SpectralSpy/evaluation"
	"github.com/adsrx222/SpectralSpy/fingerprint"
	"github.com/adsrx222/SpectralSpy/internal/benchaudio"
	"github.com/adsrx222/SpectralSpy/internal/benchio"
)

func run(ctx context.Context, args []string, out io.Writer) error {
	config := evaluation.DefaultConfig()
	flags := flag.NewFlagSet("benchmark", flag.ContinueOnError)
	flags.SetOutput(out)
	manifest := flags.String("manifest", "", "JSON catalog and held-out unknown WAV manifest")
	output := flags.String("output", "", "parent directory for a new completed report")
	durations := flags.String("durations", "0.5,1,2,5", "query durations in seconds")
	export := flags.Bool("export-app-queries", false, "export nonempty clean requests for separate application replay")
	machine := flags.String("machine", "", "hardware label to store with results")
	codecs := flags.Bool("ffmpeg", false, "also evaluate explicit MP3, EQ, and compressor conditions")
	flags.Int64Var(&config.Seed, "seed", config.Seed, "reproducible excerpt/noise seed")
	flags.IntVar(&config.QueriesPerTrack, "queries", config.QueriesPerTrack, "distinct offsets per track per duration")
	flags.IntVar(&config.Repeats, "repeats", config.Repeats, "timed repetitions per excerpt (not quality trials)")
	flags.IntVar(&config.Warmup, "warmup", config.Warmup, "untimed repetitions per excerpt")
	flags.IntVar(&config.Engine.Workers, "workers", 0, "extraction workers; zero uses GOMAXPROCS")
	flags.IntVar(&config.Matcher.MinAlignedMatches, "min-matches", config.Matcher.MinAlignedMatches, "frozen minimum aligned evidence")
	flags.Float64Var(&config.Matcher.MinScore, "min-score", config.Matcher.MinScore, "frozen minimum weighted score")
	flags.Float64Var(&config.Matcher.MinConfidence, "min-confidence", config.Matcher.MinConfidence, "frozen runner-up score ratio")
	flags.Float64Var(&config.OffsetTolerance, "offset-tolerance", config.OffsetTolerance, "correct-match offset tolerance in seconds")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *manifest == "" || *output == "" {
		return fmt.Errorf("--manifest and --output are required; positional arguments are not supported")
	}
	config.Durations = nil
	for _, part := range strings.Split(*durations, ",") {
		value, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
			return fmt.Errorf("invalid duration %q", part)
		}
		config.Durations = append(config.Durations, value)
	}
	engine, err := fingerprint.New(config.Engine)
	if err != nil {
		return err
	}
	config.Matcher.Profile = engine.Profile()
	environment := benchio.Capture(ctx, *machine)
	runner := evaluation.Runner{Config: config}
	if *codecs {
		version, err := benchaudio.FFmpegVersion(ctx)
		if err != nil {
			return err
		}
		environment.ExternalTools = map[string]string{"ffmpeg": version}
		runner.Config.Conditions = append(runner.Config.Conditions, evaluation.FFmpegConditions()...)
		runner.Transform = benchaudio.FFmpeg
	}
	if err := runner.Config.Validate(); err != nil {
		return err
	}
	corpus, err := benchaudio.LoadManifest(ctx, *manifest, config.Engine.SampleRate)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "Indexing the catalog and evaluating fixed excerpts...")
	report, err := runner.Run(ctx, corpus)
	if err != nil {
		return err
	}
	dir, err := benchio.RunDirectory(*output, "core")
	if err != nil {
		return err
	}
	result := struct {
		Environment benchio.Environment `json:"environment"`
		Report      evaluation.Report   `json:"evaluation"`
	}{environment, report}
	path := filepath.Join(dir, "report.json")
	if *export {
		queries, err := benchio.ReplayQueries(ctx, report, corpus)
		if err != nil {
			return err
		}
		if err := benchio.WriteJSON(filepath.Join(dir, "application_queries.json"), queries); err != nil {
			return err
		}
	}
	if err := benchio.WriteJSON(path, result); err != nil {
		return err
	}
	fmt.Fprintf(out, "Completed: %s\n", path)
	return nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
