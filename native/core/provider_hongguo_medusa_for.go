package core

// 状态（2026-11-29）：md5SumV3 / branch2F13 / hashF13 / newAesV3 密钥扩展 /
// (*aesV3).block / (*aesV3).encrypt 均已对齐真机；encrypt 有逐字节回归
// （provider_hongguo_medusa_for_test.go）。剩余：BuildMedusaFor 的外层装配
// （前缀 24B、env1..env4、base64）尚未接线，本文件仍没有调用点、不参与签名，
// 在线播放仍标开发快照。
//
// 常量来源修正：K 表与 IV 必须取 arm64 切片；从 x86_64 切片误读出的一组
// IV（0xf2fb79e0…）会让 64 步全错，已换回真实 IV（0x79e0f2fb…）。
//
// 红果 1.2.33 Medusa(For) 家族：md5SumV3 / branch2F13 / hashF13 / BuildMedusaFor。
// 参数与常量来自 2026-11-28 对 hg-go 1.2.33 arm64 切片的反汇编与运行期抓包，
// 离线对账样本见 ~/Desktop/红果Medusa移植资料/。

import (
	"crypto/md5"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"math/bits"
)

// 红果 1.2.33 Medusa(For) 家族：md5SumV3 / branch2F13 / hashF13 / BuildMedusaFor。
// 全部参数与常量来自 2026-11-28 对 hg-go 1.2.33 的反汇编与运行期抓包，
// 离线对账样本见 ~/Desktop/红果Medusa移植资料/。

// hongguoMedusaForK 对应 crypto.md5SumV3 的 K 表（0x101b65fc0，运行期按 rotK 轮转）。
var hongguoMedusaForK = [64]uint32{
	0xa7aefe20, 0x7149f1d6, 0x47e4ca07, 0xe9b58f67, 0x93b924de, 0xc614d0f5, 0x38afe0ef, 0xb2bbad73,
	0xe24444c3, 0x9d3aec9b, 0xdf7b37e4, 0xd8b16d40, 0xf8ac31b8, 0x76b9a90b, 0x31d833ee, 0x953fce64,
	0x353595a4, 0x4609c13b, 0x36925008, 0x8c6d0925, 0x5df5c177, 0x1cfbf52b, 0x8a4fa7f0, 0x114ca35e,
	0x8193f984, 0x7a7a8733, 0x316ab4d5, 0x3c20cfc9, 0xa6d84453, 0x3a18500c, 0x798ec47a, 0x97a76b28,
	0x66c4ff96, 0x51716443, 0x0dd2fc3b, 0xb5696da7, 0xbbeb3ac5, 0x5c53d204, 0xd32608ce, 0x7279b9ec,
	0xf4188ecf, 0xf7d793db, 0x332cc491, 0xab76ae15, 0x9bebe727, 0x18a01384, 0x5be9f8a7, 0x5f90a754,
	0x39b663c0, 0x36673c83, 0x7c92f514, 0x9d7d94d7, 0xe2e8d9aa, 0x5f7e9ea9, 0x7abd4551, 0x569e05da,
	0x40a25632, 0x3df5a9a5, 0xbab37d80, 0x454286dc, 0x3f5d4e78, 0x03d7b75d, 0xb1fe4af7, 0xa5ab26a3,
}

// hongguoMedusaForIV 对应 md5SumV3 的 8 个初始常量。
// 注意：必须取 arm64 切片的立即数形式（movz 低位 + movk 高位），
// 早期从 x86_64 切片按大端读出的 0xf2fb79e0 一组是错的。
var hongguoMedusaForIV = [8]uint32{
	0x79e0f2fb, 0xc8b52570, 0xebc2f8cd, 0x7c104d93,
	0x19be4866, 0xe85986b4, 0xe19b326e, 0x71d1d7d4,
}

// hongguoBranch2F13Perm 对应 branch2F13 的 320 字节置换表（hex 串常量）。
var hongguoBranch2F13Perm = []byte{
	0x0f, 0x07, 0x04, 0x00, 0x09, 0x08, 0x03, 0x0a, 0x06, 0x0b, 0x05, 0x0d, 0x0e, 0x01, 0x0c, 0x02, 0x0f, 0x05, 0x08, 0x0c, 0x00, 0x09, 0x02, 0x01, 0x03, 0x07, 0x0e, 0x06, 0x0b, 0x0a, 0x0d, 0x04, 0x06, 0x05, 0x00, 0x07, 0x0c, 0x00, 0x0a, 0x04, 0x08, 0x0f, 0x01, 0x0b, 0x0d, 0x09, 0x02, 0x0e, 0x06, 0x0b, 0x02, 0x05, 0x04, 0x03, 0x08, 0x01, 0x01, 0x07, 0x0a, 0x00, 0x0d, 0x0c, 0x09, 0x0e, 0x0d, 0x07, 0x0e, 0x0f, 0x0b, 0x02, 0x08, 0x03, 0x0c, 0x05, 0x09, 0x01, 0x00, 0x04, 0x06, 0x0a, 0x0d, 0x09, 0x02, 0x06, 0x0f, 0x0b, 0x0a, 0x04, 0x08, 0x07, 0x00, 0x0c, 0x05, 0x03, 0x01, 0x0e, 0x0c, 0x09, 0x0f, 0x07, 0x06, 0x0f, 0x03, 0x0e, 0x02, 0x0d, 0x04, 0x05, 0x01, 0x0b, 0x0a, 0x00, 0x0c, 0x05, 0x0a, 0x09, 0x0e, 0x08, 0x02, 0x04, 0x04, 0x07, 0x03, 0x0f, 0x01, 0x06, 0x0b, 0x00, 0x0b, 0x0f, 0x04, 0x08, 0x02, 0x0a, 0x07, 0x00, 0x09, 0x0d, 0x06, 0x01, 0x0e, 0x03, 0x05, 0x0c, 0x0b, 0x06, 0x0a, 0x05, 0x08, 0x02, 0x0c, 0x03, 0x07, 0x0f, 0x0e, 0x09, 0x0d, 0x00, 0x01, 0x04, 0x09, 0x06, 0x08, 0x0f, 0x05, 0x08, 0x00, 0x04, 0x0a, 0x0b, 0x03, 0x0d, 0x01, 0x02, 0x0c, 0x0e, 0x09, 0x0d, 0x0c, 0x06, 0x04, 0x07, 0x0a, 0x03, 0x03, 0x0f, 0x00, 0x08, 0x01, 0x05, 0x02, 0x0e, 0x01, 0x00, 0x0d, 0x0f, 0x09, 0x0a, 0x0b, 0x0e, 0x04, 0x02, 0x08, 0x07, 0x03, 0x06, 0x0c, 0x05, 0x01, 0x08, 0x0a, 0x0c, 0x0f, 0x09, 0x05, 0x06, 0x0b, 0x00, 0x03, 0x04, 0x02, 0x0e, 0x07, 0x0d, 0x04, 0x08, 0x0f, 0x00, 0x0c, 0x0f, 0x0e, 0x0d, 0x0a, 0x01, 0x06, 0x02, 0x07, 0x09, 0x05, 0x03, 0x04, 0x02, 0x05, 0x08, 0x0d, 0x0b, 0x0a, 0x06, 0x06, 0x00, 0x0e, 0x0f, 0x07, 0x0c, 0x09, 0x03, 0x0a, 0x08, 0x04, 0x0f, 0x00, 0x0b, 0x01, 0x06, 0x0d, 0x0c, 0x07, 0x09, 0x03, 0x0e, 0x05, 0x02, 0x0a, 0x07, 0x0b, 0x05, 0x0f, 0x00, 0x02, 0x0e, 0x01, 0x08, 0x03, 0x0d, 0x0c, 0x06, 0x09, 0x04, 0x0d, 0x07, 0x0f, 0x08, 0x05, 0x0f, 0x06, 0x04, 0x0b, 0x0a, 0x0e, 0x0c, 0x09, 0x00, 0x02, 0x03, 0x0d, 0x0c, 0x02, 0x07, 0x04, 0x01, 0x0b, 0x0e, 0x0e, 0x08, 0x06, 0x0f, 0x09, 0x05, 0x00, 0x03,
}

func hongguoRotr32(v, n uint32) uint32 {
	return bits.RotateLeft32(v, -int(n&31))
}

// hongguoMD5SumV3Shift 对应 md5SumV3 固定轮移位表（每轮 4 个值，各重复 4 次）。
var hongguoMD5SumV3Shift = [64]uint32{
	7, 12, 17, 22, 7, 12, 17, 22, 7, 12, 17, 22, 7, 12, 17, 22,
	5, 9, 14, 20, 5, 9, 14, 20, 5, 9, 14, 20, 5, 9, 14, 20,
	4, 11, 16, 23, 4, 11, 16, 23, 4, 11, 16, 23, 4, 11, 16, 23,
	6, 10, 15, 21, 6, 10, 15, 21, 6, 10, 15, 21, 6, 10, 15, 21,
}

// hongguoMD5SumV3 复刻 crypto.md5SumV3（0x1005c1a20）。
//
// 实测语义（用真机抓到的 14 组输入 + 逐轮中间状态校准，4 轮全等）：
//
//	K[i]   = ROR(K0[i], rotK)                // rotK 即调用点的 K 轮转量
//	iv[0..3] = ROR(IV[i], rotA)              // rotA 为 IV 轮转量
//	iv[4..7] = ROR(IV[4+i], (rotA+6)&0xff)
//	64 步标准 MD5 轮结构，但
//	  - 消息字取 sTable[perm[idx]]
//	  - 每步角色右移一位：a 的下标 r = (-idx) mod 4
//	  - F/G/H/I 按 round = idx/16 选择
//	收尾 out[i] = (iv[i] + state[i]) ^ iv[4+i]，16 字节再拼 sumMd5 得 20 字节。
func hongguoMD5SumV3(sTable []uint32, perm []byte, rotK, rotA uint32) []byte {
	if len(perm) < 64 {
		return nil
	}
	var k [64]uint32
	for i := range k {
		k[i] = hongguoRotr32(hongguoMedusaForK[i], rotK)
	}
	var iv [8]uint32
	for i := 0; i < 4; i++ {
		iv[i] = hongguoRotr32(hongguoMedusaForIV[i], rotA)
	}
	rotB := (rotA + 6) & 0xff
	for i := 0; i < 4; i++ {
		iv[4+i] = hongguoRotr32(hongguoMedusaForIV[4+i], rotB)
	}

	var regs [4]uint32
	copy(regs[:], iv[:4])
	for idx := 0; idx < 64; idx++ {
		pb := perm[idx]
		if int(pb) >= len(sTable) {
			return nil
		}
		m := sTable[pb]
		kk := k[idx]
		r := (4 - idx%4) % 4
		a := regs[r]
		b := regs[(r+1)%4]
		c := regs[(r+2)%4]
		d := regs[(r+3)%4]
		var f uint32
		switch idx / 16 {
		case 0:
			f = (b & c) | (^b & d)
		case 1:
			f = (b & d) | (c & ^d)
		case 2:
			f = b ^ c ^ d
		default:
			f = c ^ (b | ^d)
		}
		tmp := a + f + m + kk
		regs[r] = b + bits.RotateLeft32(tmp, int(hongguoMD5SumV3Shift[idx]&31))
	}

	var out [16]byte
	words := [4]uint32{
		(iv[0] + regs[0]) ^ iv[4],
		(iv[1] + regs[1]) ^ iv[5],
		(iv[2] + regs[2]) ^ iv[6],
		(iv[3] + regs[3]) ^ iv[7],
	}
	for i, w := range words {
		binary.LittleEndian.PutUint32(out[i*4:], w)
	}
	res := make([]byte, 0, 20)
	res = append(res, out[:]...)
	res = binary.LittleEndian.AppendUint32(res, hongguoSumMd5(out[:]))
	return res
}

// ───────────────────────── branch2F13 / hashF13 ─────────────────────────

// hongguoBranch2F13Table 对应 branch2F13 @0x1005c20d0 入口处的 5 项 u32 表
// （0x1013be234，低 32 位参与相加；高 32 位在真机里恒为 0）。
var hongguoBranch2F13Table = [5]uint32{
	0x8980f29b, 0xeb549c7f, 0xb08726db, 0xd40cb5e6, 0xe8f559e4,
}

// hongguoBranch2F13Rot8 是 branch2F13 里被旋转后拼进缓冲的 8 字节常量
// （0x1005c2130 的 mov/movk 拼出的 0xf80b15d49d779684，按小端写栈）。
const hongguoBranch2F13Rot8 = uint64(0xf80b15d49d779684)

// hongguoHashF13Fold 复刻 hashF13 @0x1005c2870 开头的三段滚动混淆，
// 初值 0x20230928；奇偶位用两套不同的移位混合。
func hongguoHashF13Fold(a, b, c []byte) uint64 {
	h := uint64(0x20230928)
	for _, blob := range [][]byte{a, b, c} {
		for i, v := range blob {
			if i&1 == 0 {
				h = (h ^ (uint64(uint32(h)) >> 4)) ^ (h << 6)
				h ^= uint64(v)
				continue
			}
			h = (uint64(v) | (h << 12)) ^ (h ^ (uint64(uint32(h)) >> 7)) ^ ^uint64(0)
		}
	}
	return h
}

// hongguoBranch2F13 复刻 branch2F13（0x1005c20d0）。ts 为请求秒级时间戳；
// 真机里它由调用方留在 x9，branch2F13 直接拿来加表项。
func hongguoBranch2F13(h uint64, a, b, c []byte, ts uint32) []byte {
	q := int(((h & 13) * 86) >> 8)
	if q < 0 || q >= len(hongguoBranch2F13Table) {
		return nil
	}
	argA := ts + hongguoBranch2F13Table[q]
	argK := (argA + 1) & 0xff

	rot := (argA + 5) & 7
	var rot8 [8]byte
	for i := 0; i < 8; i++ {
		v := byte(hongguoBranch2F13Rot8 >> (8 * uint(i)))
		rot8[i] = byte((uint16(v) | uint16(v)<<8) >> rot)
	}

	dst := make([]byte, 0, 64)
	dst = append(dst, a...)
	dst = append(dst, b...)
	dst = append(dst, c...)
	dst = append(dst, rot8[:]...)
	dst = binary.LittleEndian.AppendUint32(dst, 0x1a0)

	var table [16]uint32
	for i := 0; i < 16; i++ {
		table[i] = binary.LittleEndian.Uint32(dst[i*4:])
	}
	off := q * 64
	if off+64 > len(hongguoBranch2F13Perm) {
		return nil
	}
	return hongguoMD5SumV3(table[:], hongguoBranch2F13Perm[off:off+64], argK, argA)
}

// hongguoHashF13 复刻 hashF13（0x1005c2870）的分派：
//
//	h = 折叠(a,b,c)（初值 0x20230928）
//	mode = (h & 15) % 3
//	mode == 2 → branch2F13，直接返回它的 20 字节
//	mode == 0/1 → 另一条 128 字节缓冲 + md5SumV3 + 逐字节混合的长路径
//
// 真机日志（~/Desktop/hg_sign.log，1612 条）里 branch 只有 0 和 2，
// 与这里 mode==2 / mode!=2 的二分完全对应，折叠与分派已用日志复核。
// mode 0/1 的长路径尚未移植，这里返回 nil，调用方必须把它当失败而不是
// 当“空摘要”使用，避免产出服务端一定会拒的签名。
func hongguoHashF13(a, b, c []byte, ts uint32) []byte {
	h := hongguoHashF13Fold(a, b, c)
	if (h&15)%3 == 2 {
		return hongguoBranch2F13(h, a, b, c, ts)
	}
	return nil
}

// ─────────────────── BuildMedusaFor 信封常量（已提取，未接线） ───────────────────
//
// BuildMedusaFor @0x1005c5180 的调用图已核对清楚，和 V5 完全同构，只换摘要：
//
//	SM3(key)@0x1005cd4b0 → hashF13@0x1005c2870 → Proto@0x1005cd260 ×4
//	→ SM3@0x1005cd4b0 → deviceProtoFor@0x1005c4aa0 → keyHash@0x1005c3720
//	→ xmxor@0x1005c3450 → newAesV3@0x1005c3920 → aesV3.encrypt@0x1005c4310
//
// 摘要换成 hongguoHashF13（此时必须 mode==2，即走 hongguoBranch2F13）。
//
// 注意：外层还不能直接套 hongguoSealV5 的字节布局。V5 的 res 第 25 字节是
// header 的 0xCA，而 28 组真实 For 签名第 25 字节是 0x15，两者信封不同。
// 所以 For 的 Proto 层字段顺序和 seal 布局仍需按 0x1005c5180 逐段对齐，
// 不能靠复用 V5 的装配函数蒙过去。
//
// 下面三组常量取自 0x101e55af0 的 Go 字符串表（64/32/32 字节的 hex 文本）。

// hongguoMedusaForHexKey 是 For 变体自己的 64 字符 hex key（V5 用的是另一串）。
const hongguoMedusaForHexKey = "8ebdfa3806ecc5cee79423e6029ed82540bc2218bb7eae7f1cb691f7aa8aa2f5"

// hongguoMedusaForTailA 是从 28 组真实签名里直接反解出来的，不是猜的：
// 真实签名前 25 字节满足
//
//	bytes[0:4]  = ts ^ 5                       // ts 由 bytes[0:4]^5 反解
//	bytes[4:20] = ts 的 4 字节小端按 i&3 循环 XOR tailA[i]
//	bytes[20:22]= randA 低 16 位
//	bytes[22:24]= 0x00, 0x01
//	bytes[24]   = cipher[0x1f]
//
// 28 组全部吻合，所以 tailA 是下面的常量。注意这是 For 自己的值，和 V5
// 从 metasec img 里取的那段不同；后者在本地从没被证实过。
const hongguoMedusaForTailAHex = "f1e85ffad1d7dc3bd02ac87051cf6118"

// 更正（2026-11-28 稍晚）：上面这两个 32 字符串**确实存在且被使用**。
// 0x101e55af0 起的表按 16 字节步进读是：
//
//	[0] @0x101e55af0 = ptr 0x1008a43a8, len 0x40(64)  → hexKey（32 字节）
//	[1] @0x101e55b00 = ptr 0x10088d3b6, len 0x20(32)  → 16 字节常量
//	[2] @0x101e55b10 = ptr 0x10088d3d6, len 0x20(32)  → aesV3 的 key
//
// BuildMedusaFor 在 0x1005c6118 取 [2]、0x1005c6124 调 hex.DecodeString，
// 把解出的 16 字节从 x4/x5/x6 传给 0x1005c6160 的 aesV3.encrypt。
// 所以 [2] 是真实密钥材料，不是当年那个"站不住"的猜测。
const (
	hongguoMedusaForConst32aHex = "f1593376766ea98d34f31b057a9d5be4"
	hongguoMedusaForAesKeyHex   = "1fe109a4125283f418de9e051a969e12"
)

// aesV3 的调用点（0x1005c6134~0x1005c6160）：
//
//	newAesV3(recv=[sp+0x400], ptr=[sp+0x1f0], idx=w3[sp+0xce0])   → x0 = aes 对象
//	hex.DecodeString(0x101e55b10)                                  → 16 字节 key
//	aesV3.encrypt(aes=x0, data=x1/x2/x3, key=x4/x5/x6)
//
// 也就是 aesV3.encrypt(recv, data []byte, key16 []byte)。

// hongguoMedusaForEnvInts 是 0x1013bacb8 处的环境字段常量序列
// （proto 字段值；顺序对应 BuildMedusaFor 里各 hongguoProto 调用的实参）。
var hongguoMedusaForEnvInts = [12]uint64{
	0x1, 0x2, 0x3, 0x4631, 0x8020b9b, 0x5, 0x55, 0xa, 0x4, 0x2e, 0xd8, 0x18,
}

// hongguoMedusaForMode 复刻 hashF13 的分派结果：0/1 走长路径，2 走 branch2F13。
func hongguoMedusaForMode(a, b, c []byte) int {
	h := hongguoHashF13Fold(a, b, c)
	return int((h & 15) % 3)
}

// hongguoMedusaForDigest 产出 BuildMedusaFor 里喂给信封的 20 字节摘要：
// a = SM3(key)，b = md5(body)（body 为空时取 16 个 0），c = ts 的 LE32。
// mode 不是 2 时返回 nil——长路径没移植，绝不能拿空摘要冒充。
func hongguoMedusaForDigest(key, body []byte, ts uint32) []byte {
	sum := hongguoSM3(key)
	var bodyDigest [16]byte
	if len(body) != 0 {
		bodyDigest = md5.Sum(body)
	}
	var stamp [4]byte
	binary.LittleEndian.PutUint32(stamp[:], ts)
	return hongguoHashF13(sum[:], bodyDigest[:], stamp[:], ts)
}

// hongguoMedusaForStamp 在 base 前后最多 60 秒里挑一个让分派落在 branch2F13
// 的时间戳。折叠值随时间戳变化，实测 1 秒内必有可用点（28 组真实 URL 全部成立），
// 所以服务端那点时钟容差足够覆盖。
func hongguoMedusaForStamp(key, body []byte, base int64) (uint32, bool) {
	sum := hongguoSM3(key)
	var bodyDigest [16]byte
	if len(body) != 0 {
		bodyDigest = md5.Sum(body)
	}
	var stamp [4]byte
	for delta := int64(0); delta <= 60; delta++ {
		for _, candidate := range []int64{base - delta, base + delta} {
			if candidate <= 0 || candidate > int64(^uint32(0)) {
				continue
			}
			ts := uint32(candidate)
			binary.LittleEndian.PutUint32(stamp[:], ts)
			if hongguoMedusaForMode(sum[:], bodyDigest[:], stamp[:]) == 2 {
				return ts, true
			}
		}
	}
	return 0, false
}

// hongguoMedusaForSboxB64 是 newAesV3@0x1005c3920 用的表常量（0x101e55ae0 指向的
// Go 字符串，ptr=0x1008b069d len=1368）。解出来正好 1024 字节 = 4 张 256 字节 S-box，
// 逐张和标准 AES S-box 比对只有 0~2/256 个位置相同，是自定义表。
//
// newAesV3 的选择逻辑（0x1005c397c-0x1005c39c0）：
//
//	idx  = arg & 3
//	sbox = decoded[idx*256 : idx*256+256]
//
// 也就是说 For 的 S-box 来自这张静态表，**不是** V5 那条从 metasec img 里取的
// tailB 路径——`tailB` 因此不再是 For 的必需输入。
const hongguoMedusaForSboxB64 = "+n0Ia5xZs0sEXznQOEqRmQBnpiCf9U2Ccybu3xhmgzOAAxn72f6uqqmwUsYL83klTni0NqxdGieeiNu9PGPsSRXBMB/cuFbUbM3KCUPINaPvHvSW0vwOcnuUhNHqRVpiAj/TEoE0K91+5ijypUYTATsh9mE3KSoN7Yyvv51cuyR2D3XkU4nhmI2xmmVwT1RMWKtub4sjxAcRDLrPoKSO2AU9FLLadMPX577Wf95IFj6FkKFVt3dCIsmGUC4X+WQxLJvxbRxEaOPpqJOXyzJX6+Vxaq3AzMfF/WAdoi1Hp+JRaV56zgpBtpWP97mH4DoGEIq1+FvV8LyS/3wvwugbQOwb2r26mJEMsiuDQTRn+wrYdrVGBVlhI3WQhyrjUBVMrLF5667llUcEaPCGPVGLD8qO5LlO8hKCvA7V9+8oJc9bXelqVQLhM76T5/WtnT45JKji+hdX0HoNCDDWuKON/QeaxB5uImSX0h2wv0VmP2zd2yeApxHcpsVS+MC2yFwAc2B7oBkTqsk1SEvTpM2fmfMQREBUfin0Bh+iq6EvPPavhWI2IX9e3yAas7Tm/3KEj2UmlFp36kN4x0rMLBRrxuh0U/zUHM4xcAMYjJY4MonxOl/X+alpt2M3WMI7w3HLnpIBigtNiJu7T21v4P6lSd5WFgntnMEt7oF92XzRLkJbTcGmXepE/UVOG6E/0YnhfS+q26utWcuxzpooyeD2cDlK1/8w9d28VzsRjbLuALbmGlp8+d7EzS6Au7lMpZ+ECMZvQmzwJ+eLOpxR+2chdUExp8ogQyq3v9l68rX4jCwjg0+PYKAEEzcU4wHFY2ZcdIHfWL1okD3SszT0GZMyKdZJrg1L2AeerB4tC0C4crp2EHGo5FYdSP7lwkeR2ocmnR+Ia8CYviUJlzOjhRZef9xuVOn3qcjow3fQgivsAmKKkg4+sA8F8/GWeDiGNhg8JM8KtFPMYWWkx5TVFX5t73kiNRJqjlIGVXtGZFCV4gzt0xcDopuZ6xz8r9Rzafpf9ywev8jh8592gHFIqpStZPuJxmDDMrNN0uBE3V+oscdoIzTJbRJ/t+sVvqnReJOgDJKk10fjisJwqyZBmnmn2BSFj8BvVtCMEbkuPOKdzw7eA11GPs04Qw8zWtkaZWwiO/wwpojqN6K0jY5RnNZA7vn4hPSul+nKCkVnVwQvg1zVxcSCtqORmB9KrJaBbssbCQivGJVJfVTt+hYxOtq4ZvWl8f4QAQZ0zGPffCgl9s6yT4vlvIdpu4YhBwA25wtQWZsc6GJYGWHyvSdeuh3mmUI9DSq13Fsp8C1MU3tqc04/df9LoTUXVXI5INOw/e8C7Hd+5CvbkMEFnnrUUmskEw=="

// hongguoMedusaForSboxBlob 解出上面的 base64（1024 字节）。
func hongguoMedusaForSboxBlob() []byte {
	raw, err := base64.StdEncoding.DecodeString(hongguoMedusaForSboxB64)
	if err != nil || len(raw) != 1024 {
		return nil
	}
	return raw
}

// ─────────────── newAesV3@0x1005c3920 / aesV3.encrypt@0x1005c4310 观察记录 ───────────────
//
// 本轮从反汇编（正确 arm64 切片）确认到的结构，写下来避免重复劳动：
//
//	签名：newAesV3(recv x0, ptr x1, idx w3)  // x2 未用
//	0x1005c394c  取 0x101e55ae0 的 Go 字符串（ptr=0x1008b069d len=0x558）
//	0x1005c3960  bl 0x10016f0f0        // base64 解码 → 1024 字节
//	0x1005c3974  bl 0x1000192d0        // runtime.newobject(aesV3 类型)
//	0x1005c397c  idx = w3 & 3
//	0x1005c39a4  sbox = decoded[idx*256 : idx*256+256]
//	0x1005c39d8  对象布局：[+0]=idx、[+8]=sbox ptr、[+0x10]=256、[+0x18]=cap
//	0x1005c39f4~0x1005c3a38 往 sp+0x90 写 16 字节表，取 [idx*32] 两 qword
//	                         → 对象 [+0x20]、[+0x30]（即 P20 附近）
//	0x1005c3a50~0x1005c3b20 再写 256 字节表（sp+0x90 起）
//	0x1005c3b24  x21 = obj+0x40；0x1005c3b2c 取该表 [idx*128]
//	                         → 推算 key schedule 落到 [+0x40]，6 个 key × 8 字节 = 48
//
// 还没读到的：0x1005c3b30 之后的 key schedule 主体，以及 aesV3.encrypt 的实参。
// 注意 6 个 key 对应的轮数（用了 9/11/13 这类奇数）与标准 AES-128（11 轮）不同，
// 这块必须照抄，不能套标准 AES。

// hongguoMedusaForAesSeed 是 newAesV3 在 0x1005c3b44-0x1005c3b64 拼出的 4 个
// uint32 种子（x2=0x823dc546ca025ddc、x3=0xc298225fc9420583，按小端拆字）：
//
//	seed[0]=0xca025ddc seed[1]=0x823dc546 seed[2]=0xc9420583 seed[3]=0xc298225f
//
// 用法与 V5 一致（0x1005c3b6c 取 seed[idx&3]，0x1005c3b64-0x1005c3bd8 把它铺成
// 16 字节，再与入参逐字节异或得到 key schedule 的初始 state）：
//
//	w2 = seed[idx&3]
//	for i:=0;i<16;i++ { state[i] = byte(w2 >> (8*(i&3))) ^ input[i] }
//
// 注意这是 For 自己的种子表，和 V5 那组 0xbbb5de72… 不同。
var hongguoMedusaForAesSeed = [4]uint32{0xca025ddc, 0x823dc546, 0xc9420583, 0xc298225f}

// ─────────── For 版 aesV3 的 P20 表（0x1005c3a50~0x1005c3a38 写入 sp+0x90） ───────────
//
// 这段按 u64 槽位写入 sp+0x90 起的 16 个槽（每槽 8 字节，值都很小），
// 0x1005c3a20 取 [sp+0x90 + idx*32] 的 4 个 qword 写进对象 [+0x20]。
// 已能从指令流直接读出的槽位（按 u64 计，下标 0 起）：
//
// 槽值全部读出（[1] 由 0x1005c39ec 的 duffzero 清零后未再写，故为 0）：
//
//	[0]=1  [1]=0  [2]=2  [3]=3  [4]=2  [5]=0  [6]=3  [7]=1
//	[8]=0  [9]=1  [10]=3 [11]=2 [12]=1 [13]=0 [14]=2 [15]=3
//
// 按 4 个一行的 idx 行：
//
//	row0 = {1,0,2,3}  row1 = {2,0,3,1}  row2 = {0,1,3,2}  row3 = {1,0,2,3}
//
// 全 0~3 小整数，形态上是 Nibble 置换表，不是 AES 常量轮密钥——
// 沿用 V5 的 P20/P40 常量是不对的。
var hongguoMedusaForP20 = [4][4]byte{
	{1, 0, 2, 3},
	{2, 0, 3, 1},
	{0, 1, 3, 2},
	{1, 0, 2, 3},
}

//
// 另：key schedule 主体（0x1005c3c60 起）与仓库里 aesV3 那段 port 的结构一致
// （轮 0..11、每 4 轮一次 RotWord 式步骤、结果落在对象 +0xc0 的 48 字节），
// 但仓库那条注释给出的 V5 地址实为 VM 解释器，所以只能"结构同形"参考，
// 常量必须用 For 自己的（种子、S-box、P20）重算。

// ─────────────── aesV3.encrypt@0x1005c4310 观察记录（本轮） ───────────────
//
//	+32   str x1 → [sp+0x1e0]     // x1 = 入参切片 ptr
//	+36   str x0 → [sp+0x1d8]     // x0 = aesV3 对象
//	+40   str x5 → [sp+0x200]
//	+44   str x4 → [sp+0x1f8]
//	+48   str x2 → [sp+0x1e8]     // x2 = 长度
//	+52   cmp x2, #0x20 → 超过 32 字节就 makeslice，否则用栈上 sp+0x138
//	+124  memmove(新缓冲, 入参, 长度)
//	+160  清零 sp+0x87 的 16 字节（16 个 nibble 状态）
//	+184~ 逐字节：取高 nibble → ubfx #4,#4 → and #0x8 → orr → 写回
//
// 也就是说 aesV3 是 **nibble 级置换 + 分组轮函数** 的混合体，第一步就把每个字节
// 压成一个 nibble（0..15），和上面 P20 表全是 0~3 小整数完全自洽。
// 这解释了为什么 703 字节载荷完全高熵：每个字节先被 nibble 化再进轮函数。
//
// 还差 0x1005c43dc 之后的轮函数主体 + 结尾的 nibble 还原（拼回字节），
// 以及调用点（0x1005c6160）传进来的 x1/x2/x4/x5 各是什么。

// ───── aesV3.encrypt 的"位压缩"阶段（0x1005c43c8~0x1005c44ac） ─────
//
// 把输入的每 8 字节压成 1 个字节：从第 i*8+k 个字节里各取 1 位，
// 按固定位置（0x08/0x02/0x80/0x04/0x10/0x20/... ）拼成 out[i]，i = 0..30。
// 形态与 V5 的 hongguoCompactCipherV5 里那段位压缩完全同构：
//
//	bit 位置（源字节内）: k=0 取 bit4→0x08；k=1 取 bit6→0x40；
//	k=2 取 bit2→0x02；k=3 取 bit7→0x80；k=4 取 bit1→0x04；
//	k=5 取 bit4→0x10；k=6 取 bit5→0x20；k=7 取 bit7→…
//
// 结论：aesV3.encrypt = 「每 8 字节压成 1 字节的位压缩」+「nibble/分组轮函数」+
// 结尾还原。输入是 703 字节，31 个输出字节正好对应 31*8 = 248 字节，
// 与前面还原出的"前 248 字节被 seal 比特嵌入覆盖"完全对上。
//
// 这也说明：aesV3.encrypt 的"输入"其实是被 seal 覆盖过的 out 缓冲，
// 而不是明文 proto——它的角色是给 seal 生成校验位，不是加密载荷本身。
// 下面这条推论要下一步用真实样本验证：703 字节高熵载荷另有来源
// （更可能是 hongguoXmxor 的 key 不对，或中间还有一层我们没剥）。

// ─────── 结构判定：For 的 aesV3.encrypt ≈ V5 的 compactCipher（本轮） ───────
//
// 0x1005c4310 的骨架与仓库里 hongguoCompactCipherV5 完全同形：
//
//	+160  清零 16 字节 nibble 态（sp+0x87）
//	+184  循环 31 次：把 8 字节各取 1 位压成 1 字节        ← 与 compactCipher 的位压缩一致
//	+420  x6 = 1 → strb 到 sp+0xa6
//	+496  复制第二段输入（长度 x5）
//	+628  for x4 := 0; x4 < 0x20; x4 += 0x10 {           ← 每 16 字节一块
//	        清零 sp+0x77 的 16 字节
//	        for x10 := 0; x10 < 16; x10++ { 取 nibble 态 ... }
//	        bl 0x1005c3de0                              ← 轮函数（aesV3.block）
//	      }
//
// 也就是说：**轮函数在 0x1005c3de0**（位于 newAesV3 与 encrypt 之间，约 1328 字节），
// 而 encrypt 本身只是"位压缩 + 两个 16 字节块过轮函数"的外壳——和 V5 的
// compactCipher 是同一套骨架。
//
// 因此 For 的 aesV3 可以按仓库已有骨架实现，只要把
//   种子(0xca025ddc…)、S-box（静态 1024B，idx&3 切）、P20（已提取）、
//   aesV3 密钥（0x101e55d3d6 → 16 字节）
// 换成 For 的值即可；**轮函数 0x1005c3de0 是最后要照抄的一段**。
//
// 遗留疑点（不要当结论）：For 真实签名第 25 字节是 0x15、V5 是 0xCA，
// 若两者 seal 骨架一致，这个差异目前没有解释，可能说明 prologue 长度不同，
// 需要后续用真实样本再核。

// ─────── aesV3 轮函数 @0x1005c3de0 的入口结构（本轮） ───────
//
//	+24   str x1 → [sp+0x80]        // x1 = 输入块 ptr
//	+28   清零 sp+0x28 的 8 字节
//	+32   for x2 := 0; x2 < 4; x2++ {
//	        ldr w4, [x1 + x2*4]     // 把输入前 16 字节读成 4 个 uint32
//	        str w4, [sp+0x28 + x2*4]
//	      }
//	+124  for x1 := 0; x1 < 4; x1++ { 内层 x2 循环在 0x1005c429c }
//	+152  for x1 := 1; x1 < 3; x1++  { ... }
//
// 也就是标准的 4×4 state 结构（4 个 uint32、两轮嵌套循环），与仓库 aesV3 那段
// `block()` 的形态一致，但**轮常数与 S-box 是 For 自己的**。
//
// 0x1005c3de0~0x1005c4310 共 336 行反汇编（约 1328 字节），是整条链上
// 唯一还没照抄完的函数。

// ─────── aesV3 轮函数 @0x1005c3de0 的主体（本轮读到） ───────
//
//	+52~+120  state[0..3] = data[0:16] 读成 4 个 uint32
//	+124      for x1:=0; x1<4; x1++ { for x2<4 { ... } }
//	+388~+440 state[x1][x2] ^= rk[0xc0 + (x1+4)*4 + x2]     ← AddRoundKey（rk 在对象 +0xc0）
//	+448~+488 state[?] = 按 obj+0x20 的表重排（p20）
//	+520~+580 把 state 复制到 sp+0x58
//	+592~+660 for x2:=0; x2<16; x2++ {
//	            idx = [obj+0x40 + x2*8]        // 8 字节一项的置换表，必须 <0x10
//	            b   = sbox[idx]                // 用的就是 sp+0x58 里那份 state
//	            state[(x2>>2)][x2&3] = b
//	          }                                 ← 表驱动 nibble 替换
//	+276~+376 返回 16 字节（makeslice16 + 复制 state + return 16,16）
//
// 结构与仓库 aesV3 的 block() 完全同形：对象 +0x20 = p20 表、+0x40 = p40 表、
// +0xc0 = 48 字节轮密钥。**需要提取的是 For 的 p40 表**（4 组 × 16 项 × 8 字节）。
//
// 到这里 block 的骨架已经全部可读，剩下的只是把 p40 表数值抄出来 + 按上面顺序写 Go。

// hongguoMedusaForP40 是从 0x1005c3a50~0x1005c3b20 的 stp 序列逐条读出的
// 置换表（sp+0x90 起 64 个 8 字节槽；槽 0 由 duffzero 清零），
// 按 idx 分成 4 组、每组 16 项：
//
//	g0 = {0,9,14,11, 4,13,2,7, 8,1,6,15, 12,5,10,3}
//	g1 = {0,9,14,15, 4,13,2,7, 8,1,6,3,  12,5,10,11}
//	g2 = {0,9,14,7,  4,13,2,11, 8,1,6,3, 12,5,10,15}
//	g3 = {0,9,14,11, 4,13,2,7, 8,1,6,15, 12,5,10,3}
//
// 注意 g0 与 g3 相同（和 p20 的 row0==row3 一样的规律），且每项都 <16，
// 与轮函数里 `cmp x4, #0x10` 的边界检查一致。
var hongguoMedusaForP40 = [4][16]byte{
	{0, 9, 14, 11, 4, 13, 2, 7, 8, 1, 6, 15, 12, 5, 10, 3},
	{0, 9, 14, 15, 4, 13, 2, 7, 8, 1, 6, 3, 12, 5, 10, 11},
	{0, 9, 14, 7, 4, 13, 2, 11, 8, 1, 6, 3, 12, 5, 10, 15},
	{0, 9, 14, 11, 4, 13, 2, 7, 8, 1, 6, 15, 12, 5, 10, 3},
}

// ─────── aesV3 轮函数 @0x1005c3de0 的控制流（本轮补充） ───────
//
//	+52~+120  state[0..3] = data[0:16]
//	+124      for x1:=0; x1<4; x1++ { 循环体在 0x1005c429c }        ← 初始 AddRoundKey
//	+152      for r:=1; r<3; r++ {                                  ← 两轮
//	            if r==1 { 0x1005c3e94: 复制 state→sp+0x48，循环体 0x1005c3fa0 }
//	            else    { 0x1005c3ed0: 循环体 0x1005c4080 }
//	          }
//	+248      for x1:=0; x1<4; x1++ { for x2<4 {
//	            state[x1][x2] ^= rk[0xc0 + (x1+4)*4 + x2]           ← 末轮 AddRoundKey（rk[16:32]）
//	          } }
//	+276~+376 out = make([]byte,16); copy(out, state); return out
//
// 两轮里用到的替换/重排：
//	  0x1005c3fc4  按 obj+0x20（p20）取 qword 重排行
//	  0x1005c4030  for i<16 { idx=[obj+0x40+i*8]（p40）; state[i>>2][i&3]=sbox[idx] }
//
// 待补：0x1005c429c（初始 AddRoundKey 循环体）与 r==2 分支 0x1005c4080 的细节，
// 补完才能落成逐位正确的 Go——**在这之前不写"看起来对"的实现进签名路径**。

// ─────── aesV3 轮函数的两处 AddRoundKey（本轮读到） ───────
//
//	0x1005c429c（初始）：for x1<4 { for x2<4 {
//	    state[x1][x2] ^= rk[ x1*4 + x2 ]        // rk[0:16]
//	  } }
//
//	0x1005c4080（r==2 分支）：for x2<4 { for x3<4 {
//	    state[x2][x3] ^= rk[ (x2+4)*4 + x3 ]    // rk[16:32]
//	  } }
//
//	0x1005c3ee4（末轮）：同样用 rk[ (x1+4)*4 + x3 ]，即 rk[16:32]
//
// 所以轮密钥布局是 3 个 16 字节块：rk[0:16] 做初始 AddRoundKey，
// rk[16:32] 在中间轮和末轮各用一次；rk[32:48] 目前的读法里还没被用到
// （可能是 key schedule 多算了，或我漏读了一段）。
//
// 配合已读出的控制流，block 的完整形状是：
//
//	KeyXOR(rk[0:16]) → p20 重排 + p40/S-box 替换 → KeyXOR(rk[16:32])
//	→ p20 重排 + p40/S-box 替换 → KeyXOR(rk[16:32]) → 返回 16 字节
//
// 这是"2 轮 SPN + 3 个轮密钥"，不是标准 AES。落码时必须照这个顺序，
// 且 rk[32:48] 的用途要与 key schedule 段对齐后才能确定。

// ─────── aesV3 key schedule @0x1005c3b30 起（本轮读到） ───────
//
//	+652~+700   state[0..3] 先取 seed[idx&3] 铺 16 字节，再与入参逐字节异或
//	+732~+980   for r:=0; r<12; r++ { 每 4 个一个 RotWord 式步骤 }：
//	              - 非 4 的倍数：w[r] = w[r-4] ^ w[r-1]（+4/+8/+12 的偏移链）
//	              - 4 的倍数：先 RotWord，再查 [x0+0x8] 的 S-box（SubWord），
//	                再用 seed 按 (x3 & 0x18) 右移当作轮常数
//	+1004~+1052 for x1:=0; x1<12; x1++ { obj[0xc0 + x1*4] = state[x1] }
//	              → 轮密钥就是 12 个 uint32 = 48 字节，落在对象 +0xc0
//
// 所以 rk 是 48 字节（12 个字），不是"6 个 8 字节"。之前那条"6 key × 8B"
// 的记录错了，这里更正：**rk = 12 × uint32**。
//
// block 里只用到 rk[0:16]（初始 AddRoundKey）与 rk[16:32]（中间与末轮）；
// 剩下的 rk[32:48] 若确实没被用到，说明 key schedule 算满 12 字而 block 只用 8 字——
// 这个不一致要么是我漏读了一段 block，要么 schedule 就是多算的，需要实测确认。

// ───────────── 以下为 aesV3 的移植草稿：未验证、未接线，禁止用于签名 ─────────────
//
// 按 0x1005c3de0 反汇编逐段读出后整理的骨架。缺口：
//   * key schedule 的轮常数细节（seed 右移 (x3&0x18)）尚未逐位核对；
//   * rk[32:48] 在 block 里没被读到使用，来源不明；
//   * 各步顺序（AddKey/ShiftRows/SubBytes/MixColumns）按读到的跳转整理，
//     但两轮内的顺序仍需用运行时实参确认。
// 因此这些函数**保持未接线**，只作为后续对照反汇编的骨架。

func hongguoMedusaForAesAddKey(s *[4][4]byte, rk []byte, off int) {
	for x1 := 0; x1 < 4; x1++ {
		for x2 := 0; x2 < 4; x2++ {
			s[x1][x2] ^= rk[off+x1*4+x2]
		}
	}
}

// 0x1005c3fc4：按 p20 重排（读到的形式是 s[x1][p20[x2]]）。
func hongguoMedusaForAesShiftRows(s *[4][4]byte, p20 [4]byte) {
	var t [4][4]byte
	for x1 := 0; x1 < 4; x1++ {
		for x2 := 0; x2 < 4; x2++ {
			t[x1][x2] = s[x1][p20[x2]]
		}
	}
	*s = t
}

// 0x1005c4030：for i<16 { idx = p40[i]; s[i>>2][i&3] = sbox[idx] }
func hongguoMedusaForAesSubBytes(s *[4][4]byte, sbox []byte, p40 [16]byte) {
	var t [4][4]byte
	for i := 0; i < 16; i++ {
		t[i>>2][i&3] = sbox[p40[i]]
	}
	*s = t
}

// 0x1005c40fc：标准 MixColumns（GF(2^8) 多项式 0x1b）。
func hongguoMedusaForAesMixColumns(s *[4][4]byte) {
	xt := func(v byte) byte {
		if v&0x80 != 0 {
			return (v << 1) ^ 0x1b
		}
		return v << 1
	}
	for c := 0; c < 4; c++ {
		a0, a1, a2, a3 := s[0][c], s[1][c], s[2][c], s[3][c]
		s[0][c] = xt(a0) ^ (xt(a1) ^ a1) ^ a2 ^ a3
		s[1][c] = a0 ^ xt(a1) ^ (xt(a2) ^ a2) ^ a3
		s[2][c] = a0 ^ a1 ^ xt(a2) ^ (xt(a3) ^ a3)
		s[3][c] = (xt(a0) ^ a0) ^ a1 ^ a2 ^ xt(a3)
	}
}

// 0x1005c3de0：2 轮 SPN + 3 个轮密钥（rk 长度至少 32）。
func hongguoMedusaForAesBlock(data []byte, sbox []byte, p20 [4]byte, p40 [16]byte, rk []byte) []byte {
	if len(data) < 16 || len(sbox) < 256 || len(rk) < 32 {
		return nil
	}
	var s [4][4]byte
	for i := 0; i < 16; i++ {
		s[i>>2][i&3] = data[i]
	}
	hongguoMedusaForAesAddKey(&s, rk, 0) // 初始 AddRoundKey rk[0:16]
	hongguoMedusaForAesShiftRows(&s, p20)
	hongguoMedusaForAesSubBytes(&s, sbox, p40)
	hongguoMedusaForAesAddKey(&s, rk, 16) // 中间 AddRoundKey rk[16:32]
	hongguoMedusaForAesSubBytes(&s, sbox, p40)
	hongguoMedusaForAesMixColumns(&s)
	hongguoMedusaForAesAddKey(&s, rk, 16) // 末轮 AddRoundKey rk[16:32]
	out := make([]byte, 16)
	for i := 0; i < 16; i++ {
		out[i] = s[i>>2][i&3]
	}
	return out
}

// ───────────── aesV3 key schedule 草稿（同样未验证、未接线） ─────────────
//
// 0x1005c3b44~0x1005c3d54：
//
//	state[i] = byte(seed[idx&3] >> (8*(i&3))) ^ key16[i]      i=0..15
//	前 4 个字即 w[0..3]；再按 r=4..11：
//	  r%4 != 0 → w[r] = w[r-4] ^ w[r-1]
//	  r%4 == 0 → w[r] = w[r-4] ^ SubWord(RotWord(w[r-1])) ^ rcon
//	最后 12 个字（48 字节）写进对象 +0xc0 作为轮密钥。
//
// 两处细节仍需核对：rcon 的取法（反汇编里是 seed 按 (2*r)&0x18 右移）与
// SubWord 的字节顺序。验证前不要接线。
func hongguoMedusaForAesSchedule(key16 []byte, sbox []byte, idx int) []byte {
	if len(key16) < 16 || len(sbox) < 256 {
		return nil
	}
	seed := hongguoMedusaForAesSeed[idx&3]
	var w [12]uint32
	var s [16]byte
	for i := 0; i < 16; i++ {
		s[i] = byte(seed>>(8*uint(i&3))) ^ key16[i]
	}
	for i := 0; i < 4; i++ {
		w[i] = uint32(s[i*4]) | uint32(s[i*4+1])<<8 | uint32(s[i*4+2])<<16 | uint32(s[i*4+3])<<24
	}
	for r := 4; r < 12; r++ {
		prev := w[r-1]
		if r%4 == 0 {
			rcon := byte(seed >> uint((2*r)&0x18))
			t := uint32(sbox[byte(prev>>8)]) |
				uint32(sbox[byte(prev>>16)])<<8 |
				uint32(sbox[byte(prev>>24)])<<16 |
				uint32(sbox[byte(prev)])<<24
			w[r] = w[r-4] ^ t ^ uint32(rcon)
		} else {
			w[r] = w[r-4] ^ prev
		}
	}
	rk := make([]byte, 48)
	for i, v := range w {
		rk[i*4] = byte(v)
		rk[i*4+1] = byte(v >> 8)
		rk[i*4+2] = byte(v >> 16)
		rk[i*4+3] = byte(v >> 24)
	}
	return rk
}

// hongguoMedusaForBitT1 / BitT2 是 For 版位压缩（0x1005c43c8~0x1005c44ac）的取位/落位表。
//
// 逐条读出的 8 组（按组内字节偏移 0..7 排列）：
//
//	偏移0: ubfx #4,#4 + and #0x2  → 源 bit5 → 落 bit1
//	偏移1: and #0x40              → 源 bit6 → 落 bit6
//	偏移2: ubfx #2,#1             → 源 bit2 → 落 bit0
//	偏移3: lsl #3 + and #0x80     → 源 bit4 → 落 bit7
//	偏移4: ubfx #1,#7 + and #0x4  → 源 bit3 → 落 bit2
//	偏移5: lsl #3 + and #0x10     → 源 bit1 → 落 bit4
//	偏移6: ubfiz #5,#1            → 源 bit0 → 落 bit5
//	偏移7: ubfx #4,#4 + and #0x8  → 源 bit7 → 落 bit3
//
// 注意第 8 组（偏移 7）在反汇编里是循环尾部那段（+184~+208），所以字节顺序
// 与直觉相反——**这张表和 V5 的 {6,5,3,4,2,7,1,0}/{1,7,3,6,2,0,4,5} 完全不同，
// 不能混用**。
var hongguoMedusaForBitT1 = [8]uint{5, 6, 2, 4, 3, 1, 0, 7}
var hongguoMedusaForBitT2 = [8]uint{1, 6, 0, 7, 2, 4, 5, 3}

// ───────────── aesV3 encrypt 外壳草稿（未验证、未接线） ─────────────
//
// 0x1005c4310 的结构（结合已读到的位压缩与两块循环）：
//
//	buf = copy(data)
//	state[32]：先清零；flag 字节 state[0x0f]（对应反汇编 +424 的 strb）置 1
//	位压缩：for i<31 { state[i] = 用 For 的 BitT1/BitT2 从 buf[i*8..i*8+7] 各取 1 位 }
//	块循环：for off:=0; off<0x20; off+=0x10 {
//	          清零 16 字节 nibble 态
//	          bl 0x1005c3de0（block）
//	        }
//	返回 32 字节
//
// 仍不确定：flag 字节的下标（反汇编里是 sp+0xa6，相对状态基址 +0x0f 还是 +0x1f 需要
// 与状态基址一起确认）、两块结果如何合并。**验证前不要接线。**
func hongguoMedusaForAesEncrypt(data, key16, sboxAll []byte, idx int) []byte {
	if len(sboxAll) < 1024 || len(key16) < 16 {
		return nil
	}
	sbox := sboxAll[(idx&3)*256 : (idx&3)*256+256]
	rk := hongguoMedusaForAesSchedule(key16, sbox, idx)
	if rk == nil {
		return nil
	}
	state := make([]byte, 32)
	state[15] = 1
	for i := 0; i < 31 && (i+1)*8 <= len(data); i++ {
		var acc byte
		for k := 0; k < 8; k++ {
			bit := (data[i*8+k] >> hongguoMedusaForBitT1[k]) & 1
			acc |= bit << hongguoMedusaForBitT2[k]
		}
		state[i] = acc
	}
	p20 := hongguoMedusaForP20[idx&3]
	p40 := hongguoMedusaForP40[idx&3]
	for off := 0; off < 0x20; off += 0x10 {
		b := hongguoMedusaForAesBlock(state[off:off+16], sbox, p20, p40, rk)
		if b == nil {
			return nil
		}
		copy(state[off:off+16], b)
	}
	return state
}

// ─────── 用仓库里"已验证可用"的 V5 结构做模板，重写 For 版（可对账） ───────
//
// 仓库的 hongguoAesV3V5 / (*hongguoAesV3).block / hongguoMixColumn /
// hongguoCompactCipherV5 是细节与搜索接口能通的那套（服务端接受），所以
// **它们就是 For 版最好的模板**：For 与 V5 属同一族，差别在常量。
// 下面把仓库那套按 (seed, p20, p40, sbox, bitT1, bitT2) 参数化，
// For 只是换一组常量——这样还能用 V5 常量做 oracle 自测。

// hongguoMedusaForAesV3With 与 hongguoAesV3V5 同构，只是种子/表由调用方给。
func hongguoMedusaForAesV3With(data, sbox []byte, seed uint32, p20 [4]byte, p40 [16]byte) *hongguoAesV3 {
	a := &hongguoAesV3{sbox: sbox, p20: p20, p40: p40}
	state := make([]byte, 48)
	for i := 0; i < 16; i++ {
		state[i] = byte(seed>>(uint(i%4)*8)) ^ data[i]
	}
	for r := 4; r < 12; r++ {
		base := (r - 1) * 4
		w0, w1, w2, w3 := state[base], state[base+1], state[base+2], state[base+3]
		var t [4]byte
		if r%4 == 0 {
			rcon := byte(seed >> uint((2*r)&0x18))
			t[0] = a.sbox[w1] ^ rcon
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

// hongguoMedusaForBlockWith 与 (*hongguoAesV3).block 同构。
func hongguoMedusaForBlockWith(a *hongguoAesV3, data []byte) []byte {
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

// hongguoMedusaForCompactWith 与 hongguoCompactCipherV5 同构，位表与 hexKey 由调用方给。
func hongguoMedusaForCompactWith(buf []byte, ts uint32, hexKey, body []byte, bitT1, bitT2 [8]uint) []byte {
	out32 := make([]byte, 32)
	out32[0x1f] = 1
	for i := 0; i < 31 && len(buf) >= (i+1)*8; i++ {
		var acc byte
		for k := 0; k < 8; k++ {
			bit := (buf[k+i*8] >> byte(bitT1[k])) & 1
			acc |= bit << byte(bitT2[k])
		}
		out32[i] = acc
	}
	md5_1 := md5.Sum(hexKey[:16])
	off := (int(ts&3) << 8)
	sbox := body[off : off+0x100]
	aes := hongguoAesV3V5(md5_1[:], sbox, int(ts&3))
	md5_2 := md5.Sum(hexKey[16:])
	t1 := make([]byte, 16)
	for i := 0; i < 16; i++ {
		t1[i] = out32[i] ^ md5_2[i]
	}
	t1 = aes.block(t1)
	t2 := make([]byte, 16)
	for i := 0; i < 16; i++ {
		t2[i] = t1[i] ^ out32[16+i]
	}
	t2 = aes.block(t2)
	copy(out32[0:16], t1[:16])
	copy(out32[16:32], t2[:16])
	return out32
}

// ───────────── For 常量包装（2026-11-28） ─────────────
//
// 上面三个 With 版本已被回归测试证明：用 V5 常量喂进去会逐字节复现仓库里
// 可用的 V5 实现。所以 For 侧不再是"猜算法"，只是把这组常量换掉：
//
//	S-box   = hongguoMedusaForSboxBlob()  按 idx&3 切 256B
//	seed    = hongguoMedusaForAesSeed[idx&3]
//	p20/p40 = hongguoMedusaForP20/P40[idx&3]
//	位表    = hongguoMedusaForBitT1/BitT2

func hongguoMedusaForSbox(idx int) []byte {
	blob := hongguoMedusaForSboxBlob()
	if blob == nil {
		return nil
	}
	off := (idx & 3) * 256
	return blob[off : off+256]
}

// hongguoMedusaForAesV3 用 For 常量构造 aesV3（对应 newAesV3@0x1005c3920）。
func hongguoMedusaForAesV3(key16 []byte, idx int) *hongguoAesV3 {
	if len(key16) < 16 {
		return nil
	}
	sbox := hongguoMedusaForSbox(idx)
	if sbox == nil {
		return nil
	}
	return hongguoMedusaForAesV3With(key16, sbox,
		hongguoMedusaForAesSeed[idx&3], hongguoMedusaForP20[idx&3], hongguoMedusaForP40[idx&3])
}

// hongguoMedusaForEncrypt 复刻 (*aesV3).encrypt@0x1005c4310。
//
// 2026-11-29 用参考程序实抓的 8 组 (输入 734B → 输出 735B) 逐字节对齐后确定：
//
//	out32  = 位压缩(buf)              // 32B，末字节置 1
//	key16  = md5(sec1[0:16])          // sec1 = 0x101e55b00 的 64 字符 hex 串
//	aes    = newAesV3(key16, idx)     // idx 由调用方给（真机里随请求变化，取 0..3）
//	t1     = block(out32[0:16] ^ sec2)        // sec2 = 0x101e55b10 的 32 字符 hex 串
//	t2     = block(t1 ^ out32[16:32])
//	cipher = t1 || t2
//	out[0] = cipher[31]
//	out[1:] = buf，按 BitT1/BitT2 把 cipher[0:31] 的位散射回 buf[idx]
//
// 注意：散射源是 **cipher**，不是 out32；这是与 compactCipherV5 的实质差异。
func hongguoMedusaForEncrypt(buf, sec1, sec2 []byte, idx int) []byte {
	if len(sec1) < 16 || len(sec2) < 16 {
		return nil
	}
	key16 := md5.Sum(sec1[:16])
	aes := hongguoMedusaForAesV3(key16[:], idx)
	if aes == nil {
		return nil
	}
	T1 := hongguoMedusaForBitT1
	T2 := hongguoMedusaForBitT2
	out32 := make([]byte, 32)
	out32[31] = 1
	for i := 0; i < 31; i++ {
		var acc byte
		for k := 0; k < 8; k++ {
			bit := (buf[i*8+k] >> byte(T1[k])) & 1
			acc |= bit << byte(T2[k])
		}
		out32[i] = acc
	}
	t1 := make([]byte, 16)
	for i := 0; i < 16; i++ {
		t1[i] = out32[i] ^ sec2[i]
	}
	t1 = hongguoMedusaForBlockWith(aes, t1)
	t2in := make([]byte, 16)
	for i := 0; i < 16; i++ {
		t2in[i] = t1[i] ^ out32[16+i]
	}
	t2 := hongguoMedusaForBlockWith(aes, t2in)
	cipher := append(append([]byte(nil), t1...), t2...)
	out := append([]byte(nil), buf...)
	for i := 0; i < 31; i++ {
		for k := 0; k < 8; k++ {
			id := k + i*8
			bit := (cipher[i] >> byte(T2[k])) & 1
			out[id] = (out[id] &^ (1 << byte(T1[k]))) | (bit << byte(T1[k]))
		}
	}
	return append([]byte{cipher[31]}, out...)
}

// hongguoMedusaForSec1 / Sec2 是 BuildMedusaFor 里 hex.DecodeString 的两个常量
// （0x101e55b00 / 0x101e55b10）。
const hongguoMedusaForSec1Hex = "8ebdfa3806ecc5cee79423e6029ed82540bc2218bb7eae7f1cb691f7aa8aa2f5"
const hongguoMedusaForSec2Hex = "1fe109a4125283f418de9e051a969e12"

func hongguoMedusaForSec1() []byte {
	b, err := hex.DecodeString(hongguoMedusaForSec1Hex)
	if err != nil {
		return nil
	}
	return b
}

func hongguoMedusaForSec2() []byte {
	b, err := hex.DecodeString(hongguoMedusaForSec2Hex)
	if err != nil {
		return nil
	}
	return b
}

// ─────────────────── For seal 外层（2026-12-01 与真机同调用对拍） ───────────────────
//
// 已由同一 TID 的完整链路确认：
//
//	hk = hongguoSM3(hexKey || LE32(R) || hexKey)
//	X  = hongguoXmxor(env4, hk)
//	A  = header(9) || mask(reverse(X)) || mask(reverse(buf8)) || R_hi(2)
//	C  = aesV3.encrypt(A, sec2)
//	res= prefix(24) || C
//
// mask = hongguoKeyHashMask(R)，应用顺序为 mask[3-(i&3)]。
func hongguoMedusaForReverse(in []byte) []byte {
	out := append([]byte(nil), in...)
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

func hongguoMedusaForMasked(in, mask []byte) []byte {
	out := append([]byte(nil), in...)
	for i := range out {
		out[i] ^= mask[3-(i&3)]
	}
	return out
}

func hongguoMedusaForPrefix(ts, randA uint32) []byte {
	tailA, err := hex.DecodeString(hongguoMedusaForTailAHex)
	if err != nil || len(tailA) < 16 {
		return nil
	}
	out := make([]byte, 0, 24)
	var stamp [4]byte
	binary.LittleEndian.PutUint32(stamp[:], ts)
	out = append(out, stamp[:]...)
	for i := 0; i < 16; i++ {
		out = append(out, stamp[i&3]^tailA[i])
	}
	out = append(out, byte(randA), byte(randA>>8), 0, 1)
	return out
}

// hongguoMedusaForSeal 用已组装好的 For env4 生成最终 X-Medusa（不含 env4 构造）。
func hongguoMedusaForSeal(env4 []byte, randA, ts uint32, buf8, header []byte, idx int) (string, error) {
	res, err := hongguoMedusaForSealBytes(env4, randA, ts, buf8, header, idx)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(res), nil
}

func hongguoMedusaForSealBytes(env4 []byte, randA, ts uint32, buf8, header []byte, idx int) ([]byte, error) {
	if len(env4) == 0 || len(buf8) != 8 || len(header) != 9 || idx < 0 || idx > 3 {
		return nil, hongguoNewErr("红果 For 封印参数异常")
	}
	hexKey, err := hex.DecodeString(hongguoMedusaForHexKey)
	if err != nil || len(hexKey) < 16 {
		return nil, hongguoNewErr("红果 For 密钥异常")
	}
	var stamp [4]byte
	binary.LittleEndian.PutUint32(stamp[:], randA)
	key := hongguoSM3(append(append(append([]byte(nil), hexKey...), stamp[:]...), hexKey...))
	mask := hongguoKeyHashMask(randA)
	X := hongguoXmxor(env4, key[:])
	body := hongguoMedusaForMasked(hongguoMedusaForReverse(X), mask)
	buf := hongguoMedusaForMasked(hongguoMedusaForReverse(buf8), mask)
	body = append(body, buf...)
	body = append(body, byte(randA>>16), byte(randA>>24))
	A := append(append([]byte(nil), header...), body...)
	sec1, sec2 := hongguoMedusaForSec1(), hongguoMedusaForSec2()
	C := hongguoMedusaForEncrypt(A, sec1, sec2, idx)
	if C == nil {
		return nil, hongguoNewErr("红果 For 加密失败")
	}
	prefix := hongguoMedusaForPrefix(ts, randA)
	if prefix == nil {
		return nil, hongguoNewErr("红果 For 前缀失败")
	}
	return append(prefix, C...), nil
}

// hongguoBuildForEnv4 复刻 BuildMedusaFor 的 proto4/env4 字段布局。
// 2026-12-01 用 For完整链样本逐字段对拍；f3/f14/f16/f19/f24 等随机字段由调用方给。
func hongguoBuildForEnv4(deviceID string, ts uint32, digest, env1, env3 []byte, f3 uint32, f14 []byte, f16 string, f19 []byte, extraJSON string) []byte {
	tailA, err := hex.DecodeString(hongguoMedusaForTailAHex)
	if err != nil || len(tailA) < 16 {
		return nil
	}
	f1 := append([]byte(nil), tailA[:16]...)
	for _, i := range []int{0, 4, 8, 12} {
		f1[i] += 6
	}
	buf8 := []byte{0x40, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}
	return hongguoProto([]hongguoProtoField{
		{Num: 1, Val: f1, Kind: "bytes"},
		{Num: 2, Val: int64(6), Kind: "uint"},
		{Num: 3, Val: f3, Kind: "uint"},
		{Num: 4, Val: "8662", Kind: "string"},
		{Num: 5, Val: deviceID, Kind: "string"},
		{Num: 6, Val: "1588093228", Kind: "string"},
		{Num: 7, Val: "7.1.3.32", Kind: "string"},
		{Num: 8, Val: "v04.06.04-ml-android", Kind: "string"},
		{Num: 9, Val: int64(135006208), Kind: "uint"},
		{Num: 10, Val: buf8, Kind: "bytes"},
		{Num: 12, Val: uint64(ts) * 2, Kind: "uint"},
		{Num: 13, Val: digest, Kind: "bytes"},
		{Num: 14, Val: f14, Kind: "bytes"},
		{Num: 15, Val: env1, Kind: "message"},
		{Num: 16, Val: f16, Kind: "string"},
		{Num: 17, Val: uint64(ts) * 2, Kind: "uint"},
		{Num: 19, Val: f19, Kind: "bytes"},
		{Num: 20, Val: "none", Kind: "string"},
		{Num: 21, Val: int64(624), Kind: "uint"},
		{Num: 23, Val: env3, Kind: "message"},
		{Num: 24, Val: extraJSON, Kind: "string"},
	})
}

func hongguoBuildForEnv1(extra uint32) []byte {
	return hongguoProto([]hongguoProtoField{
		{Num: 1, Val: int64(222), Kind: "uint"},
		{Num: 2, Val: int64(20), Kind: "uint"},
		{Num: 3, Val: int64(1388734), Kind: "uint"},
		{Num: 5, Val: extra, Kind: "uint"},
	})
}

func hongguoBuildForEnv2(ts uint32) []byte {
	return hongguoProto([]hongguoProtoField{
		{Num: 1, Val: uint64(ts) * 2, Kind: "uint"},
		{Num: 2, Val: int64(3), Kind: "uint"},
		{Num: 4, Val: int64(400), Kind: "uint"},
	})
}

func hongguoBuildForEnv3(deviceProto, env2 []byte, f1, f7 uint32) []byte {
	return hongguoProto([]hongguoProtoField{
		{Num: 1, Val: f1, Kind: "uint"},
		{Num: 2, Val: int64(292662798), Kind: "uint"},
		{Num: 3, Val: int64(292662792), Kind: "uint"},
		{Num: 5, Val: int64(14), Kind: "uint"},
		{Num: 6, Val: "v04.06.04.03-bugfix", Kind: "string"},
		{Num: 7, Val: f7, Kind: "uint"},
		{Num: 12, Val: deviceProto, Kind: "message"},
		{Num: 13, Val: env2, Kind: "message"},
		{Num: 14, Val: "7.1.3.32", Kind: "string"},
	})
}
