<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/wordmark-dark.svg">
    <img src="docs/assets/wordmark-light.svg" alt="csvscope" width="300">
  </picture>
</p>

<p align="center">Stream a CSV file of any size and get a data quality report: empty cells, malformed values, outliers, repeated rows and rule violations.</p>

<p align="center">
  <a href="https://github.com/melisakumral/csvscope/actions/workflows/ci.yml"><img src="https://github.com/melisakumral/csvscope/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/melisakumral/csvscope/actions/workflows/codeql.yml"><img src="https://github.com/melisakumral/csvscope/actions/workflows/codeql.yml/badge.svg" alt="CodeQL"></a>
  <img src="https://img.shields.io/badge/go-1.25-00ADD8" alt="Go 1.25">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="MIT license"></a>
</p>

## What it does

A CSV file is a plain table, and real ones are rarely clean: blank cells,
`N/A` in a number column, a date written `15/03/2024` among thousands of
`2024-03-15`, an address without a domain, an age of 250, the same row
exported twice. csvscope reads the file row by row, never holding it in
memory, and reports where those problems are:

- detects the delimiter (`,` `;` tab `|`) and tolerates a UTF-8 byte order mark;
- infers each column's type (bool, int, float, date in 13 layouts, email,
  string) from every value, and counts the values that do not fit, such as
  dates in a minority layout;
- counts missing values (blank cells and tokens such as `NA`, `null`, `-`);
- finds outliers with Tukey's IQR fences or z-scores;
- finds repeated rows by a 64-bit row hash and rows with too many or too few fields;
- checks declared rules from a JSON file (`not_null`, `unique`, `regex`,
  `range`, `enum`, `date_format`); `validate` exits with status 1 when an
  error-severity rule fails, so it can gate a pipeline;
- serves a local dashboard whose centrepiece is a column-by-row missing-value
  matrix, with a histogram of each column's values above its strip.

Memory depends on the number of columns, not rows. Every summary is a
constant-size sketch: Welford's running mean and variance, P² quantile
estimators for the quartiles, reservoir samples, HyperLogLog for distinct
counts, and a matrix that folds rows into at most 160 bands by merging
neighbours as the file grows. The duplicate hash set is capped
(`-max-dup-keys`, 2 million by default); past the cap the count is reported
as a lower bound.

When the input is a file, csvscope reads it twice: the first pass gathers
the sketches and decides the types and fences, the second lists the exact
malformed and outlying rows and fills exact histograms. From standard input
it reads once and estimates outliers from the sample.

## Architecture

```mermaid
flowchart LR
    F[(file.csv)] --> SRC[csvsource<br/>BOM, delimiter, byte count]
    SRC --> P1[profile pass 1<br/>types, missing, duplicates]
    P1 --> SK[sketch<br/>Welford, P², reservoir,<br/>HyperLogLog, row matrix]
    SK --> DEC[infer<br/>type decision, fences]
    DEC --> P2[profile pass 2<br/>malformed, outliers, histograms]
    SRC --> RU[rules<br/>streaming validation]
    P2 --> RE[report<br/>table, json, markdown]
    RU --> RE
    P2 --> SV[server<br/>API, SSE, token]
    RU --> SV
    SV --> UI[embedded dashboard]
```

Standard library only; the dashboard is plain HTML, CSS and JavaScript
embedded with `go:embed`. See [docs/architecture.md](docs/architecture.md)
for the details.

## Screenshots

The demo file `testdata/customers.csv` is fictional customer data with
deliberate problems, including a stretch of rows whose `last_login` was
never filled.

| Overview | Missing-value matrix |
|---|---|
| ![Overview](docs/screenshots/overview.png) | ![Missing-value matrix](docs/screenshots/matrix.png) |
| **Columns** | **Column detail** |
| ![Columns](docs/screenshots/columns.png) | ![Column detail](docs/screenshots/column-detail.png) |
| **Rules** | **Problem rows** |
| ![Rules](docs/screenshots/rules.png) | ![Problem rows](docs/screenshots/problems.png) |
| **Dark theme** | **About** |
| ![Matrix, dark theme](docs/screenshots/matrix-dark.png) | ![About](docs/screenshots/about.png) |

## Install

```sh
go install github.com/melisakumral/csvscope/cmd/csvscope@latest
```

Or download a binary for Linux, macOS or Windows (amd64 and arm64) from the
[releases page](https://github.com/melisakumral/csvscope/releases). To build
from a checkout: `make build` (output in `bin/`).

## Usage

```sh
csvscope profile testdata/customers.csv
```

```
file             testdata/customers.csv
rows             647
columns          10
delimiter        comma
quality score    93.4 / 100
missing cells    128 (2%)
malformed cells  29
outliers (iqr)   4
duplicate rows   5
ragged rows      2
parse errors     0

COLUMN         TYPE                      FILLED  MISSING  MALFORMED  OUTLIERS  DISTINCT  MIN         MEDIAN      MAX
customer_id    int                       647     0%       0          0         639       1001        1320.87     1640
email          email                     636     1.7%     10         0         630       -           -           -
age            int                       633     2.2%     5          2         48        -3          44.07       250
signup_date    date YYYY-MM-DD           647     0%       9          0         424       2023-01-01  2023-12-31  2024-11-30
last_login     date YYYY-MM-DD hh:mm:ss  564     12.8%    1          0         559       2023-01-23  2024-02-23  2025-03-13
...

ROW  LINE  KIND       COLUMN         VALUE                 DETAIL
89   90    malformed  signup_date    07/01/2024            expected a date like YYYY-MM-DD
97   98    malformed  email          pelin-at-example.com  expected an email address
122  123   duplicate                                       same as row 121
...
```

### Commands

| Command | What it does |
|---|---|
| `profile [flags] file.csv` | Column types, missing, malformed and outlying values, duplicate and ragged rows. `-format table\|json\|markdown`. |
| `validate -rules rules.json [flags] file.csv` | Checks every rule in one pass. Exit status 0 when clean, 1 when a rule with severity `error` fails, 2 on a usage or input error. |
| `sample [-n 20] [-seed 1] file.csv` | A uniform random sample of rows in one pass (reservoir sampling), as `csv`, `table`, `json` or `markdown`. The same seed gives the same rows. |
| `serve [flags] file.csv` | The dashboard on `127.0.0.1:7880`. Rescans when the file or the rules change and streams progress to the page. |

Use `-` as the file name to read standard input (except for `serve`).

### Common flags

| Flag | Default | Meaning |
|---|---|---|
| `-delimiter` | `auto` | `auto`, `comma`, `semicolon`, `tab`, `pipe` or any single character |
| `-no-header` | off | the first row is data; columns become `column_1`, `column_2`, ... |
| `-null` | `default` | comma-separated tokens read as missing; `default` is `NA, N/A, #N/A, null, none, nil, nan, -, ?`; `blank-only` for none |
| `-outliers` | `iqr` | `iqr` (fences at `-iqr-k` interquartile ranges, 1.5) or `zscore` (beyond `-z`, 3) |
| `-one-pass` | off | read a file once, as for standard input |
| `-max-dup-keys` | 2,000,000 | row hashes kept for duplicate detection |
| `-problems` | 50 | example rows kept per problem kind |

### Rules

```json
{
  "rules": [
    { "column": "customer_id", "type": "unique" },
    { "column": "email", "type": "not_null" },
    { "column": "email", "type": "regex", "pattern": "^[a-z0-9._%+-]+@example\\.com$" },
    { "column": "age", "type": "range", "min": 18, "max": 100 },
    { "column": "plan", "type": "enum", "values": ["free", "basic", "pro", "team"] },
    { "column": "active", "type": "enum", "values": ["yes", "no"], "case_insensitive": true },
    { "column": "signup_date", "type": "date_format", "format": "YYYY-MM-DD" },
    { "name": "last login is a timestamp", "column": "last_login", "type": "date_format",
      "format": "YYYY-MM-DD hh:mm:ss", "severity": "warn" }
  ]
}
```

Empty values are only judged by `not_null`; the other rules skip them.
`date_format` accepts `YYYY MM DD hh mm ss` tokens or a Go layout. Unknown
keys are rejected so a typo cannot silently switch a check off. A rule with
`"severity": "warn"` is reported but does not change the exit status.

```sh
csvscope validate -rules testdata/rules.json testdata/customers.csv || echo "data rejected"
```

### Dashboard

```sh
csvscope serve -rules testdata/rules.json testdata/customers.csv
# csvscope dashboard: http://127.0.0.1:7880/?token=3f9c...#/overview
```

Pages: Overview, Missing matrix, Columns (with a detail view per column),
Rules, Problem rows and About. Keys `1` to `6` switch pages and `t` toggles
the light and dark themes. A container demo that publishes the port on the
host loopback only is in [deploy/docker-compose.yml](deploy/docker-compose.yml).

## Performance

`go test -bench . ./internal/profile/` profiles a synthetic 100,000-row,
six-column file with planted problems (the file is written by the test, not
committed). On a laptop (Intel i7-13700H) one pass runs at about 30 MB/s,
roughly 550,000 rows per second on one core, with about one allocation per
row; the default two-pass run takes about a third longer. A test profiles
200,000 rows and checks that the heap stays well below the file size.

## Security note

`serve` binds to 127.0.0.1 and refuses other addresses unless
`-allow-remote` is given. Every API call needs the access token, compared in
constant time; a random 128-bit token is created when neither `-token`
nor `CSVSCOPE_TOKEN` is set. The dashboard shows values and whole rows from
the file, so treat its address like the data. See [SECURITY.md](SECURITY.md).

## License

MIT, copyright (c) 2026 Melisa. See [LICENSE](LICENSE).
