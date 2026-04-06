package output

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

const (
	FormatPretty = "pretty"
	FormatJSON   = "json"
)

// Colors for terminal output
const (
	colorReset  = "\033[0m"
	colorKey    = "\033[36m"  // cyan
	colorString = "\033[32m"  // green
	colorNumber = "\033[33m"  // yellow
	colorBool   = "\033[35m"  // magenta
	colorNull   = "\033[90m"  // gray
	colorBrace  = "\033[37m"  // white
	colorError  = "\033[31m"  // red
	colorDim    = "\033[90m"  // gray
)

func isTTY() bool {
	info, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

func Print(data []byte, format string) {
	switch format {
	case FormatJSON:
		printJSON(data)
	default:
		printPretty(data)
	}
}

func printJSON(data []byte) {
	var v interface{}
	if err := json.Unmarshal(data, &v); err != nil {
		fmt.Println(string(data))
		return
	}
	out, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		fmt.Println(string(data))
		return
	}
	fmt.Println(string(out))
}

func printPretty(data []byte) {
	var v interface{}
	if err := json.Unmarshal(data, &v); err != nil {
		fmt.Println(string(data))
		return
	}

	color := isTTY()

	switch val := v.(type) {
	case map[string]interface{}:
		// Check for common list patterns
		if list := extractList(val); list != nil {
			list = flattenBobItems(list)
			printTable(list, color)
			printMeta(val, color)
			return
		}
		printObject(flattenBobObject(val), "", color)

	case []interface{}:
		if len(val) > 0 {
			val = flattenBobItems(val)
			printTable(val, color)
			return
		}
		fmt.Println("(empty list)")

	default:
		fmt.Println(formatValue(v, color))
	}
}

// flattenBobItems processes HiBob-style items where keys are
// paths like "/root/displayName" and values are {"value": ...}.
func flattenBobItems(items []interface{}) []interface{} {
	if len(items) == 0 {
		return items
	}

	// Check if items use HiBob path-style keys
	first, ok := items[0].(map[string]interface{})
	if !ok {
		return items
	}
	hasBobKeys := false
	for k := range first {
		if strings.HasPrefix(k, "/") {
			hasBobKeys = true
			break
		}
	}
	if !hasBobKeys {
		return items
	}

	result := make([]interface{}, len(items))
	for i, item := range items {
		obj, ok := item.(map[string]interface{})
		if !ok {
			result[i] = item
			continue
		}
		result[i] = flattenBobObject(obj)
	}
	return result
}

func flattenBobObject(obj map[string]interface{}) map[string]interface{} {
	hasBobKeys := false
	for k := range obj {
		if strings.HasPrefix(k, "/") {
			hasBobKeys = true
			break
		}
	}
	if !hasBobKeys {
		return obj
	}

	flat := make(map[string]interface{})
	for k, v := range obj {
		if !strings.HasPrefix(k, "/") {
			flat[k] = v
			continue
		}

		// Extract short name from path
		parts := strings.Split(k, "/")
		shortName := parts[len(parts)-1]

		// Unwrap {"value": X}
		if m, ok := v.(map[string]interface{}); ok {
			if val, exists := m["value"]; exists {
				flat[shortName] = val
				continue
			}
		}
		flat[shortName] = v
	}
	return flat
}

func extractList(obj map[string]interface{}) []interface{} {
	// HiBob common patterns: "employees", "items", "results",
	// "data", "values"
	listKeys := []string{
		"employees", "items", "results", "data", "values",
		"members", "entries", "records", "reports", "tasks",
		"goals", "positions", "policies", "requests",
		"goalTypes", "goalCycles", "keyResults",
	}
	for _, key := range listKeys {
		if arr, ok := obj[key].([]interface{}); ok {
			return arr
		}
	}

	// Fallback: if object has a single array field, treat it as list
	var singleArr []interface{}
	arrayCount := 0
	for _, v := range obj {
		if arr, ok := v.([]interface{}); ok {
			singleArr = arr
			arrayCount++
		}
	}
	if arrayCount == 1 {
		return singleArr
	}

	return nil
}

func printMeta(obj map[string]interface{}, color bool) {
	skip := map[string]bool{
		"employees": true, "items": true, "results": true,
		"data": true, "values": true, "members": true,
		"entries": true, "records": true, "reports": true,
		"tasks": true, "goals": true, "positions": true,
		"policies": true, "requests": true,
		"goalTypes": true, "goalCycles": true,
		"keyResults": true,
	}

	var meta []string
	for k, v := range obj {
		if skip[k] {
			continue
		}
		// Skip array fields (already rendered as table)
		if _, isArr := v.([]interface{}); isArr {
			continue
		}
		meta = append(meta, fmt.Sprintf("%s: %v", k, v))
	}
	if len(meta) > 0 {
		sort.Strings(meta)
		dim := ""
		reset := ""
		if color {
			dim = colorDim
			reset = colorReset
		}
		fmt.Printf("\n%s%s%s\n", dim, strings.Join(meta, " | "), reset)
	}
}

func printTable(items []interface{}, color bool) {
	if len(items) == 0 {
		fmt.Println("(empty list)")
		return
	}

	// Collect all keys from first few items to determine columns
	keySet := make(map[string]bool)
	keyOrder := []string{}
	sampleSize := len(items)
	if sampleSize > 10 {
		sampleSize = 10
	}

	for i := 0; i < sampleSize; i++ {
		obj, ok := items[i].(map[string]interface{})
		if !ok {
			// Not objects, just print as list
			for _, item := range items {
				fmt.Println(formatValue(item, color))
			}
			return
		}
		for k := range obj {
			if !keySet[k] {
				keySet[k] = true
				keyOrder = append(keyOrder, k)
			}
		}
	}

	// Prioritize common useful columns
	priority := map[string]int{
		"id": 1, "employeeId": 2, "displayName": 3,
		"fullName": 4, "name": 5, "title": 6,
		"email": 7, "status": 8, "department": 9,
		"type": 10, "startDate": 11, "endDate": 12,
		"description": 13, "createdAt": 14,
	}

	// Select columns: prioritized + first scalars, max 6
	type colInfo struct {
		key      string
		priority int
	}
	var cols []colInfo
	for _, k := range keyOrder {
		p, hasPriority := priority[k]
		if !hasPriority {
			p = 100
		}
		// Only include scalar values
		if isScalarInItems(k, items[:sampleSize]) {
			cols = append(cols, colInfo{k, p})
		}
	}
	sort.Slice(cols, func(i, j int) bool {
		return cols[i].priority < cols[j].priority
	})
	maxCols := 6
	if len(cols) > maxCols {
		cols = cols[:maxCols]
	}

	if len(cols) == 0 {
		// Fallback: print indented JSON
		for _, item := range items {
			printObject(
				item.(map[string]interface{}), "", color,
			)
			fmt.Println()
		}
		return
	}

	// Calculate column widths
	colKeys := make([]string, len(cols))
	widths := make([]int, len(cols))
	for i, c := range cols {
		colKeys[i] = c.key
		widths[i] = len(c.key)
	}

	rows := make([][]string, len(items))
	for i, item := range items {
		obj, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		row := make([]string, len(cols))
		for j, c := range cols {
			val := flatValue(obj[c.key])
			row[j] = val
			if len(val) > widths[j] {
				widths[j] = len(val)
			}
		}
		rows[i] = row
	}

	// Cap column widths
	for i := range widths {
		if widths[i] > 40 {
			widths[i] = 40
		}
	}

	// Print header
	keyColor := ""
	reset := ""
	dimColor := ""
	if color {
		keyColor = colorKey
		reset = colorReset
		dimColor = colorDim
	}

	header := ""
	sep := ""
	for i, k := range colKeys {
		header += fmt.Sprintf(
			"%s%-*s%s  ", keyColor, widths[i], k, reset,
		)
		sep += strings.Repeat("─", widths[i]) + "  "
	}
	fmt.Println(header)
	fmt.Printf("%s%s%s\n", dimColor, sep, reset)

	// Print rows
	for _, row := range rows {
		if row == nil {
			continue
		}
		line := ""
		for i, val := range row {
			display := val
			if len(display) > widths[i] {
				display = display[:widths[i]-1] + "…"
			}
			line += fmt.Sprintf("%-*s  ", widths[i], display)
		}
		fmt.Println(line)
	}

	fmt.Printf(
		"\n%s(%d items)%s\n", dimColor, len(items), reset,
	)
}

func isScalarInItems(
	key string, items []interface{},
) bool {
	for _, item := range items {
		obj, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		v, exists := obj[key]
		if !exists || v == nil {
			continue
		}
		switch v.(type) {
		case map[string]interface{}, []interface{}:
			return false
		}
		return true
	}
	return true
}

func flatValue(v interface{}) string {
	if v == nil {
		return ""
	}
	switch val := v.(type) {
	case string:
		return val
	case float64:
		if val == float64(int64(val)) {
			return fmt.Sprintf("%d", int64(val))
		}
		return fmt.Sprintf("%g", val)
	case bool:
		if val {
			return "yes"
		}
		return "no"
	default:
		return fmt.Sprintf("%v", v)
	}
}

func printObject(
	obj map[string]interface{}, indent string, color bool,
) {
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	maxKeyLen := 0
	for _, k := range keys {
		if len(k) > maxKeyLen {
			maxKeyLen = len(k)
		}
	}
	if maxKeyLen > 30 {
		maxKeyLen = 30
	}

	for _, k := range keys {
		v := obj[k]
		keyStr := k
		valStr := ""

		switch val := v.(type) {
		case map[string]interface{}:
			if color {
				fmt.Printf(
					"%s%s%s%s:\n",
					indent, colorKey, keyStr, colorReset,
				)
			} else {
				fmt.Printf("%s%s:\n", indent, keyStr)
			}
			printObject(val, indent+"  ", color)
			continue

		case []interface{}:
			if len(val) == 0 {
				valStr = "(empty)"
			} else if isScalarList(val) {
				parts := make([]string, len(val))
				for i, item := range val {
					parts[i] = flatValue(item)
				}
				valStr = strings.Join(parts, ", ")
			} else {
				if color {
					fmt.Printf(
						"%s%s%s%s:\n",
						indent, colorKey, keyStr, colorReset,
					)
				} else {
					fmt.Printf("%s%s:\n", indent, keyStr)
				}
				for _, item := range val {
					if obj, ok := item.(map[string]interface{}); ok {
						printObject(obj, indent+"  ", color)
						fmt.Println()
					} else {
						fmt.Printf(
							"%s  %s\n",
							indent, flatValue(item),
						)
					}
				}
				continue
			}

		case nil:
			valStr = "-"

		default:
			valStr = flatValue(v)
		}

		if color {
			fmt.Printf(
				"%s%s%-*s%s  %s\n",
				indent, colorKey, maxKeyLen, keyStr,
				colorReset, colorizeValue(v),
			)
		} else {
			fmt.Printf(
				"%s%-*s  %s\n",
				indent, maxKeyLen, keyStr, valStr,
			)
		}
	}
}

func colorizeValue(v interface{}) string {
	switch val := v.(type) {
	case string:
		return colorString + val + colorReset
	case float64:
		return colorNumber + flatValue(v) + colorReset
	case bool:
		return colorBool + flatValue(v) + colorReset
	case nil:
		return colorNull + "-" + colorReset
	case []interface{}:
		if isScalarList(val) {
			parts := make([]string, len(val))
			for i, item := range val {
				parts[i] = flatValue(item)
			}
			return colorString + strings.Join(parts, ", ") +
				colorReset
		}
		return fmt.Sprintf("(%d items)", len(val))
	default:
		return fmt.Sprintf("%v", v)
	}
}

func isScalarList(arr []interface{}) bool {
	for _, v := range arr {
		switch v.(type) {
		case map[string]interface{}, []interface{}:
			return false
		}
	}
	return true
}

func formatValue(v interface{}, color bool) string {
	if color {
		return colorizeValue(v)
	}
	return flatValue(v)
}
