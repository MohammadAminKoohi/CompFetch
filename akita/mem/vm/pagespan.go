package vm

// OverlapsSource uses the immutable reserved source span, never a lookup of
// whichever allocation might later reuse that PA. Admission validates token
// alignment/size. Subtraction avoids address+size overflow in delayed packets.
func (k MigrationToken) OverlapsSource(address, bytes uint64) bool {
	return address >= k.SourcePA && address-k.SourcePA < k.PageBytes ||
		address < k.SourcePA && k.SourcePA-address < bytes
}
