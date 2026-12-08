// 回归测试：For 版移植必须能在 V5 常量下逐字节复现仓库里可用的 V5 实现。
// 只要这条通过，For 与 V5 的差异就被限定在常量集合里，而不是算法。
package core

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"testing"
)

func TestMedusaForPortReducesToV5(t *testing.T) {
	sbox := make([]byte, 1024)
	for i := range sbox {
		sbox[i] = byte(i*7 + 3)
	}
	key16 := make([]byte, 16)
	for i := range key16 {
		key16[i] = byte(i*11 + 5)
	}
	for idx := 0; idx < 4; idx++ {
		// schedule
		want := hongguoAesV3V5(key16, sbox[idx*256:idx*256+256], idx)
		got := hongguoMedusaForAesV3With(key16, sbox[idx*256:idx*256+256],
			hongguoAesSeed[idx], hongguoP20[idx], hongguoP40[idx])
		if !bytes.Equal(got.rk[:], want.rk[:]) {
			t.Fatalf("idx=%d schedule mismatch\n got %x\nwant %x", idx, got.rk[:], want.rk[:])
		}
		// block
		blk := make([]byte, 16)
		for i := range blk {
			blk[i] = byte(i*13 + idx)
		}
		if g, w := hongguoMedusaForBlockWith(got, blk), want.block(blk); !bytes.Equal(g, w) {
			t.Fatalf("idx=%d block mismatch\n got %x\nwant %x", idx, g, w)
		}
	}
	// compact
	hexKey := make([]byte, 32)
	for i := range hexKey {
		hexKey[i] = byte(i*3 + 1)
	}
	buf := make([]byte, 300)
	for i := range buf {
		buf[i] = byte(i*5 + 2)
	}
	for _, ts := range []uint32{0, 1, 2, 3, 12345, 999999} {
		g := hongguoMedusaForCompactWith(buf, ts, hexKey, sbox, hongguoBitT1, hongguoBitT2)
		w := hongguoCompactCipherV5(buf, ts, hexKey, sbox)
		if !bytes.Equal(g, w) {
			t.Fatalf("ts=%d compact mismatch\n got %x\nwant %x", ts, g, w)
		}
	}
	_ = md5.Sum
}

// 2026-11-29 真机抓包：参考程序 (*aesV3).encrypt(734B 输入, 16B 常量) → 735B。
// 输入/输出取自 hg-go 1.2.33 arm64 参考程序运行期 lldb 抓取，逐字节一致。
const medusaForEncSampleA = "354c8cb9b501a50b184484b9a4e42d57e579b99446e0b218d43e8c64167e612b1b7e7906b5d69e347caf23848aad4025deae42af766fcb859353d16af3405bdb7e71e0c7a2106dc21b703b865fa1951deebe15a0b7e30e4743f8bc5d1b2b4acc24f2c208b9f9054a49490060fed56f1813456e7f38fa9ebccdb0f09a09954c7f106fac4478d9d712e08c4a80b9e81eb3555f73d35bb2a9d1d8089ba764b8cc1c193931c55fe27c0f4fcc074716e5afdb34637a8643d8de2d42e85d29fdf3ed05b429f0a8143493726668fc56dc88da3532c1954987b8e597c046938b4a52d49d602cbe781bf0ad35aba935b624d8dac3d3ce0f30e36bcf77433aa1c1c209d9602d1b0a647405edbb5f91aca92013fd2c19fd0273e1cc7d37af2fe604eb377d469129a2185384f53d4c79d1f1b491a2f2a8faf09f7374cb0dae3c6e89caa3c33f36d3205a773d48ca8091c485615b0d0a135a15df2e8fc5e7645ef9ccdf306d26dae666a0c23964f4fe172a1344eb53367a3052df71c0b53184af68f1d244b37f55f77ed3bbd5b967d7d3d6e24d357f361e73012a511517315e83c9b70dab1526506df374d7b8c536bf86973d566ae970e6d907888bf1dabbc020b19bbda0cb661fcbb2a18e604a5355ac60d893b1c0d0d857cbf0ad0816cbe469867014bd487e3776c367e955a8f9f33b7583683d60af91fa1d5c2db81eb120b552d8f45ba2a02b2fd561ac23d910487869d155ecf0b4e1f97fedc18d4ca07801cf66b00fabbe047e75eb4052045b8345443539e97a05e1014c395dd6c7cdc2785e08f38a7008f89e265f105af2979a1e73000d66f9bad9385ad27f7431e4f5f580b683a60b9f12a96f9752a0b91afb730e77cda4cdb77dea422fb20fd4d0824ec814f55af224f6122e11063033d31fbe076818adecad10c0fdb10bde1887f6dbb616b1284d6f68ca0ebc2db006151c09df01aacb4bea0b3f114e29748d283952b3e6b20080afe010da68161d5285fb8a286213813667fcf729f7d8ffff97d8fffed70d2a"

const medusaForEncSampleOut = "d1350c88a9bd01a40b384480a9a4e62c57e579bd9446e2b398f43e8c741e7e612b3b7e7d16bdd69f347cef27948aad41a5feee42bf766dca059313d17afb405a5b5e71e4d7aa126c421b303f8657a3959deefe11b0b7e30fc743f8bc5d1b2b4a4c24b2c208b9f904ca69090460fed76f1833056e7f38fa9f3ccdf0f08a09954d7f306fa84470d9d692e08c4e90b9ea1fb3551f77d35bb0a8d1f8089ba76cb8cd9c197935c55fe07c0f4f8c035716e5ae5b34637a9643dadf2d62a85929f5f1ec859429f0a8143492f26668f846d488db3512c195598fb8e517e006978b4250d51d606cba7813f2acb5aba935b624dadbc3f38e0f30e36bcff7433aa1c1c209d9602d1b0a647405edbb5f91aca92013fd2c19fd0273e1cc7d37af2fe604eb377d469129a2185384f53d4c79d1f1b491a2f2a8faf09f7374cb0dae3c6e89caa3c33f36d3205a773d48ca8091c485615b0d0a135a15df2e8fc5e7645ef9ccdf306d26dae666a0c23964f4fe172a1344eb53367a3052df71c0b53184af68f1d244b37f55f77ed3bbd5b967d7d3d6e24d357f361e73012a511517315e83c9b70dab1526506df374d7b8c536bf86973d566ae970e6d907888bf1dabbc020b19bbda0cb661fcbb2a18e604a5355ac60d893b1c0d0d857cbf0ad0816cbe469867014bd487e3776c367e955a8f9f33b7583683d60af91fa1d5c2db81eb120b552d8f45ba2a02b2fd561ac23d910487869d155ecf0b4e1f97fedc18d4ca07801cf66b00fabbe047e75eb4052045b8345443539e97a05e1014c395dd6c7cdc2785e08f38a7008f89e265f105af2979a1e73000d66f9bad9385ad27f7431e4f5f580b683a60b9f12a96f9752a0b91afb730e77cda4cdb77dea422fb20fd4d0824ec814f55af224f6122e11063033d31fbe076818adecad10c0fdb10bde1887f6dbb616b1284d6f68ca0ebc2db006151c09df01aacb4bea0b3f114e29748d283952b3e6b20080afe010da68161d5285fb8a286213813667fcf729f7d8ffff97d8fffed70d2a"

func TestMedusaForEncryptMatchesCapture(t *testing.T) {
	a, err := hex.DecodeString(medusaForEncSampleA)
	if err != nil {
		t.Fatal(err)
	}
	sec1 := hongguoMedusaForSec1()
	sec2 := hongguoMedusaForSec2()
	if sec1 == nil || sec2 == nil {
		t.Fatal("constants missing")
	}
	got := hongguoMedusaForEncrypt(a, sec1, sec2, 1)
	gotHex := hex.EncodeToString(got)
	if gotHex != medusaForEncSampleOut {
		t.Fatalf("encrypt mismatch\n got %v\nwant %v", gotHex, medusaForEncSampleOut)
	}
}
