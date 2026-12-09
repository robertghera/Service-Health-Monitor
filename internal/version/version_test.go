package version

import "testing"

func TestCommitIsShortSHA(t *testing.T) {
	saved := Commit
	defer func() { Commit = saved }()

	Commit = "867e68d763f7f12ef20730bbb1dcbfd4b1d6bee0"
	if got := Current().Commit; got != "867e68d" {
		t.Errorf("Commit = %q, want 867e68d", got)
	}
}
