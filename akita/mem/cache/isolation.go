package cache

import "github.com/sarchlab/akita/v3/mem/vm"

// DirectoryEmpty is a correctness inspection after the native complete flush,
// not a replacement for dirty-write acknowledgments or physical queue drain.
func DirectoryEmpty(d Directory) bool {
	for _, set := range d.GetSets() {
		for _, b := range set.Blocks {
			if b.IsValid || b.IsDirty || b.IsLocked || b.ReadCount != 0 {
				return false
			}
		}
	}
	return true
}

func AddressInPage(address, base, bytes uint64) bool {
	return address >= base && address-base < bytes
}

// PageDataAbsent permits an invalid reserved line for a post-cut logical miss.
// Such a miss cannot fill before the native-bound downstream AT reopens A.
func PageDataAbsent(d Directory, pid vm.PID, base, bytes uint64) bool {
	for _, set := range d.GetSets() {
		for _, b := range set.Blocks {
			if b.PID == pid && AddressInPage(b.Tag, base, bytes) && (b.IsValid || b.IsDirty) {
				return false
			}
		}
	}
	return true
}
