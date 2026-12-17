package util

import (
	"errors"
	"flag"
	"os"
	"strings"

	"github.com/alvarorichard/Goanime/v2/internal/downloads"
)

// DownloadLibrary is shared by the CLI, the picker and all path builders.
// An explicit -o stays in force even if the saved preference changes.
var DownloadLibrary *downloads.Library

var ErrLibraryRequested = errors.New("download library command requested")

type LibraryRequest struct {
	Browse, List, Reset bool
	Set                 string
}

var GlobalLibraryRequest LibraryRequest

func (r LibraryRequest) requested(fs *flag.FlagSet, otherAction bool) (bool, error) {
	var invalid, override bool
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "o", "download-dir":
			override = true
			invalid = invalid || strings.TrimSpace(f.Value.String()) == ""
		case "set-download-dir":
			invalid = invalid || strings.TrimSpace(r.Set) == ""
		}
	})
	if invalid {
		return false, errors.New("provide a download directory")
	}

	n := 0
	for _, enabled := range []bool{r.Browse, r.List, r.Reset, r.Set != ""} {
		if enabled {
			n++
		}
	}
	if n > 1 {
		return false, errors.New("choose one of --downloads, --list-downloads, --set-download-dir or --reset-download-dir")
	}
	if n == 1 && (otherAction || fs.NArg() > 0 || (override && (r.Reset || r.Set != ""))) {
		return false, errors.New("run the downloads command separately from other actions")
	}
	return n == 1, nil
}

// EnsureDownloadDir checks the destination before creating any parent folders.
// A disconnected volume should not be silently recreated on the system disk.
func EnsureDownloadDir(dir string) error {
	if DownloadLibrary != nil {
		if _, err := DownloadLibrary.MediaDir(dir); err != nil {
			return err
		}
	}
	return os.MkdirAll(dir, 0o700)
}
