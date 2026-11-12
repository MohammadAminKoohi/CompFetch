package sim

// DirectPortIngressIdle proves that no previously sent message remains in the
// receiver or its incoming direct transport. The caller must first close the
// producers. Opposite-direction responses need not retire for a discard/retry.
// Unknown transports fail closed.
func DirectPortIngressIdle(port Port) bool {
	p, ok := port.(*LimitNumMsgPort)
	if !ok || p.Peek() != nil {
		return false
	}
	c, ok := p.conn.(*DirectConnection)
	if !ok {
		return false
	}
	c.Lock()
	defer c.Unlock()
	for _, e := range c.ends {
		for _, m := range e.buf {
			if m.Meta().Dst == port {
				return false
			}
		}
	}
	return true
}

// DirectPortIdle inspects receive queues and all queued sends on the existing
// local direct connection. It is conservative for unsupported transports. Used
// only after global producer closure, on the serial engine; not a fence itself.
func DirectPortIdle(port Port) bool {
	p, ok := port.(*LimitNumMsgPort)
	if !ok || p.Peek() != nil {
		return false
	}
	c, ok := p.conn.(*DirectConnection)
	if !ok {
		return false
	}
	c.Lock()
	defer c.Unlock()
	for _, e := range c.ends {
		if len(e.buf) != 0 {
			return false
		}
	}
	return true
}

// BufferedSenderIdle reads the existing pending-send buffer without clearing it.
func BufferedSenderIdle(sender BufferedSender) bool {
	s, ok := sender.(*bufferedSenderImpl)
	return ok && s.buffer.Size() == 0
}

// DirectPortTrafficIdle inspects this endpoint's receive queue and every queued
// direct transfer whose source OR destination is this endpoint. Unlike the
// global DirectPortIdle, unrelated endpoints on a shared bus may stay active.
// A delivered request must still be represented by its caller's inflight parent
// until the real response; this predicate alone is not physical retirement.
func DirectPortTrafficIdle(port Port) bool {
	p, ok := port.(*LimitNumMsgPort)
	if !ok || p.Peek() != nil {
		return false
	}
	c, ok := p.conn.(*DirectConnection)
	if !ok {
		return false
	}
	c.Lock()
	defer c.Unlock()
	for _, e := range c.ends {
		for _, q := range e.buf {
			if q.Meta().Src == port || q.Meta().Dst == port {
				return false
			}
		}
	}
	return true
}
