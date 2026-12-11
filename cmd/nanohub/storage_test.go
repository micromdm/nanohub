package main

import (
	"testing"

	"github.com/micromdm/nanolib/log"
)

func TestMySQLMDMOptions(t *testing.T) {
	for _, tc := range []struct {
		options string
		n       int
		err     bool
	}{
		{"", 0, false},
		{"delete_completed_commands=1", 1, false},
		{"delete_completed_commands=0", 0, false},
		{"delete_completed_commands=yes", 0, true},
		{"delete_completed_commands", 0, true},
		{"delete=1", 0, true},
		{"delete_completed_commands=1,bogus=1", 0, true},
	} {
		t.Run(tc.options, func(t *testing.T) {
			opts, err := mysqlMDMOptions(tc.options, log.NopLogger)
			if tc.err {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if have, want := len(opts), tc.n; have != want {
				t.Errorf("options: have %d, want %d", have, want)
			}
		})
	}
}

func TestNewStoreOptionsNotSupported(t *testing.T) {
	for _, storage := range []string{"file", "inmem"} {
		dsn := t.TempDir()
		if _, _, _, err := NewStore(storage, dsn, "delete_completed_commands=1", log.NopLogger); err != ErrOptionsNotSupported {
			t.Errorf("%s: have %v, want %v", storage, err, ErrOptionsNotSupported)
		}
	}
}
