package core

import (
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha512"
	"errors"
	"io"
)

var hongguoTTMagic = []byte{0x74, 0x63, 0x05, 0x10, 0x00, 0x00}

var hongguoTTMix = []byte{
	0x4d, 0xd4, 0xc2, 0xe6, 0xb8, 0x31, 0x62, 0x09, 0x0e, 0x52, 0xb3, 0xc7, 0xa6, 0x73, 0x3b, 0xa4,
	0x1c, 0xb2, 0x46, 0x2b, 0x82, 0x9a, 0xb5, 0x8a, 0x19, 0x6b, 0x39, 0xdb, 0x57, 0x17, 0x75, 0x24,
	0xf4, 0x9b, 0xaf, 0x7f, 0x08, 0xe8, 0xd6, 0x8d, 0x26, 0xa7, 0x2e, 0x37, 0xc1, 0xa9, 0x5a, 0x2f,
	0x1f, 0x05, 0xa5, 0x18, 0x92, 0xae, 0xf2, 0x94, 0x97, 0x32, 0xb6, 0x2a, 0x38, 0xaa, 0xdd, 0x58,
}

func hongguoTTDerive(key []byte) []byte {
	sum := sha512.Sum512(key)
	digest := sha512.New()
	_, _ = digest.Write(sum[:])
	_, _ = digest.Write(hongguoTTMix)
	return digest.Sum(nil)
}

func hongguoTTPad(data []byte) []byte {
	pad := 16 - len(data)%16
	out := make([]byte, len(data)+pad)
	copy(out, data)
	for i := len(data); i < len(out); i++ {
		out[i] = byte(pad)
	}
	return out
}

func hongguoTTUnpad(data []byte) ([]byte, error) {
	if len(data) == 0 || len(data)%16 != 0 {
		return nil, errors.New("红果设备注册返回格式异常")
	}
	pad := int(data[len(data)-1])
	if pad < 1 || pad > 16 || pad > len(data) {
		return nil, errors.New("红果设备注册返回格式异常")
	}
	for _, b := range data[len(data)-pad:] {
		if int(b) != pad {
			return nil, errors.New("红果设备注册返回格式异常")
		}
	}
	return data[:len(data)-pad], nil
}

func hongguoTTGzip(data []byte) ([]byte, error) {
	var buf bytes.Buffer
	writer, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err = writer.Write(data); err != nil {
		return nil, err
	}
	if err = writer.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func hongguoTTGunzip(data []byte) ([]byte, error) {
	reader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return io.ReadAll(io.LimitReader(reader, 1<<20))
}

func hongguoTTEncrypt(plain []byte) ([]byte, error) {
	compressed, err := hongguoTTGzip(plain)
	if err != nil {
		return nil, err
	}
	var key [32]byte
	if _, err = rand.Read(key[:]); err != nil {
		return nil, err
	}
	sum := sha512.Sum512(compressed)
	packed := hongguoTTPad(append(sum[:], compressed...))
	derived := hongguoTTDerive(key[:])
	block, err := aes.NewCipher(derived[:16])
	if err != nil {
		return nil, err
	}
	cipher.NewCBCEncrypter(block, derived[16:32]).CryptBlocks(packed, packed)
	out := make([]byte, 0, len(hongguoTTMagic)+len(key)+len(packed))
	out = append(out, hongguoTTMagic...)
	out = append(out, key[:]...)
	out = append(out, packed...)
	return out, nil
}

func hongguoTTDecrypt(data []byte) ([]byte, error) {
	if len(data) < 0x36 || !bytes.Equal(data[:len(hongguoTTMagic)], hongguoTTMagic) {
		return nil, errors.New("红果设备注册返回格式异常")
	}
	cipherLen := len(data) - 0x26
	if cipherLen <= 0 || cipherLen%16 != 0 {
		return nil, errors.New("红果设备注册返回格式异常")
	}
	derived := hongguoTTDerive(data[6:38])
	block, err := aes.NewCipher(derived[:16])
	if err != nil {
		return nil, err
	}
	packed := make([]byte, cipherLen)
	cipher.NewCBCDecrypter(block, derived[16:32]).CryptBlocks(packed, data[38:])
	packed, err = hongguoTTUnpad(packed)
	if err != nil {
		return nil, err
	}
	if len(packed) < sha512.Size {
		return nil, errors.New("红果设备注册返回格式异常")
	}
	sum := sha512.Sum512(packed[sha512.Size:])
	if !bytes.Equal(sum[:], packed[:sha512.Size]) {
		return nil, errors.New("红果设备注册返回格式异常")
	}
	return hongguoTTGunzip(packed[sha512.Size:])
}
