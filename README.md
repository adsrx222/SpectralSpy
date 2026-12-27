# SpectralSpy

v1.0.0 · [MIT License](LICENSE)

SpectralSpy is a Go library for extracting spectral fingerprints and matching
short audio excerpts against caller-supplied candidate occurrences. A SQLite/Gin
application remains under `src`; the core packages do not require a database,
HTTP framework, or audio-file decoder.Extraction uses windowed FFTs, 
local-maximum/local-average peak selection, and spectral-pair hashes.

- Matching, candidates prepared: **0.584 ms median / 2.04 ms P95**.
- Known-song recall: **100% (60/60)**.
- Correct-song offsets within 100 ms: **66.7% (40/60)**.
- Unknown false accepts: **56.7% (17/30)**.

[Full benchmark results](#results--2026-12-27)

## Packages

```text
fingerprint/          Configurable extraction, profiles, and extraction benchmarks
matching/             Candidate ranking, decisions, and matching benchmarks
evaluation/           In-memory corpus evaluation and reproducible reports
cmd/benchmark/        Core extraction/matching/quality/robustness evaluator
cmd/benchmark-app/    Separate SQLite lookup and local HTTP replay benchmark
cmd/data/             Existing SQLite ingestion command
src/                  Existing SQLite/Gin application and schema
internal/audiofile/   Shared WAV preparation
internal/benchaudio/   Evaluation manifests and optional FFmpeg transforms
```

## Installation and library use

Use Go 1.25.1 or a compatible newer toolchain:

```bash
go get github.com/adsrx222/SpectralSpy/fingerprint
go get github.com/adsrx222/SpectralSpy/matching
```

The engine accepts finite mono samples at its configured sample rate. It does not
open audio files, resample, or normalize them:

```go
package example

import (
    "context"

    "github.com/adsrx222/SpectralSpy/fingerprint"
)

func Extract(ctx context.Context, samples []float64) (fingerprint.Result, error) {
    return fingerprint.Default().Process(ctx, samples)
}
```

## Core evaluation

A manifest explicitly separates indexed recordings from recordings absent from the catalog:

```json
{
  "catalog": [
    {"id": "track-a", "path": "audio/a.wav"},
    {"id": "track-b", "path": "audio/b.wav"}
  ],
  "unknown": [
    {"id": "held-out-c", "path": "audio/c.wav"}
  ]
}
```

Paths are relative to the manifest. At least two catalog tracks and one unknown
track are required. IDs and exact decoded recordings must be distinct. Every
recording must supply the requested durations and distinct excerpt offsets; the
runner fails instead of silently shortening audio. For the defaults, use full
recordings longer than five seconds. Prefer a consistent recording format to
limit preparation differences.

```bash
go run ./cmd/benchmark \
  --manifest ./workspace/corpus.json \
  --output ./benchmark-results \
  --durations 0.5,1,2,5 \
  --queries 3 --repeats 5 --warmup 1 --seed 42 \
  --machine "describe CPU and RAM here"
```

### Results

Apple M2 Pro · 16 GiB RAM · macOS 26.5.2 · Go 1.25.1  
20 indexed / 10 unknown tracks · 360 excerpts · 2,880 quality trials · 5 timing repeats

[Raw report](benchmark-results/core-20261227T104036Z-1950421206/report.json)

#### In-memory timing

| Query (s) | Extraction P50 (ms) | Extraction P95 (ms) | Matching P50 (ms) | Matching P95 (ms) |
|---:|---:|---:|---:|---:|
| 0.5 | 1.064 | 2.158 | 0.004 | 0.030 |
| 1 | 1.659 | 4.395 | 0.073 | 0.301 |
| 2 | 2.619 | 7.260 | 0.216 | 0.899 |
| 5 | 5.420 | 11.024 | 0.584 | 2.042 |

#### Identification/rejection — clean

| Query (s) | Correct / known | Wrong / known | Rejected / known | False accepts / unknown | Offset ≤100 ms / correct |
|---:|---:|---:|---:|---:|---:|
| 0.5 | 0/60 | 0/60 | 60/60 | 0/30 | — |
| 1 | 53/60 | 1/60 | 6/60 | 6/30 | 25/53 |
| 2 | 59/60 | 0/60 | 1/60 | 7/30 | 32/59 |
| 5 | 60/60 | 0/60 | 0/60 | 17/30 | 40/60 |

#### Robustness — 5-second queries

| Condition | Correct / known | False accepts / unknown | Offset ≤100 ms / correct |
|---|---:|---:|---:|
| Noise, 30 dB SNR | 60/60 | 15/30 | 40/60 |
| Noise, 10 dB SNR | 60/60 | 15/30 | 38/60 |
| Noise, 0 dB SNR | 60/60 | 15/30 | 33/60 |
| Noise, −5 dB SNR | 60/60 | 13/30 | 28/60 |
| Clipping, ±0.3 | 60/60 | 15/30 | 40/60 |
| Low-pass, 2 kHz | 60/60 | 17/30 | 39/60 |
| Echo, 80 ms / 0.4 decay | 60/60 | 13/30 | 38/60 |
