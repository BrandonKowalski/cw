//go:build !darwin

package cli

import "io"

func holdTerminal(io.Writer) func() {
	return func() {}
}
