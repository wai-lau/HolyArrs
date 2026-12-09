//go:build !linux

package importer

import "os"

func dropCache(*os.File, int64, int64) {}
