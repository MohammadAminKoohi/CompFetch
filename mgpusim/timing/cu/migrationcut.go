package cu

// MigrationProducerClosed inspects the existing global shadow/replay pause.
func (cu *ComputeUnit) MigrationProducerClosed() bool { return cu.isPaused }
