package service

import (
	"context"
	"fmt"

	"ITAssetPro/internal/model"
)

// RefreshToolDefinitionEmbeddings reconciles the vector collection to the
// current approved, active, executable read catalog.
func RefreshToolDefinitionEmbeddings(ctx context.Context) (int, error) {
	if GetChromemDB() == nil {
		return 0, fmt.Errorf("向量数据库未初始化")
	}
	return reconcileAIToolVectorCollection(ctx, model.DB)
}

// SyncSingleToolDefinition deliberately reconciles the whole governed set so
// an update cannot leave stale or newly-unapproved descriptors behind.
func SyncSingleToolDefinition(ctx context.Context, _ model.ToolDefinition) (int, error) {
	return RefreshToolDefinitionEmbeddings(ctx)
}

// DeleteToolDefinitionFromVector reconciles the whole governed set after a
// logical definition is removed.
func DeleteToolDefinitionFromVector(ctx context.Context, _ int64) (int, error) {
	return RefreshToolDefinitionEmbeddings(ctx)
}
