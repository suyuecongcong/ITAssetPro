# 本地AI模型集成指南

## 方案对比

### 1. Ollama (推荐)
**优点**：
- 安装简单，一条命令搞定
- 自动管理模型下载和加载
- 支持多种开源模型
- 内存/显存管理智能

**安装步骤**：
```bash
# Linux/macOS
curl -fsSL https://ollama.com/install.sh | sh

# Windows: 下载 ollama-setup.exe

# 启动服务
ollama serve

# 下载模型
ollama pull qwen2.5:7b
ollama pull llama3.1:8b
```

**配置修改**：
```yaml
ai:
  base_url: http://localhost:11434/v1
  model: qwen2.5:7b
  api_key: "ollama"
  timeout_seconds: 60  # 本地模型可能需要更长时间
```

### 2. LM Studio
**优点**：
- 图形界面，用户友好
- 自动硬件优化
- 支持GGUF格式模型

**使用方法**：
1. 下载LM Studio
2. 在模型市场搜索并下载中文模型
3. 启动服务器，通常在 `http://localhost:1234/v1`

### 3. vLLM (高性能)
**适合生产环境**：
```bash
pip install vllm

# 启动API服务器
python -m vllm.entrypoints.openai.api_server \
  --model Qwen/Qwen2.5-7B-Instruct \
  --host 0.0.0.0 \
  --port 8000 \
  --trust-remote-code
```

## 模型推荐

### 中文优化模型
- **Qwen2.5-7B-Instruct**: 阿里开源，中文能力强
- **DeepSeek-Coder-6.7B**: 代码专用，适合技术问答
- **Yi-6B-Chat**: 01实验室，对话质量好

### 硬件需求
| 模型 | 显存 | 内存 | 适用场景 |
|------|------|------|---------|
| Qwen2.5-1.5B | 3GB | 4GB | 轻量级部署 |
| Qwen2.5-7B | 8GB | 16GB | 平衡方案 |
| Qwen2.5-14B | 16GB | 32GB | 高质量 |

## 配置示例

### 开发环境 (Ollama)
```yaml
ai:
  base_url: http://localhost:11434/v1
  model: qwen2.5:7b
  api_key: "ollama"
  timeout_seconds: 60
  text_to_sql_enabled: true
```

### 生产环境 (vLLM)
```yaml
ai:
  base_url: http://model-server:8000/v1
  model: Qwen/Qwen2.5-7B-Instruct
  api_key: "empty"
  timeout_seconds: 120
  text_to_sql_enabled: true
```

## 性能优化

### 1. 模型量化
```bash
# 使用量化版本减少显存
ollama pull qwen2.5:7b-q4_K_M  # 4位量化
```

### 2. 批处理优化
```yaml
ai:
  # 增加批处理大小
  batch_size: 4
  # 启用缓存
  enable_cache: true
```

### 3. GPU加速
确保CUDA环境正确：
```bash
nvidia-smi  # 检查GPU状态
```

## 切换方案

### 云端/本地无缝切换
```yaml
# 开发用本地
ai:
  base_url: ${AI_BASE_URL:-http://localhost:11434/v1}
  model: ${AI_MODEL:-qwen2.5:7b}
  api_key: ${AI_API_KEY:-ollama}

# 生产用云端
# 环境变量: AI_BASE_URL=https://integrate.api.nvidia.com/v1
# 环境变量: AI_MODEL=openai/gpt-oss-120b
# 环境变量: AI_API_KEY=nvapi-xxx
```

## 验证测试

### 测试连接
```bash
curl http://localhost:11434/v1/models \
  -H "Authorization: Bearer ollama"
```

### 测试对话
```bash
curl http://localhost:11434/v1/chat/completions \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer ollama" \
  -d '{
    "model": "qwen2.5:7b",
    "messages": [{"role": "user", "content": "你好"}]
  }'
```

## 故障排除

### 常见问题
1. **显存不足**: 使用更小的模型或量化版本
2. **响应慢**: 检查GPU利用率，考虑模型量化
3. **连接失败**: 确认服务端口和防火墙设置

### 监控指标
- GPU使用率
- 内存占用
- 响应延迟
- 吞吐量 (tokens/second)



工具管道已经正常工作（意图AI选了assets_idle_count，拿到了189台）
但 gemma3:270m 是小模型，看到10条规则的系统提示词后，把规则当成对话来回应
用户输入是JSON格式，小模型从JSON中提取不出实际问题
架构回答：意图AI通过API工具获取数据是正确的设计。向量AI只负责文本嵌入，不应承担数据检索。当前流程正确。


1. 优化系统提示词（解决核心问题）
之前：10条冗长规则，小模型把规则当对话内容回应 之后：2句话精简指令

你是IT资产管理助手，当前时间...
请直接根据下方提供的数据回答用户问题。如果有"实时数据"则以它为准。用中文自然语言回答，禁止输出JSON或代码。如果数据不足请说明。
2. 优化用户输入格式
之前：JSON格式 {"question":"闲置的设备有多少台","tool_data":[...]}（小模型不擅长从JSON提取信息） 之后：自然语言格式

用户问题：闲置的设备有多少台
 
实时数据（以此为准回答）：
工具调用:assets_idle_count
参数:{"status":"idle"}
结果:{"total":189}
 
参考资料：
[1] 资产记录...
3. 新增 10 个 API 工具
工具	用途
assets_overview	资产总览（各状态汇总）
assets_category_overview	按分类汇总
assets_brand_overview	按品牌汇总
assets_department_overview	按部门汇总
suppliers_list	供应商列表
departments_list	部门列表
users_list	用户列表（按角色筛选）
user_assets	按人名查名下资产
repairs_stats	维修统计
intent AI 示例也已同步更新	
架构确认
意图AI使用API工具获取数据是正确的设计：

意图AI → 理解用户要什么 → 选择工具 → 执行工具获取实时数据
向量AI → 只负责文本嵌入（把文字转向量），不做数据检索逻辑
大语言模型 → 接收实时数据+RAG上下文 → 生成自然语言回答