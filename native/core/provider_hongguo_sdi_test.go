package core

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func TestHongguoSDIReferenceVector(t *testing.T) {
	plainHex := "bc6c4900d902000078014cd23d88d360180770aeed35b5cbc9e1e26de724878d4fdec424dc74b587820787c50f5c73546ce897da522420844e2fc5a138854ec1293805a7d22963c68c1dab53e9543a954240fe28796ff9f17f9e240f2f799ff2ef42b974daed0dfaef07a7c7c52fb6d5ebd82765a62acc78794db5da9954ed363ef7ec06cb29daf91d85119d31dda00b4f7a71f4e6aaaec84c2593349948b939aaf66debf1aba6d5fdd0b4ec476633e5cef4209bff43c4b9887f445c1da4dcd980bd688e7259f473297702f04b34e722c67894800570f3973c9f72e77b3e7bc343ed839fa219a18e410216600956600376c02da4dc99000f04200433108118246001966005366007dcc3943b1c4c80077c108010cc4004d687d929b722ee451c15b3c88b98093ce0830084600622108304acc5c75b11f7b7464a1809a692b805d40108c1bc240ef3358b63118fef57cdcb7add7c6b5e3ffb74d51a0c9fb76e6aaffb958f4efb44b2fe6dd7837b43d2648564522b9d76e57ff7a1fb2db9600553d7d979c99035599555f6f42e63f484880c9d54d20dcd7887bf8aad198badf91b0000ffff70f725490000000000000000"
	cipherHex := "661376d6a563682b3890758cae746119828f05b1a4fd1435262e5f8ecdb6e22cf2dfc1486f5a9bde2883c43394d595f1f706cb137385de898eac4ab811c85e706fff4cf784933a5206996c2a93bc0a02d85b58e6ce5d3e5bfdecc88e111a23118e21d18197c0bf7e6f02f49baf28e164fd720cb9a3e07f7ec28a3b276d0030741e288069a23cabf65e13d1eafd369e6f3d94851f5a7ad2c13ad3bcbeafb8e2e9c3610d0197015637c56f707edba772675da4ebceba28e89599757cca334b6240d8a63c51f116d054dfcc43a1f80adf3fddfd290c2ded6f9c8d17c1254e04cb7b3056c4f676663b4b9b482fe846697fc46e8e5f66757c62c8e368ae822faf7862d13fda34b0e31e6af84b1204d4f6a0982f60ceee2fcb1d0677b4548e16c3dfa9a5fd4367595f54448f014e1b218c859ed92101c9e6589867622b21ef2a009537b1d99d18bed5c5bd9286c46c32ba9220276cf19e6f7b1a97574f8dc3800633592ee94262f97b9c7aa7941ca432b307aaca90fce17cb7d929ddcf47bf5fe35607ece847c15fbeccb138fc83d6267025379905a58fc542651deba7b32f1e0cf84000601c5abedac5ff9379a9895bfecdc0"
	plain, err := hex.DecodeString(plainHex)
	if err != nil {
		t.Fatal(err)
	}
	cipher, err := hex.DecodeString(cipherHex)
	if err != nil {
		t.Fatal(err)
	}
	iv := []byte{0xb2, 0x93, 0x17, 0x4f, 0x27, 0x04, 0x20, 0x20}
	decoded, err := hongguoSDIDecrypt(cipher, iv)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(decoded, plain) {
		t.Fatalf("SDI decrypt mismatch\n got %x\nwant %x", decoded, plain)
	}
	reencoded := hongguoSDIEncrypt(plain, iv)
	if !bytes.Equal(reencoded, cipher) {
		t.Fatalf("SDI encrypt mismatch\n got %x\nwant %x", reencoded, cipher)
	}
}

// 2026-12-01 真机响应样本：自造 436B 请求体 POST /sdi/get_token 得到，解出的 token
// 直接喂给播放链能拿到 1080p 地址。用来锁死响应解析格式（回归用）。
func TestHongguoSDITokenFromResponse(t *testing.T) {
	respHex := "08a48c9081041002280232400dcfab3cccad3d77341ea34063c224f5ae8a14179c354cd2cb04f87498f041dc0b6147945f690e985690762e23ffa8c60ff7b89742897656d63a89b6eff23e75"
	resp, err := hex.DecodeString(respHex)
	if err != nil {
		t.Fatal(err)
	}
	token, expires := hongguoSDITokenFromResponse(resp)
	if token != "A1WLCtaKYmVgmTJB8pNG3ROgt" {
		t.Fatalf("token mismatch: %q", token)
	}
	if expires != 404 {
		t.Fatalf("expires mismatch: %d", expires)
	}
}

// 换发请求体结构：f1=1077938244 / f2=2 / f3=2 / f4 / f5=毫秒，真机总长 436B。
func TestHongguoSDIMintBodyShape(t *testing.T) {
	body := hongguoSDIMintBody("2205000760306747")
	if len(body) != 436 {
		t.Fatalf("body len=%d want 436", len(body))
	}
	if body[0] != 0x08 || body[1] != 0xc4 || body[2] != 0x90 || body[3] != 0x80 || body[4] != 0x82 || body[5] != 0x04 {
		t.Fatalf("f1 prefix mismatch: %x", body[:6])
	}
	if body[6] != 0x10 || body[7] != 0x02 || body[8] != 0x18 || body[9] != 0x02 || body[10] != 0x22 {
		t.Fatalf("f2/f3/f4 tag mismatch: %x", body[6:11])
	}
}

// 载荷模板必须是 684B（前 664 + 设备号字段 + 后 20），插入后正好 702B。
func TestHongguoSDIPayloadShape(t *testing.T) {
	if len(hongguoSDIPayloadHead) != 664 || len(hongguoSDIPayloadTail) != 20 {
		t.Fatalf("template split wrong: %d/%d", len(hongguoSDIPayloadHead), len(hongguoSDIPayloadTail))
	}
	payload := hongguoSDIBuildPayload("2205000760306747")
	if len(payload) != 702 {
		t.Fatalf("payload len=%d want 702", len(payload))
	}
	if !bytes.Contains(payload, append([]byte{0x42, 0x10}, []byte("2205000760306747")...)) {
		t.Fatalf("device field missing")
	}
}
