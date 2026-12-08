package core

import (
	"encoding/hex"
	"testing"
)

// hongguoF13DigestVectors 是参考程序（短剧播放器 1.2.33）真实 Digest 调用的
// 输入/输出对：keyHash = 32B、md5 = 16B、ts。2026-11-30 用 lldb 在
// (*Field13Image).Digest 入口/返回点抓取；用作 f13 VM 的回归靶子。
var hongguoF13DigestVectors = []struct {
	keyHash, md5Sum, want string
	ts                    uint32
}{
	{"07036f59397d5682d484a8f54b174256520f8602fdcdc285047312a3782632d7", "11dd6c51db94a32da2d45e5b6fceeca6", "3cace7646eae42e4f777955c7420f4e17f6331a0", 1795907162},
	{"16f60ecffa591922a61011446ba38584c37e73261eaf0cd6a474dd7a4b5afc08", "7cf7a901ba3caf6fb1b4beb53334e921", "118f2a68d376952e490d2a18751527e024f23d4b", 1795907254},
	{"e0ed9ab6e73c115cdef4fc0258549c92442c2548e93022ed73053ef53f393fdd", "ff305fe61268f66623a004b909e3247b", "3e3a432c1ac7004a1108181082a8b47e7e40c922", 1795907299},
	{"325555ad08463107dddbe520eab5ce6b2de4f3231c0efefcc3f9626277a31bf7", "cec1ead56b0881bafde0b79a3635b50e", "446d11d80173d1ed0a9d95e720b720beae87f102", 1795907339},
	{"760af60ffca21236c0936565040835fced15620f19c1af4413192db5ce2b16bc", "401aa58931111e1554a21eda6d235ae2", "fc0e6ee76a4451e892195e87982ed14ded820871", 1795907379},
	{"0c3ad3b61de37a9f8b63ee2dcc07c3d7323f1aa8d91d8f6cb756c475e677bec4", "e9c11eee4bd69e69eea5e61a4179edfd", "2c579d66e95f0acd1ad78f60f8d762ee3d95eb3f", 1795907411},
	{"96bda76940774832c3c68f6e28c31b85c4e68fc16356e37e39367df83cc4a05e", "a0e952808dd9a4962b07a641679ace43", "54e13bbc13799e67d3219bbeeda3b86c77216052", 1795907415},
	{"74e483c14728e68fc80a6c29a284448e7ad3bab441dc3cfa318bd7f8a2b172af", "a7939fda04af8c1c9df769a761f8704e", "fe982a388948a4bab417c55a7ba7c0003d67ddf8", 1795907423},
	{"c10b74ce9a9040b8a648996526cef835e413a74045be4d349a8102338a10f602", "de5840579a67b841caaad0b8cb9aaf5d", "6f6297363521e274d598703ac5358f56f5ffad30", 1795907485},
}

// TestF13DigestVectors 逐条跑真机样本；这些向量在 2026-11-30 已全部通过，
// 其中含曾报 "hongguo f13: VM memory exhausted" 的输入（op 0x1d 分支偏移译码错误）。
func TestF13DigestVectors(t *testing.T) {
	img, err := newHongguoField13Image()
	if err != nil {
		t.Fatalf("newHongguoField13Image: %v", err)
	}
	for i, v := range hongguoF13DigestVectors {
		keyHash, err := hex.DecodeString(v.keyHash)
		if err != nil {
			t.Fatalf("vector %d keyHash: %v", i, err)
		}
		md5Sum, err := hex.DecodeString(v.md5Sum)
		if err != nil {
			t.Fatalf("vector %d md5: %v", i, err)
		}
		out, err := img.digest(keyHash, md5Sum, v.ts)
		if err != nil {
			t.Errorf("vector %d ts=%d: %v", i, v.ts, err)
			continue
		}
		if got := hex.EncodeToString(out); got != v.want {
			t.Errorf("vector %d ts=%d digest = %s, want %s", i, v.ts, got, v.want)
		}
	}
}
