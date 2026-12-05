package handler

import (
	"encoding/json"
	"strconv"
	"strings"
)

// FlexibleStringList is a helper type that accepts string or number arrays in JSON.
type FlexibleStringList []string

func (l *FlexibleStringList) UnmarshalJSON(data []byte) error {
	if len(data) == 0 || string(data) == "null" {
		*l = nil
		return nil
	}

	var raw []json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	result := make([]string, 0, len(raw))
	for _, item := range raw {
		var s string
		if err := json.Unmarshal(item, &s); err == nil {
			s = strings.TrimSpace(s)
			if s != "" {
				result = append(result, s)
			}
			continue
		}

		var num json.Number
		if err := json.Unmarshal(item, &num); err == nil {
			str := strings.TrimSpace(num.String())
			if str != "" {
				result = append(result, str)
			}
		}
	}

	*l = result
	return nil
}

// ToInt64Slice converts the list into int64 ids while tolerating empty/invalid entries.
func (l FlexibleStringList) ToInt64Slice() ([]int64, error) {
	if len(l) == 0 {
		return []int64{}, nil
	}

	parsed := make([]int64, 0, len(l))
	for _, raw := range l {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			continue
		}
		parsed = append(parsed, id)
	}

	return parsed, nil
}
