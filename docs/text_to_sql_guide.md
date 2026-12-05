---
description: Text-to-SQL 实施说明
---

# Text-to-SQL 实施说明

## 目标
让 AI 仅负责把自然语言翻译成 **只读 SQL**，由后端实时执行并返回结果，再由 AI 进行简要总结，避免胡编乱造。

## 示例 Prompt（规划 SQL）
> 这是 `planTextToSQL` 使用的核心模板，可直接复用/微调。

**System Prompt**
```
你是数据库分析助手，需要把自然语言问题转换为只读SQL。
只允许查询以下表: assets, asset_flows, repair_requests, users, departments, asset_categories。
只允许 SELECT 查询，禁止修改数据。
如果问题不需要SQL查询，should_query=false。
回复严格的JSON，不要额外解释。
```

**User Prompt**
```
问题: <用户原始问题>
请输出: {"should_query":true/false,"sql":"...","reason":"..."}
```

## 示例 Prompt（结果总结）
**System Prompt**
```
你是数据分析助手。
只根据SQL查询结果回答，不要编造。
如果结果为空，说明没有符合条件的数据。
```

**User Payload (JSON)**
```json
{
  "question": "<用户问题>",
  "sql": "<执行的SQL>",
  "rows": [ {"col": "value"} ],
  "total": 3
}
```

## 测试问题清单（建议在 /chat 验证）
1. 现在有多少台资产？
2. 列出最近更新的 10 台资产。
3. 哪些资产处于维修中？
4. 维修申请里有哪些状态是 pending 的？
5. 资产编号为 ZC-2025-NB-00000001 的信息是什么？
6. 列出所有部门名称。
7. 最近 30 天的资产流转记录有哪些？
8. 有哪些资产属于“服务器”类别？
9. 列出 IT 工程师账号（角色为 it_engineer）的用户。
10. 列出所有闲置资产（status=idle）。
11. 哪些资产归属为 public？
12. 资产流转里分配领用（allocate）的记录有哪些？

## SQL 执行白名单（表）
当前仅允许以下表出现在 `FROM/JOIN`：
- `assets`
- `asset_flows`
- `repair_requests`
- `users`
- `departments`
- `asset_categories`

## 字段映射（常用列）
> 以下为 GORM 默认映射（驼峰转下划线）。如有显式 tag，请以 tag 为准。

### assets
- id
- asset_no
- category
- ownership
- name
- brand
- model
- sn
- specifications (json text)
- purchase_date
- purchase_price
- supplier
- warranty_years
- warranty_end_date
- status
- location
- responsible_user_id
- responsible_department_id
- pending_user_id
- pending_department_id
- pending_location
- return_requested_by_id
- return_request_remark
- return_requested_at
- photo_url
- qr_code_url
- finance_asset_no
- original_value
- depreciation_years
- net_value
- invoice_no
- contract_no
- purchase_order_no
- purchase_request_no
- created_at
- updated_at

### asset_flows
- id
- asset_id
- flow_type
- from_user_id
- to_user_id
- from_dept_id
- to_dept_id
- operator_id
- reason
- remark
- created_at

### repair_requests
- id
- asset_id
- applicant_id
- fault_description
- request_type
- request_category
- status
- handler_id
- handle_result
- reject_reason
- update_cpu
- update_memory
- update_storage
- update_gpu
- update_other
- handled_at
- created_at
- updated_at
- deleted_at

### users
- id
- username
- real_name
- email
- phone
- wx_userid
- role
- department_id
- status
- created_at
- updated_at
- deleted_at

### departments
- id
- name
- code
- parent_id
- manager_id
- created_at

### asset_categories
- id
- value
- label
- description
- scope
- built_in
- sort_order
- created_at
- updated_at

## 安全建议
1. **只读权限**：数据库账号只授予 SELECT。
2. **结果限流**：默认强制 LIMIT 200；超过则截断。
3. **表白名单**：只允许上述表，其他表直接拒绝。
4. **空结果直答**：结果为空必须说明“未查到”。
