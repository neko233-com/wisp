//go:build !windows

package plugins

import "fmt"

// dllFactory exists so plugin folders stay portable. Shared-library plugins are
// only wired up on Windows today; other platforms still get built-ins and
// child-process plugins.
func dllFactory(path string, info Info) (func() (Processor, error), error) {
	return nil, fmt.Errorf("shared library plugins are not supported on this platform yet (%s)", info.ID)
}
