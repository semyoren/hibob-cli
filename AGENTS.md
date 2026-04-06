# HiBob CLI — Agent Instructions

## What is this

`hibob` is a CLI tool that wraps the entire HiBob HR platform API (157 commands). It is installed globally at `~/.local/bin/hibob`.

## Discovery

Run `hibob agent-schema` to generate `/tmp/hibob-agent-schema.json` — a machine-readable schema of all available commands with their flags, argument types, and descriptions. Read this file before making any hibob calls.

## Auth

Credentials are pre-configured in `~/.hibob-cli/config.yaml`. Check with `hibob auth status`. If not configured, run `hibob auth login` interactively.

## How to Use

All commands follow the pattern:
```
hibob <group> <command> [positional-args] [--flags]
```

Always use `-o json` when you need to parse the output programmatically. Default output is `pretty` (human-readable tables).

## Key Commands

### People
```bash
# Search employees (returns all by default)
hibob people search-for-employees -o json

# With specific fields
hibob people search-for-employees --fields displayName,email -o json

# With custom fields
hibob people search-for-employees --include-custom-fields -o json

# Get one employee
hibob people read-company-employee-fields-by-employee-id <employee-id> -o json
```

### Who's Out
```bash
# Time off only (fast)
hibob whosout -o json

# Full: time off + holiday calendars + working patterns
hibob whosout --include-calendars -o json

# With custom fields
hibob whosout --include-calendars --include-custom-fields -o json

# Specific date
hibob whosout --date 2026-04-10 --include-calendars -o json
```

### Time Off
```bash
hibob timeoff read-a-list-of-whos-out-of-the-office --from 2026-04-06 --to 2026-04-06 --include-pending --include-private -o json
hibob timeoff read-a-list-of-whos-out-of-the-office-today-or-on -o json
hibob timeoff-balance get-the-balance-for-a-given-employee <employee-id> -o json
```

### Reports
```bash
hibob reports read-company-reports -o json
hibob reports download-the-report-by-id <report-id> --format json -o json
```

### Metadata
```bash
hibob metadata get-all-employee-fields -o json
hibob metadata get-all-company-lists -o json
hibob metadata get-a-specific-company-list-by-name <list-name> -o json
```

### Goals
```bash
hibob goals search-goals -o json
hibob goals create-goals -b '{"..."}' -o json
```

## Request Body

For POST/PUT/PATCH endpoints, provide data via:
1. **Typed flags** (preferred): `--field-name value`
2. **Raw JSON**: `--body '{"key":"value"}'` or `-b '...'`
3. **Stdin**: `echo '{}' | hibob ...`

If no body is provided, `{}` is sent automatically for POST/PUT/PATCH.

## HiBob Data Format

Employee fields use path-style keys: `/root/displayName`, `/work/department`, `/payroll/employment/calendarId`. Values are wrapped: `{"value": "actual_value"}`.

The CLI flattens this automatically in pretty output but returns raw structure in JSON mode.

## Holiday Calendars

`configs/calendars.json` in `~/.hibob-cli/` contains synced holiday calendar data. This requires manual sync via browser cookie (not automatable). If `hibob whosout --include-calendars` reports no calendars, the user needs to run `hibob calendars sync --cookie "..."`.

## Error Handling

- HTTP 403: Service user lacks permission for this endpoint
- HTTP 404: Resource not found
- "received HTML instead of JSON": Credentials invalid or endpoint requires different auth
- "required flag(s) not set": Missing mandatory flags

## Build System

```bash
make generate    # Full reproducible pipeline (sync docs → codegen → build → schema)
make install INSTALL_DIR=~/.local/bin
```

Generated files (`*.gen.go`) are recreated by `make generate`. Hand-written commands (`whosout.go`, `calendars.go`, `auth.go`, `agent_schema.go`) are preserved.
