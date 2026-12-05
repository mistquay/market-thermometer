//go:build race

package store

// raceDetector 为 true 时跳过写入耗时断言（-race 插桩约慢 10 倍）。
const raceDetector = true
