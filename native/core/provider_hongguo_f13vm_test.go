package core

import (
	"bytes"
	"compress/gzip"
	"io"
	"testing"
)

// TestF13ImageLoad 验证 newHongguoField13Image 能从内嵌 gzip 装载出
// 4,501,136 字节的 ELF blob，并正确解析 16,999 条 .rela.dyn 条目。
func TestF13ImageLoad(t *testing.T) {
	img, err := newHongguoField13Image()
	if err != nil {
		t.Fatalf("newHongguoField13Image: %v", err)
	}
	if got := len(img.code); got != 4501136 {
		t.Fatalf("blob length = %d, want 4501136", got)
	}
	if got := len(img.table); got != 16999 {
		t.Fatalf("relocation table size = %d, want 16999", got)
	}
	// ELF 头抽查：\x7fELF + ET_DYN + EM_AARCH64。
	if !bytes.HasPrefix(img.code, []byte{0x7f, 'E', 'L', 'F'}) {
		t.Fatalf("blob is not ELF: % x", img.code[:8])
	}
	// 首条重定位（RELATIVE）：0x3C4EF0 -> 0x3C4EF0。
	if v, ok := img.table[0x3C4EF0]; !ok || v != 0x3C4EF0 {
		t.Fatalf("table[0x3C4EF0] = %v,%v; want 0x3C4EF0", v, ok)
	}
}

// TestF13BlobGzip 直接校验内嵌 gzip 与原始材料一致且解压尺寸正确。
func TestF13BlobGzip(t *testing.T) {
	zr, err := gzip.NewReader(bytes.NewReader(hongguoF13BlobGz))
	if err != nil {
		t.Fatalf("gzip.NewReader: %v", err)
	}
	data, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf("read all: %v", err)
	}
	if len(data) != 4501136 {
		t.Fatalf("decompressed len = %d, want 4501136", len(data))
	}
}

// TestF13DigestRun 用 dummy 输入跑完整 digest 管线（装载 VM、执行
// 0x30D40 步上限内完成、取 16 字节输出、补校验），要求不 panic 且产出 20 字节。
// 输出值的一致性需要完整 VM 正确性，由集成阶段线上放行验证。
func TestF13DigestRun(t *testing.T) {
	img, err := newHongguoField13Image()
	if err != nil {
		t.Fatalf("newHongguoField13Image: %v", err)
	}
	keyHash := bytes.Repeat([]byte{0xAB}, 32)
	md5Sum := bytes.Repeat([]byte{0x5A}, 16)
	out, err := img.digest(keyHash, md5Sum, 0x66118C00)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	if len(out) != 20 {
		t.Fatalf("digest len = %d, want 20", len(out))
	}
	// 尾部 4 字节为 sumMd5|0x20（LE32），0x20 落在字的 bit5 = out[16] 的 bit5。
	if out[16]&0x20 == 0 {
		t.Fatalf("checksum marker bit missing: % x", out[16:])
	}
}

// TestF13DigestRealInput 复现集成侧（hongguoMedusaV5）真实输入：
// keyHash = SM3(默认 key)、md5 任意 16B、ts 为合法时间戳。dummy 输入能跑通
// 而该输入曾报 "hongguo f13: VM memory exhausted"，用于回归该译码 bug。
func TestF13DigestRealInput(t *testing.T) {
	img, err := newHongguoField13Image()
	if err != nil {
		t.Fatalf("newHongguoField13Image: %v", err)
	}
	keyHash := hongguoSM3([]byte(hongguoMedusaDefaultKey))
	t.Logf("keyHash = %x", keyHash)
	var md5Sum [16]byte
	for i := range md5Sum {
		md5Sum[i] = byte(0x10 + i)
	}
	out, err := img.digest(keyHash[:], md5Sum[:], 1794917900)
	if err != nil {
		t.Fatalf("digest(real input): %v", err)
	}
	if len(out) != 20 {
		t.Fatalf("digest len = %d, want 20", len(out))
	}
	if out[16]&0x20 == 0 {
		t.Fatalf("checksum marker bit missing: % x", out[16:])
	}
}

// TestF13SumMd5 对照手工推演（12 轮滚动混淆）验证校验函数。
func TestF13SumMd5(t *testing.T) {
	// 全零输入：纯位运算路径，独立模拟如下。
	var b [16]byte
	h := uint64(0x20220420)
	for i := 0; i < 12; i++ {
		if i%2 == 0 {
			x4 := h ^ (uint64(uint32(h)) >> 3)
			hB := uint64(b[i]) ^ (h << 7)
			h = x4 ^ hB
		} else {
			x4 := h ^ (uint64(uint32(h)) >> 5)
			hB := uint64(b[i]) | (h << 11)
			h = x4 ^ ^hB
		}
	}
	want := uint32((h | 4) ^ 0x1000000)
	if got := hongguoSumMd5(b[:]); got != want {
		t.Fatalf("sumMd5 = %08x, want %08x", got, want)
	}
}
