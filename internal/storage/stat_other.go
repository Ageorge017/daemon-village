//go:build !linux

package storage

import "errors"

func stat(string) (usage, error) { return usage{}, errors.New("only Linux can be measured") }

// Own is unknown on this system.
func Own() (used, total uint64, ok bool) { return 0, 0, false }
