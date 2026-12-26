package service

import (
	"bytes"
	"encoding/binary"
	"image"
	"testing"
)

// minimalBMP 生成 1x1 24 位合法 BMP，用于验证 service 包已注册 BMP 解码器。
func minimalBMP() []byte {
	const fileSize = 54 + 4
	b := make([]byte, fileSize)
	copy(b[0:2], "BM")
	binary.LittleEndian.PutUint32(b[2:], fileSize)
	binary.LittleEndian.PutUint32(b[10:], 54)
	binary.LittleEndian.PutUint32(b[14:], 40)
	binary.LittleEndian.PutUint32(b[18:], 1) // width
	binary.LittleEndian.PutUint32(b[22:], 1) // height
	binary.LittleEndian.PutUint16(b[26:], 1) // planes
	binary.LittleEndian.PutUint16(b[28:], 24)
	binary.LittleEndian.PutUint32(b[34:], 4) // pixel data size
	return b
}

func TestBMPImageDecodeConfigRegistered(t *testing.T) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(minimalBMP()))
	if err != nil {
		t.Fatalf("BMP 解码器未注册或最小 BMP 无效: %v", err)
	}
	if format != "bmp" || cfg.Width != 1 || cfg.Height != 1 {
		t.Fatalf("BMP 解析结果异常: format=%s %dx%d", format, cfg.Width, cfg.Height)
	}
}
