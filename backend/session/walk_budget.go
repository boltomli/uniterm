package session

import (
	"fmt"

	"github.com/ys-ll/uniterm/backend/utils"
)

// Recursive remote-directory walks (size scans before a transfer, recursive
// delete/mkdir helpers) run against a listing the remote endpoint controls:
// depth, entry count and every name. Without a budget one hostile or broken
// server makes the backend walk forever before the first byte moves, or grow
// its slice of the tree without bound (F-7d3ffd8605, F-1891c98281,
// F-6e2c59c929, F-788caa935a).
const (
	// maxRemoteWalkDepth bounds nesting. Real trees stay far below this.
	maxRemoteWalkDepth = 64
	// maxRemoteWalkEntries bounds the total entries one walk visits.
	maxRemoteWalkEntries = 200_000
)

// walkBudget counts the entries one walk has visited.
type walkBudget struct {
	entries int
}

// spend counts n more entries and fails once the budget is gone.
func (b *walkBudget) spend(n int) error {
	b.entries += n
	if b.entries > maxRemoteWalkEntries {
		return fmt.Errorf("remote directory is too large to walk (%d entries; limit %d)", b.entries, maxRemoteWalkEntries)
	}
	return nil
}

// checkWalkDepth fails when the walk nests deeper than the limit.
func checkWalkDepth(depth int) error {
	if depth > maxRemoteWalkDepth {
		return fmt.Errorf("remote directory nests deeper than %d levels", maxRemoteWalkDepth)
	}
	return nil
}

// checkWalkChildName refuses a listing entry that is not a plain single path
// component before it is joined onto the walked directory: a name like "x/.."
// would otherwise resolve back to the same directory and re-walk it.
func checkWalkChildName(name string) error {
	return utils.SafeRemoteName(name)
}
