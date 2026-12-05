package logger

import (
	"bytes"
	"errors"
	"log/slog"
	"reflect"
	"strings"
	"testing"
)

func TestPrepareLogPreservesStructuredArguments(t *testing.T) {
	msg, attrs := prepareLog("created", []any{"user_id", int64(7), "name", "alice"})
	if msg != "created" || !reflect.DeepEqual(attrs, []any{"user_id", int64(7), "name", "alice"}) {
		t.Fatalf("got %q %#v", msg, attrs)
	}
}

func TestPrepareLogPreservesStructuredAttributes(t *testing.T) {
	input := []any{"data", "payload", slog.String("name", "alice")}
	msg, attrs := prepareLog("created", input)
	if msg != "created" || !reflect.DeepEqual(attrs, input) {
		t.Fatalf("got %q %#v", msg, attrs)
	}
}

func TestPrepareLogFormatsLegacyDataAndPreservesError(t *testing.T) {
	wantErr := errors.New("boom")
	msg, attrs := prepareLog("workflow=%s assets=%d", []any{"data", "wf-1", 2, "error", wantErr})
	if msg != "workflow=wf-1 assets=2" {
		t.Fatalf("message = %q", msg)
	}
	if !reflect.DeepEqual(attrs, []any{"error", wantErr}) {
		t.Fatalf("attrs = %#v", attrs)
	}
}

func TestPrepareLogGroupsLegacyExtraData(t *testing.T) {
	msg, attrs := prepareLog("completed", []any{"data", "wf-1", 2})
	if msg != "completed" || !reflect.DeepEqual(attrs, []any{"data", []any{"wf-1", 2}}) {
		t.Fatalf("got %q %#v", msg, attrs)
	}
}

func TestPrepareLogGroupsEvenLengthLegacyData(t *testing.T) {
	msg, attrs := prepareLog("completed", []any{"data", "2026-07", 3, 5})
	if msg != "completed" || !reflect.DeepEqual(attrs, []any{"data", []any{"2026-07", 3, 5}}) {
		t.Fatalf("got %q %#v", msg, attrs)
	}
}

func TestPrepareLogIgnoresEscapedPercentWhenCountingFormatVerbs(t *testing.T) {
	msg, attrs := prepareLog("workflow=%s progress=100%%", []any{"data", "wf-1"})
	if msg != "workflow=wf-1 progress=100%" || attrs != nil {
		t.Fatalf("got %q %#v", msg, attrs)
	}
}

func TestCorrectedLegacyLogPatternsProduceCleanOutput(t *testing.T) {
	tests := []struct {
		name string
		msg  string
		args []any
		want string
	}{
		{
			name: "specific asset query",
			msg:  "[AI-Chat] 检测到特定资产编号=%s，RAG最大结果数=%d，每集合=%d",
			args: []any{"data", "IT-001", 15, 8},
			want: "资产编号=IT-001，RAG最大结果数=15，每集合=8",
		},
		{
			name: "collection counts",
			msg:  "[AI-Chat] 集合=%s: 文档数=%d, 匹配数=%d",
			args: []any{"data", "assets", 12, 3},
			want: "集合=assets: 文档数=12, 匹配数=3",
		},
		{
			name: "disabled todo setting",
			msg:  "todo notifier: setting (%d) %s is disabled",
			args: []any{"data", int64(42), "采购通知"},
			want: "setting (42) 采购通知 is disabled",
		},
		{
			name: "todo dispatch positions",
			msg:  "todo notifier: dispatching workflow=%s via setting=(%d) %s to role=%s",
			args: []any{"data", "wf-1", int64(42), "采购通知", "purchase"},
			want: "workflow=wf-1 via setting=(42) 采购通知 to role=purchase",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg, attrs := prepareLog(tt.msg, tt.args)
			var output bytes.Buffer
			slog.New(slog.NewTextHandler(&output, nil)).Info(msg, attrs...)
			got := output.String()
			if strings.Contains(got, "%!") {
				t.Fatalf("corrupt formatted output: %s", got)
			}
			if !strings.Contains(got, tt.want) {
				t.Fatalf("output %q does not contain %q", got, tt.want)
			}
		})
	}
}
