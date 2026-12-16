//go:build windows

package main

import "io/fs"

func ownedByRoot(fs.FileInfo) bool { return false }

func ownedByMe(fs.FileInfo) bool { return true }
