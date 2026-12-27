# Suggested README changes (not applied)

Update core commands to use `--manifest ./workspace/corpus.json`.
Replace the introduction's "no published performance or accuracy claims" paragraph only if publishing the following scoped development baseline. Keep the broader limitations and method descriptions.

Add an explicit current-status sentence near the top:

> Experimental: the current policy identifies known five-second excerpts well in this small development corpus, but unknown-track rejection and timestamp localization remain unreliable. These results do not establish production readiness.

## Development baseline: Daft Punk corpus

One local `spectralspy-v2` run indexed 20 full recordings and queried excerpts from those recordings plus 10 held-out recordings. Durations were 0.5/1/2/5 seconds, with three distinct excerpts per recording and five timing repetitions. Policy was frozen at three aligned occurrences and a 1.2 runner-up score ratio; it is not calibrated. Seed: 42. Machine: Apple M2 Pro, 16 GiB RAM, 10 logical CPUs; macOS 26.5.2, go1.25.1.

| Audio s | Extract mean ms | Extract P95 ms | Extract P99 ms | Match mean ms | Match P95 ms | Mean query FPs | Mean candidate rows |
|---|---|---|---|---|---|---|---|
| 0.5 | 0.740 | 1.014 | 1.250 | 0.007 | 0.025 | 3.4 | 27.9 |
| 1 | 1.259 | 1.851 | 2.936 | 0.072 | 0.209 | 21.9 | 330.3 |
| 2 | 1.984 | 2.870 | 4.241 | 0.214 | 0.551 | 66.4 | 949.6 |
| 5 | 4.152 | 5.731 | 10.192 | 0.677 | 1.756 | 198.8 | 2218.4 |

| Audio s | Correct known | Wrong known | Rejected known | False accepts unknown | Correct-match offset ≤100 ms |
|---|---|---|---|---|---|
| 0.5 | 0/60 (0.0%) | 0 | 60 | 0/30 (0.0%) | — |
| 1 | 53/60 (88.3%) | 1 | 6 | 6/30 (20.0%) | 47.2% |
| 2 | 59/60 (98.3%) | 0 | 1 | 7/30 (23.3%) | 54.2% |
| 5 | 60/60 (100.0%) | 0 | 0 | 17/30 (56.7%) | 66.7% |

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

These measurements describe in-memory extraction and matching on one small, single-artist catalog. Timings exclude audio loading, decoding, full-track indexing, and transformations; matching also excludes candidate retrieval. Each duration has 60 known and 30 held-out excerpts, drawn from only 20/10 source tracks. Excerpts and perturbations are correlated. Offset results apply only to correct accepted identifications. No codec, microphone capture, SQLite, HTTP, deployment capacity, or large-catalog result is implied. Full corpus preparation can take several minutes and retain substantial memory.

[Raw report](benchmark-results/core-20261227T094011Z-4177560355/report.json) · [Detailed analysis](benchmark-results/core-20261227T094011Z-4177560355/analysis.md)

### Findings that must accompany the table

- Five-second identity recall is 60/60 for known inputs, **not 100% overall accuracy**: false acceptance is 17/30 unknown inputs, and only 40/60 known queries identify both the correct track and location within 100 ms.
- Do not describe half-second identification as supported: all 60 clean known excerpts were rejected at the tested settings.
- Offset accuracy needs both a tolerance success rate and a tail statistic. Five-second clean offset error has a 10.59 ms median but a 108.33 s P95.
- Noise robustness depends on duration: one-second known identification is 53/60 clean, 30/60 at 0 dB, and 16/60 at -5 dB. All tested five-second conditions retain 60/60 known identities but falsely accept 13–17/30 held-out queries.
- The full evaluator command took about 7m24s, mostly outside its 21.53 s evaluation phase. Retained decoded samples alone account for roughly 2.76 GiB of storage. These preparation costs are excluded from API latency figures.

Do not infer a recommended production threshold or minimum safe query duration from this one evaluation. Validate acceptance and location confidence separately on other recordings.
