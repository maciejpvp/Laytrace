package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/png"
	"io"
	"math"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/chromedp"

	"laytrace/internal/fileio"
	"laytrace/internal/render"
)

type SnapshotOptions struct {
	View, Workflow, Theme, Size string
}

const maxDimension = 4096

var sizePattern = regexp.MustCompile(`^([0-9]{3,4})x([0-9]{3,4})$`)

func (a *App) Snapshot(ctx context.Context, input, output string, options SnapshotOptions) (string, error) {
	if options.Theme != "dark" && options.Theme != "light" {
		return "", errors.New("--theme must be light or dark")
	}
	var width, height int
	if options.Size != "" {
		if match := sizePattern.FindStringSubmatch(options.Size); match != nil {
			width, _ = strconv.Atoi(match[1])
			height, _ = strconv.Atoi(match[2])
		}
		if min(width, height) < 240 || max(width, height) > maxDimension {
			return "", errors.New("--size must be WIDTHxHEIGHT with each dimension between 240 and 4096")
		}
	}
	doc, err := readDiagram(input, output, true)
	if err != nil {
		return "", err
	}
	if options.View != "" && options.Workflow != "" {
		return "", errors.New("choose --workflow or --view")
	}
	fragment := ""
	view := "overview"
	if options.Workflow != "" {
		var ids []string
		for _, w := range doc.Workflows {
			if doc.V2 == nil || w.Change == nil || *w.Change != "deleted" {
				ids = append(ids, w.ID)
			}
		}
		if !slices.Contains(ids, options.Workflow) {
			if len(ids) == 0 {
				return "", errors.New("unknown workflow: this diagram has no workflows")
			}
			return "", fmt.Errorf("unknown workflow; available IDs: %s", strings.Join(ids, ", "))
		}
		view = options.Workflow
		fragment = "workflow=" + view
	} else if options.View != "" || doc.V2 != nil {
		view = options.View
		if view == "" {
			view = doc.V2.DefaultView
		}
		if !slices.Contains(doc.Selectors(), view) {
			return "", errors.New("unknown --view selector for this diagram")
		}
		if doc.V2 != nil || view != "view:overview" {
			fragment = "view=" + view
		}
	}
	page, cleanup, err := fileio.CreateScratch("laytrace-snapshot-*.html")
	if err != nil {
		return "", err
	}
	defer cleanup()
	if err := render.Diagram(page, doc); err != nil {
		return "", err
	}
	if err := page.Close(); err != nil {
		return "", err
	}
	path, err := filepath.Abs(page.Name())
	if err != nil {
		return "", err
	}
	target := url.URL{
		Scheme:   "file",
		Path:     "/" + strings.TrimPrefix(filepath.ToSlash(path), "/"),
		RawQuery: "export=" + options.Theme,
		Fragment: fragment,
	}
	if width > 0 {
		target.RawQuery += fmt.Sprintf("&aspect=%.6f", float64(width)/float64(height))
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	image, err := capture(ctx, target.String(), width, height)
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, chromedp.ErrPollingTimeout) {
		return "", errors.New("snapshot timed out waiting for the browser or diagram layout")
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", fmt.Errorf("snapshot %s: %w", view, err)
	}
	return view, fileio.WriteAtomic(output, func(w io.Writer) error { _, err := w.Write(image); return err })
}

func capture(ctx context.Context, target string, width, height int) ([]byte, error) {
	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.Flag("host-resolver-rules", "MAP * ~NOTFOUND"),
		chromedp.Flag("no-sandbox", false), chromedp.Flag("disable-component-update", true))
	browser := os.Getenv("LAYTRACE_BROWSER")
	if browser == "" {
		for _, candidate := range []string{
			"chromium", "chromium-browser", "google-chrome", "chrome", "msedge", "brave-browser",
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
			"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
		} {
			if path, err := exec.LookPath(candidate); err == nil {
				browser = path
				break
			}
		}
	}
	if browser != "" {
		if _, err := exec.LookPath(browser); err != nil {
			return nil, errors.New("cannot find Chromium executable specified by LAYTRACE_BROWSER")
		}
		opts = append(opts, chromedp.ExecPath(browser))
	}
	alloc, release := chromedp.NewExecAllocator(ctx, opts...)
	defer release()
	tab, closeTab := chromedp.NewContext(alloc)
	defer closeTab()
	if err := chromedp.Do(tab, chromedp.EmulateViewport(1280, 800), chromedp.Navigate(target)); err != nil {
		return nil, fmt.Errorf("cannot start Chromium or open viewer; install Chrome or set LAYTRACE_BROWSER: %w", err)
	}
	bounds, err := chromedp.Run(tab, chromedp.Poll[[]int]("window.laytraceExport"))
	if err != nil {
		return nil, err
	}
	if len(bounds) != 2 || min(bounds[0], bounds[1]) <= 0 {
		return nil, errors.New("cannot lay out diagram")
	}
	if width == 0 {
		scale := min(1.5, float64(maxDimension)/float64(max(bounds[0], bounds[1])))
		width = max(1, int(math.Round(float64(bounds[0])*scale)))
		height = max(1, int(math.Round(float64(bounds[1])*scale)))
	}
	if err := chromedp.Do(tab, chromedp.EmulateViewport(int64(width), int64(height)),
		chromedp.Poll[chromedp.Void](fmt.Sprintf("document.documentElement.dataset.viewport === '%dx%d'", width, height))); err != nil {
		return nil, err
	}
	data, err := chromedp.Run(tab, chromedp.CaptureScreenshot())
	if err != nil {
		return nil, err
	}
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width != width || config.Height != height {
		return nil, errors.New("invalid PNG or unexpected dimensions")
	}
	if _, err := png.Decode(bytes.NewReader(data)); err != nil {
		return nil, fmt.Errorf("invalid PNG: %w", err)
	}
	return data, nil
}
