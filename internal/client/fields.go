package client

import (
	"encoding/json"
	"fmt"
	"strings"
)

type FieldInfo struct {
	JsonPath string `json:"jsonPath"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Type     string `json:"type"`
}

func (c *Client) FetchCustomFieldPaths() ([]string, error) {
	data, _, err := c.Do("GET", "/company/people/fields", nil)
	if err != nil {
		return nil, fmt.Errorf("fetching fields: %w", err)
	}

	var fields []struct {
		JsonPath string `json:"jsonPath"`
		Category string `json:"category"`
		TypeData struct {
			Type string `json:"type"`
		} `json:"typeData"`
	}
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, fmt.Errorf("parsing fields: %w", err)
	}

	var paths []string
	for _, f := range fields {
		if isCustomCategory(f.Category) {
			path := "/" + strings.ReplaceAll(f.JsonPath, ".", "/")
			paths = append(paths, path)
		}
	}
	return paths, nil
}

func isCustomCategory(cat string) bool {
	if strings.HasPrefix(cat, "category_") {
		return true
	}
	return false
}
