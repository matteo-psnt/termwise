package provider

import (
	"errors"
	"fmt"
	"net"

	"github.com/matteo-psnt/termwise/internal/cliname"
)

// Explain is MapError for a call to the named provider: when the key, the
// model or the connection is at fault, the reason says which and what to do.
func Explain(name, modelID string, err error) error {
	err = MapError(err)
	var pe *Error
	info, ok := Lookup(name)
	if !ok || !errors.As(err, &pe) {
		return err
	}
	switch {
	case pe.Kind == ErrAuth && !info.LoginOnly: // login providers say how to sign in again
		return NewError(pe.Kind, fmt.Sprintf("%s rejected the API key. Run `%s config` to update it.", info.DisplayName, cliname.Name()), pe.Err)
	case pe.Kind == ErrModelNotFound && modelID != "":
		return NewError(pe.Kind, fmt.Sprintf("%s has no model %q. Run `%s config model list` to see what it has.", info.DisplayName, modelID, cliname.Name()), pe.Err)
	}
	if cause := connectionError(err); cause != nil {
		next := "Check your network connection."
		if info.NoAuth {
			next = "Is it running?"
		}
		return NewError(pe.Kind, fmt.Sprintf("Can't reach %s: %v. %s", info.DisplayName, cause, next), pe.Err)
	}
	return err
}

// connectionError returns the part of err that says why no server answered,
// or nil when one did.
func connectionError(err error) error {
	var dns *net.DNSError
	var op *net.OpError
	errors.As(err, &dns)
	errors.As(err, &op)
	switch {
	case dns != nil:
		return dns
	case op != nil:
		return op
	}
	return nil
}
