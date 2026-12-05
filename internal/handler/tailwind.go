package handler

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type TailwindHandler struct {
	inputCSSPath  string
	outputCSSPath string
	projectRoot   string
}

func NewTailwindHandler() *TailwindHandler {
	projectRoot, _ := os.Getwd()
	return &TailwindHandler{
		inputCSSPath:  filepath.Join(projectRoot, "web/src/input.css"),
		outputCSSPath: filepath.Join(projectRoot, "web/static/css/tailwind.css"),
		projectRoot:   projectRoot,
	}
}

// CompileCSS 编译Tailwind CSS
func (h *TailwindHandler) CompileCSS(c *gin.Context) {
	type CompileRequest struct {
		Minify     bool `json:"minify"`
		Watch      bool `json:"watch"`
		Production bool `json:"production"`
	}

	var req CompileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request format"})
		return
	}

	// 检查输入文件是否存在
	if _, err := os.Stat(h.inputCSSPath); os.IsNotExist(err) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Input CSS file not found"})
		return
	}

	// 构建编译命令
	args := []string{
		"--input", h.inputCSSPath,
		"--output", h.outputCSSPath,
	}

	if req.Minify || req.Production {
		args = append(args, "--minify")
	}

	// 执行编译命令
	cmd := exec.Command("npx", append([]string{"tailwindcss"}, args...)...)
	cmd.Dir = h.projectRoot

	output, err := cmd.CombinedOutput()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Failed to compile CSS",
			"details": string(output),
		})
		return
	}

	// 获取文件大小
	fileInfo, _ := os.Stat(h.outputCSSPath)
	fileSize := fileInfo.Size()

	c.JSON(http.StatusOK, gin.H{
		"success":    true,
		"message":    "CSS compiled successfully",
		"fileSize":   fileSize,
		"outputPath": h.outputCSSPath,
		"compiledAt": time.Now().Format("2006-01-02 15:04:05"),
		"minified":   req.Minify || req.Production,
	})
}

// GetCSSStatus 获取CSS编译状态
func (h *TailwindHandler) GetCSSStatus(c *gin.Context) {
	inputInfo, inputErr := os.Stat(h.inputCSSPath)
	outputInfo, outputErr := os.Stat(h.outputCSSPath)

	response := gin.H{
		"inputFile":  h.inputCSSPath,
		"outputFile": h.outputCSSPath,
	}

	if inputErr == nil {
		response["inputExists"] = true
		response["inputSize"] = inputInfo.Size()
		response["inputModified"] = inputInfo.ModTime().Format("2006-01-02 15:04:05")
	} else {
		response["inputExists"] = false
	}

	if outputErr == nil {
		response["outputExists"] = true
		response["outputSize"] = outputInfo.Size()
		response["outputModified"] = outputInfo.ModTime().Format("2006-01-02 15:04:05")

		// 检查是否需要重新编译
		if inputErr == nil {
			needsRecompile := inputInfo.ModTime().After(outputInfo.ModTime())
			response["needsRecompile"] = needsRecompile
		}
	} else {
		response["outputExists"] = false
		response["needsRecompile"] = true
	}

	c.JSON(http.StatusOK, response)
}

// GetCSSContent 获取CSS文件内容（用于预览）
func (h *TailwindHandler) GetCSSContent(c *gin.Context) {
	content, err := os.ReadFile(h.outputCSSPath)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "CSS file not found"})
		return
	}

	// 只返回前1000行用于预览
	lines := strings.Split(string(content), "\n")
	if len(lines) > 1000 {
		lines = lines[:1000]
		lines = append(lines, "\n... (truncated for preview)")
	}

	c.JSON(http.StatusOK, gin.H{
		"content":   strings.Join(lines, "\n"),
		"lines":     len(lines),
		"truncated": len(lines) >= 1000,
	})
}

// WatchCSS 启动CSS监听模式
func (h *TailwindHandler) WatchCSS(c *gin.Context) {
	// 检查是否已经在监听
	// 这里可以添加状态管理来避免重复启动

	args := []string{
		"--input", h.inputCSSPath,
		"--output", h.outputCSSPath,
		"--watch",
	}

	cmd := exec.Command("npx", append([]string{"tailwindcss"}, args...)...)
	cmd.Dir = h.projectRoot

	// 在后台运行
	err := cmd.Start()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Failed to start watch mode",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Watch mode started",
		"pid":     cmd.Process.Pid,
	})
}

// RebuildCSS 重新构建CSS
func (h *TailwindHandler) RebuildCSS(c *gin.Context) {
	// 先删除现有文件
	os.Remove(h.outputCSSPath)

	// 重新编译
	h.CompileCSS(c)
}
