package handler

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

// parseSQLiteDateTime parses a SQLite datetime string (with or without fractional
// seconds and timezone) into time.Time. The SQLite driver returns MAX/MIN of date
// columns as a plain string, not a typed time value, so direct Scan into
// sql.NullTime fails with "unsupported Scan, storing driver.Value type string
// into type *time.Time". This helper tries the common layouts.
func parseSQLiteDateTime(raw string, loc *time.Location) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, fmt.Errorf("empty datetime")
	}
	layouts := []string{
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999-07:00",
		"2006-01-02 15:04:05-07:00",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05.999999",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04:05",
		time.RFC3339Nano,
		time.RFC3339,
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, raw, loc); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("unrecognized datetime %q", raw)
}

// scanSQLiteMaxTime runs an aggregate query (e.g. MAX(updated_at)) on a GORM
// builder and returns the value as a time.Time. Uses sql.NullString to avoid the
// SQLite-driver Scan-into-time.Time error. Returns zero time on parse failure or
// empty result.
func scanSQLiteMaxTime(query *gorm.DB, expr string, loc *time.Location) time.Time {
	var raw sql.NullString
	if err := query.Select(expr).Scan(&raw).Error; err != nil || !raw.Valid || raw.String == "" {
		return time.Time{}
	}
	t, err := parseSQLiteDateTime(raw.String, loc)
	if err != nil {
		return time.Time{}
	}
	return t
}

// scanSQLiteMinTime is the MIN counterpart of scanSQLiteMaxTime.
func scanSQLiteMinTime(query *gorm.DB, expr string, loc *time.Location) time.Time {
	return scanSQLiteMaxTime(query, expr, loc)
}
