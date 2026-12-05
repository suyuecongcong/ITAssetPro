package util

import (
	"sync"

	"github.com/bwmarrin/snowflake"
)

var (
	node     *snowflake.Node
	nodeOnce sync.Once
)

// InitSnowflake 初始化Snowflake节点
func InitSnowflake(machineID int64) error {
	var err error
	nodeOnce.Do(func() {
		node, err = snowflake.NewNode(machineID)
	})
	return err
}

// GenerateID 生成分布式ID
func GenerateID() int64 {
	nodeOnce.Do(func() {
		// 如果 InitSnowflake 未被调用，使用默认机器ID 1
		if node == nil {
			node, _ = snowflake.NewNode(1)
		}
	})
	return node.Generate().Int64()
}
