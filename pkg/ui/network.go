//go:build darwin || linux || windows

package ui

import (
	"context"
	"fmt"
	"github.com/altenwald/backlog/pkg/network"
	"strings"
	"time"
)

func (b *preview) enqueue(ctx context.Context, fn func()) {
	select {
	case b.events <- fn:
		b.gpu.RequestRedraw()
	case <-ctx.Done():
	}
}
func (b *preview) configureNetwork(ctx context.Context) {
	h, ok := b.store.(*network.Hub)
	if !ok {
		return
	}
	h.Service.OnPair = func(req network.PairRequest) {
		b.enqueue(ctx, func() {
			b.confirm("Connect with "+req.Name+" ("+req.Address+")?", func() error { req.Approve(true); return nil })
			b.editor.cancel = func() { req.Approve(false) }
		})
	}
	h.Service.OnOTP = func(name, otp string) {
		b.enqueue(ctx, func() {
			b.openForm("Pairing code for "+name, []editField{{"Code (expires in two minutes)", otp, false}}, func([]editField) error { return nil })
		})
	}
}
func (b *preview) showNetwork() {
	h, ok := b.store.(*network.Hub)
	if !ok {
		b.status = "Network service is unavailable in this preview."
		return
	}
	var names []string
	for _, peer := range h.Peers() {
		names = append(names, peer.Name+" — "+peer.Address)
	}
	b.openForm("Connect to a computer", []editField{{"Available computers", strings.Join(names, "\n"), true}, {"Address (host:port)", "", false}}, func(fields []editField) error {
		address := strings.TrimSpace(fields[1].value)
		if address == "" {
			return fmt.Errorf("Enter an address")
		}
		peer := network.Peer{Name: address, Address: address}
		for _, p := range h.Peers() {
			if p.Address == address {
				peer = p
				break
			}
		}
		b.status = "Waiting for approval on " + peer.Name
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			err := h.Connect(ctx, peer, func(ctx context.Context) (string, error) {
				result := make(chan string, 1)
				b.enqueue(ctx, func() {
					b.openForm("Pair with "+peer.Name, []editField{{"Code from the other computer", "", false}}, func(f []editField) error {
						select {
						case result <- f[0].value:
						default:
						}
						return nil
					})
					b.editor.cancel = cancel
				})
				select {
				case code := <-result:
					return code, nil
				case <-ctx.Done():
					return "", ctx.Err()
				}
			})
			b.enqueue(ctx, func() {
				if b.report(err) {
					b.refreshData()
					b.status = "Connected to " + peer.Name
				}
				b.dirty = true
			})
		}()
		return nil
	})
}
