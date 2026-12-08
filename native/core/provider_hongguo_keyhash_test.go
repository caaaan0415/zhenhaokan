package core

import (
	"encoding/hex"
	"testing"
)

func TestHongguoKeyHashReferenceVector(t *testing.T) {
	in, _ := hex.DecodeString("8ebdfa3806ecc5cee79423e6029ed82540bc2218bb7eaef71cb691f7aa8aa2f59df51dcb8ebdfa3806ecc5cee79423e6029ed82540bc2218bb7eaef71cb691f7aa8aa2f5")
	want, _ := hex.DecodeString("14976a063680f3b017433742422760447d5829c5210d8aa3082173c45e8bffeb")
	h := hongguoSM3(in)
	t.Logf("got=%x want=%x equal=%v", h, want, string(h[:]) == string(want))
}
