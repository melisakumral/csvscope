# Architecture

csvscope is one binary built from the Go standard library. Every package
under `internal/` has a single job and its own tests.

```
cmd/csvscope        profile, validate, sample, serve; flag parsing and exit codes
internal/csvsource  BOM check, delimiter detection, lenient encoding/csv reader, byte counter
internal/infer      value classification, date layouts, null tokens, column type decision
internal/sketch     Welford, P², reservoir, HyperLogLog, histogram, binned row matrix
internal/profile    the two-pass profiler and the report model
internal/rules      rules file parsing and streaming validation
internal/report     table, JSON and Markdown writers
internal/server     dashboard: embedded UI, JSON API, SSE, token guard, file watcher
internal/logging    slog setup
```

## Reading the input

`csvsource.Open` wraps the reader in a 64 KiB `bufio.Reader` and peeks at
the start without consuming it. A UTF-8 byte order mark is skipped; a UTF-16
mark is refused with a clear error. The delimiter is chosen among `,` `;`
tab and `|` by counting each candidate outside quotes on up to 50 records:
the candidate that splits the most records into the same non-zero number of
fields wins, and a record cut off by the end of the sample is ignored.
Records then come from `encoding/csv` with lazy quotes, a variable number of
fields and a reused record slice.

## Pass 1: sketches

For every row the profiler:

1. checks each cell against the null tokens; missing cells are counted per
   column and flagged in the row matrix;
2. classifies the other values (`infer.Classify`) and adds them to the
   column tally, which also counts, per date layout, how many values parse
   with it;
3. feeds numbers into a `numAcc` (Welford mean and variance, min, max, P²
   estimators for p25, p50 and p75, a 2,048-value reservoir); dates feed one
   `numAcc` per layout they parse with, as days since 1970-01-01;
4. hashes each value into an exact set (up to 16,384 distinct values per
   column) and a HyperLogLog sketch, and counts up to 1,000 values for the
   most common list;
5. hashes the whole row; a repeated hash is a duplicate row.

`sketch.Matrix` keeps at most 160 row bins. When a new row would need bin
161, neighbouring bins are merged pairwise and the bin size doubles, so a
file of ten rows and a file of a hundred million rows produce the same
size of summary.

## Deciding types

`infer.Tally.Decide` picks the most specific type that covers at least half
of a column's filled values. Ints count towards float. For dates the
column type is decided by all date-like values, but only the most common
layout is valid; this is what tells `05/03/2024` day-first from month-first
and flags the odd `2024-13-45` or `15/03/2024` in an ISO column. The
outlier fences come from the decided interpretation: `Q1 - k*IQR` and
`Q3 + k*IQR`, or `mean +- z*stddev`.

## Pass 2: exact checks

When the source can be reopened, a second pass checks each filled value
against the decided type. Values that do not fit become malformed problem
rows; numeric values go into an exact histogram over `[min, max]` and are
compared with the fences. Problem examples are capped per kind (50 by
default) while the counts stay exact. Without a second pass the histogram
and outlier count are scaled from the reservoir sample and marked as
estimates.

## Validation

`rules.Validate` resolves each rule's column against the header, then
streams the file once. `unique` keeps a hash set capped at two million
values, past which the result is marked approximate. Each rule also gets a
violation strip (violations per row band) for the dashboard. The result is
`Failed` when any rule with severity `error` has a violation; the CLI turns
that into exit status 1.

## Dashboard

`server.Server` runs scans in the background and cancels a running scan when
a new one starts. A watcher polls the size and modification time of the CSV
and rules files every two seconds. The browser receives `state` and
`progress` events over SSE and fetches `/api/state` when a new version is
ready. All API routes pass through a constant-time token check; static
files are served with a restrictive Content-Security-Policy. The listener
refuses non-loopback addresses unless `-allow-remote` is set.

The matrix page draws on a canvas: one column strip per CSV column, one row
per band, colour from paper to terracotta by the share of empty cells in the
band, a histogram of the column's values on top, and the per-band share of
empty cells on the right. With `prefers-reduced-motion` the final frame is
drawn directly.
