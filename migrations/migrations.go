// Package migrations 嵌入 SQL 迁移脚本，供 internal/database 启动时按文件名字典序执行。
//
// 命名纪律（基线已冻结，只增不改）：
//   - schema.up.sql 是基线：全新库的终态全量 DDL，发布后不再修改；
//   - 此后的结构变更写成独立文件 schema_0001_描述.up.sql：四位序号保证执行顺序，
//     "." 的字典序小于 "_"，保证基线先于增量文件执行；
//   - 已发布的迁移文件不可修改——runner 按文件名记录内容校验和，内容对不上会拒绝启动。
//     需要纠正结构时，再写一个新的增量文件。
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
