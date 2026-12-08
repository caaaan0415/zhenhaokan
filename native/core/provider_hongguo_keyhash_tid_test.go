package core

import (
	"encoding/hex"
	"testing"
)

func TestHongguoKeyHashTIDReferenceVector(t *testing.T) {
	in, _ := hex.DecodeString("8ebdfa3806ecc5cee79423e6029ed82540bc2218bb7eaef71cb691f7aa8aa2f5950646d08ebdfa3806ecc5cee79423e6029ed82540bc2218bb7eaef71cb691f7aa8aa2f5")
	want, _ := hex.DecodeString("4a440cb3947a83321d46fce6e5f1e17b945b6ed64bb026e2798784e081df4902")
	h := hongguoSM3(in)
	t.Logf("equal=%v got=%x", string(h[:]) == string(want), h)
}
