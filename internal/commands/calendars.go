package commands

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

const (
	bobAppBase     = "https://app.hibob.com/api"
	calendarsFile = "calendars.json"
)

type CalendarEvent struct {
	Date      string `json:"date"`
	Name      string `json:"name"`
	Portion   string `json:"portion,omitempty"`
	IsHoliday bool   `json:"isHoliday"`
}

type Calendar struct {
	ID            int             `json:"id"`
	Name          string          `json:"name"`
	EmployeeCount int             `json:"employeeCount"`
	Events        []CalendarEvent `json:"events"`
}

type CalendarsData struct {
	SyncedAt  string     `json:"synced_at"`
	Year      int        `json:"year"`
	Calendars []Calendar `json:"calendars"`
}

var calendarsCmd = &cobra.Command{
	Use:   "calendars",
	Short: "Holiday calendars management",
}

var calendarsSyncCmd = &cobra.Command{
	Use:   "sync",
	Short: "Sync holiday calendars from Bob (requires browser cookie)",
	Long: `Sync holiday calendars from Bob's internal API.

This command requires a browser session cookie because the calendars
API is not part of Bob's public API.

To get the cookie:
  1. Open app.hibob.com in your browser and log in
  2. Open DevTools (F12) → Network tab
  3. Refresh the page, find any request to app.hibob.com
  4. Copy the Cookie header value
  5. Pass it via --cookie flag

Example:
  hibob calendars sync --cookie "JSESSIONID=abc123; ..."`,
	RunE: func(cmd *cobra.Command, args []string) error {
		cookie, _ := cmd.Flags().GetString("cookie")
		year, _ := cmd.Flags().GetInt("year")

		if cookie == "" {
			return fmt.Errorf(
				"--cookie is required\n\n" +
					"To get it:\n" +
					"  1. Open app.hibob.com in browser\n" +
					"  2. DevTools (F12) → Network → " +
					"copy Cookie header\n" +
					"  3. hibob calendars sync " +
					"--cookie \"your_cookie_here\"",
			)
		}

		if year == 0 {
			year = time.Now().Year()
		}

		fmt.Printf("Fetching calendars for %d...\n", year)

		// Step 1: Get list of calendars
		calList, err := fetchCalendarList(cookie)
		if err != nil {
			return fmt.Errorf("fetching calendar list: %w", err)
		}

		fmt.Printf("Found %d calendars\n", len(calList))

		// Step 2: Fetch events for each calendar
		var calendars []Calendar
		for _, cal := range calList {
			id, ok := cal["id"].(float64)
			if !ok {
				continue
			}
			name, _ := cal["name"].(string)
			calID := int(id)

			empCount := 0
			if emps, ok := cal["employees"].([]interface{}); ok {
				empCount = len(emps)
			}

			fmt.Printf("  %s (ID: %d, %d employees)...\n",
				name, calID, empCount)

			events, err := fetchCalendarEvents(
				cookie, calID, year,
			)
			if err != nil {
				fmt.Fprintf(os.Stderr,
					"  WARNING: failed to fetch %s: %v\n",
					name, err,
				)
				continue
			}

			calendars = append(calendars, Calendar{
				ID:            calID,
				Name:          name,
				EmployeeCount: empCount,
				Events:        events,
			})
		}

		// Step 3: Save to file
		data := CalendarsData{
			SyncedAt:  time.Now().UTC().Format(time.RFC3339),
			Year:      year,
			Calendars: calendars,
		}

		projectRoot := configDir()
		outPath := filepath.Join(projectRoot, calendarsFile)

		jsonData, err := json.MarshalIndent(data, "", "  ")
		if err != nil {
			return fmt.Errorf("marshaling data: %w", err)
		}

		if err := os.WriteFile(
			outPath, jsonData, 0644,
		); err != nil {
			return fmt.Errorf("writing file: %w", err)
		}

		totalEvents := 0
		for _, c := range calendars {
			totalEvents += len(c.Events)
		}

		fmt.Printf(
			"\nSaved %d calendars (%d events) to %s\n",
			len(calendars), totalEvents, outPath,
		)
		return nil
	},
}

var calendarsShowCmd = &cobra.Command{
	Use:   "show",
	Short: "Show synced holiday calendars",
	RunE: func(cmd *cobra.Command, args []string) error {
		projectRoot := configDir()
		path := filepath.Join(projectRoot, calendarsFile)

		jsonData, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf(
				"no calendars synced yet, " +
					"run: hibob calendars sync --cookie ...",
			)
		}

		printResult(jsonData)
		return nil
	},
}

func fetchCalendarList(
	cookie string,
) ([]map[string]interface{}, error) {
	url := bobAppBase +
		"/company/timeoff/calendars?withUsage=true"

	body, err := doInternalRequest(url, cookie)
	if err != nil {
		return nil, err
	}

	var wrapper struct {
		Calendars []map[string]interface{} `json:"calendars"`
	}
	if err := json.Unmarshal(body, &wrapper); err != nil {
		// Try as plain array fallback
		var arr []map[string]interface{}
		if err2 := json.Unmarshal(body, &arr); err2 != nil {
			return nil, fmt.Errorf(
				"parsing calendar list: %w\nBody: %s",
				err, string(body[:min(200, len(body))]),
			)
		}
		return arr, nil
	}
	return wrapper.Calendars, nil
}

func fetchCalendarEvents(
	cookie string, calendarID, year int,
) ([]CalendarEvent, error) {
	url := fmt.Sprintf(
		"%s/company/timeoff/calendars/%d/events?year=%d",
		bobAppBase, calendarID, year,
	)

	body, err := doInternalRequest(url, cookie)
	if err != nil {
		return nil, err
	}

	var wrapper struct {
		Events []json.RawMessage `json:"events"`
	}
	if err := json.Unmarshal(body, &wrapper); err != nil {
		return nil, fmt.Errorf("parsing events: %w", err)
	}

	var events []CalendarEvent
	for _, raw := range wrapper.Events {
		var e map[string]interface{}
		if err := json.Unmarshal(raw, &e); err != nil {
			continue
		}
		event := CalendarEvent{}
		if d, ok := e["date"].(string); ok {
			event.Date = d
		}
		if n, ok := e["name"].(string); ok {
			event.Name = n
		}
		if p, ok := e["portion"].(string); ok {
			event.Portion = p
		}
		if h, ok := e["isHoliday"].(bool); ok {
			event.IsHoliday = h
		}
		if event.Date != "" {
			events = append(events, event)
		}
	}
	return events, nil
}

func doInternalRequest(
	url, cookie string,
) ([]byte, error) {
	client := &http.Client{
		CheckRedirect: func(
			req *http.Request, via []*http.Request,
		) error {
			return http.ErrUseLastResponse
		},
	}

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Cookie", cookie)
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}

	ct := resp.Header.Get("Content-Type")
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf(
			"HTTP %d: %s", resp.StatusCode,
			http.StatusText(resp.StatusCode),
		)
	}
	if strings.Contains(ct, "html") {
		return nil, fmt.Errorf(
			"received HTML instead of JSON " +
				"(cookie expired or invalid)",
		)
	}

	return body, nil
}

func configDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	dir := filepath.Join(home, ".hibob-cli")
	_ = os.MkdirAll(dir, 0700)
	return dir
}

func init() {
	calendarsSyncCmd.Flags().String(
		"cookie", "",
		"Browser cookie from app.hibob.com",
	)
	calendarsSyncCmd.Flags().Int(
		"year", 0,
		"Year to fetch (default: current year)",
	)

	calendarsCmd.AddCommand(calendarsSyncCmd)
	calendarsCmd.AddCommand(calendarsShowCmd)
	rootCmd.AddCommand(calendarsCmd)
}
