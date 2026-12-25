package service

// 供 service_test 外部测试调用 pageWindow 校验边界（P3-3 同类溢出保护）。
func PageWindowForTest(total, page, pageSize int) (int, int) {
	return pageWindow(total, page, pageSize)
}
