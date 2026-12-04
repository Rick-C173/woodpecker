package model

import (
	"encoding/binary"
	"fmt"
	"math"
)

// EncodeVector 将向量编码为 little-endian float32 二进制（SQLite 测试库 embedding 列用）。
// PostgreSQL/pgvector 分支仍走 pgvector.NewVector，不使用本函数。
func EncodeVector(v []float32) []byte {
	if v == nil {
		return nil
	}
	buf := make([]byte, len(v)*4)
	for i, f := range v {
		binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(f))
	}
	return buf
}

// DecodeVector 解码 EncodeVector 的产物；长度不是 4 的倍数时返回错误。
func DecodeVector(b []byte) ([]float32, error) {
	if len(b) == 0 {
		return nil, nil
	}
	if len(b)%4 != 0 {
		return nil, fmt.Errorf("向量字节长度 %d 不是 4 的倍数", len(b))
	}
	out := make([]float32, len(b)/4)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[i*4:]))
	}
	return out, nil
}
