package service

import (
	"context"
	"fmt"
	"strings"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/pkg/logger"

	chromem "github.com/philippgille/chromem-go"
)

// RefreshKnowledgeBaseEmbeddings syncs all knowledge base entries to the chromem vector database.
func RefreshKnowledgeBaseEmbeddings(ctx context.Context) (int, error) {
	if GetChromemDB() == nil {
		return 0, fmt.Errorf("向量数据库未初始化")
	}

	entries, err := model.LoadKnowledgeBase()
	if err != nil {
		return 0, err
	}
	if len(entries) == 0 {
		return 0, nil
	}

	col := GetCollection(collectionKnowledge)
	if col == nil {
		return 0, fmt.Errorf("知识库集合不可用")
	}

	docs := make([]chromem.Document, 0, len(entries))
	for _, entry := range entries {
		if strings.TrimSpace(entry.Content) == "" {
			continue
		}
		content := buildKnowledgeBaseEmbeddingInput(entry)
		docID := fmt.Sprintf("kb_%d", entry.ID)
		docs = append(docs, chromem.Document{
			ID:      docID,
			Content: content,
			Metadata: map[string]string{
				"source_type": "knowledge",
				"source_id":   fmt.Sprintf("%d", entry.ID),
				"title":       entry.Title,
			},
		})
	}

	if len(docs) == 0 {
		return 0, nil
	}

	// 批量添加到 chromem
	batchSize := 50
	count := 0
	for i := 0; i < len(docs); i += batchSize {
		end := i + batchSize
		if end > len(docs) {
			end = len(docs)
		}
		if err := AddDocumentsToCollection(ctx, collectionKnowledge, docs[i:end]); err != nil {
			logger.Error("[KnowledgeBase] 同步批次-%d 失败:", "data", i, end, "error", err)

			continue
		}
		count += end - i
	}

	return count, nil
}

// SyncSingleKnowledgeEntry syncs a single knowledge base entry to chromem after create/update.
func SyncSingleKnowledgeEntry(ctx context.Context, entry model.KnowledgeBaseEntry) {
	if GetChromemDB() == nil || strings.TrimSpace(entry.Content) == "" {
		return
	}
	EnqueueNotify(func() {
		content := buildKnowledgeBaseEmbeddingInput(entry)
		docID := fmt.Sprintf("kb_%d", entry.ID)
		err := AddDocumentToCollection(ctx, collectionKnowledge, docID, content, map[string]string{
			"source_type": "knowledge",
			"source_id":   fmt.Sprintf("%d", entry.ID),
			"title":       entry.Title,
		})
		if err != nil {
			logger.Error("[KnowledgeBase] 同步条目 到向量数据库失败:", "data", entry.ID, "error", err)

		}
	})
}

// DeleteKnowledgeEntryFromVector removes a knowledge entry from the vector database.
func DeleteKnowledgeEntryFromVector(ctx context.Context, id int64) {
	if GetChromemDB() == nil {
		return
	}
	EnqueueNotify(func() {
		docID := fmt.Sprintf("kb_%d", id)
		if err := DeleteFromCollection(ctx, collectionKnowledge, docID); err != nil {
			logger.Error("[KnowledgeBase] 从向量数据库删除条目 失败:", "data", id, "error", err)

		}
	})
}

func buildKnowledgeBaseEmbeddingInput(entry model.KnowledgeBaseEntry) string {
	title := strings.TrimSpace(entry.Title)
	content := strings.TrimSpace(entry.Content)
	tags := strings.TrimSpace(entry.Tags)
	if tags != "" {
		return fmt.Sprintf("标题:%s\n标签:%s\n内容:%s", title, tags, content)
	}
	return fmt.Sprintf("标题:%s\n内容:%s", title, content)
}
