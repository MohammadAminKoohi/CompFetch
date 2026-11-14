package sim

// DirectPortMatchingIdle inspects matching traffic without dequeuing it or
// changing timing/order. Callers must join addressless responses to their actual
// parents. Unsupported buffers/transports fail closed. Unrelated bus endpoints
// and unrelated messages may stay active; this is an inspection, not a fence.
func DirectPortMatchingIdle(port Port, matches func(Msg) bool) bool {
	p, ok := port.(*LimitNumMsgPort)
	if !ok || !PortMessagesIdle(port, matches) {
		return false
	}
	c, ok := p.conn.(*DirectConnection)
	if !ok {
		return false
	}
	c.Lock()
	defer c.Unlock()
	for _, endpoint := range c.ends {
		for _, msg := range endpoint.buf {
			if (msg.Meta().Src == port || msg.Meta().Dst == port) && matches(msg) {
				return false
			}
		}
	}
	return true
}

// PortMessagesIdle inspects only received messages. For a NoC endpoint the
// caller must additionally retain accepted remote parents through responses;
// this does not claim that an empty receiver proves an empty network.
func PortMessagesIdle(port Port, matches func(Msg) bool) bool {
	p, ok := port.(*LimitNumMsgPort)
	if !ok || matches == nil {
		return false
	}
	p.bufLock.RLock()
	b, ok := p.buf.(*bufferImpl)
	if !ok {
		p.bufLock.RUnlock()
		return false
	}
	for _, item := range b.elements {
		if matches(item.(Msg)) {
			p.bufLock.RUnlock()
			return false
		}
	}
	p.bufLock.RUnlock()
	return true
}
