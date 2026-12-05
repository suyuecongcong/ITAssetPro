package service

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"ITAssetPro/config"
	"ITAssetPro/internal/pkg/logger"

	chromem "github.com/philippgille/chromem-go"
)

type appLogEntry struct {
	ID       string
	Content  string
	Metadata map[string]string
}

const localLogLimit = 300

var (
	localLogMu sync.RWMutex
	localLogs  []appLogEntry
)

func buildAppLogEntry(category, message string) (appLogEntry, chromem.Document) {
	ts := time.Now()
	logID := fmt.Sprintf("log_%d", ts.UnixNano())
	content := fmt.Sprintf("[%s] %s: %s", ts.Format("2006-01-02 15:04:05"), category, message)
	metadata := map[string]string{
		"category":  category,
		"timestamp": ts.Format(time.RFC3339),
	}
	entry := appLogEntry{
		ID:       logID,
		Content:  content,
		Metadata: metadata,
	}
	doc := chromem.Document{
		ID:       logID,
		Content:  content,
		Metadata: metadata,
	}
	return entry, doc
}

func appendLocalLog(entry appLogEntry) {
	localLogMu.Lock()
	defer localLogMu.Unlock()
	localLogs = append(localLogs, entry)
	if len(localLogs) > localLogLimit {
		localLogs = localLogs[len(localLogs)-localLogLimit:]
	}
}

func queryLocalLogs(query string, limit int) []map[string]interface{} {
	localLogMu.RLock()
	defer localLogMu.RUnlock()
	if limit <= 0 {
		limit = 20
	}
	filter := strings.TrimSpace(query)
	if filter == "" || filter == "最近日志" {
		filter = ""
	}
	results := make([]map[string]interface{}, 0, limit)
	for i := len(localLogs) - 1; i >= 0 && len(results) < limit; i-- {
		entry := localLogs[i]
		if filter != "" && !strings.Contains(entry.Content, filter) {
			continue
		}
		results = append(results, map[string]interface{}{
			"id":         entry.ID,
			"content":    entry.Content,
			"similarity": 1,
			"metadata":   entry.Metadata,
		})
	}
	return results
}

// AppLog captures a runtime log entry and stores it in the vector database.
func AppLog(category, message string) {
	entry, doc := buildAppLogEntry(category, message)
	appendLocalLog(entry)
	if GetChromemDB() == nil {
		return
	}
	EnqueueNotify(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		col := GetCollection(collectionAppLogs)
		if col == nil {
			return
		}
		err := col.AddDocument(ctx, doc)
		if err != nil {
			logger.Error("[AppLog] 写入向量数据库失败:", "error", err)

		}
	})
}

// AppLogSync captures a runtime log entry synchronously.
func AppLogSync(ctx context.Context, category, message string) error {
	if GetChromemDB() == nil {
		entry, _ := buildAppLogEntry(category, message)
		appendLocalLog(entry)
		return fmt.Errorf("向量数据库未初始化")
	}
	entry, doc := buildAppLogEntry(category, message)
	appendLocalLog(entry)
	return AddDocumentToCollection(ctx, collectionAppLogs, doc.ID, doc.Content, doc.Metadata)
}

// QueryAppLogs queries recent app logs from the vector database.
func QueryAppLogs(ctx context.Context, query string, limit int) ([]map[string]interface{}, error) {
	cfg := config.GetConfig()
	localResults := queryLocalLogs(query, limit)
	if cfg == nil || !cfg.AI.EnableVector {
		return localResults, nil
	}
	if GetChromemDB() == nil {
		return localResults, nil
	}
	if limit <= 0 {
		limit = 20
	}

	col := GetCollection(collectionAppLogs)
	if col == nil {
		return localResults, nil
	}

	count := col.Count()
	if count == 0 {
		return localResults, nil
	}
	if limit > count {
		limit = count
	}

	// Use a generic query if empty
	if query == "" {
		query = "最近日志"
	}

	results, err := col.Query(ctx, query, limit, nil, nil)
	if err != nil {
		logger.Error("[AppLog] 查询日志失败:", "error", err)

		return localResults, nil
	}

	if len(localResults) >= limit {
		return localResults, nil
	}

	logs := make([]map[string]interface{}, 0, len(results))
	for _, r := range results {
		logs = append(logs, map[string]interface{}{
			"id":         r.ID,
			"content":    r.Content,
			"similarity": r.Similarity,
			"metadata":   r.Metadata,
		})
	}
	if len(localResults) == 0 {
		return logs, nil
	}
	merged := make([]map[string]interface{}, 0, limit)
	seen := make(map[string]struct{}, len(localResults))
	for _, item := range localResults {
		if id, ok := item["id"].(string); ok {
			seen[id] = struct{}{}
		}
		merged = append(merged, item)
		if len(merged) >= limit {
			return merged, nil
		}
	}
	for _, item := range logs {
		id, _ := item["id"].(string)
		if id != "" {
			if _, exists := seen[id]; exists {
				continue
			}
		}
		merged = append(merged, item)
		if len(merged) >= limit {
			break
		}
	}
	return merged, nil
}
