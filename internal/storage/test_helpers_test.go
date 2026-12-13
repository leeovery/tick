package storage

import (
	"os"
	"time"

	"github.com/leeovery/tick/internal/task"
)

// WithLockTimeout sets the lock acquisition timeout.
func WithLockTimeout(d time.Duration) StoreOption {
	return func(s *Store) {
		s.lockTimeout = d
	}
}

// WriteJSONL writes tasks to a JSONL file as the store writes it.
func WriteJSONL(path string, tasks []task.Task) error {
	data, err := MarshalJSONL(tasks)
	if err != nil {
		return err
	}
	return writeAtomic(path, data)
}

// ReadJSONL reads tasks from a JSONL file as the store reads it. A missing
// file is an error.
func ReadJSONL(path string) ([]task.Task, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseJSONL(data)
}
