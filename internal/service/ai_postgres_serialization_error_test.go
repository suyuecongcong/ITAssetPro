package service

import (
	"errors"
	"fmt"
	"testing"
)

type testSQLStateError struct {
	state   string
	message string
}

func (e testSQLStateError) Error() string    { return e.message }
func (e testSQLStateError) SQLState() string { return e.state }

func TestNormalizeProposalErrorClassifiesDatabaseConcurrency(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantCode   string
		wantStatus int
	}{
		{"normal/existing typed conflict is preserved", NewConflictAIError(errors.New("typed")), AIErrorCodeConflict, 409},
		{"normal/SQLite lock remains a conflict", errors.New("database is locked"), AIErrorCodeConflict, 409},
		{"boundary/PostgreSQL serialization SQL state is a conflict", testSQLStateError{state: "40001", message: "serialization failure"}, AIErrorCodeConflict, 409},
		{"boundary/PostgreSQL deadlock SQL state is a conflict", testSQLStateError{state: "40P01", message: "deadlock"}, AIErrorCodeConflict, 409},
		{"boundary/wrapped PostgreSQL state remains a conflict", fmt.Errorf("commit failed: %w", testSQLStateError{state: "40001", message: "serialization failure"}), AIErrorCodeConflict, 409},
		{"error/driver SQLSTATE text is a conflict", errors.New("ERROR: could not serialize access (SQLSTATE 40001)"), AIErrorCodeConflict, 409},
		{"error/driver deadlock text is a conflict", errors.New("ERROR: deadlock detected (SQLSTATE 40P01)"), AIErrorCodeConflict, 409},
		{"error/unclassified database failure stays fail closed", errors.New("connection reset"), AIErrorCodeDependencyBadGateway, 502},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := asAIError(normalizeProposalError("confirm AI action proposal", tc.err))
			if got.Code != tc.wantCode || got.HTTPStatus != tc.wantStatus {
				t.Fatalf("normalized error code=%q status=%d, want code=%q status=%d", got.Code, got.HTTPStatus, tc.wantCode, tc.wantStatus)
			}
		})
	}
}
