package mem

// RetryOf returns the immediate native ancestor of a CU shadow-buffer retry.
// Retries are independent immutable send attempts of one retained logical access.
func RetryOf(req AccessReq) string {
	switch r := req.(type) {
	case *ReadReq:
		return r.RetryOf
	case *WriteReq:
		return r.RetryOf
	}
	return ""
}
