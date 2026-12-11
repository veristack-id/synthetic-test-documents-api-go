// Package exutil holds the small helpers the examples share: loading .env, building a
// client, resolving sample images and printing results.
package exutil

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/veristack-id/synthetic-test-documents-api-go/veristack"
)

// Root returns the repository root (the folder with go.mod), so the examples work from
// any directory.
func Root() string {
	dir, err := os.Getwd()
	if err != nil {
		return "."
	}
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			return d
		}
		if filepath.Dir(d) == d {
			return dir
		}
	}
}

// SamplesDir is the folder with the sample images.
func SamplesDir() string {
	if d := os.Getenv("VERISTACK_SAMPLES_DIR"); d != "" {
		return d
	}
	return filepath.Join(Root(), "samples")
}

// OutDir is the folder examples write files to. It is created when needed.
func OutDir() string {
	d := filepath.Join(Root(), "out")
	_ = os.MkdirAll(d, 0o755)
	return d
}

// Client loads .env and builds a client from VERISTACK_API_KEY and VERISTACK_BASE_URL.
func Client() *veristack.Client {
	veristack.LoadDotEnv(filepath.Join(Root(), ".env"))
	key := os.Getenv("VERISTACK_API_KEY")
	if key == "" {
		Fatal("Missing VERISTACK_API_KEY. Copy .env.example to .env and add your key.")
	}
	c, err := veristack.New(key, veristack.WithBaseURL(os.Getenv("VERISTACK_BASE_URL")))
	Check(err)
	return c
}

// ImagePath resolves an image argument (a path, or a file name in samples/), falling back
// to a sample. It exits when the file does not exist.
func ImagePath(arg, fallback string) string {
	p := arg
	if p == "" {
		p = fallback
	}
	if p == "" {
		return ""
	}
	if _, err := os.Stat(p); err != nil {
		p = filepath.Join(SamplesDir(), p)
	}
	if _, err := os.Stat(p); err != nil {
		Fatal("Image not found: " + arg + fallback)
	}
	return p
}

// Image reads the image ImagePath resolves.
func Image(arg, fallback string) veristack.Image {
	img, err := veristack.ImageFromFile(ImagePath(arg, fallback))
	Check(err)
	return img
}

// Show prints a raw JSON result with long strings (base64) shortened.
func Show(label string, raw []byte) {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		fmt.Println(string(raw))
		return
	}
	out, _ := json.MarshalIndent(shorten(v), "", "  ")
	fmt.Printf("\n=== %s ===\n%s\n", label, out)
}

func shorten(v any) any {
	switch t := v.(type) {
	case string:
		if len(t) > 120 {
			return fmt.Sprintf("%s... (%d chars)", t[:40], len(t))
		}
	case map[string]any:
		for k, x := range t {
			t[k] = shorten(x)
		}
	case []any:
		for i, x := range t {
			t[i] = shorten(x)
		}
	}
	return v
}

// Check prints an API error clearly and exits, or does nothing when err is nil.
func Check(err error) {
	if err == nil {
		return
	}
	var apiErr *veristack.Error
	if errors.As(err, &apiErr) {
		code := ""
		if apiErr.Code != "" {
			code = " (" + apiErr.Code + ")"
		}
		fmt.Fprintf(os.Stderr, "\nAPI error %d%s: %s\n", apiErr.Status, code, apiErr.Error())
		if apiErr.Body != nil {
			b, _ := json.MarshalIndent(apiErr.Body, "", "  ")
			fmt.Fprintln(os.Stderr, string(b))
		}
		if apiErr.RequestID != "" {
			fmt.Fprintf(os.Stderr, "Request id: %s (quote it if you contact support)\n", apiErr.RequestID)
		}
		os.Exit(1)
	}
	Fatal(err.Error())
}

// Fatal prints a message to stderr and exits with status 1.
func Fatal(msg string) {
	fmt.Fprintln(os.Stderr, strings.TrimSpace(msg))
	os.Exit(1)
}
