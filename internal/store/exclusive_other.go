//go:build !darwin

package store

import "errors"

func renameExclusive(a, b string) error { return errors.New("exclusive session move requires macOS") }
