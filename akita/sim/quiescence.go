package sim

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
