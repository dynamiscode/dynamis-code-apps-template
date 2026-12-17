//go:build !dcs496fixture

package root

// unrestrictedActivationFixture reports whether this build may treat DCS-496
// catalog entries as fixture-approved. Production builds always return false;
// real-user activation requires a reviewed server acceptance entry and DCS-504
// recovery evidence.
func unrestrictedActivationFixture() bool { return false }
