package main

import (
	"flag"
	"log"
)

func main() {
	configPath := flag.String("config", "config/config.yaml", "Path to config file")
	dryRun := flag.Bool("dry-run", false, "Deprecated. No-op.")
	flag.Parse()

	_ = configPath
	_ = dryRun
	log.Println("user_roles 已废弃，角色仅由 department_role_assignments 管理；该迁移工具不再需要执行。")
}
