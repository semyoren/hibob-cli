package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/semyonkotliarenko/hibob-cli/internal/client"
	"github.com/spf13/cobra"
)

type outEntry struct {
	EmployeeID   string                 `json:"employeeId"`
	DisplayName  string                 `json:"displayName"`
	Email        string                 `json:"email"`
	Department   string                 `json:"department"`
	Reason       string                 `json:"reason"`
	Details      string                 `json:"details,omitempty"`
	CustomFields map[string]interface{} `json:"customFields,omitempty"`
}

var whosoutCmd = &cobra.Command{
	Use:   "whosout",
	Short: "Who's out today (time off + holidays + non-working days)",
	Long: `Shows everyone who is out today by combining three sources:
  - Time off requests (from Bob API)
  - Holiday calendars (from synced configs/calendars.json)
  - Working patterns (non-working days per employee schedule)

Run 'hibob calendars sync' first to enable holiday detection.`,
	RunE: runWhosout,
}

func init() {
	whosoutCmd.Flags().String(
		"date", "",
		"Date to check (YYYY-MM-DD, default: today)",
	)
	whosoutCmd.Flags().Bool(
		"exclude-pending", false,
		"Exclude pending time off requests",
	)
	whosoutCmd.Flags().Bool(
		"exclude-private", false,
		"Exclude private time off requests",
	)
	whosoutCmd.Flags().Bool(
		"include-calendars", false,
		"Include holiday calendars and working patterns (requires synced calendars)",
	)
	whosoutCmd.Flags().Bool(
		"include-custom-fields", false,
		"Include all custom employee fields",
	)
	rootCmd.AddCommand(whosoutCmd)
}

func runWhosout(cmd *cobra.Command, args []string) error {
	c, err := client.New()
	if err != nil {
		return err
	}

	dateStr, _ := cmd.Flags().GetString("date")
	excludePending, _ := cmd.Flags().GetBool("exclude-pending")
	excludePrivate, _ := cmd.Flags().GetBool("exclude-private")
	includeCalendars, _ := cmd.Flags().GetBool("include-calendars")
	includeCustomFields, _ := cmd.Flags().GetBool("include-custom-fields")
	includePending := !excludePending
	includePrivate := !excludePrivate

	var checkDate time.Time
	if dateStr != "" {
		checkDate, err = time.Parse("2006-01-02", dateStr)
		if err != nil {
			return fmt.Errorf("invalid date format: %w", err)
		}
	} else {
		checkDate = time.Now()
	}

	dateFormatted := checkDate.Format("2006-01-02")
	dayOfWeek := strings.ToLower(checkDate.Weekday().String())

	fmt.Fprintf(os.Stderr, "Checking %s (%s)...\n",
		dateFormatted, checkDate.Weekday())

	// Deduplicate by employee ID
	seen := make(map[string]bool)
	var results []outEntry

	// Step 1: Fetch all employees (for email/department enrichment)
	fmt.Fprintf(os.Stderr, "Fetching employee data...\n")
	employees, err := fetchAllEmployees(c, includeCustomFields)
	if err != nil {
		return fmt.Errorf("fetching employees: %w", err)
	}
	fmt.Fprintf(os.Stderr, "  %d employees loaded\n",
		len(employees))

	// Build lookup map
	empMap := make(map[string]*employeeInfo, len(employees))
	for i := range employees {
		empMap[employees[i].id] = &employees[i]
	}

	// Step 2: Time off requests
	fmt.Fprintf(os.Stderr, "Fetching time off data...\n")
	timeoffOuts, err := fetchTimeoffOuts(
		c, dateFormatted, includePending, includePrivate,
	)
	if err != nil {
		fmt.Fprintf(os.Stderr,
			"WARNING: time off fetch failed: %v\n", err)
	} else {
		for _, entry := range timeoffOuts {
			// Enrich with employee data
			if emp, ok := empMap[entry.EmployeeID]; ok {
				entry.Email = emp.email
				entry.Department = emp.department
				if entry.DisplayName == "" {
					entry.DisplayName = emp.displayName
				}
				if len(emp.customFields) > 0 {
					entry.CustomFields = emp.customFields
				}
			}
			seen[entry.EmployeeID] = true
			results = append(results, entry)
		}
	}

	// Step 3: Calendar + working pattern check
	if includeCalendars {
		calendars := loadCalendars(dateFormatted)

		for _, emp := range employees {
			if seen[emp.id] {
				continue
			}

			// Check working pattern
			if emp.workingPattern != nil {
				hours, ok := emp.workingPattern[dayOfWeek]
				if ok && hours == 0 {
					seen[emp.id] = true
					results = append(results, outEntry{
						EmployeeID:   emp.id,
						DisplayName:  emp.displayName,
						Email:        emp.email,
						Department:   emp.department,
						Reason:       "Non-working day",
						CustomFields: emp.customFields,
					})
					continue
				}
			}

			// Check holiday calendar
			if emp.calendarID > 0 && calendars != nil {
				if holiday := findHoliday(
					calendars, emp.calendarID, dateFormatted,
				); holiday != "" {
					seen[emp.id] = true
					results = append(results, outEntry{
						EmployeeID:   emp.id,
						DisplayName:  emp.displayName,
						Email:        emp.email,
						Department:   emp.department,
						CustomFields: emp.customFields,
						Reason:       "Holiday",
						Details:     holiday,
					})
				}
			}
		}
	}

	fmt.Fprintf(os.Stderr, "\n")

	if len(results) == 0 {
		fmt.Println("No one is out.")
		return nil
	}

	// Output
	outputData := make([]map[string]interface{}, len(results))
	for i, r := range results {
		entry := map[string]interface{}{
			"employeeId":  r.EmployeeID,
			"displayName": r.DisplayName,
			"email":       r.Email,
			"department":  r.Department,
			"reason":      r.Reason,
		}
		if r.Details != "" {
			entry["details"] = r.Details
		}
		for k, v := range r.CustomFields {
			entry[k] = v
		}
		outputData[i] = entry
	}

	jsonBytes, _ := json.Marshal(outputData)
	printResult(jsonBytes)

	return nil
}

type employeeInfo struct {
	id             string
	displayName    string
	email          string
	department     string
	calendarID     int
	workingPattern map[string]float64
	customFields   map[string]interface{}
}

func fetchAllEmployees(
	c *client.Client, includeCustomFields bool,
) ([]employeeInfo, error) {
	baseFields := []string{
		"/root/displayName",
		"/root/email",
		"/work/department",
		"/payroll/employment/calendarId",
		"/payroll/employment/actualWorkingPattern",
	}

	if includeCustomFields {
		customPaths, err := c.FetchCustomFieldPaths()
		if err != nil {
			fmt.Fprintf(os.Stderr,
				"  WARNING: failed to fetch custom fields: %v\n",
				err)
		} else {
			fmt.Fprintf(os.Stderr,
				"  %d custom fields loaded\n", len(customPaths))
			baseFields = append(baseFields, customPaths...)
		}
	}

	fieldsJSON, _ := json.Marshal(baseFields)
	body := fmt.Sprintf(`{
		"fields": %s,
		"humanReadable": "APPEND"
	}`, string(fieldsJSON))

	data, _, err := c.Do(
		"POST", "/people/search",
		strings.NewReader(body),
	)
	if err != nil {
		return nil, err
	}

	var resp struct {
		Employees []json.RawMessage `json:"employees"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	var result []employeeInfo
	for _, raw := range resp.Employees {
		var emp map[string]interface{}
		if err := json.Unmarshal(raw, &emp); err != nil {
			continue
		}

		info := employeeInfo{
			id: getStr(emp, "id"),
		}

		info.displayName = getStr(emp, "displayName")
		if info.displayName == "" {
			info.displayName = getStr(emp, "fullName")
		}
		info.email = getNestedValue(emp, "/root/email")
		// Prefer humanReadable department name
		info.department = getHumanReadableField(
			emp, "work", "department",
		)
		if info.department == "" {
			info.department = getNestedValue(
				emp, "/work/department",
			)
		}

		// Calendar ID
		if calRaw := getNestedValueRaw(
			emp, "/payroll/employment/calendarId",
		); calRaw != nil {
			if calID, ok := calRaw.(float64); ok {
				info.calendarID = int(calID)
			}
			// Human readable returns calendar name as string,
			// need numeric ID. Try from nested payroll object.
			if payroll, ok := emp["payroll"].(map[string]interface{}); ok {
				if employment, ok := payroll["employment"].(map[string]interface{}); ok {
					if calID, ok := employment["calendarId"].(float64); ok {
						info.calendarID = int(calID)
					}
				}
			}
		}

		// Working pattern
		wpRaw := getNestedValueRaw(
			emp,
			"/payroll/employment/actualWorkingPattern",
		)
		if wpRaw == nil {
			if payroll, ok := emp["payroll"].(map[string]interface{}); ok {
				if employment, ok := payroll["employment"].(map[string]interface{}); ok {
					wpRaw = employment["actualWorkingPattern"]
				}
			}
		}
		if wpMap, ok := wpRaw.(map[string]interface{}); ok {
			if days, ok := wpMap["days"].(map[string]interface{}); ok {
				info.workingPattern = make(map[string]float64)
				for day, hours := range days {
					if h, ok := hours.(float64); ok {
						info.workingPattern[day] = h
					}
				}
			}
		}

		// Custom fields - collect all /custom/ paths
		if includeCustomFields {
			info.customFields = make(map[string]interface{})
			for k, v := range emp {
				if !strings.HasPrefix(k, "/custom/") &&
					!strings.HasPrefix(k, "/personal/custom") {
					continue
				}
				// Unwrap {"value": X}
				if m, ok := v.(map[string]interface{}); ok {
					if val, exists := m["value"]; exists {
						// Use short name from path
						parts := strings.Split(k, "/")
						shortName := parts[len(parts)-1]
						info.customFields[shortName] = val
					}
				}
			}
			// Also check humanReadable.custom
			if hr, ok := emp["humanReadable"].(map[string]interface{}); ok {
				if custom, ok := hr["custom"].(map[string]interface{}); ok {
					for catKey, catVal := range custom {
						if catMap, ok := catVal.(map[string]interface{}); ok {
							for fieldKey, fieldVal := range catMap {
								info.customFields[fieldKey] = fieldVal
							}
						} else {
							info.customFields[catKey] = catVal
						}
					}
				}
			}
		}

		result = append(result, info)
	}
	return result, nil
}

func fetchTimeoffOuts(
	c *client.Client, date string,
	includePending, includePrivate bool,
) ([]outEntry, error) {
	path := fmt.Sprintf(
		"/timeoff/whosout?from=%s&to=%s",
		date, date,
	)
	if includePending {
		path += "&includePending=true"
	}
	if includePrivate {
		path += "&includePrivate=true"
	}
	path += "&includeHourly=true"

	data, _, err := c.Do("GET", path, nil)
	if err != nil {
		return nil, err
	}

	var resp struct {
		Outs []map[string]interface{} `json:"outs"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, err
	}

	var result []outEntry
	for _, out := range resp.Outs {
		entry := outEntry{
			EmployeeID:  getStr(out, "employeeId"),
			DisplayName: getStr(out, "employeeDisplayName"),
			Email:       getStr(out, "employeeEmail"),
			Reason:      "Time Off",
			Details: getStr(out, "policyTypeDisplayName"),
		}
		result = append(result, entry)
	}
	return result, nil
}

func loadCalendars(date string) *CalendarsData {
	dir := configDir()
	path := filepath.Join(dir, calendarsFile)

	jsonData, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(os.Stderr,
			"  No calendars synced (run: hibob calendars sync)\n")
		return nil
	}

	var data CalendarsData
	if err := json.Unmarshal(jsonData, &data); err != nil {
		fmt.Fprintf(os.Stderr,
			"  WARNING: invalid calendars.json: %v\n", err)
		return nil
	}

	// Check year matches
	year := date[:4]
	expectedYear := fmt.Sprintf("%d", data.Year)
	if year != expectedYear {
		fmt.Fprintf(os.Stderr,
			"  WARNING: calendars synced for %d, "+
				"checking %s\n", data.Year, year)
	}

	fmt.Fprintf(os.Stderr, "  %d calendars loaded\n",
		len(data.Calendars))
	return &data
}

func findHoliday(
	data *CalendarsData, calendarID int, date string,
) string {
	for _, cal := range data.Calendars {
		if cal.ID != calendarID {
			continue
		}
		for _, event := range cal.Events {
			if event.Date == date {
				return event.Name
			}
		}
		return ""
	}
	return ""
}

func getHumanReadableField(
	emp map[string]interface{}, section, field string,
) string {
	hr, ok := emp["humanReadable"].(map[string]interface{})
	if !ok {
		return ""
	}
	sec, ok := hr[section].(map[string]interface{})
	if !ok {
		return ""
	}
	if v, ok := sec[field].(string); ok {
		return v
	}
	return ""
}

func getStr(m map[string]interface{}, key string) string {
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
		if f, ok := v.(float64); ok {
			return fmt.Sprintf("%.0f", f)
		}
	}
	return ""
}

func getNestedValue(
	emp map[string]interface{}, path string,
) string {
	raw := getNestedValueRaw(emp, path)
	if raw == nil {
		return ""
	}
	if s, ok := raw.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", raw)
}

func getNestedValueRaw(
	emp map[string]interface{}, path string,
) interface{} {
	// Try direct path key (HiBob style: "/root/email")
	if v, ok := emp[path]; ok {
		if m, ok := v.(map[string]interface{}); ok {
			if val, exists := m["value"]; exists {
				return val
			}
		}
		return v
	}
	return nil
}
