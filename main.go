package main

import (
	"fmt"
	"log"
	"os"
	"sort"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// sortPaths 根据指定的规则对路径切片进行排序。
// 规则:
// 1. 盘符优先 (C: < D:).
// 2. 绝对路径之间，按盘符和路径字典序排序.
// 3. 所有相对路径排在最后，并按字典序排序.
func sortPaths(paths []string) {
	sort.Slice(paths, func(i, j int) bool {
		pathA := paths[i]
		pathB := paths[j]

		isAbsA := strings.Contains(pathA, ":")
		isAbsB := strings.Contains(pathB, ":")

		// 规则1: 绝对路径优先
		if isAbsA && !isAbsB {
			return true
		}
		if !isAbsA && isAbsB {
			return false
		}

		// 规则2: 两个都是绝对路径
		if isAbsA && isAbsB {
			normA := strings.ToLower(strings.ReplaceAll(pathA, "\\", "/"))
			normB := strings.ToLower(strings.ReplaceAll(pathB, "\\", "/"))
			return normA < normB
		}

		// 规则3: 两个都是相对路径
		return pathA < pathB
	})
}

// processEnvScope 处理指定范围（用户或系统）的环境变量
func processEnvScope(scopeName string, regKey registry.Key, regPath string, valueName string) {
	log.Printf("开始处理 %s 环境变量...", scopeName)

	// 打开环境变量所在的注册表项
	key, err := registry.OpenKey(regKey, regPath, registry.READ|registry.WRITE)
	if err != nil {
		log.Printf("错误：无法打开 %s 注册表项: %v", scopeName, err)
		log.Printf("提示：修改 %s 变量可能需要管理员权限。", scopeName)
		return
	}
	defer key.Close()

	// 读取 Path 变量
	pathValue, _, err := key.GetStringValue(valueName)
	if err != nil {
		if err == registry.ErrNotExist {
			log.Printf("%s 的 Path 变量不存在，跳过。", scopeName)
			return
		}
		log.Printf("错误：无法读取 %s 的 Path 变量: %v", scopeName, err)
		return
	}

	// 分割
	paths := strings.Split(pathValue, ";")

	// 去重和过滤空字符串
	seen := make(map[string]bool)
	var validPaths []string
	for _, p := range paths {
		trimmedPath := strings.TrimSpace(p)
		if trimmedPath == "" {
			continue
		}
		// 不区分大小写去重
		lowerPath := strings.ToLower(trimmedPath)
		if !seen[lowerPath] {
			seen[lowerPath] = true
			validPaths = append(validPaths, trimmedPath)
		}
	}

	// 检查路径是否存在
	var existingPaths []string
	var removedPaths []string
	for _, p := range validPaths {
		// 只检查绝对路径
		if strings.Contains(p, ":") {
			if _, err := os.Stat(p); os.IsNotExist(err) {
				removedPaths = append(removedPaths, p)
			} else {
				existingPaths = append(existingPaths, p)
			}
		} else {
			// 保留相对路径
			existingPaths = append(existingPaths, p)
		}
	}

	if len(removedPaths) > 0 {
		log.Printf("\n--- %s 中发现不存在的路径 (%d 个)，已移除 ---", scopeName, len(removedPaths))
		for _, p := range removedPaths {
			fmt.Println(p)
		}
	}

	log.Printf("\n正在对 %s 的 %d 个有效路径进行排序...", scopeName, len(existingPaths))
	sortPaths(existingPaths)
	newPathValue := strings.Join(existingPaths, ";")

	// 检查是否有变化
	originalPathForCompare := strings.Join(validPaths, ";") // 使用去重后的原始路径进行比较
	if newPathValue == originalPathForCompare {
		log.Printf("%s Path 变量已经符合规范，无需修改。", scopeName)
		return
	}

	log.Println("\n最终将要写入的新 Path 值为:")
	for _, p := range existingPaths {
		fmt.Println(p)
	}

	// 写回注册表
	err = key.SetStringValue(valueName, newPathValue)
	if err != nil {
		log.Printf("错误：无法写回 %s 的 Path 变量: %v", scopeName, err)
		return
	}

	log.Printf("\n成功更新 %s Path 环境变量！", scopeName)
}

func main() {
	// 处理用户环境变量
	processEnvScope(
		"用户",
		registry.CURRENT_USER,
		`Environment`,
		"Path",
	)

	fmt.Println() // 增加一个换行，使输出更清晰

	// 处理系统环境变量
	processEnvScope(
		"系统",
		registry.LOCAL_MACHINE,
		`SYSTEM\CurrentControlSet\Control\Session Manager\Environment`,
		"Path",
	)

	fmt.Println("\n处理完成。按 Enter 键退出...")
	fmt.Scanln()
}