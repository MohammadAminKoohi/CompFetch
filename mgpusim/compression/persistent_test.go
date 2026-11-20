package compression

import (
	"encoding/binary"
	"testing"

	"github.com/sarchlab/mgpusim/v3/kernels"
)

func TestPersistentKernelPhysicalResources(t *testing.T) {
	k, err := PersistentKernel()
	if err != nil {
		t.Fatal(err)
	}
	if k.WIPrivateSegmentByteSize != 0 || k.WGGroupSegmentByteSize != 10752 || k.WIVgprCount != 121 || k.WFSgprCount != 104 {
		t.Fatalf("persistent register/LDS contract changed: private=%d LDS=%d VGPR=%d SGPR=%d", k.WIPrivateSegmentByteSize, k.WGGroupSegmentByteSize, k.WIVgprCount, k.WFSgprCount)
	}
	if len(PersistentCRCTable()) != 1152*4 || len(k.Data) > 65536 || k.KernargSegmentByteSize > 65536 || binary.Size(kernels.HsaKernelDispatchPacket{}) > 65536 {
		t.Fatal("persistent backing allocation contract changed")
	}
	// The code object also reserves three HiddenNone and one unused multi-grid pointer.
	if uint64(binary.Size(PersistentArgs{}))+32 != k.KernargSegmentByteSize {
		t.Fatalf("persistent kernel argument ABI mismatch: host %d, code object %d", binary.Size(PersistentArgs{}), k.KernargSegmentByteSize)
	}
	t.Logf("kernel code %d B, arguments %d B, AQL packet %d B; each has separate 64-KiB backing per GPU", len(k.Data), k.KernargSegmentByteSize, binary.Size(kernels.HsaKernelDispatchPacket{}))
}
