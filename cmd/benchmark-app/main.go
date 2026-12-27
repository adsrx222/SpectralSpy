package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/adsrx222/SpectralSpy/internal/appbench"
	"github.com/adsrx222/SpectralSpy/internal/benchio"
)

func run(ctx context.Context, args []string, out io.Writer) error {
	c := appbench.DefaultConfig()
	flags := flag.NewFlagSet("benchmark-app", flag.ContinueOnError)
	flags.SetOutput(out)
	dbPath := flags.String("db", "", "existing, rebuilt SQLite catalog (opened read-only)")
	queryPath := flags.String("queries", "", "exported application_queries.json with expected song IDs")
	output := flags.String("output", "", "parent output directory")
	rates := flags.String("rates", "50,100,200", "offered requests per second")
	machine := flags.String("machine", "", "hardware label")
	flags.Int64Var(&c.Seed, "seed", c.Seed, "deterministic shuffled known/unknown replay seed")
	flags.DurationVar(&c.Duration, "duration", c.Duration, "measurement duration per rate/repeat")
	flags.DurationVar(&c.Warmup, "warmup", c.Warmup, "warmup per rate/repeat")
	flags.IntVar(&c.Repeats, "repeats", c.Repeats, "load repetitions")
	flags.IntVar(&c.SQLiteRepeats, "sqlite-repeats", c.SQLiteRepeats, "lookup/match repetitions per case")
	flags.DurationVar(&c.Timeout, "timeout", c.Timeout, "request timeout")
	flags.Uint64Var(&c.MaxWorkers, "max-workers", c.MaxWorkers, "bounded load generator workers")
	flags.DurationVar(&c.P95Target, "p95-target", c.P95Target, "required P95 for a passing rate")
	flags.Float64Var(&c.MaxFailureRate, "max-failure-rate", c.MaxFailureRate, "maximum incorrect/failed response fraction")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *dbPath == "" || *queryPath == "" || *output == "" || flags.NArg() != 0 {
		return fmt.Errorf("--db, --queries and --output are required")
	}
	c.Rates = nil
	for _, part := range strings.Split(*rates, ",") {
		value, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil {
			return err
		}
		c.Rates = append(c.Rates, value)
	}
	var queries benchio.QuerySet
	if err := benchio.ReadJSON(*queryPath, &queries); err != nil {
		return err
	}
	db, err := appbench.OpenReadOnly(ctx, *dbPath)
	if err != nil {
		return err
	}
	defer db.Close()
	environment := benchio.Capture(ctx, *machine)
	fmt.Fprintln(out, "Measuring SQLite lookup/matching and local HTTP replay...")
	report, err := appbench.Run(ctx, db, c, queries)
	if err != nil {
		return err
	}
	dir, err := benchio.RunDirectory(*output, "application")
	if err != nil {
		return err
	}
	result := struct {
		Environment benchio.Environment `json:"environment"`
		Report      appbench.Report     `json:"application"`
	}{environment, report}
	path := filepath.Join(dir, "report.json")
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
