//go:build !windows

package main

// runUI: the native window is Windows only. On other systems AdhamGet keeps
// running as the download engine plus the local API the browser extension uses.
func runUI(m *Manager) {
	logWarn("the AdhamGet window is Windows only; the engine and the local API on port %d work on this system", Port)
	select {}
}
