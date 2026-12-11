// Generate a synthetic test document: validate -> generate (CHARGED) -> poll -> save preview -> finalize.
//
// Usage:
//
//	go run ./examples/generate <slug>                              dry run: shows what would be sent and the cost
//	go run ./examples/generate -yes <slug>                         generate with sample values
//	go run ./examples/generate -yes -fields f.json <slug>          your values (see examples/template)
//	go run ./examples/generate -yes -design 820 -finalize <slug>
//	go run ./examples/generate -yes -fields fixed.json -replaces <job_id> <slug>   correct a preview
//	go run ./examples/generate -finalize-job <job_id>              finalize an earlier job (free)
//
// Image fields in -fields can name a file ("@signature.png"); it is converted to a data URI.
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

func loadFields(path string) map[string]string {
	data, err := os.ReadFile(path)
	exutil.Check(err)
	raw := map[string]any{}
	exutil.Check(json.Unmarshal(data, &raw))
	out := map[string]string{}
	for k, v := range raw {
		s := fmt.Sprint(v)
		if strings.HasPrefix(s, "@") {
			uri, err := veristack.ImageDataURI(s[1:])
			exutil.Check(err)
			s = uri
		}
		out[k] = s
	}
	return out
}

func finalize(vs *veristack.Client, jobID string) {
	ctx := context.Background()
	res, err := vs.Finalize(ctx, jobID)
	exutil.Check(err)
	data, err := vs.Download(ctx, res.DownloadURL)
	exutil.Check(err)
	path := filepath.Join(exutil.OutDir(), jobID+"-final.jpg")
	exutil.Check(os.WriteFile(path, data, 0o644))
	already := ""
	if res.Already {
		already = " (already was)"
	}
	fmt.Printf("Finalized%s -> %s\n", already, path)
	fmt.Println("Download links are temporary; keep your own copy.")
}

func main() {
	fieldsFile := flag.String("fields", "", "JSON file with the field values")
	design := flag.Int("design", 0, "design id")
	replaces := flag.String("replaces", "", "job id of a preview to correct")
	yes := flag.Bool("yes", false, "actually generate (charged)")
	doFinalize := flag.Bool("finalize", false, "finalize after the preview")
	finalizeJob := flag.String("finalize-job", "", "finalize an earlier job")
	flag.Parse()
	vs := exutil.Client()
	ctx := context.Background()

	if *finalizeJob != "" {
		finalize(vs, *finalizeJob)
		return
	}
	slug := flag.Arg(0)
	if slug == "" {
		flag.Usage()
		os.Exit(1)
	}
	template, err := vs.GetTemplate(ctx, slug)
	exutil.Check(err)
	if !template.Available {
		exutil.Fatal(slug + " is not available yet (coming soon).")
	}
	fields := veristack.DemoFields(template, false)
	if *fieldsFile != "" {
		fields = loadFields(*fieldsFile)
	}
	// Validate locally first: a rejected request is refunded, but a wrong-but-valid one is not.
	if problems := veristack.ValidateFields(template, fields); len(problems) > 0 {
		exutil.Fatal("Fix these fields first:\n  " + strings.Join(problems, "\n  "))
	}
	bal, err := vs.GetBalance(ctx)
	exutil.Check(err)
	unmetered := ""
	if bal.Unmetered {
		unmetered = " (unmetered)"
	}
	fmt.Printf("%s | $%v per preview | balance $%v%s\n", template.Title, bal.PricePerDocumentUSD, bal.BalanceUSD, unmetered)

	if !*yes {
		data, _ := json.Marshal(fields)
		exutil.Show("Dry run: fields that would be sent", data)
		fmt.Println("\nNothing was charged. Add -yes to generate.")
		return
	}

	opts := veristack.GenerateOptions{ReplacesJobID: *replaces}
	if *design > 0 {
		opts.DesignID = veristack.Int(*design)
	}
	job, err := vs.Generate(ctx, slug, fields, opts)
	exutil.Check(err)
	dup := ""
	if job.Duplicate {
		dup = " (duplicate of a recent identical request)"
	}
	fmt.Printf("\nJob %s%s | charged $%v | finalize before %s\n", job.JobID, dup, job.ChargedUSD, job.HoldExpires)

	last := ""
	done, err := vs.WaitForJob(ctx, job.JobID, 0, 0, func(j *veristack.Job) {
		if j.Status != last {
			last = j.Status
			fmt.Println(" ", j.Status)
		}
	})
	exutil.Check(err)
	if done.Status == "error" {
		exutil.Fatal(fmt.Sprintf("Generation failed: %v", done.Error))
	}
	preview, err := vs.Download(ctx, done.PreviewURL)
	exutil.Check(err)
	path := filepath.Join(exutil.OutDir(), job.JobID+"-preview.jpg")
	exutil.Check(os.WriteFile(path, preview, 0o644))
	fmt.Printf("Watermarked preview -> %s\n", path)
	if *doFinalize {
		finalize(vs, job.JobID)
	} else {
		fmt.Printf("\nCheck the preview, then finalize (free):\n  go run ./examples/generate -finalize-job %s\n", job.JobID)
	}
}
