// Literature Provenance (Track B 4-SIMD gfx803 Persistent Codec Kernels — kernels/persistent.cl):
// Note: Placed in this Go loader rather than persistent.cl because persistent_test.go enforces
//       SHA-256 parity between embedded persistent.cl and compiled persistent.hsaco.
//   - CODAG (Park et al., arXiv '23): warp-parallel GPU decompression layout; eliminate s_waitcnt stalls.
//     Ref: docs/references/2023_arXiv_CODAG_Park.pdf
//   - Gompresso (Sitaridi et al., arXiv '16): SIMT prefix-sum compaction & coalesced metadata access.
//     Ref: docs/references/2016_arXiv_Gompresso_Sitaridi.pdf
//   - CABA (Vijaykumar et al., ISCA '15): assist warps reusing idle CU issue slots.
//     Ref: docs/references/2015_ISCA_CABA_Vijaykumar.pdf
//   - BDI (Pekhimenko et al., PACT '12): Base-Implicit bdi_v2 delta encoding.
//     Ref: docs/references/2012_PACT_BDI_Pekhimenko.pdf
//   - BPC (Kim et al., ISCA '16) & Falcon (Li et al., arXiv '25): register-only CodecFPShuffle.
//     Ref: docs/references/2016_ISCA_BPC_Kim.pdf, docs/references/2025_arXiv_Falcon_Li.pdf
//   - HTC (Renz & Lal, CF '25): header-first split layout for high-throughput GPU codecs.
//     Ref: docs/references/2025_CF_HighThroughputCompression_Renz.pdf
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
