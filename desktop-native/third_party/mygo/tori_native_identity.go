package mygo

// NativePackageIdentity reports OS-provided bundle/executable metadata only.
// It never falls back to linker-injected strings or inferred package IDs.
// This is identity information, not an OS signature or install-ownership proof.
func (a *Application) NativePackageIdentity() (name, version, identifier string, ok bool) {
	info, ok := bundleInfo()
	if !ok {
		return "", "", "", false
	}
	return info.Name, info.Version, info.Identifier, true
}
