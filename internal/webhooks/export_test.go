package webhooks

func (d *Dispatcher) SetMaxRetries(n int) {
	if n >= 0 {
		d.maxRetries = n
	}
}
