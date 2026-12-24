package pagemigrationcontroller

import (
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

const (
	// MaxMigrationBurstPages is the maximum number of 4 KiB pages packed into a
	// single 64 KiB fragment migration burst.
	MaxMigrationBurstPages = 16
	// DefaultMigrationWireBudgetBytes is W_max = 16,384 B (256 x 64 B PCIe flits),
	// bounding HoL queuing delay for multi-page fragment migration bursts.
	DefaultMigrationWireBudgetBytes = 16384
)

// A PageMigrationReqToPMC asks the local GPU PMC to transfer a given page
// (or 1..16 page fragment burst within W_max) from another GPU PMC.
type PageMigrationReqToPMC struct {
	Migration *vm.MigrationToken
	sim.MsgMeta
	ToReadFromPhysicalAddress uint64
	ToWriteToPhysicalAddress  uint64
	PMCPortOfRemoteGPU        sim.Port
	PageSize                  uint64
	// Optional multi-page fragment burst fields (1..16 pages).
	// When PageCount <= 1 and len(SourcePAddrs) == 0, behavior is single-page.
	PageCount       int
	SourcePAddrs    []uint64
	DestPAddrs      []uint64
	WireBudgetBytes uint64 // 0 uses PMC's MaxWireBudgetBytes (default 16,384 B)
}

// Meta returns the meta data associated with the message.
func (r *PageMigrationReqToPMC) Meta() *sim.MsgMeta {
	return &r.MsgMeta
}

// PageMigrationReqToPMCBuilder can build new PMC mgiration requests
type PageMigrationReqToPMCBuilder struct {
	sendTime             sim.VTimeInSec
	src, dst             sim.Port
	ToReadFromPhyAddress uint64
	ToWriteToPhyAddress  uint64
	PMCPortOfRemoteGPU   sim.Port
	PageSize             uint64
	PageCount            int
	SourcePAddrs         []uint64
	DestPAddrs           []uint64
	WireBudgetBytes      uint64
}

// WithSendTime sets the send time of the request to build.:w
func (b PageMigrationReqToPMCBuilder) WithSendTime(
	t sim.VTimeInSec,
) PageMigrationReqToPMCBuilder {
	b.sendTime = t
	return b
}

// WithSrc sets the source of the request to build.
func (b PageMigrationReqToPMCBuilder) WithSrc(src sim.Port) PageMigrationReqToPMCBuilder {
	b.src = src
	return b
}

// WithDst sets the destination of the request to build.
func (b PageMigrationReqToPMCBuilder) WithDst(dst sim.Port) PageMigrationReqToPMCBuilder {
	b.dst = dst
	return b
}

// WithReadFrom sets the read address of the request to build.
func (b PageMigrationReqToPMCBuilder) WithReadFrom(toReadFromPhyAddress uint64) PageMigrationReqToPMCBuilder {
	b.ToReadFromPhyAddress = toReadFromPhyAddress
	return b
}

// WithWriteTo sets the write address of the request to build.
func (b PageMigrationReqToPMCBuilder) WithWriteTo(toWriteToPhyAddress uint64) PageMigrationReqToPMCBuilder {
	b.ToWriteToPhyAddress = toWriteToPhyAddress
	return b
}

// WithPageSize sets the page size.
func (b PageMigrationReqToPMCBuilder) WithPageSize(pageSize uint64) PageMigrationReqToPMCBuilder {
	b.PageSize = pageSize
	return b
}

// WithPMCPortOfRemoteGPU sets the remote PMC port.
func (b PageMigrationReqToPMCBuilder) WithPMCPortOfRemoteGPU(
	pmcPortOfRemoteGPU sim.Port,
) PageMigrationReqToPMCBuilder {
	b.PMCPortOfRemoteGPU = pmcPortOfRemoteGPU
	return b
}

// WithPageCount sets the number of pages in a multi-page fragment burst (1..16).
func (b PageMigrationReqToPMCBuilder) WithPageCount(pageCount int) PageMigrationReqToPMCBuilder {
	b.PageCount = pageCount
	return b
}

// WithSourcePAddrs sets explicit per-page source physical addresses for a multi-page burst.
func (b PageMigrationReqToPMCBuilder) WithSourcePAddrs(addrs []uint64) PageMigrationReqToPMCBuilder {
	if addrs == nil {
		b.SourcePAddrs = nil
		return b
	}
	cp := make([]uint64, len(addrs))
	copy(cp, addrs)
	b.SourcePAddrs = cp
	return b
}

// WithDestPAddrs sets explicit per-page destination physical addresses for a multi-page burst.
func (b PageMigrationReqToPMCBuilder) WithDestPAddrs(addrs []uint64) PageMigrationReqToPMCBuilder {
	if addrs == nil {
		b.DestPAddrs = nil
		return b
	}
	cp := make([]uint64, len(addrs))
	copy(cp, addrs)
	b.DestPAddrs = cp
	return b
}

// WithWireBudgetBytes sets the W_max wire budget (in bytes) for this migration request.
func (b PageMigrationReqToPMCBuilder) WithWireBudgetBytes(bytes uint64) PageMigrationReqToPMCBuilder {
	b.WireBudgetBytes = bytes
	return b
}

// Build creats a new PageMigrationReqToPMC
func (b PageMigrationReqToPMCBuilder) Build() *PageMigrationReqToPMC {
	r := &PageMigrationReqToPMC{}
	r.ID = sim.GetIDGenerator().Generate()
	r.Src = b.src
	r.Dst = b.dst
	r.SendTime = b.sendTime
	r.ToReadFromPhysicalAddress = b.ToReadFromPhyAddress
	r.ToWriteToPhysicalAddress = b.ToWriteToPhyAddress
	r.PageSize = b.PageSize
	r.PMCPortOfRemoteGPU = b.PMCPortOfRemoteGPU
	r.PageCount = b.PageCount
	if b.SourcePAddrs != nil {
		r.SourcePAddrs = make([]uint64, len(b.SourcePAddrs))
		copy(r.SourcePAddrs, b.SourcePAddrs)
	}
	if b.DestPAddrs != nil {
		r.DestPAddrs = make([]uint64, len(b.DestPAddrs))
		copy(r.DestPAddrs, b.DestPAddrs)
	}
	r.WireBudgetBytes = b.WireBudgetBytes
	return r
}

// A PageMigrationRspFromPMC notifies the PMC controlling device of page transfer completion
type PageMigrationRspFromPMC struct {
	Migration *vm.MigrationToken
	RespondTo string
	Bytes     uint64
	Failure   string
	sim.MsgMeta
}

// Meta returns the meta data associated with the message.
func (r *PageMigrationRspFromPMC) Meta() *sim.MsgMeta {
	return &r.MsgMeta
}

// PageMigrationRspFromPMCBuilder can build new PMC migration responses
type PageMigrationRspFromPMCBuilder struct {
	sendTime sim.VTimeInSec
	src, dst sim.Port
}

// WithSendTime sets the send time of the request to build.:w
func (b PageMigrationRspFromPMCBuilder) WithSendTime(
	t sim.VTimeInSec,
) PageMigrationRspFromPMCBuilder {
	b.sendTime = t
	return b
}

// WithSrc sets the source of the request to build.
func (b PageMigrationRspFromPMCBuilder) WithSrc(src sim.Port) PageMigrationRspFromPMCBuilder {
	b.src = src
	return b
}

// WithDst sets the destination of the request to build.
func (b PageMigrationRspFromPMCBuilder) WithDst(dst sim.Port) PageMigrationRspFromPMCBuilder {
	b.dst = dst
	return b
}

// Build creats a new PageMigrationReqToPMC
func (b PageMigrationRspFromPMCBuilder) Build() *PageMigrationRspFromPMC {
	r := &PageMigrationRspFromPMC{}
	r.ID = sim.GetIDGenerator().Generate()
	r.Src = b.src
	r.Dst = b.dst
	r.SendTime = b.sendTime

	return r
}

// A DataPullReq asks remote PMC that holds the page for a page
type DataPullReq struct {
	Migration *vm.MigrationToken // native lifetime; validated before a source read
	sim.MsgMeta
	ToReadFromPhyAddress uint64
	DataTransferSize     uint64
	Compressed           bool
}

// Meta returns the meta data associated with the message.
func (r *DataPullReq) Meta() *sim.MsgMeta {
	return &r.MsgMeta
}

// DataPullReqBuilder can build new Data pull reqs
type DataPullReqBuilder struct {
	sendTime             sim.VTimeInSec
	src, dst             sim.Port
	ToReadFromPhyAddress uint64
	DataTransferSize     uint64
	Compressed           bool
}

// WithSendTime sets the send time of the request to build.:w
func (b DataPullReqBuilder) WithSendTime(
	t sim.VTimeInSec,
) DataPullReqBuilder {
	b.sendTime = t
	return b
}

// WithSrc sets the source of the request to build.
func (b DataPullReqBuilder) WithSrc(src sim.Port) DataPullReqBuilder {
	b.src = src
	return b
}

// WithDst sets the destination of the request to build.
func (b DataPullReqBuilder) WithDst(dst sim.Port) DataPullReqBuilder {
	b.dst = dst
	return b
}

// WithReadFromPhyAddress sets the read address of the request to build.
func (b DataPullReqBuilder) WithReadFromPhyAddress(toReadFromPhyAddress uint64) DataPullReqBuilder {
	b.ToReadFromPhyAddress = toReadFromPhyAddress
	return b
}

// WithDataTransferSize sets the data transfer size of the request to build.
func (b DataPullReqBuilder) WithDataTransferSize(dataTransferSize uint64) DataPullReqBuilder {
	b.DataTransferSize = dataTransferSize
	return b
}

// WithCompressed sets whether compression is requested for the data pull.
func (b DataPullReqBuilder) WithCompressed(compressed bool) DataPullReqBuilder {
	b.Compressed = compressed
	return b
}

// Build creats a new DataPullReq
func (b DataPullReqBuilder) Build() *DataPullReq {
	r := &DataPullReq{}
	r.ID = sim.GetIDGenerator().Generate()
	r.Src = b.src
	r.Dst = b.dst
	r.SendTime = b.sendTime
	r.ToReadFromPhyAddress = b.ToReadFromPhyAddress
	r.DataTransferSize = b.DataTransferSize
	r.Compressed = b.Compressed
	r.TrafficBytes = 20

	return r
}

// A DataPullRsp returns requested data
type DataPullRsp struct {
	Migration *vm.MigrationToken
	sim.MsgMeta
	Data         []byte
	Compressed   bool
	OriginalSize int
	Codec        string
	Checksum     uint32
}

// Meta returns the meta data associated with the message.
func (r *DataPullRsp) Meta() *sim.MsgMeta {
	return &r.MsgMeta
}

// DataPullRspBuilder can build new Data pull rsps
type DataPullRspBuilder struct {
	sendTime     sim.VTimeInSec
	src, dst     sim.Port
	Data         []byte
	Compressed   bool
	OriginalSize int
	Codec        string
	Checksum     uint32
}

// WithSendTime sets the send time of the request to build
func (b DataPullRspBuilder) WithSendTime(
	t sim.VTimeInSec,
) DataPullRspBuilder {
	b.sendTime = t
	return b
}

// WithSrc sets the source of the request to build.
func (b DataPullRspBuilder) WithSrc(src sim.Port) DataPullRspBuilder {
	b.src = src
	return b
}

// WithDst sets the destination of the request to build.
func (b DataPullRspBuilder) WithDst(dst sim.Port) DataPullRspBuilder {
	b.dst = dst
	return b
}

// WithData sets the data to build
func (b DataPullRspBuilder) WithData(Data []byte) DataPullRspBuilder {
	b.Data = Data
	return b
}

// WithCompressed sets whether the response data is compressed
func (b DataPullRspBuilder) WithCompressed(compressed bool) DataPullRspBuilder {
	b.Compressed = compressed
	return b
}

// WithOriginalSize sets uncompressed original size
func (b DataPullRspBuilder) WithOriginalSize(size int) DataPullRspBuilder {
	b.OriginalSize = size
	return b
}

// WithCodec sets codec name used
func (b DataPullRspBuilder) WithCodec(codec string) DataPullRspBuilder {
	b.Codec = codec
	return b
}

// WithChecksum sets CRC checksum
func (b DataPullRspBuilder) WithChecksum(checksum uint32) DataPullRspBuilder {
	b.Checksum = checksum
	return b
}

// Build creats a new DataPullRsp
func (b DataPullRspBuilder) Build() *DataPullRsp {
	r := &DataPullRsp{}
	r.ID = sim.GetIDGenerator().Generate()
	r.Src = b.src
	r.Dst = b.dst
	r.SendTime = b.sendTime
	r.Data = b.Data
	r.Compressed = b.Compressed
	r.OriginalSize = b.OriginalSize
	r.Codec = b.Codec
	r.Checksum = b.Checksum
	if r.Compressed {
		r.TrafficBytes = len(r.Data) + 16 + 4
	} else {
		r.TrafficBytes = len(r.Data) + 16
	}

	return r
}
