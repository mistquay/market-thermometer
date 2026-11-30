package web

import "testing"

func TestIntradayPoolRejectsBorrowAfterClose(t *testing.T) {
	p := newTDXIntradayPool()
	p.close()
	p.close()
	if client, err := p.borrow(); client != nil || err == nil {
		t.Fatalf("closed pool accepted borrow: %v %v", client, err)
	}
}
