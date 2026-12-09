// Package veristack is a small client for the Veristack API (https://veristack.id).
//
// Every request sends the X-API-Key header. Keep the key on the server: never ship it
// in browser or mobile code. The package uses only the standard library.
package veristack

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DefaultBaseURL is the production API.
const DefaultBaseURL = "https://veristack.id/api/v1"

// Client talks to the Veristack API. Create one with New and reuse it.
type Client struct {
	APIKey  string
	BaseURL string
	HTTP    *http.Client
}

// Option customises a Client.
type Option func(*Client)

// WithBaseURL points the client at another environment, e.g. http://localhost:3000/api/v1.
func WithBaseURL(u string) Option {
	return func(c *Client) {
		if u != "" {
			c.BaseURL = strings.TrimRight(u, "/")
		}
	}
}

// WithHTTPClient replaces the default http.Client (60 second timeout).
func WithHTTPClient(h *http.Client) Option { return func(c *Client) { c.HTTP = h } }

// New builds a Client. The API key is required.
func New(apiKey string, opts ...Option) (*Client, error) {
	if apiKey == "" {
		return nil, errors.New("veristack: an API key is required (set VERISTACK_API_KEY)")
	}
	c := &Client{APIKey: apiKey, BaseURL: DefaultBaseURL, HTTP: &http.Client{Timeout: 60 * time.Second}}
	for _, o := range opts {
		o(c)
	}
	return c, nil
}

// Error is returned for any non-2xx response.
//
// Face and document endpoints answer {"error": {"code", "message"}, "request_id"};
// synthetic document endpoints answer {"error": "code", "message"}. Both are read here.
type Error struct {
	Status    int
	Code      string // e.g. "insufficient_funds", "rate_limited", "no_face"
	Message   string
	RequestID string // quote it when you report a problem
	Path      string
	Body      any // the parsed JSON error body, when there is one
}

func (e *Error) Error() string {
	msg := e.Message
	if msg == "" {
		msg = fmt.Sprintf("HTTP %d", e.Status)
	}
	return fmt.Sprintf("%s -> %d: %s", e.Path, e.Status, msg)
}

func newError(status int, body []byte, path string) *Error {
	e := &Error{Status: status, Path: path}
	var parsed map[string]any
	if json.Unmarshal(body, &parsed) == nil {
		e.Body = parsed
		switch v := parsed["error"].(type) {
		case map[string]any:
			e.Code, _ = v["code"].(string)
			e.Message, _ = v["message"].(string)
		case string:
			e.Code = v
		}
		if e.Message == "" {
			e.Message, _ = parsed["message"].(string)
		}
		e.RequestID, _ = parsed["request_id"].(string)
	} else if len(body) > 0 {
		e.Message = strings.TrimSpace(string(body))
	}
	return e
}

// Image is an image to upload.
type Image struct {
	Name        string
	Data        []byte
	ContentType string
}

// ImageFromFile reads an image file.
func ImageFromFile(path string) (Image, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Image{}, err
	}
	return ImageFromBytes(filepath.Base(path), data), nil
}

// ImageFromBytes wraps image bytes. The content type comes from the file name's extension.
func ImageFromBytes(name string, data []byte) Image {
	ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(name)))
	if ct == "" {
		ct = "image/jpeg"
	}
	return Image{Name: name, Data: data, ContentType: ct}
}

// Base64 returns the image as a plain base64 string, for the *Base64 methods.
func (i Image) Base64() string { return base64.StdEncoding.EncodeToString(i.Data) }

// Float returns a pointer to v, for optional numbers such as a threshold.
func Float(v float64) *float64 { return &v }

// Int returns a pointer to v, for optional integers.
func Int(v int) *int { return &v }

// Response holds the raw JSON of a result. Every result type embeds it, so fields the
// typed structs do not cover are still available.
type Response struct {
	Raw json.RawMessage `json:"-"`
}

func (r *Response) setRaw(b []byte) { r.Raw = append(r.Raw[:0], b...) }

type rawSetter interface{ setRaw([]byte) }

// decode parses raw into a new T and keeps the raw JSON on it. It passes err through, so
// a call can be written as: return decode[Result](c.postJSON(...)).
func decode[T any, P interface {
	*T
	rawSetter
}](raw []byte, err error) (*T, error) {
	if err != nil {
		return nil, err
	}
	out := new(T)
	if err := json.Unmarshal(raw, out); err != nil {
		return nil, fmt.Errorf("veristack: unexpected response: %w", err)
	}
	P(out).setRaw(raw)
	return out, nil
}

// field is one multipart image part.
type field struct {
	name  string
	image *Image
}

func (c *Client) do(ctx context.Context, method, path string, query url.Values, body io.Reader, contentType string) ([]byte, error) {
	u := c.BaseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-API-Key", c.APIKey)
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return nil, newError(res.StatusCode, data, path)
	}
	return data, nil
}

func (c *Client) getJSON(ctx context.Context, path string, query url.Values) ([]byte, error) {
	return c.do(ctx, http.MethodGet, path, query, nil, "")
}

func (c *Client) deleteJSON(ctx context.Context, path string) ([]byte, error) {
	return c.do(ctx, http.MethodDelete, path, nil, nil, "")
}

func (c *Client) postJSON(ctx context.Context, path string, payload any) ([]byte, error) {
	var body io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(b)
	}
	return c.do(ctx, http.MethodPost, path, nil, body, "application/json")
}

// postMultipart sends images and plain form values as multipart/form-data. Nil images and
// empty values are skipped.
func (c *Client) postMultipart(ctx context.Context, path string, files []field, values map[string]string) ([]byte, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for _, f := range files {
		if f.image == nil {
			continue
		}
		h := make(textproto.MIMEHeader)
		h.Set("Content-Disposition", fmt.Sprintf(`form-data; name=%q; filename=%q`, f.name, f.image.Name))
		h.Set("Content-Type", f.image.ContentType)
		part, err := w.CreatePart(h)
		if err != nil {
			return nil, err
		}
		if _, err := part.Write(f.image.Data); err != nil {
			return nil, err
		}
	}
	for k, v := range values {
		if v == "" {
			continue
		}
		if err := w.WriteField(k, v); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return c.do(ctx, http.MethodPost, path, nil, &buf, w.FormDataContentType())
}

// Generic is a JSON answer without a fixed shape in this client, such as a list.
type Generic struct {
	Response
	Data any // the decoded JSON: an object or a list
}

// UnmarshalJSON keeps every field of the answer in Data.
func (g *Generic) UnmarshalJSON(b []byte) error { return json.Unmarshal(b, &g.Data) }

func seg(s string) string { return url.PathEscape(s) }

// imageJSON is the JSON form of an image: {"image_base64": "..."}.
func imageJSON(b64 string) map[string]string { return map[string]string{"image_base64": b64} }

func thresholdValue(t *float64) string {
	if t == nil {
		return ""
	}
	return fmt.Sprint(*t)
}

// Download fetches a URL returned by the API (preview_url, download_url, ...).
func (c *Client) Download(ctx context.Context, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	// The key is sent only to the API's own host, never to a third-party URL.
	if base, err := url.Parse(c.BaseURL); err == nil && req.URL.Host == base.Host {
		req.Header.Set("X-API-Key", c.APIKey)
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return nil, newError(res.StatusCode, data, rawURL)
	}
	return data, nil
}

// Options are the optional settings shared by the single-image calls.
type Options struct {
	// Threshold overrides the API's default. Leave it nil until you have test data.
	Threshold *float64
}

func threshold(o *Options) *float64 {
	if o == nil {
		return nil
	}
	return o.Threshold
}

// Gate outcomes.
const (
	Accept = "accept"
	Retake = "retake"
	Reject = "reject"
)

// Policy is the threshold that was applied and where it came from
// ("vendor_default", "configured" or "request").
type Policy struct {
	Threshold float64 `json:"threshold"`
	Source    string  `json:"source"`
}

// LoadDotEnv reads KEY=value lines from a file into the environment. Variables that are
// already set win. A missing file is not an error.
func LoadDotEnv(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || !strings.Contains(line, "=") {
			continue
		}
		k, v, _ := strings.Cut(line, "=")
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(v), `'"`)
		if _, set := os.LookupEnv(k); !set {
			os.Setenv(k, v)
		}
	}
}
