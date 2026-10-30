// Package vercel follows Vercel projects' runtime logs (functions, middleware and requests)
// through Vercel's REST API, so a Vercel project shows up in Tailbee like a container. It
// pulls with an access token, which works on every plan; Hobby keeps only an hour of runtime
// logs, so Tailbee follows them live instead of fetching history.
package vercel

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// DefaultBase is Vercel's API.
const DefaultBase = "https://api.vercel.com"

// Client calls Vercel's REST API.
type Client struct {
	Token string
	Team  string // team ID ("team_…") or slug; empty: the token's personal account
	Base  string // default DefaultBase
	HTTP  *http.Client
}

// APIError is a non-2xx answer.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("vercel: %d %s", e.Status, http.StatusText(e.Status))
	}
	return fmt.Sprintf("vercel: %d %s", e.Status, e.Message)
}

// Unauthorized reports a missing, wrong or expired token, or one without access.
func Unauthorized(err error) bool {
	var ae *APIError
	return errors.As(err, &ae) && (ae.Status == http.StatusUnauthorized || ae.Status == http.StatusForbidden)
}

func (c *Client) do(ctx context.Context, path string, q url.Values) (*http.Response, error) {
	base := c.Base
	if base == "" {
		base = DefaultBase
	}
	if q == nil {
		q = url.Values{}
	}
	if c.Team != "" {
		if strings.HasPrefix(c.Team, "team_") {
			q.Set("teamId", c.Team)
		} else {
			q.Set("slug", c.Team)
		}
	}
	u := strings.TrimRight(base, "/") + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("User-Agent", "tailbee")
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	res, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode/100 != 2 {
		defer res.Body.Close()
		var body struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		b, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
		_ = json.Unmarshal(b, &body)
		return nil, &APIError{Status: res.StatusCode, Message: body.Error.Message}
	}
	return res, nil
}

func (c *Client) getJSON(ctx context.Context, path string, q url.Values, out any) error {
	res, err := c.do(ctx, path, q)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	return json.NewDecoder(res.Body).Decode(out)
}

// User is the token's owner.
type User struct {
	Username string `json:"username"`
	Email    string `json:"email"`
}

// Me checks the token.
func (c *Client) Me(ctx context.Context) (User, error) {
	var r struct {
		User User `json:"user"`
	}
	err := c.getJSON(ctx, "/v2/user", nil, &r)
	return r.User, err
}

// Project is a Vercel project.
type Project struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Framework string `json:"framework"`
}

// Projects lists the projects the token can see (in the team, if set).
func (c *Client) Projects(ctx context.Context) ([]Project, error) {
	var all []Project
	q := url.Values{"limit": {"100"}}
	for {
		var r struct {
			Projects   []Project `json:"projects"`
			Pagination struct {
				Next *int64 `json:"next"`
			} `json:"pagination"`
		}
		if err := c.getJSON(ctx, "/v9/projects", q, &r); err != nil {
			return nil, err
		}
		all = append(all, r.Projects...)
		if r.Pagination.Next == nil || len(r.Projects) == 0 || len(all) >= 1000 {
			return all, nil
		}
		q.Set("until", fmt.Sprint(*r.Pagination.Next))
	}
}

// Deployment is one deployment of a project.
type Deployment struct {
	UID     string            `json:"uid"`
	Name    string            `json:"name"`
	URL     string            `json:"url"`
	Created int64             `json:"created"` // ms
	Target  string            `json:"target"`
	Meta    map[string]string `json:"meta"`
}

// CreatedAt is when the deployment was created.
func (d Deployment) CreatedAt() time.Time { return time.UnixMilli(d.Created) }

// Production returns the project's newest ready production deployment (ok=false if none).
func (c *Client) Production(ctx context.Context, projectID string) (Deployment, bool, error) {
	var r struct {
		Deployments []Deployment `json:"deployments"`
	}
	q := url.Values{"projectId": {projectID}, "target": {"production"}, "state": {"READY"}, "limit": {"1"}}
	if err := c.getJSON(ctx, "/v6/deployments", q, &r); err != nil {
		return Deployment{}, false, err
	}
	if len(r.Deployments) == 0 {
		return Deployment{}, false, nil
	}
	return r.Deployments[0], true, nil
}

// Row is one runtime log row.
type Row struct {
	RowID              string   `json:"rowId"`
	Level              string   `json:"level"` // debug, info, warning, error, fatal, trace
	Message            string   `json:"message"`
	MessageTruncated   flexBool `json:"messageTruncated"`
	Source             string   `json:"source"` // serverless, edge-function, edge-middleware, request, delimiter
	TimestampInMs      flexNum  `json:"timestampInMs"`
	Domain             string   `json:"domain"`
	RequestMethod      string   `json:"requestMethod"`
	RequestPath        string   `json:"requestPath"`
	ResponseStatusCode flexNum  `json:"responseStatusCode"`
}

// Vercel's schema says number and boolean, its examples show strings: accept both.
type flexNum float64

func (n *flexNum) UnmarshalJSON(b []byte) error {
	f, err := strconv.ParseFloat(strings.Trim(string(b), `"`), 64)
	if err == nil {
		*n = flexNum(f)
	}
	return nil
}

type flexBool bool

func (v *flexBool) UnmarshalJSON(b []byte) error {
	*v = strings.Trim(string(b), `"`) == "true"
	return nil
}

// TS is the row's time.
func (r Row) TS() time.Time { return time.UnixMilli(int64(r.TimestampInMs)) }

// RuntimeLogs streams a deployment's runtime logs (one JSON object per line) until the
// stream ends or ctx is done. fn is called for each row.
func (c *Client) RuntimeLogs(ctx context.Context, projectID, deploymentID string, fn func(Row)) error {
	res, err := c.do(ctx, "/v1/projects/"+url.PathEscape(projectID)+"/deployments/"+url.PathEscape(deploymentID)+"/runtime-logs", nil)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	sc := bufio.NewScanner(res.Body)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for sc.Scan() {
		b := sc.Bytes()
		if len(b) == 0 || b[0] != '{' {
			continue
		}
		var r Row
		if json.Unmarshal(b, &r) == nil {
			fn(r)
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return sc.Err()
}
