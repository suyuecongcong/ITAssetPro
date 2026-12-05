package service

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode"

	"ITAssetPro/config"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/pkg/logger"

	chromem "github.com/philippgille/chromem-go"
	"gorm.io/gorm"
)

const (
	chromemDBPath              = "./data/chromem_db"
	collectionKnowledge        = "knowledge_base"
	collectionTools            = "tool_definitions"
	collectionAssets           = "assets"
	collectionAssetFlows       = "asset_flows"
	collectionRepairs          = "repairs"
	collectionAppLogs          = "app_logs"
	collectionOperationLogs    = "operation_logs"
	collectionNotificationLogs = "notification_logs"
	collectionInventory        = "inventory_records"
	collectionChatHistory      = "chat_history"
	collectionChatSessions     = "chat_sessions"
	collectionSuppliers        = "suppliers"
	collectionDepartments      = "departments"
	collectionUsers            = "users"
	collectionAssetCategories  = "asset_categories"
	collectionAppSettings      = "app_settings"
	collectionSessionTokens    = "session_tokens"
	collectionDeptManagers     = "department_manager_assignments"
	collectionDeptITEngineers  = "department_it_engineer_assignments"
	collectionWorkflows        = "workflows"
	collectionWorkflowSteps    = "workflow_steps"
	collectionWorkflowTpls     = "workflow_templates"
	collectionAssetSnapshots   = "asset_snapshots"
	collectionReceiveEvents    = "asset_receive_events"
	collectionReceiveBatch     = "asset_receive_batch_events"
	collectionWecomSyncLogs    = "wecom_sync_logs"
	collectionWxUsers          = "wx_users"
	collectionWxMessages       = "wx_messages"
	collectionTodoSettings     = "todo_notification_settings"
	collectionInventoryTasks   = "inventory_tasks"
	collectionVectorDocuments  = "vector_documents"
	localEmbedDim              = 384
)

var (
	chromemDB   *chromem.DB
	chromemOnce sync.Once
	chromemMu   sync.RWMutex
)

// chromemEmbeddingFunc returns an EmbeddingFunc based on the configured embedding_type.
// "local" (default): uses a built-in hash-based embedding that works fully offline.
// "api": uses the OpenAI-compatible embedding API endpoint.
func chromemEmbeddingFunc() chromem.EmbeddingFunc {
	cfg := config.GetConfig()
	embType := "local"
	if cfg != nil && strings.TrimSpace(cfg.AI.EmbeddingType) != "" {
		embType = strings.TrimSpace(cfg.AI.EmbeddingType)
	}

	if embType == "api" {
		baseURL := ""
		apiKey := ""
		model := "text-embedding-3-small"
		if cfg != nil {
			baseURL = strings.TrimRight(strings.TrimSpace(cfg.AI.Vector.BaseURL), "/")
			apiKey = strings.TrimSpace(cfg.AI.Vector.APIKey)
			if m := strings.TrimSpace(cfg.AI.Vector.Model); m != "" {
				model = m
			}
		}
		if baseURL == "" || strings.TrimSpace(model) == "" {
			logger.Info("[ChromemDB] embedding_type=api 但向量配置不完整，回退使用本地嵌入")

			return localHashEmbeddingFunc()
		}
		logger.Info("[ChromemDB] 使用API嵌入模式: model=", "data", baseURL, model)

		return chromem.NewEmbeddingFuncOpenAICompat(baseURL, apiKey, model, nil)
	}

	logger.Info("[ChromemDB] 使用本地哈希嵌入模式 (无需外部API)")

	return localHashEmbeddingFunc()
}

// localHashEmbeddingFunc returns a fully local embedding function using feature hashing.
// It uses character n-grams and word n-grams with the hashing trick to produce
// a fixed-dimension normalized vector. No external API required.
func localHashEmbeddingFunc() chromem.EmbeddingFunc {
	return func(_ context.Context, text string) ([]float32, error) {
		return hashEmbed(text, localEmbedDim), nil
	}
}

// identifierPattern matches hyphenated identifiers like TY-DZ-1252, SN-12345, etc.
var identifierPattern = regexp.MustCompile(`(?i)[A-Za-z]{1,5}[-_][A-Za-z]{1,5}[-_]\d{2,10}`)

// hashEmbed produces a normalized embedding vector using feature hashing.
func hashEmbed(text string, dim int) []float32 {
	// Guard against non-positive or oversized dims to keep int->uint32 conversion safe.
	if dim <= 0 || int64(dim) > int64(math.MaxUint32) {
		dim = localEmbedDim
	}
	vec := make([]float32, dim)
	text = strings.ToLower(strings.TrimSpace(text))
	if text == "" {
		// Return a zero vector for empty text
		vec[0] = 1.0
		return vec
	}

	// Tokenize: split on whitespace and punctuation for CJK-friendly tokenization
	tokens := tokenize(text)

	// Word unigrams (weight 2.0)
	for _, w := range tokens {
		h := fnv32a(w)
		// #nosec G115 -- dim is guarded above to be within uint32 range.
		idx := h % uint32(dim)
		if h&1 == 0 {
			vec[idx] += 2.0
		} else {
			vec[idx] -= 2.0
		}
	}

	// Word bigrams (weight 1.5)
	for i := 0; i < len(tokens)-1; i++ {
		bigram := tokens[i] + "|" + tokens[i+1]
		h := fnv32a(bigram)
		// #nosec G115 -- dim is guarded above to be within uint32 range.
		idx := h % uint32(dim)
		if h&1 == 0 {
			vec[idx] += 1.5
		} else {
			vec[idx] -= 1.5
		}
	}

	// Identifier-level features (weight 4.0) — high weight for identifiers like TY-DZ-1252
	// This ensures different asset numbers produce very different embeddings
	identifiers := identifierPattern.FindAllString(text, -1)
	for _, id := range identifiers {
		// Hash the complete identifier with high weight
		h := fnv32a("ID:" + id)
		// #nosec G115 -- dim is guarded above to be within uint32 range.
		idx := h % uint32(dim)
		if h&1 == 0 {
			vec[idx] += 4.0
		} else {
			vec[idx] -= 4.0
		}
		// Also hash the numeric suffix separately for extra discrimination
		parts := strings.FieldsFunc(id, func(r rune) bool { return r == '-' || r == '_' })
		if len(parts) > 0 {
			lastPart := parts[len(parts)-1]
			h2 := fnv32a("NUM:" + lastPart)
			// #nosec G115 -- dim is guarded above to be within uint32 range.
			idx2 := h2 % uint32(dim)
			if h2&1 == 0 {
				vec[idx2] += 3.0
			} else {
				vec[idx2] -= 3.0
			}
		}
	}

	// Character 3-grams (weight 1.0) — good for CJK characters
	runes := []rune(text)
	for i := 0; i <= len(runes)-3; i++ {
		gram := string(runes[i : i+3])
		h := fnv32a(gram)
		// #nosec G115 -- dim is guarded above to be within uint32 range.
		idx := h % uint32(dim)
		if h&1 == 0 {
			vec[idx] += 1.0
		} else {
			vec[idx] -= 1.0
		}
	}

	// Character 2-grams (weight 0.5) — captures character pairs
	for i := 0; i <= len(runes)-2; i++ {
		gram := string(runes[i : i+2])
		h := fnv32a(gram)
		// #nosec G115 -- dim is guarded above to be within uint32 range.
		idx := h % uint32(dim)
		if h&1 == 0 {
			vec[idx] += 0.5
		} else {
			vec[idx] -= 0.5
		}
	}

	// L2 normalize (chromem-go requires normalized vectors)
	var norm float64
	for _, v := range vec {
		norm += float64(v) * float64(v)
	}
	if norm > 0 {
		norm = math.Sqrt(norm)
		for i := range vec {
			vec[i] = float32(float64(vec[i]) / norm)
		}
	} else {
		vec[0] = 1.0
	}
	return vec
}

// tokenize splits text into tokens, handling CJK characters as individual tokens.
// Hyphenated identifiers (e.g., TY-DZ-1252) are preserved as single tokens for better discrimination.
func tokenize(text string) []string {
	// First, extract and mark identifiers to preserve them as whole tokens
	idMatches := identifierPattern.FindAllStringIndex(text, -1)
	idSet := make(map[int]int) // start -> end for identifier ranges
	for _, m := range idMatches {
		idSet[m[0]] = m[1]
	}

	var tokens []string
	var buf []rune
	bytePos := 0
	runes := []rune(text)

	for i := 0; i < len(runes); i++ {
		// Check if current byte position starts an identifier
		if end, ok := idSet[bytePos]; ok {
			// Flush buffer
			if len(buf) > 0 {
				tokens = append(tokens, string(buf))
				buf = buf[:0]
			}
			// Find the rune index for the end byte position
			idRunes := []rune{}
			for i < len(runes) && bytePos < end {
				idRunes = append(idRunes, runes[i])
				bytePos += len(string(runes[i]))
				i++
			}
			i-- // compensate for outer loop increment
			tokens = append(tokens, string(idRunes))
			continue
		}

		r := runes[i]
		bytePos += len(string(r))

		if unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hangul, r) || unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hiragana, r) {
			// Flush Latin buffer
			if len(buf) > 0 {
				tokens = append(tokens, string(buf))
				buf = buf[:0]
			}
			// Each CJK character is its own token
			tokens = append(tokens, string(r))
		} else if unicode.IsLetter(r) || unicode.IsDigit(r) {
			buf = append(buf, r)
		} else {
			// Whitespace / punctuation: flush buffer
			if len(buf) > 0 {
				tokens = append(tokens, string(buf))
				buf = buf[:0]
			}
		}
	}
	if len(buf) > 0 {
		tokens = append(tokens, string(buf))
	}
	return tokens
}

// fnv32a is a fast 32-bit FNV-1a hash function.
func fnv32a(s string) uint32 {
	h := uint32(2166136261)
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return h
}

// InitChromemDB initializes the local chromem-go vector database.
func InitChromemDB() error {
	var initErr error
	chromemOnce.Do(func() {
		if err := os.MkdirAll(chromemDBPath, 0o750); err != nil {
			initErr = fmt.Errorf("创建向量数据库目录失败: %w", err)
			return
		}

		absPath, _ := filepath.Abs(chromemDBPath)
		logger.Info("[ChromemDB] 初始化本地向量数据库:", "data", absPath)

		db, err := chromem.NewPersistentDB(chromemDBPath, false)
		if err != nil {
			initErr = fmt.Errorf("初始化向量数据库失败: %w", err)
			return
		}

		chromemDB = db
		logger.Info("[ChromemDB] 向量数据库初始化成功")

		// 确保所有集合存在
		ensureCollections()
	})
	return initErr
}

// GetChromemDB returns the chromem database instance.
func GetChromemDB() *chromem.DB {
	chromemMu.RLock()
	defer chromemMu.RUnlock()
	return chromemDB
}

func ensureCollections() {
	if chromemDB == nil {
		return
	}
	ef := chromemEmbeddingFunc()
	collections := []string{
		collectionKnowledge,
		collectionTools,
		collectionAssets,
		collectionAssetFlows,
		collectionRepairs,
		collectionAppLogs,
		collectionOperationLogs,
		collectionNotificationLogs,
		collectionInventory,
		collectionSuppliers,
		collectionDepartments,
		collectionUsers,
		collectionAssetCategories,
		collectionAppSettings,
		collectionSessionTokens,
		collectionDeptManagers,
		collectionDeptITEngineers,
		collectionWorkflows,
		collectionWorkflowSteps,
		collectionWorkflowTpls,
		collectionAssetSnapshots,
		collectionReceiveEvents,
		collectionReceiveBatch,
		collectionWecomSyncLogs,
		collectionWxUsers,
		collectionWxMessages,
		collectionTodoSettings,
		collectionInventoryTasks,
		collectionVectorDocuments,
	}
	for _, name := range collections {
		_, err := chromemDB.GetOrCreateCollection(name, nil, ef)
		if err != nil {
			logger.Error("[ChromemDB] 创建集合 失败:", "data", name, "error", err)

		}
	}
}

// GetCollection returns a chromem collection by name, creating it if needed.
func GetCollection(name string) *chromem.Collection {
	if chromemDB == nil {
		return nil
	}
	ef := chromemEmbeddingFunc()
	col, err := chromemDB.GetOrCreateCollection(name, nil, ef)
	if err != nil {
		logger.Error("[ChromemDB] 获取集合 失败:", "data", name, "error", err)

		return nil
	}
	return col
}

// AddDocumentToCollection adds a single document to a collection.
func AddDocumentToCollection(ctx context.Context, collName, docID, content string, metadata map[string]string) error {
	col := GetCollection(collName)
	if col == nil {
		return fmt.Errorf("集合 %s 不可用", collName)
	}
	return col.AddDocument(ctx, chromem.Document{
		ID:       docID,
		Content:  content,
		Metadata: metadata,
	})
}

// AddDocumentsToCollection adds multiple documents to a collection.
func AddDocumentsToCollection(ctx context.Context, collName string, docs []chromem.Document) error {
	col := GetCollection(collName)
	if col == nil {
		return fmt.Errorf("集合 %s 不可用", collName)
	}
	if len(docs) == 0 {
		return nil
	}
	return col.AddDocuments(ctx, docs, 1)
}

// QueryCollection queries a collection for similar documents.
func QueryCollection(ctx context.Context, collName string, query string, nResults int, where map[string]string, whereDoc map[string]string) ([]chromem.Result, error) {
	col := GetCollection(collName)
	if col == nil {
		return nil, fmt.Errorf("集合 %s 不可用", collName)
	}
	if nResults <= 0 {
		nResults = 6
	}
	count := col.Count()
	if count == 0 {
		return nil, nil
	}
	if nResults > count {
		nResults = count
	}
	return col.Query(ctx, query, nResults, where, whereDoc)
}

// rankAIToolDescriptors ranks only the already-authorized catalog rows supplied
// by the caller. Similarity can order candidates, but cannot add executability.
func rankAIToolDescriptors(query string, descriptors []AIToolDescriptor, limit int) []AIToolDescriptor {
	if limit <= 0 || limit > len(descriptors) {
		limit = len(descriptors)
	}
	ranked := append([]AIToolDescriptor(nil), descriptors...)
	query = strings.TrimSpace(query)
	if query == "" {
		sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].ToolKey < ranked[j].ToolKey })
		return ranked[:limit]
	}
	queryVector := hashEmbed(query, localEmbedDim)
	type scoredDescriptor struct {
		descriptor AIToolDescriptor
		score      float64
	}
	scored := make([]scoredDescriptor, 0, len(ranked))
	for _, descriptor := range ranked {
		content := strings.Join([]string{descriptor.ToolKey, descriptor.Title, descriptor.Description}, " ")
		candidateVector := hashEmbed(content, localEmbedDim)
		var score float64
		for index := range queryVector {
			score += float64(queryVector[index] * candidateVector[index])
		}
		scored = append(scored, scoredDescriptor{descriptor: descriptor, score: score})
	}
	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].score == scored[j].score {
			return scored[i].descriptor.ToolKey < scored[j].descriptor.ToolKey
		}
		return scored[i].score > scored[j].score
	})
	result := make([]AIToolDescriptor, 0, limit)
	for _, item := range scored[:limit] {
		result = append(result, item.descriptor)
	}
	return result
}

func loadApprovedAIToolVectorDocuments(ctx context.Context, db *gorm.DB) ([]chromem.Document, error) {
	if db == nil {
		return nil, NewDependencyBadGatewayAIError(fmt.Errorf("AI tool vector source database is unavailable"))
	}
	var rows []aiToolCatalogRow
	if err := db.WithContext(ctx).Table("tool_definitions AS td").
		Select(`td.name AS tool_key, td.title, td.description,
			v.version, v.implementation_key, v.input_schema, v.operation_type`).
		Joins("JOIN ai_tool_versions AS v ON v.id = td.active_version_id AND v.tool_definition_id = td.id").
		Where("td.enabled = ? AND td.ai_enabled = ?", true, true).
		Where("v.review_status = ? AND v.operation_type = ? AND v.confirmation_required = ?", model.AIToolReviewApproved, model.AIToolOperationRead, false).
		Order("td.name ASC").Scan(&rows).Error; err != nil {
		return nil, err
	}
	documents := make([]chromem.Document, 0, len(rows))
	for _, row := range rows {
		if !isStaticReadImplementationKey(row.ImplementationKey) {
			continue
		}
		content := fmt.Sprintf("工具:%s\n描述:%s\n参数:%s", row.Title, row.Description, row.InputSchema)
		documents = append(documents, chromem.Document{
			ID:      fmt.Sprintf("ai_tool_%s_v%d", row.ToolKey, row.Version),
			Content: content,
			Metadata: map[string]string{
				"source_type":        "approved_ai_tool",
				"name":               row.ToolKey,
				"implementation_key": row.ImplementationKey,
				"version":            fmt.Sprintf("%d", row.Version),
			},
		})
	}
	return documents, nil
}

func reconcileAIToolVectorCollection(ctx context.Context, db *gorm.DB) (int, error) {
	documents, err := loadApprovedAIToolVectorDocuments(ctx, db)
	if err != nil {
		return 0, err
	}
	if _, err := PurgeCollection(ctx, collectionTools, 200); err != nil {
		return 0, fmt.Errorf("reconcile AI tool vectors: %w", err)
	}
	count := 0
	for start := 0; start < len(documents); start += 50 {
		end := min(start+50, len(documents))
		if err := AddDocumentsToCollection(ctx, collectionTools, documents[start:end]); err != nil {
			return count, fmt.Errorf("reconcile AI tool vector batch: %w", err)
		}
		count += end - start
	}
	return count, nil
}

// DeleteFromCollection removes a document by ID.
func DeleteFromCollection(ctx context.Context, collName string, docIDs ...string) error {
	col := GetCollection(collName)
	if col == nil {
		return fmt.Errorf("集合 %s 不可用", collName)
	}
	if len(docIDs) == 0 {
		return nil
	}
	return col.Delete(ctx, nil, nil, docIDs...)
}

// PurgeCollection removes all documents from a collection.
func PurgeCollection(ctx context.Context, collName string, batchSize int) (int, error) {
	col := GetCollection(collName)
	if col == nil {
		return 0, fmt.Errorf("集合 %s 不可用", collName)
	}
	if batchSize <= 0 {
		batchSize = 200
	}
	deleted := 0
	for {
		count := col.Count()
		if count == 0 {
			break
		}
		limit := batchSize
		if limit > count {
			limit = count
		}
		results, err := col.Query(ctx, "全部记录", limit, nil, nil)
		if err != nil {
			return deleted, err
		}
		if len(results) == 0 {
			break
		}
		ids := make([]string, 0, len(results))
		seen := make(map[string]struct{}, len(results))
		for _, r := range results {
			if strings.TrimSpace(r.ID) == "" {
				continue
			}
			if _, ok := seen[r.ID]; ok {
				continue
			}
			seen[r.ID] = struct{}{}
			ids = append(ids, r.ID)
		}
		if len(ids) == 0 {
			break
		}
		if err := col.Delete(ctx, nil, nil, ids...); err != nil {
			return deleted, err
		}
		deleted += len(ids)
	}
	return deleted, nil
}

// GetCollectionCount returns the approximate document count in a collection.
func GetCollectionCount(collName string) int {
	col := GetCollection(collName)
	if col == nil {
		return 0
	}
	return col.Count()
}

// ChromemStatus returns a status summary of the vector database.
func ChromemStatus() map[string]interface{} {
	if chromemDB == nil {
		return map[string]interface{}{
			"status": "未初始化",
		}
	}
	absPath, _ := filepath.Abs(chromemDBPath)
	collections := []string{
		collectionKnowledge,
		collectionTools,
		collectionAssets,
		collectionAssetFlows,
		collectionRepairs,
		collectionAppLogs,
		collectionOperationLogs,
		collectionNotificationLogs,
		collectionInventory,
		collectionChatHistory,
		collectionSuppliers,
		collectionDepartments,
		collectionUsers,
		collectionAssetCategories,
		collectionAppSettings,
		collectionSessionTokens,
		collectionDeptManagers,
		collectionDeptITEngineers,
		collectionWorkflows,
		collectionWorkflowSteps,
		collectionWorkflowTpls,
		collectionAssetSnapshots,
		collectionReceiveEvents,
		collectionReceiveBatch,
		collectionWecomSyncLogs,
		collectionWxUsers,
		collectionWxMessages,
		collectionTodoSettings,
		collectionInventoryTasks,
		collectionVectorDocuments,
	}
	counts := map[string]int{}
	total := 0
	for _, name := range collections {
		c := GetCollectionCount(name)
		counts[name] = c
		total += c
	}
	return map[string]interface{}{
		"status":      "运行中",
		"path":        absPath,
		"collections": counts,
		"total_docs":  total,
	}
}

// QueryCollectionDocs returns recent documents from a collection for admin browsing.
func QueryCollectionDocs(ctx context.Context, collName, query string, limit int) ([]map[string]interface{}, error) {
	if GetChromemDB() == nil {
		return nil, fmt.Errorf("向量数据库未初始化")
	}
	allowed := map[string]struct{}{
		collectionKnowledge:        {},
		collectionTools:            {},
		collectionAssets:           {},
		collectionAssetFlows:       {},
		collectionRepairs:          {},
		collectionAppLogs:          {},
		collectionOperationLogs:    {},
		collectionNotificationLogs: {},
		collectionInventory:        {},
		collectionSuppliers:        {},
		collectionDepartments:      {},
		collectionUsers:            {},
		collectionAssetCategories:  {},
		collectionAppSettings:      {},
		collectionSessionTokens:    {},
		collectionDeptManagers:     {},
		collectionDeptITEngineers:  {},
		collectionWorkflows:        {},
		collectionWorkflowSteps:    {},
		collectionWorkflowTpls:     {},
		collectionAssetSnapshots:   {},
		collectionReceiveEvents:    {},
		collectionReceiveBatch:     {},
		collectionWecomSyncLogs:    {},
		collectionWxUsers:          {},
		collectionWxMessages:       {},
		collectionTodoSettings:     {},
		collectionInventoryTasks:   {},
		collectionVectorDocuments:  {},
	}
	if _, ok := allowed[collName]; !ok {
		return nil, fmt.Errorf("集合不存在")
	}
	if limit <= 0 {
		limit = 20
	}
	col := GetCollection(collName)
	if col == nil {
		return nil, fmt.Errorf("集合不可用")
	}
	count := col.Count()
	if count == 0 {
		return []map[string]interface{}{}, nil
	}
	if limit > count {
		limit = count
	}
	if strings.TrimSpace(query) == "" {
		query = "最近记录"
	}
	results, err := col.Query(ctx, query, limit, nil, nil)
	if err != nil {
		return nil, err
	}
	items := make([]map[string]interface{}, 0, len(results))
	for _, r := range results {
		items = append(items, map[string]interface{}{
			"id":         r.ID,
			"content":    r.Content,
			"metadata":   r.Metadata,
			"similarity": r.Similarity,
		})
	}
	return items, nil
}
