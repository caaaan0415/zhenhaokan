package core

import (
	"crypto/md5"
	cryptorand "crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"math/bits"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// mobileV5 playback signer ported from the public hongguoTV Signer/AesV3
// implementation (GPL-3.0-only) and the hongguo 1.0.9 module shipped with
// Xanerix/guoapp. It is deliberately separate from the old SDI/f13 path.

const (
	hongguoPlaybackV5MagicHex   = "2d4b4fca49750d433fb5ae2c226dcc56"
	hongguoPlaybackV5SignKeyHex = "b23c2a470a20d105dc3f8c4438f8272ed46d6c89ffdcdedd5108698d26e9489d"
	hongguoPlaybackV5License    = "646637794"
	hongguoPlaybackV5Field21    = 312
	hongguoPlaybackV5UserAgent  = "com.phoenix.read/74532 (Linux; U; Android 12; zh_CN_#Hans; PGT-AN10; Build/V417IR;tt-ok/3.12.13.20)"
)

var hongguoPlaybackV5Sbox = func() []byte {
	out, err := hex.DecodeString(
		"53290fe9e51f316f90f74a7e034d367784ab49237cd0135cdc632c322fd3be0e2624a417ecd9151a7ff64f60730a87f9445e" +
			"c6ada2f865d22b696c4188f24c0df37b75510b939f6bc2fe6883e68bc8c722181ba0bdb08c9871b50c9a16b46eea8eed20ba" +
			"4b8a14e0fcf1468dbbef05a93e5a9d7dcf06898635c1fd99f5de287a80c594daaab19b6279fbd75070cb52eb2555c456e39e" +
			"7839853874e2f0013ac0b64742d8ca10e4b79c955de8b843ce4ed464a6a72ed508091c92e7b3eedd1e1dd12afac321618fa3" +
			"d65f9167c982f43d66a53c6a1997585b346dbf9672ff37cdbc073b2dae11453304df00815476b2a13fccdb30b957a8acafe1" +
			"27400248591238922563e36406d37a24100b7902a028044e218453c2a399199c9d13dc40c55ba67e502273850ebdc1a2e218" +
			"8b8f2d9e3cb909b8c46a2a9f4a6dd93007eafa65b7b3a881aa908cc74f0ad76bbbb58617c37012ca05a469fd44e62eecf1e4" +
			"272ce860c0ae5eadf99b20d8f0234174006f3f110d7657d01645d4eff8f71471cbfe1cb2f52648727bf3c9de55153e031b4d" +
			"61757db63dbf7782eeafe9018a8891362fb14759ac32bab03b349aeb5a377c5156be4c8dfbe13a684bda39cf836697c89454" +
			"5fe0f2491acea9fc6252f4ff1e0fe72bd2df6e67a7f635e5bcc6d1a5dd951d89960887a18eb40c785cdb1f80ed42299333ab" +
			"98cdd67f316cd54346585dccd759fb722789b08807cc0fda293f7e5e1819bb0353517020b31d3d00374952bea2c421e86204" +
			"0a9ec892a05b266b7a0d0cc316f483b81af39715657ffe32ad8de0c13077646035236ee5363e5f900e9a7cf850a81cd9960b" +
			"6df73317226f99eaa6fff15cec34acb98246639b918ab2851466a7cdfc4ad1b52c2ae95a58d3734e47ddd5b7560193f644ef" +
			"9c408b7dee39b4d6aabf4de761e3252d4c7ba3843187745d55e6a5db05d42b45caed43c0c5d0b64bfa9d94a4a9d8f2f0e1a1" +
			"08dcfd288fd2bc1fc7bd675412138169cb09249875ba3b68cfb11180afae104fc9789571c6dfce02413886796ae21e3c488c" +
			"c21b9f423a066c2eabf98e2fdeeb5776e4f5d09a515ba58cbbab3e37b09fd4f6d9244df80512e84cd7956be301cf64f1429d" +
			"58577cc241f3a2c655144f81aaf95a4e108da894b38970561ae9002619fbbac91fa922ed202bfc62cb08e0de2a7f3631435f" +
			"8b47c8a3c563b4db4071ce74c46da6fa696a9e282d1e825d663b93bfd56c48dce1884bb10fccea063929f746443fd830a423" +
			"2e53da21a1f2d1bdfebc3a02c10a1b8ad31d04fd616590d272ac737e98eb33af60528716bee78ec0ee8699031177277d9cff" +
			"32542c67caf5f44591681335ae0e178f3409a7803db83892dde5b9b7f0c750e24aef077badd678a09b850b84ec1597e4963c" +
			"b5e675df1c0d6fb618496ecd76c35c798325590c2fb27a5e",
	)
	if err != nil || len(out) != 1024 {
		panic("invalid hongguo playback v5 sbox")
	}
	return out
}()

var hongguoPlaybackV5SignKey = func() []byte {
	out, err := hex.DecodeString(hongguoPlaybackV5SignKeyHex)
	if err != nil || len(out) != 32 {
		panic("invalid hongguo playback v5 sign key")
	}
	return out
}()

var hongguoPlaybackV5Magic = func() []byte {
	out, err := hex.DecodeString(hongguoPlaybackV5MagicHex)
	if err != nil || len(out) != 16 {
		panic("invalid hongguo playback v5 magic")
	}
	return out
}()

var hongguoPlaybackV5HashTable = [...]uint32{
	0xebb64faf, 0x07aadcc2, 0xcf3187bf, 0xe01138ff, 0x6d0bfcff, 0x5a30a3be, 0xb41ad638, 0x34180eb8,
	0xf233eb6f, 0xb1a584cc, 0xccc30dc7, 0x47d1db51, 0xd55653de, 0x70a84fa1, 0x57473c12, 0xf76f0288,
	0x2c077f0a, 0xda0dcad0, 0xfbb86f6c, 0xfdc4cf00, 0x688a020d, 0xe676c6a6, 0x8cd6338b, 0x1a3c8d0e,
	0xcce8b06b, 0x6ad0ed0b, 0xa0522717, 0xdc71ac83, 0x2285db71, 0xd5b4dda6, 0x736f8650, 0x6560306c,
	0x617ce2a6, 0xe423417e, 0x0a40e143, 0x544e4032, 0x88dffb2a, 0x716c1ae0, 0x4c467a88, 0x05b23bb3,
	0xe1d0b866, 0xbaa3dcb8, 0xae3374d3, 0xc3381a50, 0x1702f75b, 0xfe6da368, 0xf0b4cf48, 0x4e0ffbb8,
	0x72aad10d, 0x26c53a3d, 0xf2bce0f6, 0xb4557581, 0x4a257fdd, 0x8c3182a2, 0xab0b3b86, 0x3d5dfb14,
	0x4f103634, 0xd37b52d7, 0x444eff16, 0xeb0a33d1, 0x6ca86f6e, 0x00284ba7, 0x08387cfa, 0x5fb37586,
}

type hongguoPlaybackV5Pair struct {
	Key   string
	Value string
}

type hongguoPlaybackV5Signer struct {
	processToken string
	started      int64
	randU32      func() uint32
	randFloat    func() float64
}

var (
	hongguoPlaybackV5Once    sync.Once
	hongguoPlaybackV5Default *hongguoPlaybackV5Signer
)

func hongguoPlaybackV5SignerDefault() *hongguoPlaybackV5Signer {
	hongguoPlaybackV5Once.Do(func() {
		hongguoPlaybackV5Default = newHongguoPlaybackV5Signer("", time.Now().UnixMilli(), nil, nil)
	})
	return hongguoPlaybackV5Default
}

func newHongguoPlaybackV5Signer(processNonce string, started int64, randU32 func() uint32, randFloat func() float64) *hongguoPlaybackV5Signer {
	if processNonce == "" {
		var raw [18]byte
		if _, err := cryptorand.Read(raw[:]); err != nil {
			binary.LittleEndian.PutUint64(raw[:8], uint64(time.Now().UnixNano()))
		}
		processNonce = base64.RawURLEncoding.EncodeToString(raw[:])
	}
	token := processNonce
	if len(token) != 25 || !strings.HasPrefix(token, "A") {
		token = "A" + (processNonce + "AAAAAAAAAAAAAAAAAAAAAAAA")[:24]
	}
	if started <= 0 {
		started = time.Now().UnixMilli()
	}
	if randU32 == nil {
		randU32 = hongguoPlaybackV5CryptoUint32
	}
	if randFloat == nil {
		randFloat = func() float64 { return float64(hongguoPlaybackV5CryptoUint32()) / 4294967296.0 }
	}
	return &hongguoPlaybackV5Signer{processToken: token, started: started, randU32: randU32, randFloat: randFloat}
}

func hongguoPlaybackV5CryptoUint32() uint32 {
	var raw [4]byte
	if _, err := cryptorand.Read(raw[:]); err != nil {
		return uint32(time.Now().UnixNano())
	}
	return binary.LittleEndian.Uint32(raw[:])
}

func hongguoPlaybackV5QueryEscape(value string) string {
	const hexDigits = "0123456789ABCDEF"
	var out strings.Builder
	for _, b := range []byte(value) {
		if (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') ||
			b == '-' || b == '_' || b == '.' || b == '!' || b == '~' || b == '*' || b == '\'' || b == '(' || b == ')' {
			out.WriteByte(b)
		} else {
			out.WriteByte('%')
			out.WriteByte(hexDigits[b>>4])
			out.WriteByte(hexDigits[b&15])
		}
	}
	return out.String()
}

func hongguoPlaybackV5EncodeQuery(pairs []hongguoPlaybackV5Pair) string {
	parts := make([]string, 0, len(pairs))
	for _, pair := range pairs {
		parts = append(parts, hongguoPlaybackV5QueryEscape(pair.Key)+"="+hongguoPlaybackV5QueryEscape(pair.Value))
	}
	return strings.Join(parts, "&")
}

func hongguoPlaybackV5LE32(value uint32) []byte {
	out := make([]byte, 4)
	binary.LittleEndian.PutUint32(out, value)
	return out
}

func hongguoPlaybackV5BE32(value uint32) []byte {
	out := make([]byte, 4)
	binary.BigEndian.PutUint32(out, value)
	return out
}

func hongguoPlaybackV5IV(query, body []byte, ts uint32) uint32 {
	value := uint32(0x20230928)
	for _, data := range [][]byte{query, body, hongguoPlaybackV5LE32(ts)} {
		for index, b := range data {
			if index&1 == 0 {
				value = (value >> 4) ^ value ^ (value << 6) ^ uint32(b)
			} else {
				value = ^((value >> 7) ^ value ^ (uint32(b) | (value << 12)))
			}
		}
	}
	return value
}

func hongguoPlaybackV5SumMD5(data []byte) uint32 {
	check := uint32(0x20220420)
	for index := 0; index < 12; index++ {
		tempShift := uint(3)
		if index&1 != 0 {
			tempShift = 5
		}
		temp := (check >> tempShift) ^ check
		if index&1 == 0 {
			check = uint32(data[index]) ^ (check << 7)
		} else {
			check = ^(uint32(data[index]) | (check << 11))
		}
		check ^= temp
	}
	return (check | 4) ^ 0x1000000
}

func hongguoPlaybackV5Hash(queryHash, bodyMD5 []byte, ts uint32) []byte {
	if len(queryHash) != 32 || len(bodyMD5) != 16 || hongguoPlaybackV5IV(queryHash, bodyMD5, ts)&15 != 12 {
		return nil
	}
	iv := uint32(0x9d4a97c2)
	count := iv + ts
	table := make([]uint32, len(hongguoPlaybackV5HashTable))
	for index, value := range hongguoPlaybackV5HashTable {
		table[index] = bits.RotateLeft32(value, -int((count+1)&31))
	}
	shift := uint((count + 2) & 7)
	padding := make([]byte, 4)
	for index, value := range []uint32{0xfa, 0x45, 0x61, 0xd7} {
		padding[index] = byte(((value | (value << 8)) >> shift) & 255)
	}
	data := make([]byte, 0, 64)
	data = append(data, queryHash...)
	data = append(data, bodyMD5...)
	data = append(data, hongguoPlaybackV5LE32(ts)...)
	data = append(data, padding...)
	data = append(data, 0, 0, 0, 0, 0, 0, 1, 0xa0)
	words := make([]uint32, 0, 128)
	for index := 0; index < len(data); index += 4 {
		words = append(words, binary.BigEndian.Uint32(data[index:index+4]))
	}
	for index := 0; index < 112; index++ {
		x, y := words[index+1], words[index+14]
		words = append(words, words[index]+words[index+9]+
			(bits.RotateLeft32(x, 14)^bits.RotateLeft32(x, 25)^(x>>3))+
			(bits.RotateLeft32(y, 13)^bits.RotateLeft32(y, 15)^(y>>10)))
	}
	initialList := []uint32{0x7aba4fc8, 0x67166507, 0x6403fa00, 0x340f512f, 984304912, 3005047866, 2874125293, 2152413264}
	initial := make([]uint32, len(initialList))
	for index, value := range initialList {
		initial[index] = bits.RotateLeft32(value, -int(count&31))
	}
	state := append([]uint32(nil), initial...)
	chosen := []int{96, 1, 3, 4, 0, 6, 5, 2, 0, 7, 7}
	for index := 0; index < chosen[0]; index++ {
		base := iv + uint32(index)
		n1 := ((state[chosen[3]] ^ state[chosen[4]]) & state[chosen[1]]) ^ state[chosen[3]]
		n2 := bits.RotateLeft32(state[chosen[1]], 26) ^ bits.RotateLeft32(state[chosen[1]], 21) ^ bits.RotateLeft32(state[chosen[1]], 7)
		n4 := words[base&127] + n1 + n2 + table[base&63] + state[chosen[5]]
		n5 := bits.RotateLeft32(state[chosen[2]], 30) ^ bits.RotateLeft32(state[chosen[2]], 19) ^ bits.RotateLeft32(state[chosen[2]], 10)
		n6 := (state[chosen[2]] & state[chosen[6]]) | ((state[chosen[2]] | state[chosen[6]]) & state[chosen[7]])
		old := state[chosen[9]]
		last := state[7]
		copy(state[1:], state[:7])
		state[0] = last
		state[chosen[10]] = n5 + n6 + n4
		state[chosen[8]] = old + n4
	}
	ret := make([]byte, 32)
	for index := 0; index < 8; index++ {
		binary.BigEndian.PutUint32(ret[index*4:], state[index]+initial[index])
	}
	folded := make([]byte, 16)
	for index := 0; index < 16; index++ {
		folded[index] = ret[index] ^ ret[index+16]
	}
	check := hongguoPlaybackV5SumMD5(folded) | 0x20
	return append(folded, hongguoPlaybackV5LE32(check)...)
}

type hongguoPlaybackV5Aes struct {
	box   []byte
	con   [4]int
	order [16]int
	keys  [48]byte
}

func newHongguoPlaybackV5Aes(key []byte, ts uint32) *hongguoPlaybackV5Aes {
	variant := int(ts & 3)
	cons := [][4]int{{2, 0, 3, 1}, {1, 3, 2, 0}, {3, 2, 1, 0}, {2, 3, 1, 0}}
	orders := [][16]int{
		{0, 9, 14, 15, 4, 13, 2, 7, 8, 1, 6, 3, 12, 5, 10, 11},
		{0, 9, 14, 11, 4, 13, 2, 3, 8, 1, 6, 15, 12, 5, 10, 7},
		{0, 9, 14, 3, 4, 13, 2, 15, 8, 1, 6, 11, 12, 5, 10, 7},
		{0, 9, 14, 15, 4, 13, 2, 3, 8, 1, 6, 11, 12, 5, 10, 7},
	}
	initialList := []uint32{0xbbb5de72, 0xd4638d5b, 0x92a5f73b, 0x89f8a1c9}
	initial := initialList[variant]
	a := &hongguoPlaybackV5Aes{box: append([]byte(nil), hongguoPlaybackV5Sbox[variant*256:(variant+1)*256]...), con: cons[variant], order: orders[variant]}
	initialBytes := hongguoPlaybackV5LE32(initial)
	expanded := make([]byte, 48)
	for index := 0; index < 16; index++ {
		expanded[index] = initialBytes[index&3] ^ key[index]
	}
	rounds := uint(8)
	for index := 4; index < 12; index++ {
		at := 4 * (index - 1)
		a0, b0, c0, d0 := expanded[at], expanded[at+1], expanded[at+2], expanded[at+3]
		if index&3 == 0 {
			next := byte((int32(initial) >> (rounds & 24)) ^ int32(a.box[b0]))
			b0, c0, d0, a0 = a.box[c0], a.box[d0], a.box[a0], next
		}
		rounds += 2
		expanded[at+4] = a0 ^ expanded[at-12]
		expanded[at+5] = b0 ^ expanded[at-11]
		expanded[at+6] = c0 ^ expanded[at-10]
		expanded[at+7] = d0 ^ expanded[at-9]
	}
	copy(a.keys[:], expanded)
	return a
}

func hongguoPlaybackV5Xor(left, right []byte) []byte {
	out := make([]byte, len(left))
	for index := range left {
		out[index] = left[index] ^ right[index]
	}
	return out
}

func hongguoPlaybackV5Xtime(value byte) byte {
	out := value << 1
	if value&0x80 != 0 {
		out ^= 0x1b
	}
	return out
}

func (a *hongguoPlaybackV5Aes) block(value []byte) []byte {
	var rows [4][4]byte
	for index := 0; index < 16; index++ {
		rows[index/4][index%4] = value[index]
	}
	addCon := func(offset int) {
		for i := 0; i < 4; i++ {
			for j := 0; j < 4; j++ {
				rows[i][j] ^= a.keys[(offset+i)*4+a.con[j]]
			}
		}
	}
	addCon(0)
	for round := 1; round <= 2; round++ {
		for i := 0; i < 4; i++ {
			for j := 0; j < 4; j++ {
				rows[i][j] = a.box[rows[i][j]]
			}
		}
		before := rows
		for i := 0; i < 4; i++ {
			rows[i] = before[a.con[i]]
		}
		flat := make([]byte, 0, 16)
		for i := 0; i < 4; i++ {
			flat = append(flat, rows[i][:]...)
		}
		for index := 0; index < 16; index++ {
			rows[index/4][index%4] = flat[a.order[index]]
		}
		if round == 1 {
			before = rows
			for i := 0; i < 4; i++ {
				oldRow := before[i]
				for j := 0; j < 4; j++ {
					rows[i][j] = oldRow[a.con[j]]
				}
			}
			for i := 0; i < 4; i++ {
				total := rows[0][i] ^ rows[1][i] ^ rows[2][i] ^ rows[3][i]
				first := rows[0][i]
				rows[0][i] ^= total ^ hongguoPlaybackV5Xtime(rows[0][i]^rows[1][i])
				rows[1][i] ^= total ^ hongguoPlaybackV5Xtime(rows[1][i]^rows[2][i])
				rows[2][i] ^= total ^ hongguoPlaybackV5Xtime(rows[2][i]^rows[3][i])
				rows[3][i] ^= total ^ hongguoPlaybackV5Xtime(rows[3][i]^first)
			}
		}
		addCon(round * 4)
	}
	for i := 0; i < 4; i++ {
		for j := 0; j < 4; j++ {
			rows[i][j] ^= a.keys[(4+i)*4+j]
		}
	}
	out := make([]byte, 0, 16)
	for i := 0; i < 4; i++ {
		out = append(out, rows[i][:]...)
	}
	return out
}

func (a *hongguoPlaybackV5Aes) encrypt(source, iv []byte) ([]byte, error) {
	if len(source) < 248 || len(iv) != 16 {
		return nil, errors.New("红果 mobileV5 carrier 参数异常")
	}
	wire := []int{6, 5, 3, 4, 2, 7, 1, 0}
	compact := []int{1, 7, 3, 6, 2, 0, 4, 5}
	plain := make([]byte, 32)
	for i := 0; i < 31; i++ {
		for j := 0; j < 8; j++ {
			plain[i] |= ((source[i*8+j] >> uint(wire[j])) & 1) << uint(compact[j])
		}
	}
	plain[31] = 1
	first := a.block(hongguoPlaybackV5Xor(plain[:16], iv))
	second := a.block(hongguoPlaybackV5Xor(plain[16:], first))
	key := append(first, second...)
	out := append([]byte(nil), source...)
	for i := 0; i < 31; i++ {
		for j := 0; j < 8; j++ {
			at := i*8 + j
			out[at] = (out[at] &^ byte(1<<uint(wire[j]))) | (((key[i] >> uint(compact[j])) & 1) << uint(wire[j]))
		}
	}
	return append([]byte{key[31]}, out...), nil
}

func hongguoPlaybackV5Reverse(in []byte) []byte {
	out := append([]byte(nil), in...)
	for left, right := 0, len(out)-1; left < right; left, right = left+1, right-1 {
		out[left], out[right] = out[right], out[left]
	}
	return out
}

func hongguoPlaybackV5Xmxor(data, key []byte) []byte {
	encoded := make([]int, len(data))
	for index, value := range data {
		at := (index * 4) & 28
		d0, d1 := int(key[at]), int(key[at+1])
		mixed := int(bits.RotateLeft8(value, 4)) + d0
		mixed = (^mixed) ^ d1
		mixed = int(bits.RotateLeft8(byte(mixed), 3))
		mixed = (mixed + d1) & 255
		mixed ^= d0
		encoded[len(data)-index-1] = (^mixed) & 255
	}
	last, first := encoded[len(encoded)-1]^encoded[len(encoded)-2], encoded[0]
	encoded[0] = (^last + first) & 255
	encoded[1] = ((encoded[0] ^ encoded[len(encoded)-1] ^ 254) + encoded[1]) & 255
	encoded[2] = (encoded[2] + ((last - first) ^ int(bits.RotateLeft8(byte(encoded[1]), 3)) ^ 2)) & 255
	for index := 0; index < len(encoded)-4; index++ {
		mixed := int(bits.RotateLeft8(byte(encoded[index+2]), 3)) ^ encoded[index+1] ^ (index + 3)
		encoded[index+3] = ((^mixed) + encoded[index+3]) & 255
	}
	encoded[len(encoded)-1] ^= encoded[len(encoded)-2]
	sum := 0
	for index := 1; index < len(encoded); index++ {
		sum += encoded[index]
	}
	encoded[0] = ((encoded[0] ^ encoded[1]) + sum) & 255
	out := make([]byte, len(encoded))
	for index, value := range encoded {
		out[index] = byte(value)
	}
	return out
}

func (s *hongguoPlaybackV5Signer) medusa(query string, queryHash, f13 []byte, ts uint32, who map[string]string, now time.Time) (string, error) {
	flags := []byte{0x44, 0x80, 0, 0, 0, 0, 0, 0}
	deviceInfo := hongguoProto([]hongguoProtoField{
		{Num: 1, Val: int64(1), Kind: "sint"}, {Num: 2, Val: int64(2), Kind: "sint"},
		{Num: 3, Val: "8662", Kind: "string"}, {Num: 4, Val: who["device_id"], Kind: "string"},
		{Num: 5, Val: s.processToken, Kind: "string"}, {Num: 6, Val: "!noperm!", Kind: "string"},
		{Num: 7, Val: int64(-888888), Kind: "sint"}, {Num: 8, Val: int64(-888888), Kind: "sint"},
		{Num: 9, Val: int64(3), Kind: "sint"}, {Num: 10, Val: int64(-888888), Kind: "sint"},
		{Num: 11, Val: "!notset!", Kind: "string"}, {Num: 12, Val: "Asia/Shanghai,8", Kind: "string"},
		{Num: 13, Val: "zh_CN", Kind: "string"}, {Num: 14, Val: int64(4), Kind: "sint"},
		{Num: 16, Val: float64(0), Kind: "float"}, {Num: 17, Val: float64(0), Kind: "float"},
		{Num: 18, Val: float64(0), Kind: "float"}, {Num: 19, Val: float64(0), Kind: "float"},
		{Num: 20, Val: float64(0), Kind: "float"}, {Num: 21, Val: float64(0), Kind: "float"},
		{Num: 22, Val: who["os_version"], Kind: "string"}, {Num: 23, Val: int64(41), Kind: "sint"},
		{Num: 24, Val: int64(36), Kind: "sint"}, {Num: 25, Val: s.started, Kind: "sint"},
		{Num: 26, Val: s.started, Kind: "sint"}, {Num: 27, Val: s.started, Kind: "sint"},
		{Num: 28, Val: now.UnixMilli(), Kind: "sint"}, {Num: 29, Val: int64(-1), Kind: "sint"},
		{Num: 30, Val: who["device_type"], Kind: "string"}, {Num: 31, Val: who["device_brand"], Kind: "string"},
		{Num: 32, Val: who["device_type"], Kind: "string"}, {Num: 33, Val: who["device_type"], Kind: "string"},
		{Num: 34, Val: who["device_brand"], Kind: "string"}, {Num: 35, Val: who["device_brand"], Kind: "string"},
		{Num: 36, Val: who["device_brand"], Kind: "string"}, {Num: 38, Val: int64(31), Kind: "sint"},
	})
	envLaunch := int64(s.randFloat()*21) + 100
	envPid := int64(s.randFloat()*2000) + 10001
	env := hongguoProto([]hongguoProtoField{
		{Num: 1, Val: envLaunch, Kind: "sint"}, {Num: 2, Val: int64(247235599), Kind: "sint"},
		{Num: 3, Val: int64(247235596), Kind: "sint"}, {Num: 5, Val: int64(7), Kind: "sint"},
		{Num: 6, Val: "v04.10.03.04-bugfix", Kind: "string"}, {Num: 7, Val: envPid, Kind: "sint"},
		{Num: 8, Val: who["channel"], Kind: "string"}, {Num: 12, Val: deviceInfo, Kind: "message"},
		{Num: 13, Val: hongguoProto([]hongguoProtoField{{Num: 1, Val: int64(ts), Kind: "sint"}, {Num: 2, Val: int64(-2), Kind: "sint"}, {Num: 4, Val: int64(200), Kind: "sint"}}), Kind: "message"},
		{Num: 14, Val: who["version_name"], Kind: "string"},
	})
	message := hongguoProto([]hongguoProtoField{
		{Num: 1, Val: hongguoPlaybackV5Magic, Kind: "bytes"}, {Num: 2, Val: int64(5), Kind: "sint"},
		{Num: 3, Val: int64(s.randU32()), Kind: "sint"}, {Num: 4, Val: "8662", Kind: "string"},
		{Num: 5, Val: who["device_id"], Kind: "string"}, {Num: 6, Val: hongguoPlaybackV5License, Kind: "string"},
		{Num: 7, Val: who["version_name"], Kind: "string"}, {Num: 8, Val: "v04.10.03-ml-android", Kind: "string"},
		{Num: 9, Val: int64(0x040a0300), Kind: "sint"}, {Num: 10, Val: flags, Kind: "bytes"},
		{Num: 12, Val: int64(ts), Kind: "sint"}, {Num: 13, Val: f13, Kind: "bytes"},
		{Num: 14, Val: queryHash[:6], Kind: "bytes"},
		{Num: 15, Val: hongguoProto([]hongguoProtoField{{Num: 1, Val: int64(305), Kind: "sint"}, {Num: 2, Val: int64(4), Kind: "sint"}, {Num: 3, Val: int64(694367), Kind: "sint"}, {Num: 5, Val: int64(1621072674), Kind: "sint"}}), Kind: "message"},
		{Num: 16, Val: s.processToken, Kind: "string"}, {Num: 17, Val: int64(ts), Kind: "sint"},
		{Num: 20, Val: "none", Kind: "string"}, {Num: 21, Val: int64(hongguoPlaybackV5Field21), Kind: "sint"},
		{Num: 23, Val: env, Kind: "message"},
		{Num: 24, Val: "{\"cmr\":16777216,\"cmr2\":16777216,\"un_h\":11,\"vpn\":0,\"kd\":0,\"dyn\":\"\",\"do\":1,\"tk\":true}", Kind: "string"},
	})
	nonce := s.randU32()
	hash := hongguoSM3(append(append(append([]byte(nil), hongguoPlaybackV5SignKey...), hongguoPlaybackV5LE32(nonce)...), hongguoPlaybackV5SignKey...))
	high := (nonce >> 16) & 255
	seedValue := ^(((high << 11) | (nonce >> 24)) ^ (high >> 5) ^ high)
	seed := hongguoPlaybackV5LE32(seedValue)
	transformed := hongguoPlaybackV5Reverse(append(append([]byte(nil), flags...), hongguoPlaybackV5Xmxor(message, hash[:])...))
	for index := range transformed {
		transformed[index] ^= seed[3-(index&3)]
	}
	check := uint32(0x18000001) | ((uint32(queryHash[0]) & 63) << 14) | ((uint32(f13[0]) & 63) << 8)
	packed := append([]byte{0xca}, hongguoPlaybackV5LE32(s.randU32())...)
	packed = append(packed, hongguoPlaybackV5LE32(check)...)
	packed = append(packed, transformed...)
	packed = append(packed, byte(nonce>>16), byte(nonce>>24))
	key := md5.Sum(hongguoPlaybackV5SignKey[:16])
	iv := md5.Sum(hongguoPlaybackV5SignKey[16:])
	encrypted, err := newHongguoPlaybackV5Aes(key[:], ts).encrypt(packed, iv[:])
	if err != nil {
		return "", err
	}
	prefix := append(hongguoPlaybackV5LE32(5), hongguoPlaybackV5Magic...)
	stamp := hongguoPlaybackV5LE32(ts)
	for index := range prefix {
		prefix[index] ^= stamp[index&3]
	}
	final := append(prefix, byte(nonce), byte(nonce>>8), 0, 1)
	final = append(final, encrypted...)
	return base64.StdEncoding.EncodeToString(final), nil
}

func (s *hongguoPlaybackV5Signer) sign(base string, pairs []hongguoPlaybackV5Pair, body []byte, now time.Time) (string, http.Header, error) {
	ts := uint32(now.Unix())
	var bodyMD5 [16]byte
	hasBody := body != nil
	if hasBody {
		bodyMD5 = md5.Sum(body)
	}
	nowMs := now.UnixMilli()
	for offset := int64(0); offset < 1024; offset++ {
		full := append(append([]hongguoPlaybackV5Pair(nil), pairs...), hongguoPlaybackV5Pair{Key: "_rticket", Value: strconv.FormatInt(nowMs+offset, 10)})
		query := hongguoPlaybackV5EncodeQuery(full)
		queryHash := hongguoSM3([]byte(query))
		if hongguoPlaybackV5IV(queryHash[:], bodyMD5[:], ts)&15 != 12 {
			continue
		}
		who := map[string]string{}
		for _, name := range []string{"device_id", "version_name", "os_version", "device_type", "channel"} {
			who[name] = ""
		}
		for _, pair := range full {
			if _, ok := who[pair.Key]; ok {
				who[pair.Key] = pair.Value
			}
			if pair.Key == "device_brand" {
				who[pair.Key] = pair.Value
			}
		}
		if who["device_brand"] == "" {
			who["device_brand"] = "HONOR"
		}
		for _, name := range []string{"device_id", "version_name", "os_version", "device_type", "channel"} {
			if who[name] == "" {
				return "", nil, errors.New("红果播放签名缺少设备字段：" + name)
			}
		}
		f13 := hongguoPlaybackV5Hash(queryHash[:], bodyMD5[:], ts)
		if f13 == nil {
			continue
		}
		medusa, err := s.medusa(query, queryHash[:], f13, ts, who, now)
		if err != nil {
			return "", nil, err
		}
		headers := make(http.Header)
		headers.Set("User-Agent", hongguoPlaybackV5UserAgent)
		headers.Set("Accept", "application/json")
		headers.Set("X-Khronos", strconv.FormatUint(uint64(ts), 10))
		headers.Set("X-Helios", hongguoHelios(ts, s.randU32(), hongguoHeliosSeed1, "8662"))
		headers.Set("X-Medusa", medusa)
		if hasBody {
			headers.Set("X-SS-STUB", strings.ToUpper(hex.EncodeToString(bodyMD5[:])))
			headers.Set("Content-Type", "application/json; charset=utf-8")
		}
		return base + "?" + query, headers, nil
	}
	return "", nil, errors.New("无法生成红果 mobileV5 播放签名")
}

func (s *hongguoPlaybackV5Signer) medusaJS(query string, queryHash, f13 []byte, ts uint32, who map[string]string, now time.Time) (string, error) {
	flags := make([]byte, 8)
	deviceInfo := hongguoProto([]hongguoProtoField{
		{Num: 1, Val: int64(1), Kind: "sint"}, {Num: 2, Val: int64(2), Kind: "sint"},
		{Num: 3, Val: "8662", Kind: "string"}, {Num: 4, Val: who["device_id"], Kind: "string"},
		{Num: 5, Val: s.processToken, Kind: "string"}, {Num: 6, Val: "!noperm!", Kind: "string"},
		{Num: 12, Val: "Asia/Shanghai,8", Kind: "string"}, {Num: 13, Val: "zh_CN", Kind: "string"},
		{Num: 22, Val: who["os_version"], Kind: "string"}, {Num: 25, Val: s.started, Kind: "sint"},
		{Num: 30, Val: who["device_type"], Kind: "string"}, {Num: 31, Val: who["device_brand"], Kind: "string"},
		{Num: 32, Val: who["device_type"], Kind: "string"}, {Num: 34, Val: who["device_brand"], Kind: "string"},
	})
	env := hongguoProto([]hongguoProtoField{
		{Num: 6, Val: "v04.10.03.04-bugfix", Kind: "string"}, {Num: 8, Val: who["channel"], Kind: "string"},
		{Num: 12, Val: deviceInfo, Kind: "message"}, {Num: 14, Val: who["version_name"], Kind: "string"},
	})
	message := hongguoProto([]hongguoProtoField{
		{Num: 1, Val: hongguoPlaybackV5Magic, Kind: "bytes"}, {Num: 2, Val: int64(5), Kind: "sint"},
		{Num: 3, Val: int64(s.randU32()), Kind: "sint"}, {Num: 4, Val: "8662", Kind: "string"},
		{Num: 5, Val: who["device_id"], Kind: "string"}, {Num: 6, Val: hongguoPlaybackV5License, Kind: "string"},
		{Num: 7, Val: who["version_name"], Kind: "string"}, {Num: 8, Val: "v04.10.03-ml-android", Kind: "string"},
		{Num: 9, Val: int64(0x040a0300), Kind: "sint"}, {Num: 10, Val: flags, Kind: "bytes"},
		{Num: 12, Val: int64(ts), Kind: "sint"}, {Num: 13, Val: f13, Kind: "bytes"},
		{Num: 14, Val: queryHash[:6], Kind: "bytes"},
		{Num: 15, Val: hongguoProto([]hongguoProtoField{{Num: 1, Val: int64(1), Kind: "sint"}, {Num: 2, Val: int64(1), Kind: "sint"}, {Num: 3, Val: int64(1), Kind: "sint"}, {Num: 5, Val: int64(1), Kind: "sint"}}), Kind: "message"},
		{Num: 16, Val: s.processToken, Kind: "string"}, {Num: 17, Val: int64(ts), Kind: "sint"},
		{Num: 20, Val: "none", Kind: "string"}, {Num: 21, Val: int64(hongguoPlaybackV5Field21), Kind: "sint"},
		{Num: 23, Val: env, Kind: "message"},
		{Num: 24, Val: "{\"cmr\":16777216,\"cmr2\":16777216,\"un_h\":11,\"vpn\":0,\"kd\":0,\"dyn\":\"\",\"do\":1,\"tk\":true}", Kind: "string"},
	})
	return s.sealPlaybackV5(message, flags, queryHash, f13, ts)
}

func (s *hongguoPlaybackV5Signer) sealPlaybackV5(message, flags, queryHash, f13 []byte, ts uint32) (string, error) {
	nonce := s.randU32()
	hash := hongguoSM3(append(append(append([]byte(nil), hongguoPlaybackV5SignKey...), hongguoPlaybackV5LE32(nonce)...), hongguoPlaybackV5SignKey...))
	high := (nonce >> 16) & 255
	seedValue := ^(((high << 11) | (nonce >> 24)) ^ (high >> 5) ^ high)
	seed := hongguoPlaybackV5LE32(seedValue)
	transformed := hongguoPlaybackV5Reverse(append(append([]byte(nil), flags...), hongguoPlaybackV5Xmxor(message, hash[:])...))
	for index := range transformed {
		transformed[index] ^= seed[3-(index&3)]
	}
	check := uint32(0x18000001) | ((uint32(queryHash[0]) & 63) << 14) | ((uint32(f13[0]) & 63) << 8)
	packed := append([]byte{0xca}, hongguoPlaybackV5LE32(s.randU32())...)
	packed = append(packed, hongguoPlaybackV5LE32(check)...)
	packed = append(packed, transformed...)
	packed = append(packed, byte(nonce>>16), byte(nonce>>24))
	key := md5.Sum(hongguoPlaybackV5SignKey[:16])
	iv := md5.Sum(hongguoPlaybackV5SignKey[16:])
	encrypted, err := newHongguoPlaybackV5Aes(key[:], ts).encrypt(packed, iv[:])
	if err != nil {
		return "", err
	}
	prefix := append(hongguoPlaybackV5LE32(5), hongguoPlaybackV5Magic...)
	stamp := hongguoPlaybackV5LE32(ts)
	for index := range prefix {
		prefix[index] ^= stamp[index&3]
	}
	final := append(prefix, byte(nonce), byte(nonce>>8), 0, 1)
	final = append(final, encrypted...)
	return base64.StdEncoding.EncodeToString(final), nil
}

func (s *hongguoPlaybackV5Signer) signJS(base string, pairs []hongguoPlaybackV5Pair, body []byte, now time.Time) (string, http.Header, error) {
	ts := uint32(now.Unix())
	var bodyMD5 [16]byte
	hasBody := body != nil
	if hasBody {
		bodyMD5 = md5.Sum(body)
	}
	nowMs := now.UnixMilli()
	for offset := int64(0); offset < 1024; offset++ {
		full := append(append([]hongguoPlaybackV5Pair(nil), pairs...), hongguoPlaybackV5Pair{Key: "_rticket", Value: strconv.FormatInt(nowMs+offset, 10)})
		query := hongguoPlaybackV5EncodeQuery(full)
		queryHash := hongguoSM3([]byte(query))
		if hongguoPlaybackV5IV(queryHash[:], bodyMD5[:], ts)&15 != 12 {
			continue
		}
		who := map[string]string{}
		for _, pair := range full {
			if pair.Key == "device_id" || pair.Key == "version_name" || pair.Key == "os_version" || pair.Key == "device_type" || pair.Key == "channel" || pair.Key == "device_brand" {
				who[pair.Key] = pair.Value
			}
		}
		if who["device_brand"] == "" {
			who["device_brand"] = "HONOR"
		}
		for _, name := range []string{"device_id", "version_name", "os_version", "device_type", "channel"} {
			if who[name] == "" {
				return "", nil, errors.New("红果播放签名缺少设备字段：" + name)
			}
		}
		f13 := hongguoPlaybackV5Hash(queryHash[:], bodyMD5[:], ts)
		if f13 == nil {
			continue
		}
		medusa, err := s.medusaJS(query, queryHash[:], f13, ts, who, now)
		if err != nil {
			return "", nil, err
		}
		headers := make(http.Header)
		headers.Set("User-Agent", hongguoPlaybackV5UserAgent)
		headers.Set("Accept", "application/json")
		headers.Set("X-Khronos", strconv.FormatUint(uint64(ts), 10))
		headers.Set("X-Helios", hongguoHelios(ts, s.randU32(), hongguoHeliosSeed1, "8662"))
		headers.Set("X-Medusa", medusa)
		if hasBody {
			headers.Set("X-SS-STUB", strings.ToUpper(hex.EncodeToString(bodyMD5[:])))
			headers.Set("Content-Type", "application/json; charset=utf-8")
		}
		return base + "?" + query, headers, nil
	}
	return "", nil, errors.New("无法生成红果 mobileV5 播放签名")
}
