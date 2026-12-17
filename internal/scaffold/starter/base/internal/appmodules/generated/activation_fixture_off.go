//go:build !dcs496fixture

package generated

// unrestrictedActivationFixture stays false in production builds; real-user
// exception activation requires reviewed server acceptance and DCS-504 evidence.
func unrestrictedActivationFixture() bool { return false }
