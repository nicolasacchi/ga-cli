# ga-cli

Command-line tool for Google Analytics 4. Single binary, JSON output, service account auth.

Uses the [GA4 Data API](https://developers.google.com/analytics/devguides/reporting/data/v1) and [Admin API](https://developers.google.com/analytics/devguides/config/admin/v1).

## Install

### From source

```bash
go install github.com/nicolasacchi/ga-cli/cmd/ga-cli@latest
```

### From release

Download the binary for your platform from [Releases](https://github.com/nicolasacchi/ga-cli/releases).

```bash
V=$(curl -fsSL https://api.github.com/repos/nicolasacchi/ga-cli/releases/latest | grep -o '"tag_name": *"[^"]*"' | cut -d'"' -f4)
curl -fsSL "https://github.com/nicolasacchi/ga-cli/releases/download/${V}/ga-cli_${V#v}_linux_amd64.tar.gz" | tar -xz ga-cli
mv ga-cli ~/.local/bin/
```

### From source (local)

```bash
git clone https://github.com/nicolasacchi/ga-cli.git
cd ga-cli
make install
```

## Authentication

Uses the standard Google Cloud credential chain:

1. `GOOGLE_APPLICATION_CREDENTIALS` environment variable (JSON credentials file; the `type` field must be `service_account`, `authorized_user`, `impersonated_service_account` or `external_account`, otherwise the CLI exits 3)
2. Application Default Credentials (`gcloud auth application-default login`)

The service account needs **Viewer** role on the GA4 property.

## Usage

### List accounts and properties

```bash
ga-cli accounts list
```

### Get property details

```bash
ga-cli properties get 123456789
```

### Run a report

```bash
# Sessions and active users by date (last 7 days)
ga-cli report run 123456789 --dimensions date --metrics sessions,activeUsers

# Page views by country for a specific date range
ga-cli report run 123456789 \
  --dimensions country \
  --metrics screenPageViews \
  --start-date 2026-02-16 \
  --end-date 2026-02-22

# Top pages with pagination
ga-cli report run 123456789 \
  --dimensions pagePath \
  --metrics sessions,activeUsers \
  --limit 50 --offset 0
```

### Realtime report

```bash
# Current active users
ga-cli realtime 123456789

# Active users by country
ga-cli realtime 123456789 --dimensions country --metrics activeUsers
```

### List available dimensions and metrics

```bash
ga-cli metadata 123456789                          # everything, long
ga-cli metadata 123456789 --search revenue         # entries that contain a text
ga-cli metadata 123456789 --search item --names    # only the API names
```

## Output

All commands output JSON to stdout. Example report output:

```json
{
  "row_count": 7,
  "rows": [
    {"date": "20260222", "sessions": "1234", "activeUsers": "987"},
    {"date": "20260221", "sessions": "1100", "activeUsers": "900"}
  ]
}
```

`row_count` is the total number of rows of the report. When fewer are printed, a note on stderr says so; `--limit 0` reads all of them.

A report also has these keys, only when they apply:

| Key | Meaning |
|-----|---------|
| `sampled`, `sampled_percent` | GA4 sampled the data: the numbers are estimates from this share of the events |
| `thresholded` | GA4 applied data thresholds: rows with few users may be missing |
| `data_loss_from_other_row` | GA4 grouped some dimension values into an `(other)` row |
| `currency` | Currency of the money metrics |

The first three also print a note on stderr.

## License

MIT
