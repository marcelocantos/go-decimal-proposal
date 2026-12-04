# UW-Madison application benchmarks at d6ca40c174

Results only; the harness (migueldecimal128's Go port of the UW-Madison
decimal application benchmarks, GPL) and the fork adapters stay in the
scratch clone `/Users/marcelo/work/wt/.perf/cmp/app-bench-fork`, as for
the earlier measurements in `uw-madison-fork.md`, whose method this follows.

## Setup

- Machine: MacBook Pro M4 Max, darwin/arm64, 2026-12-04.
- Toolchain for every library: the fork at d6ca40c174 (`go1.28-devel_d6ca40c174`,
  `GOEXPERIMENT=decimal`), built with make.bash.
- Harness: `9986cf2`, as before, with the same local changes (`go 1.28` in
  go.mod, the two fork adapters, `!go_decimal && !go_decimal_poc` in
  nolib.go, two rows in the runner's library table). The upstream harness
  has moved on (its `main` is `93a08a7` on 2026-12-04) and now carries its
  own built-in-decimal adapters; it was not used, so that these figures
  compare with the earlier ones.
- decimal128-go: `861751b` (2026-11-29), the head of its `main` on
  2026-12-04, 42 commits after `da6575c`.
- bid754: `v0.2.0`.
- Adapter changes for the pin's API, in both fork adapters
  (`lib_go_decimal_poc.go`, `lib_go_decimal.go`):
  - `type Rounding decimal.RoundingMode` became `decimal.RoundingDirection`,
    and the five constants `ToNearestEven`, `ToNearestAway`, `ToZero`,
    `ToPositiveInf`, `ToNegativeInf` became `RoundTiesToEven`,
    `RoundTiesToAway`, `RoundTowardZero`, `RoundTowardPositive`,
    `RoundTowardNegative`;
  - `decimal.Quantize(x, q)` became `decimal.Quantize(x, q, decimal.RoundTiesToEven)`
    (the old two-argument form rounded ties to even);
  - `decimal.QuantizeMode(x, q, mode)` became `decimal.Quantize(x, q, direction)`;
  - `FromBID128` joined `notInlined`: its cost is 86 against the budget of
    80, because `math/decimal.BID128frombits` now converts BID to the UBD
    storage (cost 80 alone). It decodes input. The harness's contract tests
    (`go test -tags go_decimal_poc ./internal/decimal/`, and the same with
    `go_decimal`) failed on that wrapper-inlining check before this entry
    and pass with it; bid754's and decimal128-go's pass unchanged.
- Each session is `go run ./cmd/bench -lib all`: the four libraries built
  and timed interleaved. "Compute" is the fastest of 3 processes of each
  program's timed loop.

## Conditions and gates

Three sessions, 09:00–09:04 UTC (20:00–20:04 local). The 1-minute load
was 4.5 to 7.2 (4.66, 5.66 and 5.85 at the starts). Each session was kept
only when a CPU canary (the kernel's 41 `float64` reference rows, against
the 43fbd4bf6d baseline) passed before and after it. All three passed
(geometric-mean ratio 1.033–1.045); none was rejected.

Every golden check passed: 25 per session, 75 of 75. The runner's
cross-check flag (ratio outside 0.90–1.25; the gate still passes) was
raised 8, 3 and 8 times, on tax rows whose cross-check read 1.25–1.28
(tax_preparation at 1.20–1.28 for every library in every session).

## Compute time, ns per record: the three sessions and their median

| app | built-in, `go-decimal-poc` adapter | built-in, `go-decimal` adapter | decimal128-go `861751b` | bid754 |
|---|---|---|---|---|
| euro_conversion | 760.2 / 750.6 / 766.9 → **760.2** | 837.7 / 828.5 / 824.2 → **828.5** | 727.3 / 732.1 / 715.4 → **727.3** | 2354.6 / 2443.8 / 2251.2 → **2354.6** |
| tax_preparation fed | 1907.2 / 1874.2 / 1861.9 → **1874.2** | 1993.5 / 1950.2 / 1944.7 → **1950.2** | 2086.7 / 2002.5 / 2037.5 → **2037.5** | 9556.8 / 9496.2 / 9420.5 → **9496.2** |
| tax_preparation ca | 396.0 / 382.5 / 382.1 → **382.5** | 403.4 / 396.2 / 398.1 → **398.1** | 384.7 / 389.6 / 388.6 → **388.6** | 1876.6 / 1848.5 / 1826.5 → **1848.5** |
| tax_preparation nc | 629.5 / 613.0 / 609.3 → **613.0** | 663.6 / 654.1 / 654.1 → **654.1** | 633.1 / 632.7 / 651.0 → **633.1** | 3002.4 / 2985.3 / 2990.2 → **2990.2** |
| banking | 601.6 / 580.6 / 601.3 → **601.3** | 610.0 / 594.2 / 612.8 → **610.0** | 733.1 / 741.1 / 744.3 → **741.1** | not supported |
| risk_management | 5177.1 / 5227.1 / 5158.4 → **5177.1** | 5335.4 / 5345.9 / 5250.0 → **5335.4** | 11935.4 / 12481.2 / 12514.5 → **12481.2** | not supported |
| telco | 26.7 / 26.9 / 26.5 → **26.7** | 27.0 / 27.0 / 26.7 → **27.0** | 85.9 / 83.4 / 85.5 → **85.5** | not supported |

## Against the measurement at 61de57f7d1 (2026-11-14)

Medians, the `go-decimal-poc` adapter, with decimal128-go at `da6575c`
then and `861751b` now:

| app | built-in 61de57f7d1 → d6ca40c174 | decimal128-go da6575c → 861751b | bid754 | built-in / decimal128-go | built-in / bid754 |
|---|--:|--:|--:|--:|--:|
| euro_conversion | 730.8 → 760.2 | 872.3 → 727.3 | 2501.7 → 2354.6 | 0.84 → 1.05 | 0.29 → 0.32 |
| tax_preparation fed | 2024.5 → 1874.2 | 2576.2 → 2037.5 | 10537.5 → 9496.2 | 0.79 → 0.92 | 0.19 → 0.20 |
| tax_preparation ca | 410.2 → 382.5 | 463.1 → 388.6 | 2063.8 → 1848.5 | 0.89 → 0.98 | 0.20 → 0.21 |
| tax_preparation nc | 650.8 → 613.0 | 780.5 → 633.1 | 3234.8 → 2990.2 | 0.83 → 0.97 | 0.20 → 0.21 |
| banking | 594.2 → 601.3 | 872.0 → 741.1 | not supported | 0.68 → 0.81 | |
| risk_management | 5825.0 → 5177.1 | 14418.8 → 12481.2 | not supported | 0.40 → 0.41 | |
| telco | 28.3 → 26.7 | 82.3 → 85.5 | not supported | 0.34 → 0.31 | |

bid754 did not change (`v0.2.0` both times) and reads 6–10% faster than on
2026-11-14 on all four benchmarks it runs, which is the difference in
machine conditions between the sessions (load 12.1–13.5 then, 4.5–7.2
now). decimal128-go is 16–21% faster on euro and the three tax forms,
15% on banking and 13% on risk management, of which the conditions
account for about as much as they do for bid754; it is now ahead of the
built-in type on euro conversion (727 against 760) and level with it on
California tax (389 against 383).

## Residue

- The adapter and harness changes live only in the scratch clone; the raw
  session logs are `app-bench-fork-runs/d6ca-{1,2,3}.log` and
  `d6ca-{1,2,3}.RESULTS.md` there, with the adapter and go.mod diffs in
  `app-bench-fork-runs/d6ca-adapter-diff/`.
- The canary checks the machine before and after each session, not
  during it.
