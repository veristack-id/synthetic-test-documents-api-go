// Browse the template catalog (free).
//
// Usage: go run ./examples/browse [-country Germany] [-type passport] [-q license] [-all]
package main

import (
	"context"
	"flag"
	"fmt"
	"strings"

	"github.com/veristack-id/synthetic-test-documents-api-go/internal/exutil"
	"github.com/veristack-id/synthetic-test-documents-api-go/veristack"
)

func main() {
	country := flag.String("country", "", "filter by country")
	docType := flag.String("type", "", "filter by document type")
	q := flag.String("q", "", "search text")
	all := flag.Bool("all", false, "list every page")
	flag.Parse()
	vs := exutil.Client()
	ctx := context.Background()
	filter := veristack.TemplateFilter{Country: *country, Type: *docType, Q: *q}

	if *country == "" && *docType == "" && *q == "" {
		facets, err := vs.TemplateFacets(ctx)
		exutil.Check(err)
		fmt.Println("Document types:")
		for _, t := range facets.Types {
			fmt.Printf("  %4d  %-22s %s\n", t.Count, t.Value, t.Label)
		}
		var names []string
		for i, c := range facets.Countries {
			if i < 8 {
				names = append(names, c.Value)
			}
		}
		fmt.Printf("\nCountries: %d (%s, ...)\n", len(facets.Countries), strings.Join(names, ", "))
	}

	var templates []veristack.TemplateInfo
	note := " (first 25, use -all for every page)"
	if *all {
		var err error
		templates, err = vs.AllTemplates(ctx, filter)
		exutil.Check(err)
		note = ""
	} else {
		filter.PerPage = 25
		res, err := vs.ListTemplates(ctx, filter)
		exutil.Check(err)
		templates = res.Data
	}
	fmt.Printf("\nTemplates%s:\n", note)
	for _, t := range templates {
		mark := "-"
		if t.Available {
			mark = "+"
		}
		fmt.Printf("  %s %-40s %-20s %s\n", mark, t.Slug, t.TypeLabel, t.Country)
	}
	fmt.Println("\n+ available   - coming soon")
	fmt.Println("Next: go run ./examples/template <slug>")
}
