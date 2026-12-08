// provider_hongguo_f13vm.go — 纯 Go 还原 hongguo-player 的 field13 虚拟机（f13vm）。
//
// 逆向来源：hongguo-player macOS arm64 二进制（Go+Wails，包 hg-go/pkg/crypto）。
// 反汇编函数与地址（见 REA/.temp/hongguo-analysis/decompile/clean/）：
//
//	NewField13Image      0x1005b6040   MetasecImage       0x1005becb0
//	MetasecImage.func1   0x1005c2f40   (*Field13Image).Digest   0x1005b6c50
//	digestAt             0x1005b6dc0   newF13Vm           0x1005b6fa0
//	f13mem read/write/str/copyMem/fill/decodeLiteral 0x1005b61d0..0x1005b6a50
//	f13vm run/step/opBits/branch/alu/immediate/transfer/unaligned/callback/
//	      makeTables/runTable                        0x1005b7260..0x1005b9020
//	sumMd5               0x1005ba4d0
//
// 核心发现：4,501,136 字节的 blob 是一个 AArch64 ELF 共享库（ET_DYN,
// EM_AARCH64，即 libmetasec_ml.so 的内容）。VM 以 4 字节为单位解释其中
// .text 区的自定义指令流（非 ARM64 指令本身），地址空间按 ELF 的
// program header 布局：
//
//	[0x3EC9F0, 0x467860)  VM 可写数据区（= ELF PH3，.data+.bss，0x7AB70 字节）
//	[0x700000, 0x900000)  VM 堆/栈区（0x200000 字节零填充）
//	其余地址直读 blob（PH1 vaddr==offset；PH2 vaddr-0x4000==offset）
//
// NewField13Image 把 ELF .rela.dyn（[0x1D60, 0x65708)，24B/条）解析成
// map[r_offset] = addend（R_AARCH64_RELATIVE）或 0x80000000|symidx<<8。
// 所有语义按汇编逐位翻译；正确性优先于性能。
package core

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/binary"
	"errors"
	"io"
	"math/bits"
	"sync"
)

//go:embed hongguo_f13_blob.gz
var hongguoF13BlobGz []byte

// 常量均取自反汇编中的立即数（mov/movk 组合）。
const (
	f13BlobLen     = 0x44AE90 // 4,501,136：解压后 blob 长度（NewField13Image @0x1005b6060 检查）
	f13RelaStart   = 0x1D60   // ELF .rela.dyn 起始偏移
	f13RelaEnd     = 0x65708  // .rela.dyn 结束偏移（含 .rela.plt 起点）
	f13CodeVBase   = 0x3EC9F0 // VM 数据区基址（= ELF PH3 vaddr）
	f13CodeLen     = 0x7AB70  // PH3 memsz
	f13DataVBase   = 0x700000 // VM 堆区基址
	f13DataLen     = 0x200000 // 堆区大小
	f13HeapBase    = 0x750000 // f13mem.heap 初值（newF13Vm @0x1005b70c8）
	f13HeapLimit   = 0x870000 // str/makeTables/runTable 的堆上界
	f13TextSrcOff  = 0x3E49F0 // blob 内 .data 文件偏移（newF13Vm @0x1005b7034）
	f13CodeSrcLen  = 0x5E4A0  // 拷贝长度 = len(blob)-0x3EC9F0（@0x1005b6ffc）
	f13VMPCInit    = 0xA6D20  // vm.pc / vm.base 初值（newF13Vm @0x1005b719c）
	f13PCRange     = 0x4A570  // run 的 pc 合法窗口（@0x1005b72c4）
	f13RunEntry    = 0xECC40  // digestAt 调 run 的 entry（@0x1005b6de8）
	f13RunLimit    = 0x30D40  // digestAt 调 run 的步数上限（mov x2,0xd40 + movk 3,lsl16 = 0x30D40=200000，@0x1005b6df0）
	f13SubLimit    = 0x16E360 // runTable 内层 run 的步数上限（@0x1005b9188）
	f13RetSentinel = 0x900000 // 子程序返回哨兵地址（= data 区末尾）
	f13CallHost    = 0x2ABE04 // 宿主调用哨兵（alu sub=0x1E/0x32）
	f13StateBase   = 0x710000 // VM 状态区（newF13Vm 写 5 个字）
	f13StrTag      = 0x3C8288 // f13mem.str 写入的字符串对象首字段（@0x1005b6508）
	f13ReadSlow    = 0x3C4EF0 // blob 直接读区的 0x4000 平移阈值（= ELF PH2 vaddr-0x4000）
	f13Magic4      = 0x403    // R_AARCH64_RELATIVE
)

var (
	errF13Blob = errors.New("hongguo f13: invalid blob")
	errF13OOM  = errors.New("hongguo f13: VM memory exhausted")
	errF13Bad  = errors.New("hongguo f13: bad VM instruction")
)

// hongguoField13Image 对应 hg-go/pkg/crypto.Field13Image
// （NewField13Image @0x1005b6040；字段偏移 code=0/8/0x10，table=0x18）。
type hongguoField13Image struct {
	code  []byte          // 解压后的 ELF blob（len == 4501136）
	table map[int64]int64 // r_offset -> addend / 0x80000000|symidx<<8
}

var (
	hongguoF13Once  sync.Once
	hongguoF13Image *hongguoField13Image
	hongguoF13Err   error
)

// hongguoField13ImageCached 缓存只读的 metasec ELF 镜像，避免每个请求重复解压 4.5MB。
func hongguoField13ImageCached() (*hongguoField13Image, error) {
	hongguoF13Once.Do(func() {
		hongguoF13Image, hongguoF13Err = newHongguoField13Image()
	})
	return hongguoF13Image, hongguoF13Err
}

// newHongguoField13Image 对应 MetasecImage（once 装载）+ MetasecImage.func1
// （gzip 解压）+ NewField13Image（解析 .rela.dyn）。
func newHongguoField13Image() (*hongguoField13Image, error) {
	zr, err := gzip.NewReader(bytes.NewReader(hongguoF13BlobGz))
	if err != nil {
		return nil, errF13Blob
	}
	blob, err := io.ReadAll(zr)
	if err != nil {
		return nil, errF13Blob
	}
	if len(blob) != f13BlobLen {
		return nil, errF13Blob
	}
	// NewField13Image：cmp len,0x44ae90；循环 pos=0x1d60..0x65708 步 0x18，
	// makemap_small + mapassign_fast64（map[int64]int64）。
	img := &hongguoField13Image{code: blob, table: make(map[int64]int64, 17000)}
	for pos := f13RelaStart; pos+0x18 <= f13RelaEnd; pos += 0x18 {
		key := int64(binary.LittleEndian.Uint64(blob[pos:]))
		v1 := int64(binary.LittleEndian.Uint64(blob[pos+8:]))
		v2 := int64(binary.LittleEndian.Uint64(blob[pos+16:]))
		var val int64
		if v1 == f13Magic4 { // R_AARCH64_RELATIVE：重定向到 addend
			val = v2
		} else { // 其他类型：宿主符号句柄 ((r_info>>32)<<8)+0x80000000
			val = int64(uint64(uint32(v1>>32))<<8 + 0x80000000)
		}
		img.table[key] = val
	}
	return img, nil
}

// f13mem 对应 hg-go/pkg/crypto.f13mem
// （字段偏移：img=0；code slice=8/0x10/0x18；data slice=0x20/0x28/0x30；heap=0x38）。
type f13mem struct {
	img  *hongguoField13Image
	code []byte // [0x3EC9F0, 0x467860)：ELF PH3（.data + .bss 补零）
	data []byte // [0x700000, 0x900000)：堆/栈
	heap int64  // 堆顶，初始 0x750000，上界 0x870000
}

// sliceAt 定位 addr 所属的 VM 可写区（read/write/str/copyMem 共用的三分支，
// 如 write @0x1005b6358-0x1005b639c）。
func (m *f13mem) sliceAt(addr int64) ([]byte, int64) {
	if u := uint64(addr - f13CodeVBase); u < f13CodeLen {
		return m.code, f13CodeVBase
	}
	if u := uint64(addr - f13DataVBase); u < f13DataLen {
		return m.data, f13DataVBase
	}
	return nil, 0
}

// loadByte 对应 read 的逐字节路径（read @0x1005b6250-0x1005b62e8 及
// digestAt 内联版 @0x1005b6e8c-0x1005b6f18）：
//  1. [0x3EC9F0,0x467860) -> code；2) [0x700000,0x900000) -> data；
//  3. 其余：>=0x3C4EF0 先 -0x4000（ELF PH2 的 vaddr→offset），再直读 blob；
//     越界返回 0（不 panic；分支 1/2 的越界则按原版 slice panic）。
func (m *f13mem) loadByte(off int64) byte {
	if u := uint64(off - f13CodeVBase); u < f13CodeLen {
		return m.code[u] // 原版为 slice 索引（越界会 panic，保持一致）
	}
	if u := uint64(off - f13DataVBase); u < f13DataLen {
		return m.data[u]
	}
	if off >= f13ReadSlow {
		off -= 0x4000
	}
	if u := uint64(off); u < uint64(len(m.img.code)) {
		return m.img.code[u]
	}
	return 0
}

// read 对应 (*f13mem).read @0x1005b61d0：size==8 时先查 img.table
// （mapaccess_fast64），未命中走逐字节小端组装。
func (m *f13mem) read(addr int64, size int) int64 {
	if size == 8 {
		if v, ok := m.img.table[addr]; ok {
			return v
		}
	}
	var buf [8]byte // sp+0x20 的结果缓冲，高位保持零
	for i := 0; i < size; i++ {
		buf[i] = m.loadByte(addr + int64(i))
	}
	return int64(binary.LittleEndian.Uint64(buf[:]))
}

// write 对应 (*f13mem).write @0x1005b6340：定位区、边界检查、小端写入。
func (m *f13mem) write(addr int64, val int64, size int) error {
	s, base := m.sliceAt(addr)
	if s == nil {
		return errF13OOM // @0x1005b63b8 全局 errOOM
	}
	off := addr - base
	if off < 0 || off+int64(size) > int64(len(s)) {
		return errF13OOM
	}
	var buf [8]byte
	binary.LittleEndian.PutUint64(buf[:], uint64(val))
	copy(s[off:off+int64(size)], buf[:size])
	return nil
}

// str 对应 (*f13mem).str @0x1005b6490：在堆上对齐分配 ((len+0x40)&^0x3F)，
// 在 addr 处写 24 字节"字符串对象"
// {tag=0x3C8288, len+1(4B), len(4B), dataPtr(8B)}，再拷贝数据到堆。
func (m *f13mem) str(addr int64, s []byte) error {
	old := m.heap
	m.heap = ((int64(len(s)) + 0x40) &^ 0x3f) + old
	if m.heap >= f13HeapLimit || m.heap < old {
		return errF13OOM // @0x1005b64cc / 0x1005b64c8
	}
	alloc := old
	if err := m.write(addr, f13StrTag, 8); err != nil {
		return err
	}
	if err := m.write(addr+8, int64(len(s))+1, 4); err != nil {
		return err
	}
	if err := m.write(addr+0xc, int64(len(s)), 4); err != nil {
		return err
	}
	if err := m.write(addr+0x10, alloc, 8); err != nil {
		return err
	}
	// 数据落到 alloc 所在区（原版为定位 + memmove(alloc, s.ptr, s.len)）。
	dst, base := m.sliceAt(alloc)
	if dst == nil {
		return errF13OOM
	}
	off := alloc - base
	if off < 0 || off+int64(len(s))+1 > int64(len(dst)) {
		return errF13OOM
	}
	copy(dst[off:off+int64(len(s))], s)
	// @0x1005bd9b4：write(alloc+len, 0, 1) —— 真机在字符串数据后补一个 NUL，
	// 后续 VM 代码按 NUL 计算字符串长度；漏掉会让长度变成垃圾值。
	dst[off+int64(len(s))] = 0
	return nil
}

// copyMem 对应 (*f13mem).copyMem @0x1005b6700：n<=0x4000；n<=0x20 用栈缓冲。
func (m *f13mem) copyMem(dst, src int64, n int64) error {
	if n > 0x4000 {
		return errF13OOM // @0x1005b6718
	}
	var stack [0x20]byte
	var buf []byte
	if n <= 0x20 {
		buf = stack[:n]
	} else {
		buf = make([]byte, n)
	}
	for i := int64(0); i < n; i++ {
		buf[i] = m.loadByte(src + i)
	}
	s, base := m.sliceAt(dst)
	if s == nil {
		return errF13OOM
	}
	off := dst - base
	if off < 0 || off+n > int64(len(s)) {
		return errF13OOM
	}
	copy(s[off:off+n], buf)
	return nil
}

// fill 对应 (*f13mem).fill @0x1005b6960：用 val 的低字节填 n 字节。
func (m *f13mem) fill(dst int64, val int64, n int64) error {
	s, base := m.sliceAt(dst)
	if s == nil {
		return errF13OOM
	}
	off := dst - base
	if off < 0 || off+n > int64(len(s)) {
		return errF13OOM
	}
	b := byte(val)
	for i := int64(0); i < n; i++ {
		s[off+i] = b
	}
	return nil
}

// decodeLiteral 对应 (*f13mem).decodeLiteral @0x1005b6a50：
// 循环最多 300 次：tag=loadByte(src+i)，tag==0 结束；
// 否则 write(dst+i, loadByte(key+i)^tag, 1)。
func (m *f13mem) decodeLiteral(key, dst, src int64) error {
	for i := int64(0); i < 0x12c; i++ {
		tag := int64(m.loadByte(src + i))
		if tag == 0 {
			return nil // @0x1005b6bc8
		}
		b := int64(m.loadByte(key + i))
		if err := m.write(dst+i, b^tag, 1); err != nil {
			return err
		}
	}
	return errF13OOM // @0x1005b6bdc
}

// f13vm 对应 hg-go/pkg/crypto.f13vm
// （newobject @0x1005b7064；字段偏移：mem=0；regs=8..0x108（32*int64）；
// base=0x108；pc=0x110；hi=0x118；halt=0x120（1 字节））。
type f13vm struct {
	mem  *f13mem
	regs [32]int64
	base int64 // 绝对跳转基址（branch op=0x0D 用）
	pc   int64
	hi   int64 // 32 位乘积高半部分（alu sub=0x39 写 / sub=0x34 读）
	halt byte  // bit0：子程序完成标志
}

// newF13Vm 对应 newF13Vm @0x1005b6fa0：
// 构造 f13mem（code 从 blob[0x3E49F0:len-0x8000] 拷入 0x7AB70 缓冲），
// 写 5 个状态字到 [0x710000..]，把 buf 存为字符串对象 @0x740000，
// 初始化寄存器与 pc=base=0xA6D20。
func newF13Vm(img *hongguoField13Image, buf []byte, slot int64, ts uint32) (*f13vm, error) {
	code := make([]byte, f13CodeLen) // makeslice(0x7AB70) @0x1005b6fd4
	copy(code, img.code[f13TextSrcOff:int64(len(img.code))-0x8000])
	mem := &f13mem{
		img:  img,
		code: code,
		data: make([]byte, f13DataLen),
		heap: f13HeapBase,
	}
	// @0x1005b70d0-0x1005b713c：5 个 64 位初始值写入 0x710000+i*8。
	init := [5]int64{0x730000, 0x740000, slot, int64(ts), f13CallHost}
	for i := int64(0); i < 5; i++ {
		if err := mem.write(f13StateBase+i*8, init[i], 8); err != nil {
			return nil, err
		}
	}
	// @0x1005b7164：str(mem, 0x740000, buf)。
	if err := mem.str(0x740000, buf); err != nil {
		return nil, err
	}
	vm := &f13vm{mem: mem, base: f13VMPCInit, pc: f13VMPCInit}
	// @0x1005b71a8-0x1005b71d8：vm+0x28/0x30/0x38/0x40/0xF0/0x100/0x108/0x110。
	vm.regs[4] = 0x710000
	vm.regs[5] = 0x3D6830
	vm.regs[6] = 0x3D6AC0
	vm.regs[7] = f13CallHost
	vm.regs[29] = 0x720000
	vm.regs[31] = f13RetSentinel
	return vm, nil
}

// run 对应 (*f13vm).run @0x1005b7260：循环 limit 次；
// entry==pc 或（entry==0x900000 且 halt bit0）→ 正常返回；
// pc 越界 [0xA6D20, 0xA6D20+0x4A570) 或步数耗尽 → errOOM。
func (vm *f13vm) run(entry int64, limit int) error {
	for n := limit; n > 0; n-- {
		if entry == vm.pc {
			return nil
		}
		if entry == f13RetSentinel && vm.halt&1 != 0 {
			return nil
		}
		if uint64(vm.pc-f13VMPCInit) >= f13PCRange {
			return errF13OOM
		}
		if err := vm.step(); err != nil {
			return err
		}
	}
	return errF13OOM
}

// step 对应 (*f13vm).step @0x1005b7350：读 4 字节指令，op=insn&0x3f，
// 跳转表 0x10111b0a0（63 项）分派；成功后 pc 推进、regs[0]=0。
func (vm *f13vm) step() error {
	insn := uint32(vm.mem.read(vm.pc, 4))
	op := insn & 0x3f
	var newPC int64
	var err error
	switch op {
	case 0x04: // opBits
		err = vm.opBits(insn)
		newPC = vm.pc + 4
	case 0x11: // alu（返回新 pc）
		newPC, err = vm.alu(insn)
	case 0x0d, 0x14, 0x1d, 0x2b, 0x2d: // branch（返回新 pc，无错误路径）
		newPC = vm.branch(insn)
	case 0x06, 0x0f, 0x21, 0x30, 0x34, 0x35, 0x37, 0x3b: // immediate
		err = vm.immediate(insn)
		newPC = vm.pc + 4
	case 0x01, 0x10, 0x13, 0x16, 0x18, 0x1a, 0x1c, 0x1f, 0x28,
		0x2f, 0x31, 0x3d, 0x3e, 0x3f: // transfer（其余 op 落入 unaligned）
		err = vm.transfer(insn)
		newPC = vm.pc + 4
	default:
		return errF13Bad // op∉[1,0x3f] 或跳转表 0x1005b7484 槽位
	}
	if err != nil {
		return err
	}
	vm.pc = newPC
	vm.regs[0] = 0 // @0x1005b7460 str xzr,[x2,8]（reg0 恒零）
	return nil
}

// opBits 对应 (*f13vm).opBits @0x1005b74b0。
// 字段：sub=(insn>>6)&0x3f，a=(insn>>12)&0x1f，b=(insn>>17)&0x1f，
// c=(insn>>22)&0x1f，d=(insn>>27)&0x1f。
func (vm *f13vm) opBits(insn uint32) error {
	sub := (insn >> 6) & 0x3f
	a := int((insn >> 12) & 0x1f)
	b := int((insn >> 17) & 0x1f)
	c := int((insn >> 22) & 0x1f)
	d := int((insn >> 27) & 0x1f)
	r := &vm.regs
	switch sub {
	case 0x0b: // @0x1005b74e8：r[d] = (r[c]>>a) & ((1<<(b+1))-1)
		r[d] = (r[c] >> uint(a)) & ((int64(1) << uint(b+1)) - 1)
	case 0x16: // @0x1005b7514
		if c == 0x1f {
			r[d] = int64(int32(r[a])) // sext32
		} else {
			t := uint32(r[a]) >> uint(b)
			t &= uint32((uint64(1) << uint(c+1)) - 1)
			r[d] = int64(int32(t))
		}
	case 0x22: // @0x1005b755c
		switch a {
		case 2: // rev32 + ror16 再 sext32（bswap16 语义）
			v := bits.RotateLeft32(bits.ReverseBytes32(uint32(r[b])), 16)
			r[d] = int64(int32(v))
		case 0x10: // sext8(r[c])
			r[d] = int64(int8(uint8(r[c])))
		case 0x18: // sext16(r[d])（原地）
			r[d] = int64(int16(uint16(r[d])))
		default:
			return errF13Bad
		}
	default:
		return errF13Bad
	}
	return nil
}

// branch 对应 (*f13vm).branch @0x1005b75e0，返回新 pc。
// 命中条件时 newPC = pc + 4 + sext16(offset)*4（共同尾部 @0x1005b77bc）；
// op=0x0D 为绝对跳转 base+target*4。
func (vm *f13vm) branch(insn uint32) int64 {
	op := insn & 0x3f
	r := &vm.regs
	switch op {
	case 0x14: // @0x1005b7604：r[A]!=r[B] 条件跳
		regA := int((insn >> 7) & 0x1f)
		regB := int(((insn >> 12) & 0xf) | ((insn >> 27) & 0x10))
		off := int64(int16(uint16(
			((insn >> 26) & 0x1f) |
				((insn >> 16) & 0x3e0) |
				((insn >> 6) & 0x7c00) |
				((insn << 9) & 0x8000))))
		if r[regA] != r[regB] {
			return vm.pc + 4 + off*4
		}
	case 0x0d: // @0x1005b7658：绝对跳转 base+target*4
		target := int64(uint32(
			((insn >> 11) & 0x1f) |
				(((insn>>1)&0x3e0)|((insn>>6)&0x7c00)|((insn>>11)&0x8000))&0x7fff |
				((insn >> 11) & 0xf8000) |
				((insn >> 1) & 0x1f00000) |
				((insn >> 6) & 0x2000000)))
		return vm.base + target*4
	case 0x1d: // @0x1005bea04：r[C]<=0 条件跳（off = bits11..15 | bits26..30<<5 |
		// bits21..25<<10 | bit16<<15；对照 (*f13vm).branch 0x1005bea34-0x1005bea40）
		regC := int(((insn >> 7) & 0xf) | ((insn >> 27) & 0x10))
		off := int64(int16(uint16(
			((insn >> 11) & 0x7c1f) |
				((insn >> 21) & 0x3e0) |
				((insn >> 1) & 0x8000))))
		if r[regC] <= 0 {
			return vm.pc + 4 + off*4
		}
	case 0x2b: // @0x1005b7708：r[C]>0 条件跳
		regC := int(((insn >> 7) & 0xf) | ((insn >> 27) & 0x10))
		off := int64(int16(uint16(
			((insn >> 11) & 0x3ff) |
				((insn >> 16) & 0x7c00) |
				((insn >> 6) & 0x8000))))
		if r[regC] > 0 {
			return vm.pc + 4 + off*4
		}
	case 0x2d: // @0x1005b7750：r[A]==r[B] 条件跳
		regA := int(((insn >> 22) & 0xf) | ((insn >> 27) & 0x10))
		regB := int(((insn >> 7) & 0xf) | ((insn >> 17) & 0x10))
		off := int64(int16(uint16(
			((insn >> 16) & 0x1f) |
				((insn >> 21) & 0x3e0) |
				((insn >> 1) & 0x7c00) |
				((insn << 9) & 0x8000))))
		if r[regA] == r[regB] {
			return vm.pc + 4 + off*4
		}
	default:
		// 未识别的 branch op：@0x1005b77b4 视为不跳转（cond=0）。
	}
	return vm.pc + 4
}

// alu 对应 (*f13vm).alu @0x1005b77e0：sub 分派跳转表 0x10111a900（0x3b 项），
// 返回 (新pc, err)；默认新 pc = pc+4。
func (vm *f13vm) alu(insn uint32) (int64, error) {
	sub := (insn >> 6) & 0x3f
	if sub > 0x3a {
		return 0, errF13Bad // @0x1005b7818
	}
	next := vm.pc + 4 // @0x1005b781c-24
	a := int((insn >> 12) & 0x1f)
	b := int((insn >> 17) & 0x1f)
	c := int((insn >> 22) & 0x1f)
	d := int((insn >> 27) & 0x1f)
	r := &vm.regs
	switch sub {
	case 0x00: // @0x1005b7848：r[a] = sext32(sext32(r[b]) >> d)
		t := int64(int32(r[b])) >> uint(d)
		r[a] = int64(int32(t))
	case 0x03: // @0x1005b7860：r[b] = sext32(r[d] << c)
		r[b] = int64(int32(r[d] << uint(c)))
	case 0x07: // @0x1005b7874：bit27 混合移位
		if (insn>>27)&1 == 1 {
			dst := int((d & 0x1e) | int(insn>>12&1))
			r[dst] = int64(int32(bits.RotateLeft32(uint32(r[b]), -int(c))))
		} else {
			sh := uint((d & 0x1e) | int(insn>>22&1))
			r[b] = int64(uint32(uint32(r[a]) >> sh))
		}
	case 0x0a: // @0x1005b78c0：AND
		r[a] = r[c] & r[d]
	case 0x0c: // @0x1005b78d4：r[c] = r[d] << (a+32)
		r[c] = r[d] << uint(a+32)
	case 0x0d: // sub=0x0d 直跳通用尾部：无操作（跳转表 @0x1005b7bdc）
	case 0x0e: // @0x1005b78e8：ADD64
		r[b] = r[c] + r[a]
	case 0x10: // @0x1005b78fc：SUB64
		r[a] = r[b] - r[d]
	case 0x12: // @0x1005b7910：bit12 混合移位
		if (insn>>12)&1 == 1 {
			src := int((a & 0x1e) | int(insn>>17&1))
			sh := int(uint32(r[c]) & 0x1f)
			r[d] = int64(int32(bits.RotateLeft32(uint32(r[src]), -sh)))
		} else {
			src := int((a & 0x1e) | int(insn>>27&1))
			sh := uint(uint32(r[b]) & 0x1f)
			r[c] = int64(uint32(uint32(r[src]) >> sh))
		}
	case 0x17: // @0x1005b796c：SHL64
		r[a] = r[b] << uint(c)
	case 0x1d: // @0x1005b797c：XOR
		r[d] = r[a] ^ r[b]
	case 0x1e, 0x32: // @0x1005b7ae4：间接跳转/宿主调用（0x32 带链接）
		if sub == 0x32 {
			r[b] = vm.pc + 4 // 链接：保存返回地址
		}
		target := r[c]
		switch {
		case target == f13CallHost: // 宿主回调，参数 = regs[5]（vm+0x30）
			if err := vm.callback(r[5]); err != nil {
				return 0, err
			}
		case target == f13RetSentinel: // @0x1005b7b10：置完成标志
			vm.halt = 1
		default: // @0x1005b7b1c：新 pc = r[c]
			return target, nil
		}
	case 0x20: // @0x1005b7990：非零条件移动
		if r[b] != 0 {
			r[d] = r[c]
		}
	case 0x21: // @0x1005b79a4：bit27 混合 64 位移位
		if (insn>>27)&1 == 1 {
			r[a] = int64(bits.RotateLeft64(uint64(r[c]), -int(b)))
		} else {
			src := int((d & 0x1e) | int(insn>>22&1))
			r[a] = int64(uint64(r[src]) >> uint(b))
		}
	case 0x22: // @0x1005b79d8：r[a] = sext32(r[d] << (r[c]&31))
		r[a] = int64(int32(r[d] << uint(uint32(r[c])&0x1f)))
	case 0x26: // @0x1005b79f4：bit27 混合（高 32 位段移位）
		if (insn>>27)&1 == 1 {
			dst := int((d & 0x1e) | int(insn>>17&1))
			r[dst] = int64(bits.RotateLeft64(uint64(r[c]), -int((a+32)&0x3f)))
		} else {
			r[a] = int64(uint64(r[c]) >> uint(b+32))
		}
	case 0x2b: // @0x1005b7a38：有符号比较 r[d]>r[c]
		if r[d] > r[c] {
			r[a] = 1
		} else {
			r[a] = 0
		}
	case 0x2c: // @0x1005b7a5c：OR
		r[a] = r[c] | r[d]
	case 0x2d: // @0x1005b7a70：bit12=1 → err；否则 lsr64 by reg
		if (insn>>12)&1 == 1 {
			return 0, errF13Bad // @0x1005b7a98
		}
		src := int((a & 0x1e) | int(insn>>17&1))
		r[d] = int64(uint64(r[src]) >> uint(uint64(r[c])&0x3f))
	case 0x2e: // @0x1005b7ab4：SUB32 截断
		r[c] = int64(int32(r[b] - r[a]))
	case 0x30: // @0x1005b7acc：NOR
		r[c] = ^(r[a] | r[d])
	case 0x33: // @0x1005b7b64：ADD32 截断
		r[a] = int64(int32(r[c] + r[d]))
	case 0x34: // @0x1005b7b7c：读乘积高半
		r[b] = vm.hi
	case 0x36: // @0x1005b7b88：有符号比较 r[d]>r[a]
		if r[d] > r[a] {
			r[b] = 1
		} else {
			r[b] = 0
		}
	case 0x39: // @0x1005b7bac：乘积高半 = hi32(u32(r[a])*u32(r[c]))
		vm.hi = int64((uint64(uint32(r[a])) * uint64(uint32(r[c]))) >> 32)
	case 0x3a: // @0x1005b7bcc：r[c] = r[b] << (r[a]&63)
		r[c] = r[b] << uint(uint64(r[a])&0x3f)
	default:
		return 0, errF13Bad // 跳转表 0x1005b7bf4 槽位
	}
	return next, nil
}

// immediate 对应 (*f13vm).immediate @0x1005b7c30（成功后 pc+=4）。
func (vm *f13vm) immediate(insn uint32) error {
	op := insn & 0x3f
	r := &vm.regs
	switch op {
	case 0x06: // @0x1005b7c54：XOR imm16
		imm := uint64(((insn >> 6) & 0x1f) |
			((insn >> 16) & 0x7fe0) |
			((insn >> 1) & 0x8000))
		dst := int(((insn >> 17) & 0xf) | ((insn >> 7) & 0x10))
		src := int(((insn >> 12) & 0xf) | ((insn >> 27) & 0x10))
		r[dst] = r[src] ^ int64(imm)
	case 0x0f: // @0x1005b7cb4：r[dst] = r[src] + sext16(imm)
		imm := int64(int16(uint16(
			((insn >> 6) & 0x3ff) |
				((insn >> 16) & 0x7c00) |
				((insn >> 1) & 0x8000))))
		dst := int((insn >> 17) & 0x1f)
		src := int(((insn >> 22) & 0xf) | ((insn >> 27) & 0x10))
		r[dst] = r[src] + imm
	case 0x21: // @0x1005b7d04：有符号比较 sext16(imm) > r[src]
		imm := int64(int16(uint16(
			((insn >> 11) & 0x1f) |
				((insn >> 1) & 0x3e0) |
				((insn >> 16) & 0x7c00) |
				((insn >> 6) & 0x8000))))
		dst := int(((insn >> 22) & 0xf) | ((insn >> 12) & 0x10))
		src := int(((insn >> 17) & 0xf) | ((insn >> 27) & 0x10))
		if imm > r[src] {
			r[dst] = 1
		} else {
			r[dst] = 0
		}
	case 0x30: // @0x1005b7d94：OR imm16
		imm := int64(uint32(((insn >> 16) & 0x1f) |
			((insn >> 1) & 0x7fe0) |
			((insn >> 6) & 0x8000)))
		dst := int((insn >> 22) & 0x1f)
		src := int((insn >> 27) & 0x1f)
		r[dst] = r[src] | imm
	case 0x34: // @0x1005b7ddc：r[dst] = sext16(imm16) << 16（sbfiz）
		imm := int16(uint16(
			((insn >> 16) & 0x1f) |
				((insn >> 21) & 0x3e0) |
				((insn << 4) & 0x7c00) |
				((insn >> 6) & 0x8000)))
		dst := int(((insn >> 22) & 0xf) | ((insn >> 7) & 0x10))
		r[dst] = int64(imm) << 16
	case 0x35: // @0x1005b7e2c：AND imm16（零扩展 32 位）
		imm := int64(uint32(((insn >> 16) & 0x1f) |
			((insn >> 21) & 0x3e0) |
			((insn << 4) & 0x7c00) |
			((insn >> 6) & 0x8000)))
		dst := int(((insn >> 22) & 0xf) | ((insn >> 7) & 0x10))
		src := int(((insn >> 12) & 0xf) | ((insn >> 27) & 0x10))
		r[dst] = r[src] & imm
	case 0x37: // @0x1005b7e98：有符号比较 sext16(imm) > r[src]
		imm := int64(int16(uint16(
			((insn >> 6) & 0x7c1f) |
				((insn >> 16) & 0x3e0) |
				((insn >> 11) & 0x8000))))
		dst := int(((insn >> 27) & 0xf) | ((insn >> 7) & 0x10))
		src := int(((insn >> 12) & 0xf) | ((insn >> 27) & 0x10))
		if imm > r[src] {
			r[dst] = 1
		} else {
			r[dst] = 0
		}
	case 0x3b: // @0x1005b7f24：r[dst] = sext32(r[src]) + sext16(imm)
		// dst = bits[7..10] | bit16<<4（ubfx(7,4)|ubfx(0xc,0x14)&0x10）；
		// src = bits[17..20] | bit31<<4（ubfx(0x11,4)|ubfx(0x1b,5)&0x10）。
		imm := int64(int16(uint16(
			((insn >> 21) & 0x1f) |
				((insn >> 6) & 0x3e0) |
				((insn >> 16) & 0x7c00) |
				((insn << 9) & 0x8000))))
		src := int(((insn >> 17) & 0xf) | ((insn >> 27) & 0x10))
		dst := int(((insn >> 7) & 0xf) | ((insn >> 12) & 0x10))
		r[dst] = int64(int32(r[src])) + imm
	default:
		return errF13Bad
	}
	return nil
}

// transfer 对应 (*f13vm).transfer @0x1005b7fb0：对齐 load/store 系列，
// 其余 op 落入 unaligned。
func (vm *f13vm) transfer(insn uint32) error {
	op := insn & 0x3f
	r := &vm.regs
	// 公共字段 @0x1005b7fd4-0x1005b8008：
	// base = r[((insn>>22)&0xf)|((insn>>27)&0x10)]（x8）
	// x10  = ((insn>>27)&0xf)|((insn>>17)&0x10)
	base := r[((insn>>22)&0xf)|((insn>>27)&0x10)]
	x10 := int(((insn >> 27) & 0xf) | ((insn >> 17) & 0x10))
	switch op {
	case 0x10: // @0x1005b802c：store 1 字节
		off := int64(int16(uint16(
			((insn >> 16) & 0x1f) |
				((insn >> 1) & 0x7fe0) |
				((insn >> 11) & 0x8000))))
		return vm.mem.write(off+base, r[x10], 1)
	case 0x01: // @0x1005b806c：load 4 字节符号扩展
		off := int64(int16(uint16(
			((insn >> 21) & 0x1f) |
				((insn >> 1) & 0x3e0) |
				((insn >> 16) & 0x7c00) |
				((insn >> 1) & 0x8000))))
		src := int(((insn >> 12) & 0xf) | ((insn >> 27) & 0x10))
		dst := int(((insn >> 17) & 0xf) | ((insn >> 7) & 0x10))
		r[dst] = int64(int32(vm.mem.read(off+r[src], 4)))
	case 0x16: // @0x1005b813c：store 4 字节
		off := int64(int16(uint16(
			((insn >> 11) & 0x1f) |
				((insn >> 16) & 0x3e0) |
				((insn << 4) & 0x7c00) |
				((insn >> 11) & 0x8000))))
		val := int(((insn >> 27) & 0xf) | ((insn >> 12) & 0x10))
		breg := int(((insn >> 17) & 0xf) | ((insn >> 27) & 0x10)) // bit31 作第 5 位（ubfx(31,1)）
		return vm.mem.write(off+r[breg], r[val], 4)
	case 0x18: // @0x1005b80f4：load 8 字节
		off := int64(int16(uint16(
			((insn >> 6) & 0x1f) |
				((insn >> 11) & 0x3e0) |
				((insn >> 1) & 0x7c00) |
				((insn >> 11) & 0x8000))))
		r[x10] = vm.mem.read(off+base, 8)
	case 0x1a: // @0x1005b8220：store 8 字节
		off := int64(int16(uint16(
			((insn >> 16) & 0x1f) |
				((insn >> 6) & 0x3e0) |
				((insn << 4) & 0x7c00) |
				((insn >> 11) & 0x8000))))
		return vm.mem.write(off+base, r[x10], 8)
	case 0x1f: // @0x1005b81c0：load 2 字节
		off := int64(int16(uint16(
			((insn >> 16) & 0x7fff) |
				((insn << 4) & 0x8000))))
		breg := int(((insn >> 7) & 0xf) | ((insn >> 27) & 0x10))
		dst := int(((insn >> 12) & 0xf) | ((insn >> 2) & 0x10))
		r[dst] = vm.mem.read(off+r[breg], 2)
	case 0x28: // @0x1005b82dc：load 1 字节（零扩展）
		off := int64(int16(uint16(
			((insn >> 16) & 0x1f) |
				((insn >> 21) & 0x3e0) |
				((insn << 4) & 0xfc00))))
		dst := int(((insn >> 12) & 0xf) | ((insn >> 17) & 0x10))
		r[dst] = vm.mem.read(off+base, 1)
	case 0x3d: // @0x1005b828c：load 1 字节（符号扩展）
		off := int64(int16(uint16(
			((insn >> 16) & 0x1f) |
				((insn >> 6) & 0x3e0) |
				((insn << 4) & 0x7c00) |
				((insn >> 11) & 0x8000))))
		dst := int(((insn >> 27) & 0xf) | ((insn >> 17) & 0x10)) // x10 字段：bit21 作第 5 位
		r[dst] = int64(int8(uint8(vm.mem.read(off+base, 1))))
	default:
		return vm.unaligned(insn)
	}
	return nil
}

// unaligned 对应 (*f13vm).unaligned @0x1005b8360：按 4/8 字节对齐边界做
// 读-改-写（位域式非对齐访存），op ∈ {0x13,0x1C,0x2F,0x31,0x3E,0x3F}。
func (vm *f13vm) unaligned(insn uint32) error {
	op := insn & 0x3f
	r := &vm.regs
	switch op {
	case 0x2f: // @0x1005b83b0：4 字节对齐窗口内的位域插入
		breg := int(((insn >> 12) & 0xf) | ((insn >> 27) & 0x10))
		off := int64(int16(uint16(
			((insn >> 16) & 0x1f) |
				((insn >> 1) & 0x3e0) |
				((insn >> 16) & 0x7c00) |
				((insn >> 6) & 0x8000))))
		addr := off + r[breg]
		dst := int(((insn >> 22) & 0xf) | ((insn >> 7) & 0x10))
		rb := int64(addr & 3)
		word := uint32(vm.mem.read(addr&^3, 4))
		mask := uint64(0xFFFFFF) >> uint(rb*8)
		v := (uint64(r[dst]) & mask) | (uint64(word) << uint((24-rb*8)&63))
		r[dst] = int64(int32(v))
	case 0x1c: // @0x1005b8480：8 字节窗口上段读取
		breg := int(((insn >> 17) & 0xf) | ((insn >> 27) & 0x10))
		off := int64(int16(uint16(
			((insn >> 6) & 0x3e0) |
				((insn >> 11) & 0x7c00) |
				((insn << 9) & 0x8000) |
				((insn >> 26) & 0x1f))))
		addr := off + r[breg]
		dst := int(((insn >> 7) & 0xf) | ((insn >> 12) & 0x10))
		rb := int64(addr & 7)
		word := uint64(vm.mem.read(addr&^7, 8))
		mask := uint64(0xFFFFFFFFFFFFFF) >> uint(rb*8)
		// 真机 0x1005bf830-0x1005bf834：shift = 0x38 - (addr&7)*8 = 56 - rb*8（不是 64-rb*8）。
		sh := uint(56 - rb*8)
		r[dst] = (r[dst] & int64(mask)) | int64(word<<sh)
	case 0x13: // @0x1005b854c：8 字节窗口下段写入
		off := int64(int16(uint16(
			((insn >> 16) & 0x7fff) |
				((insn << 4) & 0x8000))))
		breg := int(((insn >> 7) & 0xf) | ((insn >> 27) & 0x10))
		addr := off + r[breg]
		val := int(((insn >> 12) & 0xf) | ((insn >> 2) & 0x10))
		rb := int64(addr & 7)
		word := uint64(vm.mem.read(addr&^7, 8))
		mask := (uint64(1) << uint(rb*8)) - 1
		word = (word & mask) | (uint64(r[val]) << uint(rb*8))
		return vm.mem.write(addr&^7, int64(word), 8)
	case 0x3e: // @0x1005b86e8：8 字节窗口上段写入
		off := int64(int16(uint16(
			((insn >> 16) & 0x3ff) |
				((insn << 4) & 0xfc00))))
		breg := int((insn >> 27) & 0x1f)
		addr := off + r[breg]
		val := int(((insn >> 12) & 0xf) | ((insn >> 22) & 0x10))
		rb := int64(addr & 7)
		word := uint64(vm.mem.read(addr&^7, 8))
		mask := uint64(0xFFFFFFFFFFFFFF00) << uint(rb*8)
		// 真机 0x1005bfa78-0x1005bfa80：sh = 0x38 - (addr&7)*8 = 56 - rb*8。
		sh := uint(56 - rb*8)
		word = (word & mask) | (uint64(r[val]) >> sh)
		return vm.mem.write(addr&^7, int64(word), 8)
	case 0x31: // @0x1005b8798：8 字节窗口下段读取
		off := int64(int16(uint16(
			((insn >> 21) & 0x3e0) |
				((insn << 4) & 0xfc00) |
				((insn >> 16) & 0x1f))))
		breg := int(((insn >> 22) & 0xf) | ((insn >> 27) & 0x10))
		addr := off + r[breg]
		val := int(((insn >> 12) & 0xf) | ((insn >> 17) & 0x10))
		rb := int64(addr & 7)
		word := uint64(vm.mem.read(addr&^7, 8))
		sh := uint(64 - rb*8)
		var mask uint64
		if sh < 64 {
			mask = ^uint64(0) << sh
		}
		r[val] = (r[val] & int64(mask)) | int64(word>>uint(rb*8))
	case 0x3f: // @0x1005b8634：4 字节窗口下段读取
		breg := int((insn >> 27) & 0x1f)
		off := int64(int16(uint16(
			((insn >> 6) & 0x1f) |
				((insn >> 11) & 0x3e0) |
				((insn >> 1) & 0x7c00) |
				((insn >> 6) & 0x8000))))
		addr := off + r[breg]
		dst := int((insn >> 22) & 0x1f)
		rb := int64(addr & 3)
		word := uint32(vm.mem.read(addr&^3, 4))
		sh := uint(32 - rb*8)
		var mask uint32
		if sh < 32 {
			mask = ^uint32(0) << sh
		}
		v := (uint32(r[dst]) & mask) | (word >> uint(rb*8))
		r[dst] = int64(int32(v))
	default:
		return errF13Bad
	}
	return nil
}

// callback 对应 (*f13vm).callback @0x1005b88a0：按 ctx[0] 的函数编号分派
// （ctx 即 VM 侧传给宿主的参数块，regs[5]）。
func (vm *f13vm) callback(ctx int64) error {
	m := vm.mem
	fn := m.read(ctx, 8)     // @0x1005b88c8
	a := m.read(ctx+8, 8)    // @0x1005b88e8
	b := m.read(ctx+0x10, 8) // @0x1005b8904
	c := m.read(ctx+0x18, 8) // @0x1005b8920
	switch fn {
	case 0x17D5A4: // @0x1005b8974：decodeLiteral(key=a, dst=b, src=c)
		return m.decodeLiteral(a, b, c)
	case 0x223FDC, 0x22438C, 0x22441C: // @0x1005b89b4：[ctx+8] = 0（4 字节）
		// 汇编 ldr x1,[sp,0x50] 取的是 ctx+8 地址本身（@0x1005b88dc 存入），
		// 语义为宿主把 ctx 的 a 槽复位，而非对 a 值地址写入。
		return m.write(ctx+8, 0, 4)
	case 0x26F2E8: // @0x1005b8a14：构造 n 字节重复缓冲并 str 到 a
		n := m.read(ctx+0x14, 4)
		if n > 0x100 {
			return errF13OOM // @0x1005b8a78
		}
		var stack [0x20]byte
		var buf []byte
		if n <= 0x20 {
			buf = stack[:n]
		} else {
			buf = make([]byte, n)
		}
		for i := int64(0); i < n; i++ {
			buf[i] = byte(b)
		}
		return m.str(a, buf)
	case 0x26F52C: // @0x1005b8a00：无操作
		return nil
	case 0x298054: // @0x1005b8aac：清零 16 字节 @a
		if err := m.write(a, 0, 8); err != nil {
			return err
		}
		return m.write(a+8, 0, 8)
	case 0x2AB038, 0x2AB280, 0x2AB4C8, 0x2AB710, 0x2AB958: // @0x1005b8b50（含 0x2AB038：x3 初值 @0x1005b8928）
		return vm.makeTables(fn)
	case 0x3A0840: // @0x1005b8bb4：copyMem(a,b,c) 后 [ctx+0x20]=a
		if err := m.copyMem(a, b, c); err != nil {
			return err
		}
		return m.write(ctx+0x20, a, 8)
	case 0x80000B00: // @0x1005b8b8c：fill(a,b,c)
		return m.fill(a, b, c)
	case 0x80000E00, 0x80001600: // @0x1005b8c28：copyMem(a,b,c)
		return m.copyMem(a, b, c)
	case 0x80007000: // @0x1005bffc8：n=[ctx+0x20]，须 >= c；fill(a,b,c)（计数是 c，不是 n）；
		// [ctx+0x28]=a。对照 0x1005bffe4-0x1005c0000：x3 取 [sp+0x30]=c 后直接进 fill。
		n := m.read(ctx+0x20, 8)
		if uint64(n) < uint64(c) {
			return errF13OOM // @0x1005b8cec
		}
		if err := m.fill(a, b, c); err != nil {
			return err
		}
		return m.write(ctx+0x28, a, 8)
	default:
		return errF13Bad // @0x1005b8c60
	}
}

// makeTables 对应 (*f13vm).makeTables @0x1005b8d60：按函数编号选择
// blob 内的表描述符（t1..t4），幂等检查后在堆上分配 8 张 0x800 的表，
// 指针写回 t1，然后经 runTable 初始化。
func (vm *f13vm) makeTables(kind int64) error {
	var t1, t2, t3, t4 int64
	switch kind {
	case 0x2AB038: // @0x1005b8d88
		t1, t2, t3, t4 = 0x4628B8, 0xEDDA0, 0x3D6C40, 0xEE450
	case 0x2AB280: // @0x1005b8dc4
		t1, t2, t3, t4 = 0x462900, 0xEE840, 0x3D6C70, 0xEEEF0
	case 0x2AB4C8: // @0x1005b8df8
		t1, t2, t3, t4 = 0x462948, 0xEF2E0, 0x3D6CA0, 0xEF990
	case 0x2AB710: // @0x1005b8e2c
		t1, t2, t3, t4 = 0x462990, 0xEFD80, 0x3D6CD0, 0xF0400
	case 0x2AB958: // @0x1005b8e60
		t1, t2, t3, t4 = 0x4629D8, 0xF07F0, 0x3D6D00, 0xF0EA0
	default: // @0x1005b8e84：全零（callback 实际不会传入其他值）
	}
	if vm.mem.read(t1, 8) != 0 { // @0x1005b8eb0：已初始化则跳过
		return nil
	}
	old := vm.mem.heap
	next := old + 0x4000
	if next >= f13HeapLimit || old > next {
		return errF13OOM // @0x1005b8ed8
	}
	vm.mem.heap = next
	for i := int64(0); i < 8; i++ { // @0x1005b8f44：8 个块指针写回 t1
		if err := vm.mem.write(t1+i*8, old+i*0x800, 8); err != nil {
			return err
		}
	}
	// @0x1005b8f94：runTable(t2, old, 0, t3, t3+0x20)
	if err := vm.runTable(t2, old, 0, t3, t3+0x20); err != nil {
		return err
	}
	// @0x1005b8fb0-0x1005b8fec：7 次 runTable(t4, ...)。
	for j := int64(0); j < 7; j++ {
		if err := vm.runTable(t4, old+j*0x800, old+j*0x800+0x800, 0, 0); err != nil {
			return err
		}
	}
	return nil
}

// runTable 对应 (*f13vm).runTable @0x1005b9020：在堆上构造 24 字节调用帧，
// 经 defer 切换 VM 状态（pc=pc 参数）运行子程序至 0x900000，随后恢复
// 现场（base/pc/hi/halt）。defer 内 run 的错误按 Go 语义被丢弃。
func (vm *f13vm) runTable(pc, blk, end, r5, r6 int64) error {
	m := vm.mem
	// @0x1005b9064-0x1005b90cc：保存现场。
	savedBase, savedPC := vm.base, vm.pc
	savedHi, savedHalt := vm.hi, vm.halt
	old := m.heap
	m.heap = old + 0x40
	if m.heap >= f13HeapLimit || old > m.heap {
		return errF13OOM // @0x1005b908c
	}
	// @0x1005b90d4-0x1005b9124：调用帧 [old]=blk, [old+8]=end, [old+0x10]=0x2ABE04。
	if err := m.write(old, blk, 8); err != nil {
		return err
	}
	if err := m.write(old+8, end, 8); err != nil {
		return err
	}
	if err := m.write(old+0x10, f13CallHost, 8); err != nil {
		return err
	}
	// defer 体 @0x1005b914c-0x1005b9194（runTable 的实参 r5/r6 即 defer 参数）。
	vm.regs = [32]int64{}
	vm.regs[4] = old
	vm.regs[5] = r5
	vm.regs[6] = r6
	vm.regs[7] = f13CallHost
	vm.regs[29] = 0x880000
	vm.regs[31] = f13RetSentinel
	vm.base = pc
	vm.pc = pc
	vm.hi = 0
	vm.halt = 0
	_ = vm.run(f13RetSentinel, f13SubLimit) // 错误按 defer 语义丢弃
	// @0x1005b91ac-0x1005b91cc：恢复现场。
	vm.base, vm.pc = savedBase, savedPC
	vm.hi, vm.halt = savedHi, savedHalt
	return nil
}

// hongguoSumMd5 对应 sumMd5 @0x1005ba4d0：12 轮滚动混淆，初值 0x20220420，
// 结尾 (h|4)^0x01000000，取 32 位。
func hongguoSumMd5(b []byte) uint32 {
	h := uint64(0x20220420)
	for i := 0; i < 12 && i < len(b); i++ {
		if i%2 == 0 {
			// @0x1005ba50c：x4 = h ^ (u32(h)>>3)；h = b[i] ^ (h<<7)；
			// 增量：h = x4 ^ h。
			x4 := h ^ (uint64(uint32(h)) >> 3)
			hB := uint64(b[i]) ^ (h << 7)
			h = x4 ^ hB
		} else {
			// @0x1005ba518：x4 = h ^ (u32(h)>>5)；h = b[i] | (h<<11)；
			// 增量：h = x4 ^ ~h。
			x4 := h ^ (uint64(uint32(h)) >> 5)
			hB := uint64(b[i]) | (h << 11)
			h = x4 ^ ^hB
		}
	}
	return uint32((h | 4) ^ 0x1000000)
}

// digest 对应 (*Field13Image).Digest @0x1005b6c50。
// ABI：Digest(recv, keyHash []byte, md5 []byte, ts uint32) ([]byte, error)。
// buf[52] = keyHash[:min(len,32)] ‖ md5[:min(len,16)] ‖ ts(LE)；
// 滚动混淆（初值 0x20230928）得 hash32；digestAt(buf, 52, 52, hash32&0xf, ts)。
func (img *hongguoField13Image) digest(keyHash []byte, md5Sum []byte, ts uint32) ([]byte, error) {
	var buf [52]byte // sp+0x44..0x77（0x34 字节）
	n := len(keyHash)
	if n > 32 {
		n = 32 // @0x1005b6c94 csel
	}
	copy(buf[:n], keyHash[:n])
	n2 := len(md5Sum)
	if n2 > 16 {
		n2 = 16 // @0x1005b6cd0
	}
	copy(buf[32:32+n2], md5Sum[:n2])
	binary.LittleEndian.PutUint32(buf[48:], ts) // @0x1005b6d04
	h := uint64(0x20230928)                     // @0x1005b6d10
	for i := 0; i < 52; i++ {
		if i%2 == 0 { // @0x1005b6d30
			w := uint32(h)
			h = ((h ^ (uint64(w) >> 4)) ^ (h << 6)) ^ uint64(buf[i])
		} else { // @0x1005b6d48
			w := uint32(h)
			h = ^((uint64(buf[i]) | (h << 12)) ^ (h ^ (uint64(w) >> 7)))
		}
	}
	slot := int64(h & 0xf) // @0x1005b6d60 and x4, x2, 0xf
	return img.digestAt(buf[:], slot, ts)
}

// digestAt 对应 (*Field13Image).digestAt @0x1005b6dc0：
// newF13Vm → run(0xECC40, 0x30D40=200000 步) → read(mem, 0x730010, 8) 得结果基址，
// 逐字节取 16 字节，尾部补 sumMd5|0x20 校验（共 20 字节）。实测 dummy 输入
// 需约 39.4k 步（ts&0x1f==0 时最慢路径），远低于 200k 上限。
func (img *hongguoField13Image) digestAt(buf []byte, slot int64, ts uint32) ([]byte, error) {
	vm, err := newF13Vm(img, buf, slot, ts)
	if err != nil {
		return nil, err
	}
	if err := vm.run(f13RunEntry, f13RunLimit); err != nil {
		return nil, err
	}
	base := vm.mem.read(0x730010, 8) // @0x1005b6e04-0x1005b6e18
	out := make([]byte, 0x14)        // @0x1005b6e1c makeslice(20)
	for i := int64(0); i < 16; i++ { // @0x1005b6e8c 内联 loadByte
		out[i] = vm.mem.loadByte(base + i)
	}
	binary.LittleEndian.PutUint32(out[16:], hongguoSumMd5(out[:16])|0x20) // @0x1005b6f2c
	return out, nil
}
