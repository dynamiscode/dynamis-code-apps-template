//go:build dcs496fixture

package root

// unrestrictedActivationFixture is enabled only in binaries built explicitly
// with -tags dcs496fixture for deterministic tests and disposable synthetic
// browser evidence. Never build a deployment artifact with this tag.
func unrestrictedActivationFixture() bool { return true }
