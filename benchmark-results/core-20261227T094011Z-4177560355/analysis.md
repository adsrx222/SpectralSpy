# Core benchmark analysis

The main result is **fast in-memory processing, but inadequate unknown-track rejection and timestamp localization at the tested policy**. Five-second clean excerpts identified 60/60 known queries, while falsely accepting 17/30 unknown queries. Only 40/60 correct-track matches localized within 100 ms. All ten held-out songs produced at least one clean five-second false accept, so this is not confined to one negative recording.

Half-second clean queries identified none of the 60 known excerpts; their zero false-accept rate accompanies complete known-query rejection. At one second, known identification fell from 53/60 clean to 30/60 at 0 dB noise and 16/60 at -5 dB. Longer-query robustness must not be generalized to short queries.

Correct track identity also does not imply a correct location. For five-second clean queries, median absolute offset error was 10.59 ms, but P95 error was **108.33 seconds**. Repeated or ambiguous same-track offsets are a remaining failure mode; a median alone hides the long error tail.

Raw source: [report.json](report.json). Seed 42; 20 indexed and 10 held-out Daft Punk recordings; 360 distinct excerpts and 2880 condition/excerpt outcomes. Each timing phase has 1800 observations. Repeated timings are not independent quality trials.

Machine: Apple M2 Pro, 16 GiB RAM, 10 logical CPUs; macOS 26.5.2 (25F84), go1.25.1. This is one local run from an uncommitted working tree. Profile: `3b11a2702ffbbb0ad8f4993835e6f31d50e7a06c1277feee1c0a55d65ac41779`. Policy: minimum 3 aligned occurrences, score 0, runner-up ratio 1.2.

## Timing

| Audio s | Extract mean ms | Extract P95 ms | Extract P99 ms | Match mean ms | Match P95 ms | Mean query FPs | Mean candidate rows |
|---|---|---|---|---|---|---|---|
| 0.5 | 0.740 | 1.014 | 1.250 | 0.007 | 0.025 | 3.4 | 27.9 |
| 1 | 1.259 | 1.851 | 2.936 | 0.072 | 0.209 | 21.9 | 330.3 |
| 2 | 1.984 | 2.870 | 4.241 | 0.214 | 0.551 | 66.4 | 949.6 |
| 5 | 4.152 | 5.731 | 10.192 | 0.677 | 1.756 | 198.8 | 2218.4 |

Extraction excludes decoding, full-track indexing and transformations. Matching excludes candidate retrieval. Quantiles are observed per workload, not guarantees. Both known and unknown excerpts contribute to timing. The optional FFmpeg and SQLite/HTTP suites were not run.

## Clean identification and rejection

| Audio s | Correct known | Wrong known | Rejected known | False accepts unknown | Correct-match offset ≤100 ms |
|---|---|---|---|---|---|
| 0.5 | 0/60 (0.0%) | 0 | 60 | 0/30 (0.0%) | — |
| 1 | 53/60 (88.3%) | 1 | 6 | 6/30 (20.0%) | 47.2% |
| 2 | 59/60 (98.3%) | 0 | 1 | 7/30 (23.3%) | 54.2% |
| 5 | 60/60 (100.0%) | 0 | 0 | 17/30 (56.7%) | 66.7% |

Each duration has 60 known excerpts (3 from each of 20 indexed tracks) and 30 unknown excerpts (3 from each of 10 held-out tracks). Multiple excerpts and conditions share source recordings; do not treat all observations as independent evidence. Offset accuracy is conditional on correct accepted identifications.

## Robustness at 5 seconds

| Condition | Correct known (5s) | Wrong known | Rejected known | False accepts unknown |
|---|---|---|---|---|
| clean | 60/60 (100.0%) | 0 | 0 | 17/30 (56.7%) |
| clipping_0.3 | 60/60 (100.0%) | 0 | 0 | 15/30 (50.0%) |
| echo_80ms | 60/60 (100.0%) | 0 | 0 | 13/30 (43.3%) |
| lowpass_2khz | 60/60 (100.0%) | 0 | 0 | 17/30 (56.7%) |
| noise_0db | 60/60 (100.0%) | 0 | 0 | 15/30 (50.0%) |
| noise_10db | 60/60 (100.0%) | 0 | 0 | 15/30 (50.0%) |
| noise_30db | 60/60 (100.0%) | 0 | 0 | 15/30 (50.0%) |
| noise_minus5db | 60/60 (100.0%) | 0 | 0 | 13/30 (43.3%) |

Every condition uses the same source excerpts and index. Full per-duration counts are in [quality.csv](quality.csv). These perturbations are independent synthetic conditions, not combined real acoustic recordings.

## Diagnostics

Clean known rejections by cause:

```json
{
  "0.5": {
    "below evidence threshold": 52,
    "no query fingerprints": 7,
    "no candidate overlap": 1
  },
  "1": {
    "below evidence threshold": 6
  },
  "2": {
    "below evidence threshold": 1
  }
}
```

Clean known excerpts producing no fingerprints: `{0.5: 7}`.
All-condition wrong identifications: 17. All-condition false accepts: 218. Correct-track matches with offset error above 100 ms: 635. Detailed events, predicted tracks, scores, and per-track counts are in [analysis.json](analysis.json).

## README recommendations

1. Update the command to `--manifest ./workspace/corpus.json`. Paths inside that manifest are now relative to `workspace` (`waveforms/...`).
2. Add a scoped, dated baseline containing both the timing and clean quality tables above, linked to the raw report. Do not restore broad speed, accuracy, or capacity claims.
3. Report false accepts and known rejections alongside correct identifications. Do not advertise the tested acceptance policy as calibrated.
4. Describe the single-artist, 20-track catalog and 10 held-out recordings. This is a development evaluation, not a large-catalog or cross-genre result.
5. Keep offsets explicitly conditional on correct identification, and name synthetic noise/echo/filter conditions precisely.
6. Distinguish the full evaluator's preparation cost and memory use from timed in-memory API calls. Loading complete recordings can dominate the command's wall time.
7. State that codec, real speaker/microphone, SQLite, and HTTP performance were not measured in this run. The existing no-deployment-capacity-claim language remains appropriate.

## Engineering implications and publication boundary

- Validate a stricter, possibly duration-aware acceptance policy on a separate tuning corpus. In this clean five-second sample, known best-bin support ranged from 7–222 votes (median 82.5), while unknown support ranged from 2–6 (median 3). This is a calibration lead, not proof that choosing a threshold from this evaluation will generalize. No thresholds were changed or retested here.
- Consider evidence coverage/diversity and false-alarm behavior across catalog size, rather than a fixed absolute vote count plus a runner-up-song ratio alone.
- Detect ambiguous offsets within the selected song. Comparing different songs does not measure confidence in the selected timestamp. Inspect offset-bin separation and repeated-section cases before claiming accurate localization.
- Preserve this run as an untuned baseline. Do not replace it with improved-looking results from thresholds chosen on these same excerpts.

## Execution cost

The command took about **444 seconds (7 minutes 24 seconds)**. The evaluator phase, including corpus validation, indexing and queries, took **21.53 seconds**; roughly 422 seconds was outside that phase, including full-recording preparation and command setup. The retained normalized sample arrays represent about **2.76 GiB** of float64 storage before decoder, spectrogram and index overhead. This is not a measured peak RSS.

The benchmark emitted and validated a complete report. The surrounding BSD `time -l` wrapper subsequently failed a sandbox kernel-clock query; its exit status is not evidence that evaluation failed. Detailed resource accounting is omitted. See [execution-notes.json](execution-notes.json).
