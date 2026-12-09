package veristack

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Veristack synthetic document APIs: fictional test documents for QA, watermarked until
// finalized.
//
//	GET    /synthetic/templates                     list templates
//	GET    /synthetic/templates/facets              countries and types, with counts
//	GET    /synthetic/templates/{slug}              a template's form: sections, fields, designs
//	POST   /synthetic/generate                      start a watermarked preview (CHARGED)
//	GET    /synthetic/generate/{job_id}             job status: pending -> running -> done | error
//	POST   /synthetic/generate/{job_id}/finalize    unwatermarked file (free, safe to retry)
//	GET    /synthetic/balance                       balance, price per document
//	GET    /synthetic/saved[/{id}[/image]]          your saved documents

// TemplateInfo is one entry of the template list.
type TemplateInfo struct {
	ID        any    `json:"id"`
	Title     string `json:"title"`
	Slug      string `json:"slug"`
	Type      string `json:"type"`
	TypeLabel string `json:"type_label"`
	Country   string `json:"country"`
	Available bool   `json:"available"`
}

// TemplateList is one page of templates.
type TemplateList struct {
	Response
	Data        []TemplateInfo `json:"data"`
	CurrentPage int            `json:"current_page"`
	LastPage    int            `json:"last_page"`
	PerPage     int            `json:"per_page"`
	Total       int            `json:"total"`
}

// Facets are the countries and document types you can filter by.
type Facets struct {
	Response
	Countries []struct {
		Value string `json:"value"`
		Count int    `json:"count"`
	} `json:"countries"`
	Types []struct {
		Value string `json:"value"`
		Label string `json:"label"`
		Count int    `json:"count"`
	} `json:"types"`
}

// FieldOption is one choice of a select field.
type FieldOption struct {
	Value any    `json:"value"`
	Label string `json:"label"`
}

// TemplateField is one input of a template's form.
type TemplateField struct {
	Name        string        `json:"name"`
	Label       string        `json:"label"`
	Input       string        `json:"input"` // "text", "select", "image", ...
	Section     any           `json:"section"`
	Format      string        `json:"format"`
	Required    bool          `json:"required"`
	Example     any           `json:"example"`
	Default     any           `json:"default"`
	Placeholder any           `json:"placeholder"`
	Options     []FieldOption `json:"options"`
}

// Section groups fields in a template's form.
type Section struct {
	ID    any    `json:"id"`
	Title string `json:"title"`
}

// Design is one look of a template.
type Design struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	IsDefault bool   `json:"is_default"`
}

// Template is a template's form.
type Template struct {
	Response
	ID        any             `json:"id"`
	Title     string          `json:"title"`
	Slug      string          `json:"slug"`
	Type      string          `json:"type"`
	TypeLabel string          `json:"type_label"`
	Country   string          `json:"country"`
	Available bool            `json:"available"`
	PriceUSD  any             `json:"price_usd"`
	Sections  []Section       `json:"sections"`
	Fields    []TemplateField `json:"fields"`
	Designs   []Design        `json:"designs"`
}

// GenerateResult is the answer of POST /synthetic/generate.
type GenerateResult struct {
	Response
	JobID       string `json:"job_id"`
	Status      string `json:"status"`
	HoldExpires string `json:"hold_expires"`
	ChargedUSD  any    `json:"charged_usd"`
	Duplicate   bool   `json:"duplicate"`
}

// Job is the status of a generation job.
type Job struct {
	Response
	JobID       string `json:"job_id"`
	Status      string `json:"status"` // "pending", "running", "done" or "error"
	PreviewURL  string `json:"preview_url"`
	DownloadURL string `json:"download_url"`
	Watermarked bool   `json:"watermarked"`
	Finalized   bool   `json:"finalized"`
	Error       any    `json:"error"`
}

// FinalizeResult is the answer of the finalize call.
type FinalizeResult struct {
	Response
	JobID       string `json:"job_id"`
	DownloadURL string `json:"download_url"`
	Already     bool   `json:"already"`
}

// Balance is your balance and the price of one document.
type Balance struct {
	Response
	BalanceUSD          any  `json:"balance_usd"`
	PricePerDocumentUSD any  `json:"price_per_document_usd"`
	DocumentsAffordable any  `json:"documents_affordable"`
	Unmetered           bool `json:"unmetered"`
}

// SavedItem is one saved document.
type SavedItem struct {
	ID            int    `json:"id"`
	JobID         string `json:"job_id"`
	Template      string `json:"template"`
	TemplateTitle string `json:"template_title"`
	Clean         bool   `json:"clean"`
	CreatedAt     string `json:"created_at"`
	ExpiresAt     string `json:"expires_at"`
}

// SavedList is your saved documents.
type SavedList struct {
	Response
	Data  []SavedItem `json:"data"`
	Limit int         `json:"limit"`
}

// TemplateFilter narrows the template list. Zero values are ignored.
type TemplateFilter struct {
	Country, Type, Q string
	Page, PerPage    int
}

func (f TemplateFilter) query() url.Values {
	q := url.Values{}
	for k, v := range map[string]string{"country": f.Country, "type": f.Type, "q": f.Q} {
		if v != "" {
			q.Set(k, v)
		}
	}
	if f.Page > 0 {
		q.Set("page", strconv.Itoa(f.Page))
	}
	if f.PerPage > 0 {
		q.Set("per_page", strconv.Itoa(f.PerPage))
	}
	return q
}

// ListTemplates lists templates (free).
func (c *Client) ListTemplates(ctx context.Context, f TemplateFilter) (*TemplateList, error) {
	return decode[TemplateList](c.getJSON(ctx, "/synthetic/templates", f.query()))
}

// AllTemplates returns every page of ListTemplates as one list.
func (c *Client) AllTemplates(ctx context.Context, f TemplateFilter) ([]TemplateInfo, error) {
	var all []TemplateInfo
	f.PerPage = 200
	for f.Page = 1; ; f.Page++ {
		res, err := c.ListTemplates(ctx, f)
		if err != nil {
			return nil, err
		}
		all = append(all, res.Data...)
		if f.Page >= res.LastPage {
			return all, nil
		}
	}
}

// TemplateFacets returns the countries and types, with counts (free).
func (c *Client) TemplateFacets(ctx context.Context) (*Facets, error) {
	return decode[Facets](c.getJSON(ctx, "/synthetic/templates/facets", nil))
}

// GetTemplate returns a template's form: sections, fields and designs (free).
func (c *Client) GetTemplate(ctx context.Context, slug string) (*Template, error) {
	return decode[Template](c.getJSON(ctx, "/synthetic/templates/"+seg(slug), nil))
}

// GenerateOptions are the optional settings of Generate.
type GenerateOptions struct {
	DesignID      *int   // a design of the template
	ReplacesJobID string // correct an earlier preview
}

// Generate starts a watermarked preview. It is CHARGED on every call, including
// corrections and duplicates, so validate the fields first (see ValidateFields).
func (c *Client) Generate(ctx context.Context, template string, fields map[string]string, o GenerateOptions) (*GenerateResult, error) {
	body := map[string]any{"template": template, "fields": fields}
	if o.DesignID != nil {
		body["design_id"] = *o.DesignID
	}
	if o.ReplacesJobID != "" {
		body["replaces_job_id"] = o.ReplacesJobID
	}
	return decode[GenerateResult](c.postJSON(ctx, "/synthetic/generate", body))
}

// GetJob returns the status of a generation job (free).
func (c *Client) GetJob(ctx context.Context, jobID string) (*Job, error) {
	return decode[Job](c.getJSON(ctx, "/synthetic/generate/"+seg(jobID), nil))
}

// WaitForJob polls every few seconds (as the docs advise) until the job is done or has
// failed. onTick, when set, is called with every status. A zero interval is 4 seconds and a
// zero timeout 3 minutes.
func (c *Client) WaitForJob(ctx context.Context, jobID string, interval, timeout time.Duration, onTick func(*Job)) (*Job, error) {
	if interval <= 0 {
		interval = 4 * time.Second
	}
	if timeout <= 0 {
		timeout = 3 * time.Minute
	}
	deadline := time.Now().Add(timeout)
	for {
		job, err := c.GetJob(ctx, jobID)
		if err != nil {
			return nil, err
		}
		if onTick != nil {
			onTick(job)
		}
		if job.Status == "done" || job.Status == "error" {
			return job, nil
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("job %s still %q after %s", jobID, job.Status, timeout)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(interval):
		}
	}
}

// Finalize returns the unwatermarked file of a finished job (free, safe to retry). The job
// must be done; finalize before hold_expires.
func (c *Client) Finalize(ctx context.Context, jobID string) (*FinalizeResult, error) {
	return decode[FinalizeResult](c.postJSON(ctx, "/synthetic/generate/"+seg(jobID)+"/finalize", nil))
}

// GetBalance returns your balance and the price per document (free).
func (c *Client) GetBalance(ctx context.Context) (*Balance, error) {
	return decode[Balance](c.getJSON(ctx, "/synthetic/balance", nil))
}

// ListSaved lists your saved documents (free).
func (c *Client) ListSaved(ctx context.Context) (*SavedList, error) {
	return decode[SavedList](c.getJSON(ctx, "/synthetic/saved", nil))
}

// GetSaved returns the field values a saved document was generated from.
func (c *Client) GetSaved(ctx context.Context, id int) (*Generic, error) {
	return decode[Generic](c.getJSON(ctx, "/synthetic/saved/"+strconv.Itoa(id), nil))
}

// SavedImage returns the saved image (the clean file once finalized).
func (c *Client) SavedImage(ctx context.Context, id int) ([]byte, error) {
	return c.Download(ctx, c.BaseURL+"/synthetic/saved/"+strconv.Itoa(id)+"/image")
}

// DeleteSaved deletes a saved document.
func (c *Client) DeleteSaved(ctx context.Context, id int) (*Generic, error) {
	return decode[Generic](c.deleteJSON(ctx, "/synthetic/saved/"+strconv.Itoa(id)))
}

// ---- template form helpers ----

// PlaceholderPNG is a 1x1 white PNG. The examples use it for required image fields
// (signature, photo) when you give none.
const PlaceholderPNG = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8/x8AAwMCAO+ip1sAAAAASUVORK5CYII="

var dataURI = regexp.MustCompile(`^data:image/(png|jpe?g);base64,`)

func text(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

// SuggestedValue is a field's suggested value: example, default, placeholder, or the first option.
func SuggestedValue(f TemplateField) string {
	for _, v := range []any{f.Example, f.Default, f.Placeholder} {
		if s := text(v); s != "" {
			return s
		}
	}
	if len(f.Options) > 0 {
		return text(f.Options[0].Value)
	}
	return ""
}

// DemoFields returns sample values, enough to generate a test document: text and select
// fields get their suggested value, required image fields get a placeholder PNG. With
// allFields, optional fields without a suggestion are included as empty strings.
func DemoFields(t *Template, allFields bool) map[string]string {
	out := map[string]string{}
	for _, f := range t.Fields {
		if f.Input == "image" {
			if f.Required {
				out[f.Name] = PlaceholderPNG
			}
			continue
		}
		switch v := SuggestedValue(f); {
		case v != "":
			out[f.Name] = v
		case f.Required:
			out[f.Name] = "TEST"
		case allFields:
			out[f.Name] = ""
		}
	}
	return out
}

// ValidateFields checks values before generating, because every generate call is charged.
// It returns a list of problems (empty means ok).
func ValidateFields(t *Template, values map[string]string) []string {
	var problems []string
	byName := map[string]TemplateField{}
	for _, f := range t.Fields {
		byName[f.Name] = f
	}
	for _, f := range t.Fields {
		v := strings.TrimSpace(values[f.Name])
		if v == "" {
			if f.Required {
				label := f.Label
				if label == "" {
					label = f.Name
				}
				problems = append(problems, fmt.Sprintf("%s: required (%s)", f.Name, label))
			}
			continue
		}
		if f.Input == "select" && len(f.Options) > 0 {
			var allowed []string
			ok := false
			for _, o := range f.Options {
				allowed = append(allowed, text(o.Value))
				ok = ok || text(o.Value) == values[f.Name]
			}
			if !ok {
				problems = append(problems, fmt.Sprintf("%s: must be one of %s", f.Name, strings.Join(allowed, ", ")))
			}
		}
		if f.Input == "image" && !dataURI.MatchString(values[f.Name]) {
			problems = append(problems, fmt.Sprintf("%s: must be a data URI (data:image/png;base64,...)", f.Name))
		}
	}
	var extra []string
	for k := range values {
		if _, ok := byName[k]; !ok {
			extra = append(extra, k)
		}
	}
	sort.Strings(extra)
	for _, k := range extra {
		problems = append(problems, k+": not a field of this template")
	}
	return problems
}

// FieldGroup is a section with its fields.
type FieldGroup struct {
	Title  string
	Fields []TemplateField
}

// FieldsBySection groups a template's fields by section, in the template's section order.
func FieldsBySection(t *Template) []FieldGroup {
	var groups []FieldGroup
	index := map[string]int{}
	for _, s := range t.Sections {
		index[text(s.ID)] = len(groups)
		groups = append(groups, FieldGroup{Title: s.Title})
	}
	other := FieldGroup{Title: "Other"}
	for _, f := range t.Fields {
		if i, ok := index[text(f.Section)]; ok {
			groups[i].Fields = append(groups[i].Fields, f)
		} else {
			other.Fields = append(other.Fields, f)
		}
	}
	var out []FieldGroup
	for _, g := range append(groups, other) {
		if len(g.Fields) > 0 {
			out = append(out, g)
		}
	}
	return out
}

// ImageDataURI reads a PNG or JPEG file as a data URI, for image fields.
func ImageDataURI(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	mime := "image/jpeg"
	if strings.EqualFold(filepath.Ext(path), ".png") {
		mime = "image/png"
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}
