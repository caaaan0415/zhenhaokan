// provider_hongguo_medusa.go — X-Medusa (BuildMedusaV5) 管线 Go 移植。
//
// 对照来源：hongguo-player v1.2.28 macOS arm64（BuildMedusaV5 0x1005bfa10 /
// sealV5 0x1005bf370 / compactCipherV5 0x1005bf030 / aesV3V5 0x1005bed20 /
// (*aesV3).block 0x1005bc720 / deviceProtoFor 0x1005bd3e0）。
//
// 已用真实进程的 env4 对拍确认：20 字段 ENV4、18 字段 ENV3、3 字段 ENV2、
// 36 字段 deviceProto、AES key schedule、block 与 compactCipherV5 的结构/长度。
// sint 使用 zigzag；尾部 rk[4..8] 直接 XOR；每轮 rk 带 p20 置换。
//
// 2026-11-29 修复：服务端播放端点只校验 X-Medusa 和 X-Helios（重放删头实测）。
// 播放期用的是下面 hongguoMedusaPlay 的 env4 637 字节变体，和本文件上半部分的
// BuildMedusaV5 长变体不是同一套字段；旧长变体保留给详情/搜索等其他链路。
// 播放期 env4 逐字段与真机 sealV5 钩子抓到的字节一致，开发机已能取到 1080p 地址。
package core

import (
	"crypto/md5"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"math/rand"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

// ════════════════════════ 常量与表 ════════════════════════

// hexKey：BuildMedusaV5 内 hex.DecodeString 的 64 字符输入（0x10085ef08）。
const hongguoMedusaHexKey = "b23c2a470a20d105dc3f8c4438f8272ed46d6c89ffdcdedd5108698d26e9489d"

// 默认 SM3 key（key 参数为空时使用，0x100850a5a，len 0x28）。
const hongguoMedusaDefaultKey = "050000002d4b4fca49750d433fb5ae2c226dcc56"

// aesV3 key schedule 的 Rcon 替代种子表（0x1016b95c0，4×u32，按 idx 选取）。
var hongguoAesSeed = [4]uint32{0xbbb5de72, 0xd4638d5b, 0x92a5f73b, 0x89f8a1c9}

// P20：AddRoundKey / word 置换用的 4 值表（0x1016bed40 + idx*32，8B 槽取低值）。
var hongguoP20 = [4][4]byte{
	{2, 0, 3, 1},
	{1, 3, 2, 0},
	{3, 2, 1, 0},
	{2, 3, 1, 0},
}

// P40：状态 16 字节置换表（0x1016c6320 + idx*128，8B 槽取低值）。
var hongguoP40 = [4][16]byte{
	{0, 9, 14, 15, 4, 13, 2, 7, 8, 1, 6, 3, 12, 5, 10, 11},
	{0, 9, 14, 11, 4, 13, 2, 3, 8, 1, 6, 15, 12, 5, 10, 7},
	{0, 9, 14, 3, 4, 13, 2, 15, 8, 1, 6, 11, 12, 5, 10, 7},
	{0, 9, 14, 15, 4, 13, 2, 3, 8, 1, 6, 11, 12, 5, 10, 7},
}

// T1/T2：位压缩（compactCipherV5）与位散射（sealV5）的互逆位表
// （0x1016bc920 / 0x1016bc960，8B 槽取低值）。
var hongguoBitT1 = [8]uint{6, 5, 3, 4, 2, 7, 1, 0}
var hongguoBitT2 = [8]uint{1, 7, 3, 6, 2, 0, 4, 5}

// ENV4 固定串（rodata）。
const (
	hongguoMedusaVerBugfix = "v04.10.03.04-bugfix"                                                                                                           // ENV3 f6
	hongguoMedusaVerName   = "7.4.3.32"                                                                                                                      // ENV3 f14 / ENV4 f7
	hongguoMedusaChannel   = "xiaomi_8662_64"                                                                                                                // ENV3 f8
	hongguoMedusaVerML     = "v04.10.03-ml-android"                                                                                                          // ENV4 f8
	hongguoMedusaAppID     = "646637794"                                                                                                                     // ENV4 f6
	hongguoMedusaDevID     = "A7FYrewKZsafeb7tSezALbte7"                                                                                                     // ENV4 f16
	hongguoMedusaExtraJSON = `{"cmr":16777216,"cmr2":16777216,"un_h":1904058224,"vpn":0,"kd":0,"fkd":2875633904,"pd":-1948848863,"dyn":"","do":0,"tk":true}` // ENV4 f24
	hongguoMedusaLicense   = "Ai6svO3PyrwDOUSmO6ZcResxu"                                                                                                     // deviceProto f5
)

// ════════════════════════ 输入参数 ════════════════════════

// hongguoMedusaParams 对应 buildMedusa 的输入。
type hongguoMedusaParams struct {
	Key      string // BuildMedusaV5 的第一个 string 实参：完整 query string
	Body     []byte
	Stamp    uint32
	DeviceID string
	ExtraU32 uint32
}

// ════════════════════════ proto 编码原语 ════════════════════════

// hongguoProtoField：48B/项的字段描述（Num, Val, Kind 三个 interface 之外的 Go 原生形态）。
type hongguoProtoField struct {
	Num  int
	Val  interface{} // int/int64/uint32/float64/string/[]byte/message
	Kind string      // "sint" | "string" | "bytes" | "message" | "float"
}

// hongguoProto：对应 crypto.Proto(0x1005c1550)——把字段数组编码为自定义 protobuf 字节。
// tag = num<<3 | wire；sint=varint(0) / string,bytes,message=定长(2) / float=定长(5)。
func hongguoProto(fields []hongguoProtoField) []byte {
	out := make([]byte, 0, 64)
	for _, f := range fields {
		out = hongguoAppendField(out, f)
	}
	return out
}

func hongguoAppendField(out []byte, f hongguoProtoField) []byte {
	switch f.Kind {
	case "uint":
		v, _ := toUint64(f.Val)
		out = hongguoAppendVarint(out, uint64(f.Num)<<3|0)
		return hongguoAppendVarint(out, v)
	case "sint":
		v, _ := toUint64(f.Val)
		sv := int64(v)
		zz := uint64(sv<<1) ^ uint64(sv>>63)
		out = hongguoAppendVarint(out, uint64(f.Num)<<3|0)
		return hongguoAppendVarint(out, zz)
	case "string":
		s, _ := f.Val.(string)
		out = hongguoAppendVarint(out, uint64(f.Num)<<3|2)
		out = hongguoAppendVarint(out, uint64(len(s)))
		return append(out, s...)
	case "bytes", "message":
		b := toBytes(f.Val)
		out = hongguoAppendVarint(out, uint64(f.Num)<<3|2)
		out = hongguoAppendVarint(out, uint64(len(b)))
		return append(out, b...)
	case "float":
		// 不确定点 U2：asm 走 wire=5（4 字节定长），此处把 float64 压成 float32 位模式。
		var fv float64
		switch v := f.Val.(type) {
		case float64:
			fv = v
		}
		bits := float32ToBytes(float32(fv))
		out = hongguoAppendVarint(out, uint64(f.Num)<<3|5)
		return append(out, bits[:]...)
	default:
		return out
	}
}

func toUint64(v interface{}) (uint64, bool) {
	switch x := v.(type) {
	case int:
		return uint64(x), true
	case int64:
		return uint64(x), true
	case uint32:
		return uint64(x), true
	case uint64:
		return x, true
	case int32:
		return uint64(x), true
	}
	return 0, false
}

func toBytes(v interface{}) []byte {
	switch x := v.(type) {
	case []byte:
		return x
	case string:
		return []byte(x)
	}
	return nil
}

func float32ToBytes(f float32) [4]byte {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], math.Float32bits(f))
	return b
}

func hongguoAppendVarint(out []byte, v uint64) []byte {
	for v >= 0x80 {
		out = append(out, byte(v)|0x80)
		v >>= 7
	}
	return append(out, byte(v))
}

// hongguoDeviceProtoFor：36 字段设备 proto（0x1005bd3e0）。
// f3 = "8662"（aid），f4 = 调用方的 device_id；sint 使用 zigzag。
func hongguoDeviceProtoFor(deviceID string) []byte {
	return hongguoProto([]hongguoProtoField{
		{Num: 1, Val: int64(1), Kind: "sint"},
		{Num: 2, Val: int64(2), Kind: "sint"},
		{Num: 3, Val: "8662", Kind: "string"},
		{Num: 4, Val: deviceID, Kind: "string"},
		{Num: 5, Val: hongguoMedusaLicense, Kind: "string"},
		{Num: 6, Val: "!noperm!", Kind: "string"},
		{Num: 7, Val: int64(-888888), Kind: "sint"},
		{Num: 8, Val: int64(-888888), Kind: "sint"},
		{Num: 9, Val: int64(3), Kind: "sint"},
		{Num: 10, Val: int64(-888888), Kind: "sint"},
		{Num: 11, Val: "!notset!", Kind: "string"},
		{Num: 12, Val: "Asia/Shanghai,8", Kind: "string"},
		{Num: 13, Val: "zh_CN", Kind: "string"},
		{Num: 14, Val: int64(4), Kind: "sint"},
		{Num: 16, Val: float64(255.24993896484375), Kind: "float"},
		{Num: 17, Val: float64(35.58599090576172), Kind: "float"},
		{Num: 18, Val: float64(3.467449188232422), Kind: "float"},
		{Num: 19, Val: float64(3.467449188232422), Kind: "float"},
		{Num: 20, Val: float64(255.1754913330078), Kind: "float"},
		{Num: 21, Val: float64(42.17544174194336), Kind: "float"},
		{Num: 22, Val: "16", Kind: "string"},
		{Num: 23, Val: int64(41), Kind: "sint"},
		{Num: 24, Val: int64(36), Kind: "sint"},
		{Num: 25, Val: int64(1728388016635), Kind: "sint"},
		{Num: 26, Val: int64(1728388016635), Kind: "sint"},
		{Num: 27, Val: int64(1728388016635), Kind: "sint"},
		{Num: 28, Val: int64(1728388016637), Kind: "sint"},
		{Num: 29, Val: int64(-1), Kind: "sint"},
		{Num: 30, Val: "25053RT47C", Kind: "string"},
		{Num: 31, Val: "Redmi", Kind: "string"},
		{Num: 32, Val: "25053RT47C", Kind: "string"},
		{Num: 33, Val: "25053RT47C", Kind: "string"},
		{Num: 34, Val: "Xiaomi", Kind: "string"},
		{Num: 35, Val: "Redmi", Kind: "string"},
		{Num: 36, Val: "Redmi", Kind: "string"},
		{Num: 38, Val: int64(31), Kind: "sint"},
	})
}

// ════════════════════════ 混淆原语 ════════════════════════

// hongguoKeyHash（0x1005bc060）：buf = in || LE32(ts) || in → SM3 → 32B；
// 再由 ts 位混淆生成 4B 掩码。返回 (sm3, mask)。
func hongguoKeyHash(in []byte, ts uint32) (sm3 [32]byte, mask []byte) {
	buf := make([]byte, 0, 2*len(in)+4)
	buf = append(buf, in...)
	var t4 [4]byte
	binary.LittleEndian.PutUint32(t4[:], ts)
	buf = append(buf, t4[:]...)
	buf = append(buf, in...)
	sm3 = hongguoSM3(buf)
	mask = hongguoKeyHashMask(ts)
	return
}

// hongguoKeyHashMask：0x1005bc1d4-1f0 的位混淆（eon/ubfx 组合，Go 直译）。
func hongguoKeyHashMask(ts uint32) []byte {
	a := uint32((ts >> 16) & 0xff) // x4
	t := ((ts >> 5) & 0x1fffffff) & 0x7f800
	v := t | (ts >> 24)           // x3 = x5 | x3>>24
	v ^= ((ts >> 16) & 0xff) >> 5 // x6>>5
	m := a ^ ^v                   // eon x3, x4, x3
	out := make([]byte, 4)
	binary.LittleEndian.PutUint32(out, m)
	return out
}

// hongguoXmxor（0x1005bbd90）：三层处理。
//
//	L1 倒序主变换：out[len-1-i] = rot3(rot4(v)+k0 ^ k1 ...)+k1 ^ ~k0
//	L2 尾部三字节修正 + 中段扩散（循环索引参与异或）
//	L3 校验和回写 out[0]
func hongguoXmxor(in, key []byte) []byte {
	n := len(in)
	out := make([]byte, n)

	// L1：主循环（i=0..n-1），key 窗口 = key[(i&7)*4 .. +2)
	for i := 0; i < n; i++ {
		k0 := key[4*(i&7)]
		k1 := key[4*(i&7)+1]
		v := in[i]
		t := rot4(v) + k0
		t = k1 ^ ^t
		t = rot3(t) + k1
		out[n-1-i] = t ^ ^k0
	}

	// L2a：尾部三字节（0x1005bbe48-0x1005bbed4）
	if n >= 3 {
		A := out[n-1]
		B := out[n-2]
		C := out[0]
		out[0] = C + (B ^ ^A) // eon x9,x7,x6 → B ^ ~A；add → +C
		D := A ^ out[0]
		out[1] = out[1] + byte(D^0xFE) // eor x7,x7,-2 → ^~1
		t := byte((B ^ A) - C)
		out[2] = (t ^ rot3(out[1]) ^ 2) + out[2]
	} else if n == 2 {
		A := out[1]
		B := out[0]
		out[0] = B + (B ^ ^A) // 退化路径按 asm 越界保护逻辑推断，见报告 U6
	}

	// L2b：中段扩散（0x1005bbed8-0x1005bbf3c），i=0..n-5
	for i := 0; i+3 < n && i < n-4; i++ {
		out[i+3] += byte(out[i+1] ^ rot3(out[i+2]) ^ ^(byte)(i+3))
	}

	// L3：校验和（0x1005bbf40-0x1005bbf94）
	if n >= 2 {
		out[n-1] = out[n-2] ^ out[n-1]
		sum := byte(0)
		for j := 1; j < n; j++ {
			sum += out[j]
		}
		out[0] = sum + byte(out[1]^out[0])
	}
	return out
}

func rot4(b byte) byte { return (b >> 4) | (b << 4) }
func rot3(b byte) byte { return (b >> 5) | (b << 3) }

// ════════════════════════ 自定义 AES（aesV3） ════════════════════════

// hongguoAesV3 对象布局（aesV3V5 newobject 0x1010a22a0）：
//
//	+0x00: 轮数标志域（asm 里 ldrsb 越界检查用）
//	+0x08: sbox ptr（来自 body 偏移段）
//	+0x10: sbox len    +0x18: sbox cap
//	+0x20..0x3f: P20 表（32B，从 0x1016bed40+idx*32 拷贝）
//	+0x40..0xbf: P40 表（128B，从 0x1016c6320+idx*128 拷贝）
//	+0xc0..0xef: 48B 轮密钥（key schedule 输出，12 个 word）
type hongguoAesV3 struct {
	sbox []byte // len=0x100
	p20  [4]byte
	p40  [16]byte
	rk   [48]byte
}

// hongguoAesV3V5（0x1005bed20）：构造 + key schedule。
// data：16B 种子数据（调用方传 md5 前 16B）；sbox：body 的 0x100 段；idx：0..3。
func hongguoAesV3V5(data []byte, sbox []byte, idx int) *hongguoAesV3 {
	a := &hongguoAesV3{
		sbox: sbox,
		p20:  hongguoP20[idx],
		p40:  hongguoP40[idx],
	}
	seed := hongguoAesSeed[idx]

	// state[i] = seed 的第 (i&3) 字节 ^ data[i]（0x1005bee00-0x1005bee44）
	state := make([]byte, 48)
	for i := 0; i < 16; i++ {
		sb := byte(seed >> (uint(i%4) * 8))
		state[i] = sb ^ data[i]
	}

	// key schedule（0x1005bee48-0x1005bef9c）：标准 AES-128 变体，
	// round = 4..11；round%4==0 时 RotWord+SubWord+Rcon替代（seed 按 (8+2*round)&0x18 移位），
	// 其余轮原样；state[r*4+j] = temp[j] ^ state[(r-4)*4+j]。
	for r := 4; r < 12; r++ {
		base := (r - 1) * 4
		w0, w1, w2, w3 := state[base], state[base+1], state[base+2], state[base+3]
		var t [4]byte
		if r%4 == 0 {
			shift := uint((2 * r) & 0x18)
			rcon := byte(seed >> shift)
			t[0] = a.sbox[w1] ^ rcon // RotWord 后首字节 ^ Rcon
			t[1] = a.sbox[w2]
			t[2] = a.sbox[w3]
			t[3] = a.sbox[w0]
		} else {
			t[0], t[1], t[2], t[3] = w0, w1, w2, w3
		}
		for j := 0; j < 4; j++ {
			state[r*4+j] = t[j] ^ state[(r-4)*4+j]
		}
	}
	copy(a.rk[:], state[:48])
	return a
}

// block（0x1005bc720）：16 字节块加密，返回新 16B。
// 结构：ARK0(p20) → 两轮 Sub/WordPerm/BytePerm；
// 第一轮追加 InWordPerm + MixColumns；每轮末尾 ARK(rk[4*round..]) 都带 p20；
// 退出前再对 rk[4..8] 做一次直接 ARK。
func (a *hongguoAesV3) block(data []byte) []byte {
	state := append([]byte(nil), data[:16]...)

	for w := 0; w < 4; w++ {
		for b := 0; b < 4; b++ {
			state[4*w+b] ^= a.rk[4*w+int(a.p20[b])]
		}
	}

	for round := 1; round <= 2; round++ {
		for i := 0; i < 16; i++ {
			state[i] = a.sbox[state[i]]
		}
		tmp := append([]byte(nil), state...)
		for w := 0; w < 4; w++ {
			copy(state[4*w:4*w+4], tmp[4*int(a.p20[w]):4*int(a.p20[w])+4])
		}
		tmp2 := append([]byte(nil), state...)
		for i := 0; i < 16; i++ {
			state[i] = tmp2[a.p40[i]]
		}
		if round == 1 {
			tmp3 := append([]byte(nil), state...)
			for w := 0; w < 4; w++ {
				for b := 0; b < 4; b++ {
					state[4*w+b] = tmp3[4*w+int(a.p20[b])]
				}
			}
			for c := 0; c < 4; c++ {
				var col [4]byte
				for w := 0; w < 4; w++ {
					col[w] = state[4*w+c]
				}
				hongguoMixColumn(col[:])
				for w := 0; w < 4; w++ {
					state[4*w+c] = col[w]
				}
			}
		}
		for w := 0; w < 4; w++ {
			for b := 0; b < 4; b++ {
				state[4*w+b] ^= a.rk[4*(4*round+w)+int(a.p20[b])]
			}
		}
	}

	for w := 0; w < 4; w++ {
		for b := 0; b < 4; b++ {
			state[4*w+b] ^= a.rk[4*(4+w)+b]
		}
	}
	return state
}

func hongguoMixColumn(col []byte) {
	a0, a1, a2, a3 := col[0], col[1], col[2], col[3]
	x := a0 ^ a1 ^ a2 ^ a3
	col[0] = a0 ^ hongguoXtime(a0^a1) ^ x
	col[1] = a1 ^ hongguoXtime(a1^a2) ^ x
	col[2] = a2 ^ hongguoXtime(a2^a3) ^ x
	col[3] = a3 ^ hongguoXtime(a3^a0) ^ x
}

func hongguoXtime(b byte) byte {
	t := b << 1
	if b&0x80 != 0 {
		t ^= 0x1b
	}
	return t
}

// ════════════════════════ compactCipherV5 ════════════════════════

// hongguoCompactCipherV5（0x1005bf030）：buf → 32B 密文。
//
//	x0-x2 = buf（sealV5 的反转+XOR 后数据）；w3 = ts；
//	x4-x5 = hexKey；x7-x9 = body（= tailB）。
func hongguoCompactCipherV5(buf []byte, ts uint32, hexKey []byte, body []byte) []byte {
	out32 := make([]byte, 32)
	out32[0x1f] = 1 // 标志位（0x1005bf0b4）

	// 位压缩：out32[i] = Σ_k bit(buf[k+i*8], T1[k]) << T2[k]，i=0..30（0x1005bf2c0-308）
	for i := 0; i < 31 && len(buf) >= (i+1)*8; i++ {
		var acc byte
		for k := 0; k < 8; k++ {
			bit := (buf[k+i*8] >> byte(hongguoBitT1[k])) & 1
			acc |= bit << byte(hongguoBitT2[k])
		}
		out32[i] = acc
	}

	// md5_1 = md5.Sum(hexKey[:16])（0x1005bf0dc-0f0）
	md5_1 := md5.Sum(hexKey[:16])

	// sbox = body[(ts&3)*256 : +256]；aesV3V5(md5_1, sbox, ts&3)（0x1005bf100-138）
	off := (int(ts&3) << 8)
	sbox := body[off : off+0x100]
	aes := hongguoAesV3V5(md5_1[:], sbox, int(ts&3))

	// md5_2 = md5.Sum(hexKey[16:])（0x1005bf164-16c）
	md5_2 := md5.Sum(hexKey[16:])

	// t1[i] = out32[i] ^ md5_2[i]（0x1005bf188-1a8）
	t1 := make([]byte, 16)
	for i := 0; i < 16; i++ {
		t1[i] = out32[i] ^ md5_2[i]
	}
	t1 = aes.block(t1) // 第一轮 block（0x1005bf1bc）

	// t2[i] = t1[i] ^ out32[16+i]（0x1005bf1c4-1e8）
	t2 := make([]byte, 16)
	for i := 0; i < 16; i++ {
		t2[i] = t1[i] ^ out32[16+i]
	}
	t2 = aes.block(t2) // 第二轮 block（0x1005bf218）

	// out32[0:16] = 第一轮 block 结果；out32[16:32] = 第二轮 block 结果
	copy(out32[0:16], t1[:16])
	copy(out32[16:32], t2[:16])
	return out32
}

// ════════════════════════ sealV5 ════════════════════════

// hongguoSealV5（0x1005bf370）：
//
//	env4：最外层 20 字段信封编码字节；tailA：img 尾部段（取前 16B）；
//	buf8：{0x00,0x80,0,0,0,0,0,0}；hexKey：32B；tailB：img 尾部 0x400 段；
//	ts：w15；randA/randB：两个 rand.Uint32；flagB0=sm3[0]；flagB1=digest[0]。
func hongguoSealV5(env4, tailA, buf8, hexKey, tailB []byte, ts uint32, randA, randB uint32, flagB0, flagB1 byte) []byte {
	sm3Res, mask4 := hongguoKeyHash(hexKey, randA)
	data := hongguoXmxor(env4, sm3Res[:])

	flag := uint32(0x18000001) | uint32(flagB0&0x3f)<<14 | uint32(flagB1&0x3f)<<8
	header := make([]byte, 9)
	header[0] = 0xCA
	binary.LittleEndian.PutUint32(header[1:5], randB)
	binary.LittleEndian.PutUint32(header[5:9], flag)

	body := append(append([]byte(nil), buf8...), data...)
	for i, j := 0, len(body)-1; i < j; i, j = i+1, j-1 {
		body[i], body[j] = body[j], body[i]
	}
	for i := range body {
		body[i] ^= mask4[3-(i&3)]
	}

	out := make([]byte, 0, len(header)+len(body)+2)
	out = append(out, header...)
	out = append(out, body...)
	out = append(out, byte(randA>>16), byte(randA>>24))

	cipher := hongguoCompactCipherV5(out, ts, hexKey, tailB)
	for i := 0; i < 31 && i < len(cipher); i++ {
		for k := 0; k < 8; k++ {
			idx := k + i*8
			if idx >= len(out) {
				break
			}
			bit := (cipher[i] >> byte(hongguoBitT2[k])) & 1
			out[idx] = (out[idx] &^ (1 << byte(hongguoBitT1[k]))) | (bit << byte(hongguoBitT1[k]))
		}
	}

	res := make([]byte, 0, 25+len(out))
	var h [4]byte
	binary.LittleEndian.PutUint32(h[:], ts^5)
	res = append(res, h[:]...)
	var tb [4]byte
	binary.LittleEndian.PutUint32(tb[:], ts)
	for i := 0; i < 16; i++ {
		res = append(res, tb[i&3]^tailA[i])
	}
	res = append(res, byte(randA), byte(randA>>8))
	res = append(res, 0x00, 0x01, cipher[0x1f])
	res = append(res, out...)
	return res
}

// ════════════════════════ 主编排 BuildMedusaV5 ════════════════════════

// hongguoMedusaV5（0x1005bfa10）：返回 base64 后的 X-Medusa 值。
// f13vm 依赖（按约定外部提供，本文件编译不过没关系）：
//
//	newHongguoField13Image() (*hongguoField13Image, error)
//	(*hongguoField13Image) Digest(keyHash []byte, md5 []byte, ts uint32) ([]byte, error)
//	img 数据布局：[+0]=data ptr、[+0x10]=len；
//	tailA = data[0x665f0:]、tailB = data[0xffcf9 : 0xffcf9+0x400]。
func hongguoMedusaV5(p hongguoMedusaParams) (string, error) {
	img, err := hongguoField13ImageCached()
	if err != nil {
		return "", err
	}
	keyStr := p.Key
	if keyStr == "" {
		keyStr = hongguoMedusaDefaultKey
	}
	keyHash32 := hongguoSM3([]byte(keyStr))
	md5Body := make([]byte, 16)
	if len(p.Body) != 0 {
		sum := md5.Sum(p.Body)
		md5Body = sum[:]
	}
	digest, err := img.digest(keyHash32[:], md5Body, p.Stamp)
	if err != nil {
		return "", err
	}
	imgData, imgLen := imgDataSpan(img)
	if imgLen < 0x1000f9 {
		return "", errShortImage
	}
	tailA := imgData[0x665f0 : imgLen-0x665f0]
	tailB := imgData[0xffcf9 : 0xffcf9+0x400]
	hexKey, err := hex.DecodeString(hongguoMedusaHexKey)
	if err != nil {
		return "", err
	}
	buf8 := []byte{0x00, 0x80, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}

	extra := p.ExtraU32
	if extra == 0 {
		extra = rand.Uint32()
	}
	randA := rand.Uint32()
	randB := rand.Uint32()
	deviceProto := hongguoDeviceProtoFor(p.DeviceID)
	env2 := hongguoBuildEnv2(p.Stamp)
	env3 := hongguoBuildEnv3(p.Stamp, deviceProto, env2)
	env1 := hongguoBuildEnv1(extra)
	env4 := hongguoBuildEnv4(p.Stamp, tailA, buf8, digest, env1, env3, p.DeviceID, extra)
	res := hongguoSealV5(env4, tailA[:16], buf8, hexKey, tailB, p.Stamp,
		randA, randB, keyHash32[0], digest[0])
	return base64.StdEncoding.EncodeToString(res), nil
}

func imgDataSpan(img *hongguoField13Image) ([]byte, int) {
	// 按约定：img 内嵌 data ptr/len（[+0]=data ptr、[+0x10]=len）；
	// 正式实现由 f13vm 侧提供访问器，此处直译 asm 的 [img]/[img+0x10] 读取。
	return img.code, len(img.code)
}

// ════════════════════════ 四层信封装配 ════════════════════════

// hongguoBuildEnv1（4 字段）：f5 = ENV4 f3 的同一随机值。
func hongguoBuildEnv1(extra uint32) []byte {
	return hongguoProto([]hongguoProtoField{
		{Num: 1, Val: int64(1074), Kind: "sint"},
		{Num: 2, Val: int64(10), Kind: "sint"},
		{Num: 3, Val: int64(1388734), Kind: "sint"},
		{Num: 5, Val: int64(extra), Kind: "sint"},
	})
}

// hongguoBuildEnv2（3 字段）。
func hongguoBuildEnv2(ts uint32) []byte {
	return hongguoProto([]hongguoProtoField{
		{Num: 1, Val: int64(ts), Kind: "sint"},
		{Num: 2, Val: int64(-2), Kind: "sint"},
		{Num: 4, Val: int64(200), Kind: "sint"},
	})
}

// hongguoBuildEnv3（18 字段）。
func hongguoBuildEnv3(ts uint32, deviceProto, env2 []byte) []byte {
	return hongguoProto([]hongguoProtoField{
		{Num: 1, Val: int64(rand.Intn(21) + 1400), Kind: "sint"},
		{Num: 2, Val: int64(494471198), Kind: "sint"},
		{Num: 3, Val: int64(494471192), Kind: "sint"},
		{Num: 5, Val: int64(14), Kind: "sint"},
		{Num: 6, Val: hongguoMedusaVerBugfix, Kind: "string"},
		{Num: 7, Val: int64(rand.Intn(20000) + 10000), Kind: "sint"},
		{Num: 8, Val: hongguoMedusaChannel, Kind: "string"},
		{Num: 12, Val: deviceProto, Kind: "message"},
		{Num: 13, Val: env2, Kind: "message"},
		{Num: 14, Val: hongguoMedusaVerName, Kind: "string"},
		{Num: 15, Val: int64(1610), Kind: "sint"},
		{Num: 16, Val: int64(2), Kind: "sint"},
		{Num: 17, Val: int64(3310), Kind: "sint"},
		{Num: 18, Val: int64(3889278878), Kind: "sint"},
		{Num: 19, Val: int64(ts), Kind: "sint"},
		{Num: 20, Val: int64(511553698531), Kind: "sint"},
		{Num: 22, Val: int64(1561828021), Kind: "sint"},
		{Num: 23, Val: int64(1561828021), Kind: "sint"},
	})
}

// hongguoBuildEnv4（20 字段）。
func hongguoBuildEnv4(ts uint32, tailA, buf8, digest, env1, env3 []byte, deviceID string, extra uint32) []byte {
	rand6 := make([]byte, 6)
	for i := range rand6 {
		rand6[i] = byte(rand.Intn(256))
	}
	extraJSON := fmt.Sprintf(`{"cmr":16777216,"cmr2":16777216,"un_h":%d,"vpn":0,"kd":0,"fkd":%d,"pd":%d,"dyn":"","do":0,"tk":true}`,
		rand.Uint32(), rand.Uint32(), int32(rand.Uint32()))
	fields := []hongguoProtoField{
		{Num: 1, Val: tailA[:16], Kind: "bytes"},
		{Num: 2, Val: int64(5), Kind: "sint"},
		{Num: 3, Val: int64(extra), Kind: "sint"},
		{Num: 4, Val: "8662", Kind: "string"},
		{Num: 5, Val: deviceID, Kind: "string"},
		{Num: 6, Val: hongguoMedusaAppID, Kind: "string"},
		{Num: 7, Val: hongguoMedusaVerName, Kind: "string"},
		{Num: 8, Val: hongguoMedusaVerML, Kind: "string"},
		{Num: 9, Val: int64(67764992), Kind: "sint"},
		{Num: 10, Val: buf8, Kind: "bytes"},
		{Num: 12, Val: int64(ts), Kind: "sint"},
		{Num: 13, Val: digest, Kind: "bytes"},
		{Num: 14, Val: rand6, Kind: "bytes"},
		{Num: 15, Val: env1, Kind: "message"},
		{Num: 16, Val: hongguoMedusaDevID, Kind: "string"},
		{Num: 17, Val: int64(ts), Kind: "sint"},
		{Num: 20, Val: "none", Kind: "string"},
		{Num: 21, Val: int64(369), Kind: "sint"},
		{Num: 23, Val: env3, Kind: "message"},
		{Num: 24, Val: extraJSON, Kind: "string"},
	}
	return hongguoProto(fields)
}

// ════════════════════════ 播放端点变体（env4 637B） ════════════════════════
//
// 2026-11-29 用 sealV5 钩子抓到参考程序播放请求的 env4，逐字段对齐：
// f2/f9/f21 的 zigzag 常量、f12/f17 的 ts 编码、f14=keyHash[:6]、f24 固定 JSON，
// 以及 env1(4 字段)/env3(9 字段) 的常量集合都与 BuildMedusaV5 变体不同。

var hongguoPlayMedusaCounter uint32 = 4

const hongguoPlayMedusaExtraJSON = `{"cmr":16777216,"cmr2":16777216,"do":0,"dyn":"","kd":0,"tk":true,"vpn":0}`

func hongguoNextPlayMedusaCounter() uint32 {
	return atomic.AddUint32(&hongguoPlayMedusaCounter, 1) - 1
}

func hongguoBuildPlayEnv1(counter uint32) []byte {
	out := hongguoProto([]hongguoProtoField{
		{Num: 1, Val: int64(counter), Kind: "uint"},
		{Num: 2, Val: int64(1388734), Kind: "uint"},
		{Num: 3, Val: int64(1388734), Kind: "uint"},
		{Num: 5, Val: int64(1388734), Kind: "uint"},
	})
	return out
}

func hongguoBuildPlayEnv3(counter uint32, nowMillis uint64, deviceProto []byte) []byte {
	return hongguoProto([]hongguoProtoField{
		{Num: 1, Val: int64(counter), Kind: "uint"},
		{Num: 6, Val: hongguoMedusaVerBugfix, Kind: "string"},
		{Num: 7, Val: int64(151674), Kind: "uint"},
		{Num: 8, Val: "seo_laxin_pc_android", Kind: "string"},
		{Num: 12, Val: deviceProto, Kind: "message"},
		{Num: 13, Val: []byte{}, Kind: "message"},
		{Num: 14, Val: hongguoMedusaVerName, Kind: "string"},
		{Num: 15, Val: int64(4228), Kind: "uint"},
		{Num: 19, Val: nowMillis, Kind: "uint"},
	})
}

// hongguoSdiToken 保存本机设备的 SDI token，播放期 env4 的 f16 必须用它。
//
// 服务端按设备校验这个 token（2026-11-30 实测：把参考设备的 token 用到另一台设备的
// 请求上，播放端点返回 200 空包；同一台设备则返回 code:0 + video_model）。它由服务端
// 的 /sdi/get_token 换发，缓存键是 metasec:token:<device_id>:<iid>:<cdid>。
// 这里只负责「用上它」，不负责换发。设置顺序：包内 state（随注册设备持久化）> 环境变量
// HG_SDI_TOKEN > 内置旧常量（仅作兜底，过期就会被服务端拒）。
var (
	hongguoSdiTokenMu sync.Mutex
	hongguoSdiToken   string
)

func hongguoSetSDIToken(token string) {
	hongguoSdiTokenMu.Lock()
	hongguoSdiToken = token
	hongguoSdiTokenMu.Unlock()
}

// hongguoConfiguredSDIToken 只回报「外部配置过」的 token（不含内置兜底常量），
// 用来区分「我们确实带了设备 token」和「还在用旧的写死常量」。
func hongguoConfiguredSDIToken() string {
	hongguoSdiTokenMu.Lock()
	token := hongguoSdiToken
	hongguoSdiTokenMu.Unlock()
	if token != "" {
		return token
	}
	if env := os.Getenv("HG_SDI_TOKEN"); env != "" {
		return env
	}
	return os.Getenv("HG_DEV_ID_OVERRIDE")
}

func hongguoCurrentSDIToken() string {
	hongguoSdiTokenMu.Lock()
	token := hongguoSdiToken
	hongguoSdiTokenMu.Unlock()
	if token != "" {
		return token
	}
	if env := os.Getenv("HG_SDI_TOKEN"); env != "" {
		return env
	}
	if env := os.Getenv("HG_DEV_ID_OVERRIDE"); env != "" {
		return env
	}
	return hongguoMedusaDevID
}

func hongguoBuildPlayEnv4(ts uint32, tailA, buf8, digest, env1, env3, keyHash []byte, deviceID string, extra uint32) []byte {
	devID := hongguoCurrentSDIToken()
	return hongguoProto([]hongguoProtoField{
		{Num: 1, Val: tailA[:16], Kind: "bytes"},
		{Num: 2, Val: int64(10), Kind: "uint"},
		{Num: 3, Val: int64(extra), Kind: "sint"},
		{Num: 4, Val: "8662", Kind: "string"},
		{Num: 5, Val: deviceID, Kind: "string"},
		{Num: 6, Val: hongguoMedusaAppID, Kind: "string"},
		{Num: 7, Val: hongguoMedusaVerName, Kind: "string"},
		{Num: 8, Val: hongguoMedusaVerML, Kind: "string"},
		{Num: 9, Val: int64(135529984), Kind: "uint"},
		{Num: 10, Val: buf8, Kind: "bytes"},
		{Num: 12, Val: int64(ts) * 2, Kind: "uint"},
		{Num: 13, Val: digest, Kind: "bytes"},
		{Num: 14, Val: keyHash[:6], Kind: "bytes"},
		{Num: 15, Val: env1, Kind: "message"},
		{Num: 16, Val: devID, Kind: "string"},
		{Num: 17, Val: int64(ts) * 2, Kind: "uint"},
		{Num: 20, Val: "none", Kind: "string"},
		{Num: 21, Val: int64(738), Kind: "uint"},
		{Num: 23, Val: env3, Kind: "message"},
		{Num: 24, Val: hongguoPlayMedusaExtraJSON, Kind: "string"},
	})
}

// hongguoMedusaPlay 生成播放端点的 X-Medusa（env4 637B 变体）。
func hongguoMedusaPlay(p hongguoMedusaParams, rand1, rand2 byte) (string, error) {
	img, err := hongguoField13ImageCached()
	if err != nil {
		return "", err
	}
	keyHash := hongguoSM3([]byte(p.Key))
	md5Body := make([]byte, 16)
	if len(p.Body) != 0 {
		sum := md5.Sum(p.Body)
		md5Body = sum[:]
	}
	digest, err := img.digest(keyHash[:], md5Body, p.Stamp)
	if err != nil {
		return "", err
	}
	imgData, imgLen := imgDataSpan(img)
	if imgLen < 0x1000f9 {
		return "", errShortImage
	}
	tailA := imgData[0x665f0 : imgLen-0x665f0]
	tailB := imgData[0xffcf9 : 0xffcf9+0x400]
	hexKey, err := hex.DecodeString(hongguoMedusaHexKey)
	if err != nil {
		return "", err
	}
	buf8 := []byte{rand1, rand2, 0, 0, 0, 0, 0, 0}
	extra := p.ExtraU32
	if extra == 0 {
		extra = rand.Uint32()
	}
	counter := hongguoNextPlayMedusaCounter()
	env1 := hongguoBuildPlayEnv1(counter)
	env3 := hongguoBuildPlayEnv3(counter, uint64(time.Now().UnixMilli()), hongguoDeviceProtoFor(p.DeviceID))
	env4 := hongguoBuildPlayEnv4(p.Stamp, tailA, buf8, digest, env1, env3, keyHash[:], p.DeviceID, extra)
	res := hongguoSealV5(env4, tailA[:16], buf8, hexKey, tailB, p.Stamp,
		rand.Uint32(), rand.Uint32(), keyHash[0], digest[0])
	return base64.StdEncoding.EncodeToString(res), nil
}

var errShortImage = hongguoNewErr("metasec image too short")

func hongguoNewErr(msg string) error { return &hongguoSimpleError{msg} }

type hongguoSimpleError struct{ msg string }

func (e *hongguoSimpleError) Error() string { return e.msg }

// hongguoPlaybackStamp 为播放签名挑选一个 f13 虚拟机当前算得通的 ts。
//
// 背景（2026-11-30 实测）：播放 Medusa 的 digest 由 f13 VM 产出，而本仓库的
// VM 移植在 slot(= digest 内部哈希 & 0xf) % 3 == 1 时仍会报 errF13OOM
// （slot ∈ {1,4,7,10,13}），其余 11 个 slot 全部与真机一致。slot 完全由
// keyHash(查询串) ‖ md5(正文) ‖ ts 决定，而 ts 是播放请求自己选的，所以这里
// 在 now 附近挑一个能算通的 ts。
//
// 注意：X-Khronos / X-Gorgon / X-Argus / X-Ladon / X-Helios / X-Medusa 全部
// 使用同一个 ts，服务端看到的仍是一组自洽的请求头。等 f13 VM 的剩余偏差修好
// 之后，这个函数可以直接删掉、恢复成 now.Unix()。
func hongguoPlaybackStamp(now uint32, query string, body []byte) uint32 {
	img, err := hongguoField13ImageCached()
	if err != nil {
		return now
	}
	keyHash := hongguoSM3([]byte(query))
	md5Body := make([]byte, 16)
	if len(body) != 0 {
		sum := md5.Sum(body)
		md5Body = sum[:]
	}
	for i := uint32(0); i < 16; i++ {
		ts := now + i
		if _, err := img.digest(keyHash[:], md5Body, ts); err == nil {
			return ts
		}
	}
	return now
}
