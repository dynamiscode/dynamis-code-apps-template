package files

import "testing"

func TestS3ReconciliationSupported(t *testing.T) {
	cases := []struct {
		name  string
		store ObjectStore
		want  bool
	}{
		{"nil", nil, false},
		{"local", &localStore{}, false},
		{"s3 unproven", &s3Store{}, false},
		{"s3 partial", &s3Store{confirmedPutSemantics: true}, false},
		{"s3 proven", &s3Store{confirmedPutSemantics: true, versionedSnapshots: true}, true},
	}
	for _, tc := range cases {
		if got := (&Service{store: tc.store}).S3ReconciliationSupported(); got != tc.want {
			t.Errorf("%s: S3ReconciliationSupported() = %t, want %t", tc.name, got, tc.want)
		}
	}
}
