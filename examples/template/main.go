// Show one template's form and write a starter fields file you can edit (free).
//
// Usage: go run ./examples/template <slug>
//
// Writes out/<slug>.fields.json, ready for:
// go run ./examples/generate -fields out/<slug>.fields.json <slug>
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/veristack-id/synthetic-test-documents-api-go/internal/exutil"
	"github.com/veristack-id/synthetic-test-documents-api-go/veristack"
)

func main() {
	flag.Parse()
	if flag.NArg() < 1 {
		exutil.Fatal("Usage: go run ./examples/template <slug>   (find slugs with examples/browse)")
	}
	vs := exutil.Client()
	t, err := vs.GetTemplate(context.Background(), flag.Arg(0))
	exutil.Check(err)

	fmt.Printf("%s  (%s, %s)\n", t.Title, t.TypeLabel, t.Country)
	available := "no (coming soon)"
	if t.Available {
		available = "yes"
	}
	fmt.Printf("Available: %s | $%v per preview\n", available, t.PriceUSD)
	for _, s := range veristack.FieldsBySection(t) {
		fmt.Printf("\n[%s]\n", s.Title)
		for _, f := range s.Fields {
			var extra []string
			if f.Input == "select" {
				var opts []string
				for _, o := range f.Options {
					opts = append(opts, fmt.Sprint(o.Value))
				}
				extra = append(extra, "options: "+strings.Join(opts, " | "))
			}
			if f.Input == "image" {
				extra = append(extra, "base64 data URI, or @file.png in a fields file")
			}
			if f.Format != "" {
				extra = append(extra, "format "+f.Format)
			}
			if e := veristack.SuggestedValue(veristack.TemplateField{Example: f.Example, Placeholder: f.Placeholder}); e != "" {
				extra = append(extra, "e.g. "+e)
			}
			req := " "
			if f.Required {
				req = "*"
			}
			line := fmt.Sprintf("  %s %-26s %s", req, f.Name, f.Label)
			if len(extra) > 0 {
				line += "  (" + strings.Join(extra, " | ") + ")"
			}
			fmt.Println(line)
		}
	}
	if len(t.Designs) > 0 {
		fmt.Println("\nDesigns (use -design <id>):")
		for _, d := range t.Designs {
			def := ""
			if d.IsDefault {
				def = "  (default)"
			}
			fmt.Printf("  %-6d %s%s\n", d.ID, d.Name, def)
		}
	}
	path := filepath.Join(exutil.OutDir(), t.Slug+".fields.json")
	data, _ := json.MarshalIndent(veristack.DemoFields(t, true), "", "  ")
	exutil.Check(os.WriteFile(path, data, 0o644))
	fmt.Printf("\n* = required. Starter values written to out/%s.fields.json. Edit it, then:\n", t.Slug)
	fmt.Printf("  go run ./examples/generate -fields out/%s.fields.json %s\n", t.Slug, t.Slug)
}
