package core

// 红果新一代签名头套件（X-Gorgon V5 / X-Helios / X-Argus / X-Ladon / X-Khronos）——
// 从 hongguo-player v1.2.28（Go 原生实现，服务端实测可用）逐函数反汇编复原。
// 素材对照 REA/.temp/hongguo-analysis/decompile/{XGorgonV5, xgorgonWith, heliosWith,
// HeliosFor, SignerSign, buildGorgon}.asm 与 hg-arm64.funcs.json（pclntab 全函数表）。
//
// 关键结构（arm64 反汇编逐指令推导，X-Argus 数学核验通过）：
//   X-Gorgon  = hex(26B) = 8404 + khronos16(LE 2B,随机) + rand1 + rand2 + 块(20B)
//     块 = urlMD5[0:4] ‖ bodyMD5[0:4] ‖ 0×4 ‖ {00 03 0a 04} ‖ stamp(BE 4B)
//     块先整段 RC4（key={0x4a,rand1,0x16,khronosHi,0x47,0x6c,rand2,khronosLo}）
//     再逐字节混合（与老套件同一后处理）；服务端可由明文 6 字节头部重建 key 解密自校验。
//   X-Helios  = base64( 4B rand32(LE) ‖ 分块混淆输出 )，内部经 md5 种子 + 34 轮双流 + PKCS7。
//   X-Argus   = base64( stamp LE 4B )   —— 与 MuMu 真实样本 Dhr7ag== 数学核验一致。
//   X-Ladon   = base64( stamp BE 4B )   —— hongguo 简化版（服务端接受）。
//   X-Khronos = strconv stamp 十进制。

import (
	"crypto/md5"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"math/bits"
	"strconv"
)

// rc4Gorgon 对应 hg-go/pkg/crypto.rc4Gorgon（0x1005b9230）：
// 标准 RC4（S 盒 256，key 变长），输出原址异或写回 data。
func rc4Gorgon(key []byte, data []byte) {
	if len(key) == 0 || len(data) == 0 {
		return
	}
	var s [256]byte
	for i := range s {
		s[i] = byte(i)
	}
	var j byte
	for i := 0; i < 256; i++ {
		j += s[i] + key[i%len(key)]
		s[i], s[j] = s[j], s[i]
	}
	var i byte
	j = 0
	for k := range data {
		i++
		j += s[i]
		s[i], s[j] = s[j], s[i]
		data[k] ^= s[byte(int(s[i])+int(s[j]))]
	}
}

// hongguoGorgonV5 对应 hg-go/pkg/crypto.XGorgonV5（0x1005b97b0，由
// sign.(*Signer).buildGorgon 0x1005c37a0 以 Signer+0xb8 模式位启用）。
// 输出 52 个 hex 字符；khronos16 为随机 16 位值（buildGorgon 里默认 rand.Intn(65536)），
// rand1/rand2 为明文随机字节（hongguo 固定传 0x00/0x80，真实 App 样本为 0x00/0x00，
// 两者皆明文出现在头部、仅用于重建 RC4 key，取值不影响自校验）。
func hongguoGorgonV5(query, body string, stamp uint32, khronos16 uint16, rand1, rand2 byte) string {
	return hongguoGorgonMarked(query, body, stamp, khronos16, rand1, rand2, [4]byte{0x00, 0x03, 0x0a, 0x04})
}

func hongguoRegisterGorgon(query, body string, stamp uint32, khronos16 uint16) string {
	return hongguoGorgonMarked(query, body, stamp, khronos16, 0x40, 0x01, [4]byte{0x00, 0x04, 0x06, 0x04})
}

func hongguoGorgonMarked(query, body string, stamp uint32, khronos16 uint16, rand1, rand2 byte, marker [4]byte) string {
	var block [20]byte
	urlHash := md5.Sum([]byte(query))
	copy(block[0:4], urlHash[0:4])
	if body != "" {
		bodyHash := md5.Sum([]byte(body))
		copy(block[4:8], bodyHash[0:4])
	}
	copy(block[12:16], marker[:])
	binary.BigEndian.PutUint32(block[16:20], stamp)
	key := [8]byte{0x4a, rand1, 0x16, byte(khronos16 >> 8), 0x47, 0x6c, rand2, byte(khronos16)}
	rc4Gorgon(key[:], block[:])
	for i := range block {
		mixed := bits.RotateLeft8(block[i], 4) ^ block[(i+1)%len(block)]
		block[i] = bits.Reverse8(mixed) ^ 0xff ^ byte(len(block))
	}
	var out [26]byte
	out[0], out[1] = 0x84, 0x04
	binary.LittleEndian.PutUint16(out[2:4], khronos16)
	out[4], out[5] = rand1, rand2
	copy(out[6:], block[:])
	return hex.EncodeToString(out[:])
}

// hongguoHelios 对应 hg-go/pkg/crypto.heliosWith（0x1005b9d40，外层
// HeliosFor 0x1005b9c60 注入 math/rand.Uint32() 作为 rand32）。
// 复原自 554 行反汇编：
//
//	A. md5( [rand32 LE 4B] + fmt.Sprint(seed2) ) → hex 32 字符 → 按 8 字节小端解出 4×uint64 种子
//	B. 34 轮双流：v=(ror8(v)+a)^i；a=v^ror61(a)；b 流 = [seed0, a0..a33]（参与后续混淆）
//	C. Sprintf("%d-%d-%d", stamp, seed1, seed2) → PKCS7 填充到 16 字节整块
//	D. 每 16B 块 34 轮：hi=(ror8(hi)+lo)^b[i]；lo=hi^ror61(lo)
//	E. base64( [rand32 LE 4B] + 全部块输出 )，与真实样本 48 字符（36B）结构一致
//
// hongguoHelios 对应 hg-go/pkg/crypto.heliosWith（0x1005c1210）。种子由签名器静态装载：
// seed1 = 646637794（= env4 f6 常量），seed2 = "8662"（即 query 里的 aid）。
// 2026-11-29 用 Field13/sealV5 双钩子抓到的真实 X-Helios 反解明文确认。
// 2026-11-28 用参考程序真实请求离线反解验证：明文为 "<stamp>-<seed1>-<seed2>"。
const hongguoHeliosSeed1 = 646637794

// 播放请求的随机对：参考程序实测每次都是 0x04/0x05，同时用于 X-Gorgon 头部和
// X-Medusa env4 的 buf8 前两字节。
const (
	hongguoPlayRand1 = byte(0x04)
	hongguoPlayRand2 = byte(0x05)
)

func hongguoHelios(stamp uint32, rand32 uint32, seed1 uint64, seed2 string) string {
	seed2Str := seed2
	buf := make([]byte, 4, 4+len(seed2Str))
	binary.LittleEndian.PutUint32(buf[0:4], rand32)
	buf = append(buf, seed2Str...)
	digest := md5.Sum(buf)
	hexs := hex.EncodeToString(digest[:])
	var words [4]uint64
	for i := range words {
		words[i] = binary.LittleEndian.Uint64([]byte(hexs[i*8 : (i+1)*8]))
	}

	// 阶段 B（权威还原）：a=q[0]=w0，b=q[1]=w1；v(=旧b)=ror8+add 后 xor 计数器 i；
	// a=v^ror61(a)；追加 a；v=滑窗 q 弹头（3 步滞后），q 推进。
	a, v := words[0], words[1]
	q := []uint64{words[2], words[3]}
	b := make([]uint64, 0, 35)
	b = append(b, words[0])
	for i := uint64(0); i < 34; i++ {
		v = bits.RotateLeft64(v, -8) + a
		v ^= i
		q = append(q, v)
		a = v ^ bits.RotateLeft64(a, -61)
		b = append(b, a)
		v = q[0]
		q = q[1:]
	}

	formatted := strconv.FormatUint(uint64(stamp), 10) + "-" +
		strconv.FormatUint(seed1, 10) + "-" + seed2
	pad := 16 - len(formatted)%16
	padded := make([]byte, 0, len(formatted)+pad)
	padded = append(padded, formatted...)
	for i := 0; i < pad; i++ {
		padded = append(padded, byte(pad))
	}

	out := make([]byte, 0, len(padded))
	for off := 0; off < len(padded); off += 16 {
		lo := binary.LittleEndian.Uint64(padded[off : off+8])
		hi := binary.LittleEndian.Uint64(padded[off+8 : off+16])
		for i := 0; i < 34; i++ {
			hi = bits.RotateLeft64(hi, -8) + lo
			hi ^= b[i]
			lo = hi ^ bits.RotateLeft64(lo, -61)
		}
		var blk [16]byte
		binary.LittleEndian.PutUint64(blk[0:8], lo)
		binary.LittleEndian.PutUint64(blk[8:16], hi)
		out = append(out, blk[:]...)
	}

	final := make([]byte, 4, 4+len(out))
	binary.LittleEndian.PutUint32(final[0:4], rand32)
	final = append(final, out...)
	return base64.StdEncoding.EncodeToString(final)
}

// hongguoArgusV5 对应 Signer.Sign 中 X-Argus 生成：
// base64.StdEncoding( stamp 小端 4B )。已与 MuMu 真实样本
// （X-Khronos 1794841102 ↔ X-Argus "Dhr7ag=="）数学核验一致。
func hongguoArgusV5(stamp uint32) string {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], stamp)
	return base64.StdEncoding.EncodeToString(b[:])
}

// hongguoLadonV5 对应 Signer.Sign 中 X-Ladon 生成：
// base64.StdEncoding( stamp 大端 4B )（hongguo 的简化实现，服务端接受）。
func hongguoLadonV5(stamp uint32) string {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], stamp)
	return base64.StdEncoding.EncodeToString(b[:])
}

// ---------- 实测用小工具 ----------

func md5Sum(b []byte) [16]byte { return md5.Sum(b) }

func hexEncode(b []byte) string { return hex.EncodeToString(b) }

func base64Str(b []byte) string {
	return base64.StdEncoding.EncodeToString(b)
}

func khronosLittleEndian(stamp uint32) []byte {
	return []byte{byte(stamp), byte(stamp >> 8), byte(stamp >> 16), byte(stamp >> 24)}
}
