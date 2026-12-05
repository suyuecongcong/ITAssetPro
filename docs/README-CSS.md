# ITAssetPro - Tailwind CSS 构建系统

## 概述

ITAssetPro 现在使用 Tailwind CSS 作为主要的 CSS 框架，提供了现代化的响应式设计和强大的自定义功能。

## 文件结构

```
ITAssetPro/
├── web/
│   ├── src/
│   │   └── input.css          # Tailwind CSS 输入文件
│   └── static/
│       └── css/
│           └── tailwind.css   # 编译后的 CSS 文件
├── package.json               # Node.js 依赖配置
├── tailwind.config.js         # Tailwind CSS 配置
├── postcss.config.js          # PostCSS 配置
└── build-css.js              # 构建脚本
```

## 快速开始

### 1. 安装依赖

```bash
# 使用 Node.js (推荐)
npm install

# 或者使用构建脚本自动安装
node build-css.js --install
```

### 2. 构建 CSS

```bash
# 开发模式构建
npm run build-css

# 生产模式构建 (压缩)
npm run build-css-prod

# 或者使用构建脚本
node build-css.js
node build-css.js --prod
```

### 3. 监听模式 (开发时使用)

```bash
# 启动监听模式，文件变化时自动重新构建
npm run dev

# 或者使用构建脚本
node build-css.js --watch


# 开发模式（监听文件变化）
npm run dev

# 生产构建（压缩CSS）
npm run build

# 或使用自定义脚本
node build-css.js --watch
node build-css.js --prod
```

## 响应式设计优化

### 断点配置

- `xs`: 480px - 超小屏幕
- `sm`: 640px - 小屏幕 (手机)
- `md`: 768px - 中等屏幕 (平板)
- `lg`: 1024px - 大屏幕 (桌面)
- `xl`: 1280px - 超大屏幕
- `2xl`: 1536px - 超超大屏幕
- `3xl`: 1600px - 巨大屏幕

### 移动端优化功能

1. **响应式导航**: 自动适配移动端的汉堡菜单
2. **表格滚动**: 移动端表格支持水平滚动
3. **按钮适配**: 移动端按钮自动调整大小和布局
4. **卡片堆叠**: 移动端卡片垂直堆叠显示

### 自定义 CSS 类

#### 移动端辅助类
- `.mobile-hidden` - 移动端隐藏
- `.mobile-full-width` - 移动端全宽
- `.mobile-vertical` - 移动端垂直布局
- `.mobile-compact` - 移动端紧凑间距

#### 平板端辅助类
- `.tablet-grid-2` - 平板端2列网格
- `.tablet-hidden` - 平板端隐藏
- `.tablet-full-width` - 平板端全宽

#### 通用工具类
- `.scrollbar-hide` - 隐藏滚动条
- `.line-clamp-2` / `.line-clamp-3` - 文本截断
- `.glass` - 玻璃效果
- `.gradient-text` - 渐变文字

## 组件系统

### 按钮组件
```html
<!-- 主要按钮 -->
<button class="btn btn-primary">主要操作</button>

<!-- 次要按钮 -->
<button class="btn btn-secondary">次要操作</button>

<!-- 成功按钮 -->
<button class="btn btn-success">成功操作</button>

<!-- 危险按钮 -->
<button class="btn btn-danger">危险操作</button>

<!-- 小按钮 -->
<button class="btn btn-primary btn-sm">小按钮</button>
```

### 表单组件
```html
<!-- 输入框 -->
<input class="form-input" placeholder="请输入内容">

<!-- 选择框 -->
<select class="form-select">
  <option>选项1</option>
</select>

<!-- 文本域 -->
<textarea class="form-textarea" placeholder="请输入内容"></textarea>
```

### 卡片组件
```html
<div class="card">
  <div class="card-header">
    <h3>卡片标题</h3>
  </div>
  <div class="card-body">
    <p>卡片内容</p>
  </div>
</div>
```

### 模态框组件
```html
<div class="modal-overlay">
  <div class="modal-panel">
    <div class="modal-header">
      <h3 class="modal-title">标题</h3>
      <p class="modal-subtitle">副标题</p>
    </div>
    <div class="modal-body">
      内容
    </div>
    <div class="modal-footer">
      <button class="btn btn-secondary">取消</button>
      <button class="btn btn-primary">确认</button>
    </div>
  </div>
</div>
```

## 自定义主题

### 颜色配置
在 `tailwind.config.js` 中可以自定义颜色主题：

```javascript
theme: {
  extend: {
    colors: {
      brand: {
        50: '#eff6ff',
        // ... 更多颜色
      }
    }
  }
}
```

### 动画配置
项目包含自定义动画：

```css
@keyframes bubble-pop {
  from { opacity: 0; transform: translateY(6px) scale(0.97); }
  to { opacity: 1; transform: translateY(0) scale(1); }
}
```

## 开发工作流

### 推荐的开发流程

1. **启动监听模式**:
   ```bash
   npm run dev
   ```

2. **编辑样式**:
   - 在 `web/src/input.css` 中添加自定义样式
   - 在 HTML 模板中使用 Tailwind 类

3. **自动构建**:
   - 保存文件后 CSS 会自动重新编译
   - 刷新浏览器查看效果

### 生产部署

1. **构建生产版本**:
   ```bash
   npm run build
   ```

2. **验证输出**:
   - 检查 `web/static/css/tailwind.css` 是否已压缩
   - 确保所有样式都正确包含

## 性能优化

### CSS 优化
- 使用生产模式构建时自动压缩 CSS
- 移除未使用的样式类
- 优化关键渲染路径

### 响应式优化
- 移动端优先的设计理念
- 渐进式增强的布局策略
- 触摸友好的交互设计

## 故障排除

### 常见问题

1. **构建失败**:
   ```bash
   # 清理并重新安装
   rm -rf node_modules package-lock.json
   npm install
   ```

2. **样式不生效**:
   - 检查文件路径是否正确
   - 确认 HTML 中正确引用了 CSS 文件
   - 验证 Tailwind 配置是否正确

3. **监听模式不工作**:
   - 检查文件权限
   - 确认没有其他进程占用文件
   - 重启监听模式

### 调试技巧

1. **查看构建日志**:
   ```bash
   node build-css.js --verbose
   ```

2. **检查 CSS 大小**:
   ```bash
   ls -la web/static/css/tailwind.css
   ```

3. **验证样式包含**:
   在浏览器开发者工具中检查样式是否正确应用

## 更新指南

### 更新 Tailwind CSS
```bash
# 查看最新版本
npm outdated tailwindcss

# 更新到最新版本
npm update tailwindcss
```

### 添加新的依赖
```bash
# 安装新的插件
npm install @tailwindcss/typography

# 在 tailwind.config.js 中启用
module.exports = {
  plugins: [
    require('@tailwindcss/typography'),
  ],
}
```

## 最佳实践

1. **保持一致性**: 使用设计系统中的颜色和间距
2. **移动优先**: 始终从移动端设计开始
3. **性能优先**: 只包含实际使用的样式
4. **可维护性**: 使用语义化的类名和组件化思维
5. **可访问性**: 确保颜色对比度和键盘导航支持

## 支持与反馈

如果在使用过程中遇到问题，请：

1. 检查本文档的故障排除部分
2. 查看项目的 GitHub Issues
3. 联系开发团队获取支持

---

*最后更新: 2024年*
