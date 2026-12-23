package handlers

import (
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"

	"github.com/alvarorichard/Goanime/v2/internal/downloads"
	"github.com/alvarorichard/Goanime/v2/internal/player"
	"github.com/alvarorichard/Goanime/v2/internal/tui"
	"github.com/alvarorichard/Goanime/v2/internal/util"
)

// ConfigureDownloads wires both entry points to the same destination.
func ConfigureDownloads() error {
	lib, err := downloads.Open(util.GlobalOutputDir)
	if lib == nil {
		return err
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: %v (downloads go to %s)\n", err, lib.Destination())
	}
	util.DownloadLibrary = lib
	util.GlobalOutputDir = lib.Override
	tui.ConfigureDownloads(lib, player.LocalVideoCommand)
	return nil
}

var (
	libraryInteractive = tui.CanShowSpinner
	browseLibrary      = tui.BrowseDownloads
	scanLibrary        = downloads.Scan
)

func HandleLibraryRequest(r util.LibraryRequest, out io.Writer) error {
	lib := util.DownloadLibrary
	if r.Browse && libraryInteractive() {
		return browseLibrary()
	}
	if r.Reset || r.Set != "" {
		if err := lib.Save(r.Set); err != nil {
			return err
		}
		if lib.Env != "" {
			_, err := fmt.Fprintf(out, tui.UIText("Saved. %s is set and wins over it: %s\n", "Salvo. %s está definida e tem prioridade: %s\n"), downloads.EnvDir, lib.Env)
			return err
		}
		_, err := fmt.Fprintln(out, tui.UIText("Download destination", "Destino dos downloads"), lib.Destination())
		return err
	}
	videos, err := scanLibrary(lib.Roots())
	if _, writeErr := fmt.Fprintln(out, tui.UIText("Download destination", "Destino dos downloads"), lib.Destination()); writeErr != nil {
		return writeErr
	}
	var total int64
	for _, v := range videos {
		total += v.Size
		path := strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return ' '
			}
			return r
		}, v.Path)
		if _, writeErr := fmt.Fprintf(out, "%s  %10s  %s\n", v.Modified.Format("2006-01-02"), tui.FormatBytes(v.Size), path); writeErr != nil {
			return writeErr
		}
	}
	summary := tui.UIText("%d videos, %s\n", "%d vídeos, %s\n")
	if len(videos) == 1 {
		summary = tui.UIText("%d video, %s\n", "%d vídeo, %s\n")
	}
	_, writeErr := fmt.Fprintf(out, summary, len(videos), tui.FormatBytes(total))
	if err != nil {
		return err
	}
	return writeErr
}
