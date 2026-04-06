---
name: get-employees-on-holiday
description: Fetch all employees who are on vacation/time off/holiday today using HiBob CLI. Displays a detailed table with job title, slack login, and calendar.
---

# Get Employees on Holiday

Fetches all employees who are out of office today (time off + holiday calendars) using the `hibob` CLI and displays a detailed markdown table.

## Language

- ALL communication with the user MUST be in Russian.

## Prerequisites

- `hibob` CLI must be available at `$HOME/.local/bin/hibob`
- HiBob API token must be configured in hibob CLI config

## Arguments

- name: date
  description: Date to check in YYYY-MM-DD format
  required: false
  default: today

## Steps

### 1. Fetch Who's Out

Run via **Bash** tool:

```bash
PATH="$HOME/.local/bin:$PATH" hibob whosout --date {date} --include-calendars --include-custom-fields -o json 2>/dev/null
```

Save the JSON output. Extract the list of `employeeId` values.

### 2. Enrich Each Employee

For each employee ID from step 1, fetch additional fields via **Bash** tool:

```bash
PATH="$HOME/.local/bin:$PATH" hibob people read-company-employee-fields-by-employee-id {employeeId} \
  --fields work.title,personalContact.custom.field_1615809512915,payroll.employment.calendarId \
  --human-readable REPLACE \
  -o json 2>/dev/null
```

Extract from the response:
- `work.title` → Job Title
- `personalContact.custom.field_1615809512915` → Slack username
- `payroll.employment.calendarId` → Holiday Calendar name

To speed up execution, run all enrichment calls in a single Python script via **Bash** tool rather than one-by-one.

### 3. Merge and Sort

Merge whosout data with enrichment data by `employeeId`. Sort by:
1. `reason` (Holiday first, then Time Off)
2. `department` (alphabetical)
3. `displayName` (alphabetical)

### 4. Render Markdown Table

Output the result as a markdown table with these columns:

| Column | Source |
|---|---|
| # | Row number |
| Display Name | whosout → `displayName` |
| Email | whosout → `email` |
| Department | whosout → `department` |
| Job Title | enrichment → `work.title` |
| Slack | enrichment → `personalContact.custom.field_1615809512915`, prefixed with `@` |
| Calendar | enrichment → `payroll.employment.calendarId` |
| Details | whosout → `details` (type of time off or holiday name) |
| Reason | whosout → `reason` (Time Off / Holiday) |

After the table, output a summary line:

```
**Итого: {total}** (Time Off: {timeoff_count}, Holiday: {holiday_count})
```

## Optimized Execution Script

For best performance, use a single Python script that does steps 1–4 together:

```bash
PATH="$HOME/.local/bin:$PATH" python3 -c "
import json, subprocess, sys

date = '{date}'

# Step 1: whosout
out = subprocess.check_output([
    'hibob', 'whosout', '--date', date,
    '--include-calendars', '--include-custom-fields', '-o', 'json'
], stderr=subprocess.DEVNULL)
data = json.loads(out)

# Step 2: enrich
extra = {}
for r in data:
    eid = str(r['employeeId'])
    try:
        res = subprocess.check_output([
            'hibob', 'people', 'read-company-employee-fields-by-employee-id', eid,
            '--fields', 'work.title,personalContact.custom.field_1615809512915,payroll.employment.calendarId',
            '--human-readable', 'REPLACE', '-o', 'json'
        ], stderr=subprocess.DEVNULL, timeout=15)
        d = json.loads(res)
        extra[eid] = {
            'jobTitle': d.get('work',{}).get('title',''),
            'slack': d.get('personalContact',{}).get('custom',{}).get('field_1615809512915',''),
            'calendar': d.get('payroll',{}).get('employment',{}).get('calendarId',''),
        }
    except Exception:
        extra[eid] = {'jobTitle':'','slack':'','calendar':''}

# Step 3: merge and sort
rows = []
for r in data:
    eid = str(r['employeeId'])
    e = extra.get(eid, {})
    rows.append({
        'name': r['displayName'],
        'email': r['email'],
        'dept': r['department'],
        'title': e.get('jobTitle',''),
        'slack': e.get('slack',''),
        'calendar': e.get('calendar',''),
        'details': r['details'],
        'reason': r['reason'],
    })
rows.sort(key=lambda x: (x['reason'], x['dept'], x['name']))

# Step 4: render
print('| # | Display Name | Email | Department | Job Title | Slack | Calendar | Details | Reason |')
print('|---|---|---|---|---|---|---|---|---|')
for i, r in enumerate(rows, 1):
    sl = f\"@{r['slack']}\" if r['slack'] else ''
    cal = r['calendar'] if r['calendar'] else '—'
    print(f\"| {i} | {r['name']} | {r['email']} | {r['dept']} | {r['title']} | {sl} | {cal} | {r['details']} | {r['reason']} |\")

to = sum(1 for r in rows if r['reason']=='Time Off')
ho = sum(1 for r in rows if r['reason']=='Holiday')
print()
print(f'**Итого: {len(rows)}** (Time Off: {to}, Holiday: {ho})')
"
```

## Tool Usage Rules

- Use ONLY the `hibob` CLI via **Bash** tool.
- Do NOT use MCP HiBob tools — the CLI provides richer data with `--include-calendars`.
- Do NOT use the `Agent` tool.
- Do NOT hardcode employee data — always fetch fresh data from HiBob.
- Set timeout to 300000ms for the enrichment script (many sequential API calls).

## HiBob Field Reference

| Field | JSON Path | HiBob Field ID |
|---|---|---|
| Job Title | `work.title` | `work.title` |
| Slack Username | `personalContact.custom.field_1615809512915` | `personalContact.custom.field_1615809512915` |
| Holiday Calendar | `payroll.employment.calendarId` | `payroll.employment.calendarId` |
