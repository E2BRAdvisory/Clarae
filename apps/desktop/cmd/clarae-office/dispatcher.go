package main

import (
	"clarae/apps/desktop/internal/officeapi"
	"clarae/apps/desktop/internal/rpc"
)

// newDispatcher exposes the services of the office module, and only those.
func newDispatcher(o *officeapi.Office) (*rpc.Dispatcher, error) {
	d := rpc.New()
	for _, s := range officeapi.Services(o) {
		if err := d.Register(s); err != nil {
			return nil, err
		}
	}
	return d, nil
}
