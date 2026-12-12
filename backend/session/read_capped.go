package session

import (
	"fmt"
	"io"
)

// readAllCapped reads r into memory and refuses anything larger than limit.
//
// Every remote GetContent path materializes a whole remote file in the backend
// process, and the size is chosen by the remote endpoint (threat-model P1). An
// unbounded io.ReadAll therefore lets one hostile or broken server exhaust the
// local backend, which also holds every live session. The limit matches the
// local/WSL editor cap (maxEditorFileBytes); callers that need a bigger file
// use the download path, which streams to disk.
func readAllCapped(r io.Reader, limit int64, what string) ([]byte, error) {
	if limit <= 0 {
		limit = maxEditorFileBytes
	}
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s is too large to open (limit %d bytes) — download it instead", what, limit)
	}
	return data, nil
}
