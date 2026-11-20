package rob

// This ROB retains virtual requests only; the downstream native AT is the
// physical producer. Global cut uses the existing closed shadow/replay state.
func (b *ReorderBuffer) MigrationProducerClosed() bool { return b.isFlushing }
