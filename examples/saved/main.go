// Your saved synthetic documents and balance (free).
//
// Usage:
//
//	go run ./examples/saved                 list + balance
//	go run ./examples/saved -get 12         field values it was generated from
//	go run ./examples/saved -image 12       save the image to out/saved-12.jpg
//	go run ./examples/saved -delete 12
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/veristack-id/synthetic-test-documents-api-go/internal/exutil"
)

func main() {
	get := flag.Int("get", 0, "show a saved document's field values")
	image := flag.Int("image", 0, "save a saved document's image")
	del := flag.Int("delete", 0, "delete a saved document")
	flag.Parse()
	vs := exutil.Client()
	ctx := context.Background()

	switch {
	case *get > 0:
		res, err := vs.GetSaved(ctx, *get)
		exutil.Check(err)
		exutil.Show(fmt.Sprintf("GET /synthetic/saved/%d", *get), res.Raw)
	case *image > 0:
		data, err := vs.SavedImage(ctx, *image)
		exutil.Check(err)
		path := filepath.Join(exutil.OutDir(), fmt.Sprintf("saved-%d.jpg", *image))
		exutil.Check(os.WriteFile(path, data, 0o644))
		fmt.Println("Saved to", path)
	case *del > 0:
		res, err := vs.DeleteSaved(ctx, *del)
		exutil.Check(err)
		exutil.Show(fmt.Sprintf("DELETE /synthetic/saved/%d", *del), res.Raw)
	default:
		bal, err := vs.GetBalance(ctx)
		exutil.Check(err)
		unmetered := ""
		if bal.Unmetered {
			unmetered = " | unmetered key"
		}
		fmt.Printf("Balance $%v | $%v/document | covers %v%s\n", bal.BalanceUSD, bal.PricePerDocumentUSD, bal.DocumentsAffordable, unmetered)
		saved, err := vs.ListSaved(ctx)
		exutil.Check(err)
		fmt.Printf("\nSaved documents (%d/%d):\n", len(saved.Data), saved.Limit)
		if len(saved.Data) == 0 {
			fmt.Println("  none yet. Run examples/generate")
		}
		for _, d := range saved.Data {
			title := d.TemplateTitle
			if title == "" {
				title = d.Template
			}
			state := "preview"
			if d.Clean {
				state = "final  "
			}
			created := strings.Replace(truncate(d.CreatedAt, 16), "T", " ", 1)
			expires := truncate(d.ExpiresAt, 10)
			if expires == "" {
				expires = "-"
			}
			fmt.Printf("  #%-5d %-32s %s  %s  expires %s\n", d.ID, title, state, created, expires)
		}
	}
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
