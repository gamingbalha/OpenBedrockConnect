package web

import "os"

func fileUID(os.FileInfo) int { return -1 }

// FileOwner is not meaningful on Windows (development only).
func FileOwner(string) (uid, gid int, err error) { return -1, -1, nil }
