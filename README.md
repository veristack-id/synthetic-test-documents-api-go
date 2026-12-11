# Synthetic test ID document API client for Go: generate fake IDs and passports for KYC and QA automation

![Go 1.22+](https://img.shields.io/badge/go-%3E%3D1.22-00ADD8?logo=go&logoColor=white)
[![License: MIT](https://img.shields.io/badge/license-MIT-green.svg)](LICENSE)
[![API docs](https://img.shields.io/badge/docs-veristack.id-155737)](https://veristack.id/docs?utm_source=github&utm_medium=readme&utm_campaign=synthetic-test-documents-api-go&utm_content=badge#synthetic)

[![Sign in with GitHub to get a free API key](https://img.shields.io/badge/Free%20API%20key-Sign%20in%20with%20GitHub%20%E2%86%92-155737?style=for-the-badge&logo=github&logoColor=white)](https://veristack.id/api/v1/auth/github?source=gh-synth-go&next=/account)

**New to Veristack?** [Sign in with GitHub](https://veristack.id/api/v1/auth/github?source=gh-synth-go&next=/account) and your API key and free starting balance are ready in your account.

Go 1.22+ client and runnable examples for the [Veristack synthetic document generation API](https://veristack.id/apis/synthetic-document-generation?utm_source=github&utm_medium=readme&utm_campaign=synthetic-test-documents-api-go&utm_content=intro), built on the standard library (`net/http`, no dependencies). A local browser demo is included. Browse templates, call `Generate()` for a clearly fictional, watermarked preview, poll it with `WaitForJob()` and `Finalize()` the file you want. Use it to feed passports, ID cards and driver's licenses into your identity verification flows and test suites without real personal data.

Looking for another language? See [synthetic-test-documents-api-javascript](https://github.com/veristack-id/synthetic-test-documents-api-javascript), [synthetic-test-documents-api-python](https://github.com/veristack-id/synthetic-test-documents-api-python) and [synthetic-test-documents-api-ruby](https://github.com/veristack-id/synthetic-test-documents-api-ruby).

**[API reference](https://veristack.id/docs?utm_source=github&utm_medium=readme&utm_campaign=synthetic-test-documents-api-go&utm_content=quicklinks#synthetic)** |
**[Try it in the browser](https://veristack.id/playground?utm_source=github&utm_medium=readme&utm_campaign=synthetic-test-documents-api-go&utm_content=quicklinks)** |
**[Product page](https://veristack.id/apis/synthetic-document-generation?utm_source=github&utm_medium=readme&utm_campaign=synthetic-test-documents-api-go&utm_content=quicklinks)**

| Endpoint | What it does | Cost | Client method |
|---|---|---|---|
| `GET /synthetic/templates` | Lists templates (filters: `country`, `type`, `q`, `page`, `per_page`) | free | `ListTemplates()`, `AllTemplates()` |
| `GET /synthetic/templates/facets` | Countries and types, with counts | free | `TemplateFacets()` |
| `GET /synthetic/templates/{slug}` | The template's form: sections, fields, designs | free | `GetTemplate()` |
| `POST /synthetic/generate` | Starts a watermarked preview | **charged** | `Generate()` |
| `GET /synthetic/generate/{job_id}` | Job status: `pending` -> `running` -> `done` / `error` | free | `GetJob()`, `WaitForJob()` |
| `POST /synthetic/generate/{job_id}/finalize` | The unwatermarked file | free | `Finalize()` |
| `GET /synthetic/balance` | Balance and price per document | free | `GetBalance()` |
| `GET / DELETE /synthetic/saved[/{id}[/image]]` | Your saved documents | free | `ListSaved()`, `GetSaved()`, `SavedImage()`, `DeleteSaved()` |

## Setup

Go 1.22+ and no dependencies. Get your API key from your [Veristack account](https://veristack.id/api/v1/auth/github?source=gh-synth-go&next=/account) (sign in with GitHub), then set it in `.env`.

```bash
cp .env.example .env     # set VERISTACK_API_KEY
```

## Command-line flow

Go's `flag` package expects flags before file names, for example `go run ./examples/browse -country Germany`.

```bash
go run ./examples/browse                                  # types, countries, first templates
go run ./examples/browse -country Germany -type passport  # filter

go run ./examples/template ssn                            # the form, plus out/ssn.fields.json to edit

go run ./examples/generate ssn                            # dry run: validates and shows what would be sent (free)
go run ./examples/generate -yes -fields out/ssn.fields.json ssn  # charged -> out/<job>-preview.jpg
go run ./examples/generate -finalize-job <job_id>         # free -> out/<job>-final.jpg
go run ./examples/generate -yes -fields fixed.json -replaces <job_id> ssn  # correct a preview (charged)

go run ./examples/saved                                   # balance + saved documents
go run ./examples/saved -get 12                           # the field values it was generated from
go run ./examples/saved -image 12                         # save the image to out/saved-12.jpg
go run ./examples/saved -delete 12                        # delete it
```

`generate` only spends money with `-yes`. Before that, it checks your values against the template (required fields, select options, image format), so you don't pay for a mistake.

In a fields file, an image field can name a file, for example `"signature_data": "@sig.png"`. The example turns it into the required `data:image/png;base64,...` URI.

## Browser demo

The demo runs with your own key. If you do not have one yet, you can [get a free API key by signing in with GitHub](https://veristack.id/api/v1/auth/github?source=gh-synth-go&next=/account).

```bash
go run ./web                   # http://localhost:3055
```

- **Templates:** filter by country, type and text, page through results, and hide "coming soon" templates.
- **Studio:** choose a design, fill the form ("Fill sample values" does it for you), confirm the charge, then watch the job and download the watermarked preview and the final file.
- **Saved documents:** thumbnails, the field values each document was generated from, a link to open the image, and a delete button.

The browser only talks to `web/server.go`, which adds `X-API-Key` and forwards only the synthetic endpoints. The key never reaches the browser.

## Using the client

```go
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/veristack-id/synthetic-test-documents-api-go/veristack"
)

func main() {
	ctx := context.Background()
	vs, _ := veristack.New(os.Getenv("VERISTACK_API_KEY"))

	t, _ := vs.GetTemplate(ctx, "ssn")
	fields := veristack.DemoFields(t, false)
	fields["name"] = "Test Person"
	if problems := veristack.ValidateFields(t, fields); len(problems) > 0 {
		panic(problems)
	}

	job, _ := vs.Generate(ctx, t.Slug, fields, veristack.GenerateOptions{}) // charged
	done, _ := vs.WaitForJob(ctx, job.JobID, 0, 0, nil)
	if done.Status == "done" {
		fin, _ := vs.Finalize(ctx, job.JobID) // free
		file, _ := vs.Download(ctx, fin.DownloadURL)
		fmt.Println(len(file), "bytes")
	}
}
```

Errors are `*veristack.Error` values with `Status`, `Code`, `Message` and `RequestID`; use `errors.As` to read them. The snippet skips error handling to stay short.

## Rules from the docs

- **Every preview is charged**, including corrections (`replaces_job_id`). If the request is rejected, you are refunded. Finalizing is free.
- Sending the same template, design and fields within 10 minutes returns the existing job with `"duplicate": true`, and that request is **still charged**. After a timeout, poll the job you have before you retry.
- Poll every 3-5 seconds. Most previews finish in under a minute.
- Finalize before `hold_expires`. Finalizing is safe to retry: a repeat call returns the same `download_url` with `"already": true`.
- `preview_url` and `download_url` are temporary, so download the finished file and store it yourself.
- Errors: `402 insufficient_funds`, `404 template_not_found` / `job_not_found`, `422 missing_fields` / `invalid_fields` (the body lists them), `409 job_not_ready` / `hold_released`, `429 rate_limited` (with `retry_after`) / `concurrency_limit`, `503 generation_unavailable` / `finalize_disabled`.

## FAQ

**How do I generate a fake test ID in Go?**  
Get a template with `GetTemplate`, fill its fields (`DemoFields` gives sample values), validate them with `ValidateFields`, then call `Generate`, wait with `WaitForJob` and `Finalize` the result.

**Are the documents real?**  
No. Every document is clearly fictional and watermarked until finalized. It is meant for building and testing identity verification flows without real personal data.

**What does it cost?**  
Every preview is charged, including corrections. Browsing templates, finalizing and managing saved documents are free. The dry run in the generate example costs nothing.

## Learn more

- [Product page](https://veristack.id/apis/synthetic-document-generation?utm_source=github&utm_medium=readme&utm_campaign=synthetic-test-documents-api-go&utm_content=learn-more)
- [Guide: Generate synthetic test IDs](https://veristack.id/guides/generate-synthetic-test-ids?utm_source=github&utm_medium=readme&utm_campaign=synthetic-test-documents-api-go&utm_content=learn-more)
- [KYC testing use case](https://veristack.id/use-cases/kyc-testing-synthetic-documents?utm_source=github&utm_medium=readme&utm_campaign=synthetic-test-documents-api-go&utm_content=learn-more)
- [API reference](https://veristack.id/docs?utm_source=github&utm_medium=readme&utm_campaign=synthetic-test-documents-api-go&utm_content=learn-more#synthetic)
- [Pricing](https://veristack.id/pricing?utm_source=github&utm_medium=readme&utm_campaign=synthetic-test-documents-api-go&utm_content=learn-more)

## Other Veristack examples

| API | JavaScript | Python | Go | Ruby |
|---|---|---|---|---|
| Face recognition | [JavaScript](https://github.com/veristack-id/face-recognition-api-javascript) | [Python](https://github.com/veristack-id/face-recognition-api-python) | [Go](https://github.com/veristack-id/face-recognition-api-go) | [Ruby](https://github.com/veristack-id/face-recognition-api-ruby) |
| Face liveness | [JavaScript](https://github.com/veristack-id/face-liveness-api-javascript) | [Python](https://github.com/veristack-id/face-liveness-api-python) | [Go](https://github.com/veristack-id/face-liveness-api-go) | [Ruby](https://github.com/veristack-id/face-liveness-api-ruby) |
| ID document verification | [JavaScript](https://github.com/veristack-id/id-document-verification-api-javascript) | [Python](https://github.com/veristack-id/id-document-verification-api-python) | [Go](https://github.com/veristack-id/id-document-verification-api-go) | [Ruby](https://github.com/veristack-id/id-document-verification-api-ruby) |
| Document liveness | [JavaScript](https://github.com/veristack-id/document-liveness-api-javascript) | [Python](https://github.com/veristack-id/document-liveness-api-python) | [Go](https://github.com/veristack-id/document-liveness-api-go) | [Ruby](https://github.com/veristack-id/document-liveness-api-ruby) |
| Synthetic test documents | [JavaScript](https://github.com/veristack-id/synthetic-test-documents-api-javascript) | [Python](https://github.com/veristack-id/synthetic-test-documents-api-python) | **this repo** | [Ruby](https://github.com/veristack-id/synthetic-test-documents-api-ruby) |

## About Veristack

[Veristack](https://veristack.id/?utm_source=github&utm_medium=readme&utm_campaign=synthetic-test-documents-api-go&utm_content=about) provides developer APIs for face recognition, face liveness,
ID document verification, document liveness and synthetic test documents, all behind one API key.
Questions or integration help: [veristack.id](https://veristack.id/?utm_source=github&utm_medium=readme&utm_campaign=synthetic-test-documents-api-go&utm_content=contact).

Ready to build? [Get your free API key with GitHub](https://veristack.id/api/v1/auth/github?source=gh-synth-go&next=/account).
