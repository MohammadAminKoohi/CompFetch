package compression

import (
	"crypto/sha256"
	_ "embed"
	"fmt"
	"strings"

	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/insts"
	"github.com/sarchlab/mgpusim/v3/kernels"
)

//go:embed kernels/persistent.hsaco
var persistentCode []byte

//go:embed kernels/persistent.cl
var persistentSource []byte

//go:embed kernels/persistent_lib.clh
var persistentLibrary []byte

//go:embed kernels/persistent_crc.clh
var persistentCRCHelpers []byte

//go:embed kernels/persistent_crc.bin
var persistentCRC []byte

//go:embed kernels/persistent.sha256
var persistentManifest string

type PersistentArgs struct {
	OCQ, IDQ, CRCTable                                            driver.Ptr
	Depth                                                         uint32
	Padding                                                       uint32
	HiddenGlobalOffsetX, HiddenGlobalOffsetY, HiddenGlobalOffsetZ int64
}

func PersistentCodeSHA256() string { return fmt.Sprintf("%x", sha256.Sum256(persistentCode)) }
func PersistentCRCTable() []byte   { return append([]byte(nil), persistentCRC...) }
func PersistentKernel() (*insts.HsaCo, error) {
	for name, data := range map[string][]byte{"persistent.cl": persistentSource, "persistent_crc.clh": persistentCRCHelpers, "persistent_lib.clh": persistentLibrary, "persistent_crc.bin": persistentCRC, "persistent.hsaco": persistentCode, "codecs.cl": simtSource, "optimized.clh": simtOptimizedSource, "gdeflate.clh": simtGDeflateSource} {
		if !strings.Contains(persistentManifest, fmt.Sprintf("%x  %s", sha256.Sum256(data), name)) {
			return nil, fmt.Errorf("persistent source/binary mismatch: rebuild build_persistent.sh")
		}
	}
	k := kernels.LoadProgramFromMemory(persistentCode, "persistent_codec")
	if k == nil || k.WIPrivateSegmentByteSize != 0 {
		return nil, fmt.Errorf("persistent worker missing or spills private memory")
	}
	return k, nil
}
