package core

import (
	"bytes"
	"compress/zlib"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"time"
)

// 红果 SDI 的自定义 XTEA 参数。密钥和轮函数来自 1.2.33 arm64 切片的
// crypto.sdiXtea @0x1005ca040；2026-12-01 用 sdi9 的真机逐轮轨迹复核。
var hongguoSDIKey = [...]byte{
	0x78, 0x23, 0x99, 0xbd, 0xfa, 0xce, 0xde, 0xad,
	0x32, 0x30, 0x31, 0x30, 0x30, 0x34, 0x30, 0x34,
}

const (
	hongguoSDIHeaderMagic = uint32(0x20200427)
	hongguoSDIDelta       = uint32(0x9e3779b9)
)

func hongguoSDIRound(v uint32) uint32 {
	return ((v >> 5) ^ (v << 4)) + v
}

func hongguoSDIRounds(iv0 uint32) int {
	return 32 + int(iv0%5)*8
}

func hongguoSDIKeyWords(key []byte) [4]uint32 {
	var words [4]uint32
	for i := 0; i < 4 && len(key) >= (i+1)*4; i++ {
		words[i] = binary.BigEndian.Uint32(key[i*4:])
	}
	return words
}

func hongguoSDIXteaEncryptBlock(block []byte, key []byte, rounds int) {
	if len(block) < 8 || rounds <= 0 {
		return
	}
	words := hongguoSDIKeyWords(key)
	v0 := binary.BigEndian.Uint32(block)
	v1 := binary.BigEndian.Uint32(block[4:])
	var sum uint32
	for i := 0; i < rounds; i++ {
		v0 += hongguoSDIRound(v1) ^ (sum + words[sum&3])
		sum += hongguoSDIDelta
		v1 += hongguoSDIRound(v0) ^ (sum + words[(sum>>11)&3])
	}
	binary.BigEndian.PutUint32(block, v0)
	binary.BigEndian.PutUint32(block[4:], v1)
}

func hongguoSDIXteaDecryptBlock(block []byte, key []byte, rounds int) {
	if len(block) < 8 || rounds <= 0 {
		return
	}
	words := hongguoSDIKeyWords(key)
	v0 := binary.BigEndian.Uint32(block)
	v1 := binary.BigEndian.Uint32(block[4:])
	sum := hongguoSDIDelta * uint32(rounds)
	for i := 0; i < rounds; i++ {
		v1 -= hongguoSDIRound(v0) ^ (sum + words[(sum>>11)&3])
		sum -= hongguoSDIDelta
		v0 -= hongguoSDIRound(v1) ^ (sum + words[sum&3])
	}
	binary.BigEndian.PutUint32(block, v0)
	binary.BigEndian.PutUint32(block[4:], v1)
}

func hongguoSDIHeader(iv []byte) []byte {
	header := append([]byte(nil), iv...)
	return append(header, byte(hongguoSDIHeaderMagic&0xff), byte((hongguoSDIHeaderMagic>>8)&0xff),
		byte((hongguoSDIHeaderMagic>>16)&0xff), byte((hongguoSDIHeaderMagic>>24)&0xff))
}

func hongguoSDIEncrypt(plain, iv []byte) []byte {
	if len(plain)%8 != 0 || len(iv) != 8 {
		return nil
	}
	rounds := hongguoSDIRounds(binary.LittleEndian.Uint32(iv[:4]))
	out := append([]byte(nil), plain...)
	previous := append([]byte(nil), iv...)
	for offset := 0; offset+8 <= len(out); offset += 8 {
		block := out[offset : offset+8]
		for i := 0; i < 8; i++ {
			block[i] ^= previous[i]
		}
		hongguoSDIXteaEncryptBlock(block, hongguoSDIKey[:], rounds)
		previous = block
	}
	return out
}

func hongguoSDIDecrypt(cipher, iv []byte) ([]byte, error) {
	if len(cipher) == 0 || len(cipher)%8 != 0 || len(iv) != 8 {
		return nil, errors.New("红果 SDI 密文长度异常")
	}
	rounds := hongguoSDIRounds(binary.LittleEndian.Uint32(iv[:4]))
	out := append([]byte(nil), cipher...)
	previous := append([]byte(nil), iv...)
	for offset := 0; offset+8 <= len(out); offset += 8 {
		current := append([]byte(nil), out[offset:offset+8]...)
		hongguoSDIXteaDecryptBlock(out[offset:offset+8], hongguoSDIKey[:], rounds)
		for i := 0; i < 8; i++ {
			out[offset+i] ^= previous[i]
		}
		previous = current
	}
	return out, nil
}

// hongguoSDIEncode 生成明文： [4B nonce][2B LE 原始长度][2B 0][zlib(payload)]。
func hongguoSDIEncode(payload []byte, nonce uint32) ([]byte, error) {
	var compressed bytes.Buffer
	writer, err := zlib.NewWriterLevel(&compressed, zlib.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := writer.Write(payload); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	if len(payload) > 0xffff {
		return nil, errors.New("红果 SDI 载荷过长")
	}
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], nonce)
	out := make([]byte, 0, 8+compressed.Len())
	out = append(out, raw[:]...)
	out = binary.LittleEndian.AppendUint16(out, uint16(len(payload)))
	out = append(out, 0, 0)
	out = append(out, compressed.Bytes()...)
	return out, nil
}

// hongguoSDIDecode 解开 [nonce][长度][0][zlib] 明文并返回原始载荷。
func hongguoSDIDecode(plain []byte) ([]byte, error) {
	if len(plain) < 8 {
		return nil, errors.New("红果 SDI 明文过短")
	}
	reader, err := zlib.NewReader(bytes.NewReader(plain[8:]))
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return io.ReadAll(reader)
}

// hongguoSDIBlob 生成 /sdi/get_token 的 SDI 值：8 字节 IV + CBC 密文。
// payload 是内层 protobuf；nonce 是明文里的 4 字节随机值。
func hongguoSDIBlob(payload []byte, nonce, iv uint32) ([]byte, error) {
	plain, err := hongguoSDIEncode(payload, nonce)
	if err != nil {
		return nil, err
	}
	if rem := len(plain) % 8; rem != 0 {
		plain = append(plain, make([]byte, 8-rem)...)
	}
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], iv)
	header := hongguoSDIHeader(raw[:])
	cipher := hongguoSDIEncrypt(plain, header)
	if cipher == nil {
		return nil, errors.New("红果 SDI 加密失败")
	}
	return append(header, cipher...), nil
}

// 红果 SDI 请求侧的 AES 层参数（2026-12-01 从参考程序运行时读出并逐字节验证）。
var hongguoSDIRequestKey = [...]byte{
	0x6f, 0xda, 0x42, 0xc8, 0x2d, 0xc6, 0x08, 0x41,
	0x03, 0xcb, 0x07, 0x89, 0x72, 0xed, 0xb0, 0x6f,
}

var hongguoSDIRequestIV = [...]byte{
	0xa3, 0x3c, 0xeb, 0x7a, 0x62, 0x3b, 0x8a, 0x9d,
	0x04, 0x5c, 0x77, 0x3a, 0x86, 0x02, 0x48, 0x6c,
}

// hongguoSDIRequestEncode 生成 /sdi/get_token 的 f4：
//
//	P    = [4B nonce][LE16 载荷长度][00 00][zlib(载荷)]  (8 字节对齐)
//	C    = CBC-XTEA(P, hongguoSDIKey, IV=[V4 LE][27 04 20 20], 轮数=32+(V4%5)*8)
//	SRC  = [1B tag] ‖ C ‖ [V4 LE] ‖ [0x0b × 11]
//	f4   = AES-128-CBC(SRC, hongguoSDIRequestKey, hongguoSDIRequestIV)
func hongguoSDIRequestEncode(payload []byte, tag byte, nonce, v4 uint32) ([]byte, error) {
	plain, err := hongguoSDIEncode(payload, nonce)
	if err != nil {
		return nil, err
	}
	if rem := len(plain) % 16; rem != 0 {
		plain = append(plain, make([]byte, 16-rem)...)
	}
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], v4)
	iv := append(append([]byte(nil), raw[:]...), 0x27, 0x04, 0x20, 0x20)
	sealed := hongguoSDIEncrypt(plain, iv)
	if sealed == nil {
		return nil, errors.New("红果 SDI 请求加密失败")
	}
	src := make([]byte, 0, 16+len(sealed))
	src = append(src, tag)
	src = append(src, sealed...)
	src = append(src, raw[:]...)
	for i := 0; i < 16-5; i++ {
		src = append(src, byte(16-5))
	}
	block, err := aes.NewCipher(hongguoSDIRequestKey[:])
	if err != nil {
		return nil, err
	}
	out := make([]byte, len(src))
	cipher.NewCBCEncrypter(block, hongguoSDIRequestIV[:]).CryptBlocks(out, src)
	return out, nil
}

// ---- /sdi/get_token 换发（2026-12-01 全链路逐字节还原 + 真机回放验证） ----
//
// 端到端已验证：自造 436B 请求体 POST mssdk 返回 76B，解出的 token 直接喂给
// resolveHongguoAppMedia 能拿到 1080p 播放地址。
//
// 明文 P = [1B=0x01][u16 LE 载荷长度][00 00][zlib(payload)]
//   - 首字节低两位必须是 01（实测只有 X%4==1 会通过）
//   - zlib 头被参考程序强制改成 0x78 0x01
//
// C    = CBC-XTEA(P, key=hongguoSDIKey, IV=[4B v4 LE][27 04 20 20], 轮数=32+(v4%5)*8)
// SRC  = [1B tag = C[0] ^ 3][C][4B v4 LE] 再按 PKCS#7 补齐到 16 对齐
// f4   = AES-128-CBC(SRC, key=hongguoSDIRequestKey, iv=hongguoSDIRequestIV)
// body = 08 <1077938244> 10 02 18 02 22 <len> f4 28 <毫秒>
func hongguoSDIMintBody(deviceID string) []byte {
	payload := hongguoSDIBuildPayload(deviceID)
	var zbuf bytes.Buffer
	writer, err := zlib.NewWriterLevel(&zbuf, zlib.BestCompression)
	if err != nil {
		return nil
	}
	if _, err := writer.Write(payload); err != nil {
		return nil
	}
	if err := writer.Close(); err != nil {
		return nil
	}
	z := zbuf.Bytes()
	if len(z) >= 2 && z[0] == 0x78 {
		z[1] = 0x01
	}
	plain := make([]byte, 5, 5+len(z)+16)
	plain[0] = 0x01
	binary.LittleEndian.PutUint16(plain[1:3], uint16(len(payload)))
	plain = append(plain, z...)
	for len(plain)%16 != 0 {
		plain = append(plain, 0)
	}
	var v4 [4]byte
	if _, err := rand.Read(v4[:]); err != nil {
		return nil
	}
	iv := make([]byte, 0, 8)
	iv = append(iv, v4[:]...)
	iv = append(iv, 0x27, 0x04, 0x20, 0x20)
	sealed := hongguoSDIEncrypt(plain, iv)
	if sealed == nil {
		return nil
	}
	src := make([]byte, 0, len(sealed)+16)
	src = append(src, sealed[0]^0x03)
	src = append(src, sealed...)
	src = append(src, v4[:]...)
	pad := 16 - len(src)%16
	for i := 0; i < pad; i++ {
		src = append(src, byte(pad))
	}
	block, err := aes.NewCipher(hongguoSDIRequestKey[:])
	if err != nil {
		return nil
	}
	f4 := make([]byte, len(src))
	cipher.NewCBCEncrypter(block, hongguoSDIRequestIV[:]).CryptBlocks(f4, src)
	var buf bytes.Buffer
	put := func(x uint64) {
		var b [10]byte
		n := binary.PutUvarint(b[:], x)
		buf.Write(b[:n])
	}
	buf.WriteByte(0x08)
	put(1077938244)
	buf.WriteByte(0x10)
	put(2)
	buf.WriteByte(0x18)
	put(2)
	buf.WriteByte(0x22)
	put(uint64(len(f4)))
	buf.Write(f4)
	buf.WriteByte(0x28)
	put(uint64(time.Now().UnixMilli()))
	return buf.Bytes()
}

// hongguoSDITokenFromResponse 解 /sdi/get_token 的响应：
// f6 = AES-128-CBC(key=hongguoSDIRequestKey, iv=hongguoSDIRequestIV) 再 PKCS#7 去填充，
// 得到 [1B tag][C][4B v4]；C 用 sdiXtea 解出 P，P 里的 zlib 解出
// 0a <len> <token> 10 <到期周>。
func hongguoSDITokenFromResponse(resp []byte) (string, int64) {
	i := 0
	var f6 []byte
	for i < len(resp) {
		key, sh := 0, 0
		for i < len(resp) {
			c := resp[i]
			i++
			key |= int(c&0x7f) << sh
			sh += 7
			if c&0x80 == 0 {
				break
			}
		}
		num := key >> 3
		wire := key & 7
		if wire == 0 {
			for i < len(resp) {
				c := resp[i]
				i++
				if c&0x80 == 0 {
					break
				}
			}
			continue
		}
		l, sh := 0, 0
		for i < len(resp) {
			c := resp[i]
			i++
			l |= int(c&0x7f) << sh
			sh += 7
			if c&0x80 == 0 {
				break
			}
		}
		if num == 6 && i+l <= len(resp) {
			f6 = resp[i : i+l]
			break
		}
		i += l
	}
	if len(f6) == 0 || len(f6)%16 != 0 {
		return "", 0
	}
	block, err := aes.NewCipher(hongguoSDIRequestKey[:])
	if err != nil {
		return "", 0
	}
	padded := make([]byte, len(f6))
	cipher.NewCBCDecrypter(block, hongguoSDIRequestIV[:]).CryptBlocks(padded, f6)
	pad := int(padded[len(padded)-1])
	if pad <= 0 || pad > 16 || pad > len(padded) {
		return "", 0
	}
	for _, b := range padded[len(padded)-pad:] {
		if int(b) != pad {
			return "", 0
		}
	}
	plain := padded[:len(padded)-pad]
	if len(plain) < 13 {
		return "", 0
	}
	cipherText := plain[1 : len(plain)-4]
	iv := append(append([]byte(nil), plain[len(plain)-4:]...), 0x27, 0x04, 0x20, 0x20)
	inner, err := hongguoSDIDecrypt(cipherText, iv)
	if err != nil {
		return "", 0
	}
	zoff := -1
	for k := 0; k+2 < len(inner); k++ {
		h := uint32(inner[k])<<8 | uint32(inner[k+1])
		if h%31 == 0 && inner[k]&0x0f == 8 {
			zoff = k
			break
		}
	}
	if zoff < 0 {
		return "", 0
	}
	reader, err := zlib.NewReader(bytes.NewReader(inner[zoff:]))
	if err != nil {
		return "", 0
	}
	payload, err := io.ReadAll(reader)
	reader.Close()
	if err != nil || len(payload) < 3 || payload[0] != 0x0a {
		return "", 0
	}
	tl := int(payload[1])
	if tl <= 0 || 2+tl > len(payload) {
		return "", 0
	}
	token := string(payload[2 : 2+tl])
	var expires int64
	if 2+tl+2 <= len(payload) && payload[2+tl] == 0x10 {
		if v, n := binary.Uvarint(payload[3+tl:]); n > 0 {
			expires = int64(v)
		}
	}
	return token, expires
}
