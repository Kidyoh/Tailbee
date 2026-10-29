package kube

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

// Pod is the part of a Kubernetes pod the agent uses.
type Pod struct {
	Metadata struct {
		Name            string            `json:"name"`
		Namespace       string            `json:"namespace"`
		UID             string            `json:"uid"`
		Labels          map[string]string `json:"labels"`
		ResourceVersion string            `json:"resourceVersion"`
		OwnerReferences []struct {
			Kind string `json:"kind"`
			Name string `json:"name"`
		} `json:"ownerReferences"`
		CreationTimestamp time.Time `json:"creationTimestamp"`
	} `json:"metadata"`
	Spec struct {
		NodeName   string `json:"nodeName"`
		Containers []struct {
			Name  string `json:"name"`
			Image string `json:"image"`
		} `json:"containers"`
	} `json:"spec"`
	Status struct {
		Phase             string            `json:"phase"`
		ContainerStatuses []ContainerStatus `json:"containerStatuses"`
		InitContainers    []ContainerStatus `json:"initContainerStatuses"`
	} `json:"status"`
}

// ContainerStatus mirrors the Kubernetes type.
type ContainerStatus struct {
	Name         string `json:"name"`
	Image        string `json:"image"`
	ImageID      string `json:"imageID"`
	Ready        bool   `json:"ready"`
	RestartCount int    `json:"restartCount"`
	State        State  `json:"state"`
	LastState    State  `json:"lastState"`
}

// State is a container state; at most one field is set.
type State struct {
	Running *struct {
		StartedAt time.Time `json:"startedAt"`
	} `json:"running,omitempty"`
	Waiting *struct {
		Reason string `json:"reason"`
	} `json:"waiting,omitempty"`
	Terminated *struct {
		ExitCode   int       `json:"exitCode"`
		Reason     string    `json:"reason"`
		StartedAt  time.Time `json:"startedAt"`
		FinishedAt time.Time `json:"finishedAt"`
	} `json:"terminated,omitempty"`
}

var rsHash = regexp.MustCompile(`-[a-z0-9]{5,10}$`)

// Workload is the controller that owns the pod: a Deployment (through its ReplicaSet), a
// StatefulSet, DaemonSet, Job, or the pod itself.
func (p *Pod) Workload() string {
	for _, o := range p.Metadata.OwnerReferences {
		if o.Kind == "ReplicaSet" {
			if h := p.Metadata.Labels["pod-template-hash"]; h != "" && strings.HasSuffix(o.Name, "-"+h) {
				return strings.TrimSuffix(o.Name, "-"+h)
			}
			return rsHash.ReplaceAllString(o.Name, "")
		}
		return o.Name
	}
	return p.Metadata.Name
}

// Status returns the status of one container (zero value if not reported yet).
func (p *Pod) StatusOf(container string) (ContainerStatus, bool) {
	for _, s := range p.Status.ContainerStatuses {
		if s.Name == container {
			return s, true
		}
	}
	for _, s := range p.Status.InitContainers {
		if s.Name == container {
			return s, true
		}
	}
	return ContainerStatus{}, false
}

// API is a minimal client for the Kubernetes API (pods only).
type API struct {
	Base      string // https://kubernetes.default.svc
	TokenFile string // re-read on each request (projected tokens rotate)
	Token     string // used when TokenFile is empty
	HTTP      *http.Client
}

const saDir = "/var/run/secrets/kubernetes.io/serviceaccount"

// InCluster returns a client from the pod's service account, or an error outside a cluster.
func InCluster() (*API, error) {
	host, port := os.Getenv("KUBERNETES_SERVICE_HOST"), os.Getenv("KUBERNETES_SERVICE_PORT")
	if host == "" || port == "" {
		return nil, errors.New("not running in Kubernetes (KUBERNETES_SERVICE_HOST is not set)")
	}
	ca, err := os.ReadFile(saDir + "/ca.crt")
	if err != nil {
		return nil, fmt.Errorf("service account CA: %w", err)
	}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(ca)
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	tr.Proxy = nil // the API server is in-cluster
	return &API{Base: "https://" + net.JoinHostPort(host, port), TokenFile: saDir + "/token", HTTP: &http.Client{Transport: tr}}, nil
}

func (a *API) get(ctx context.Context, path string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(a.Base, "/")+path, nil)
	if err != nil {
		return nil, err
	}
	tok := a.Token
	if a.TokenFile != "" {
		if b, err := os.ReadFile(a.TokenFile); err == nil {
			tok = strings.TrimSpace(string(b))
		}
	}
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	req.Header.Set("Accept", "application/json")
	client := a.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		defer res.Body.Close()
		var st struct {
			Message string `json:"message"`
		}
		_ = json.NewDecoder(res.Body).Decode(&st)
		return nil, fmt.Errorf("kubernetes API %s: %s %s", path, res.Status, st.Message)
	}
	return res, nil
}

func nodeSelector(node string) string {
	return url.QueryEscape("spec.nodeName=" + node)
}

// ListPods returns the pods on a node and the list's resource version.
func (a *API) ListPods(ctx context.Context, node string) ([]Pod, string, error) {
	res, err := a.get(ctx, "/api/v1/pods?fieldSelector="+nodeSelector(node))
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()
	var list struct {
		Metadata struct {
			ResourceVersion string `json:"resourceVersion"`
		} `json:"metadata"`
		Items []Pod `json:"items"`
	}
	if err := json.NewDecoder(res.Body).Decode(&list); err != nil {
		return nil, "", err
	}
	return list.Items, list.Metadata.ResourceVersion, nil
}

// errGone means the watch's resource version expired: list again.
var errGone = errors.New("watch expired")

// WatchPods streams changes after rv until the server ends the watch or ctx ends. It
// returns the last resource version seen.
func (a *API) WatchPods(ctx context.Context, node, rv string, fn func(kind string, p Pod)) (string, error) {
	res, err := a.get(ctx, "/api/v1/pods?watch=true&allowWatchBookmarks=true&timeoutSeconds=300&fieldSelector="+nodeSelector(node)+"&resourceVersion="+url.QueryEscape(rv))
	if err != nil {
		return rv, err
	}
	defer res.Body.Close()
	sc := bufio.NewScanner(res.Body)
	sc.Buffer(make([]byte, 64<<10), 16<<20)
	for sc.Scan() {
		var ev struct {
			Type   string          `json:"type"`
			Object json.RawMessage `json:"object"`
		}
		if json.Unmarshal(sc.Bytes(), &ev) != nil {
			continue
		}
		switch ev.Type {
		case "ERROR":
			var st struct {
				Code int `json:"code"`
			}
			_ = json.Unmarshal(ev.Object, &st)
			if st.Code == http.StatusGone {
				return rv, errGone
			}
			return rv, fmt.Errorf("watch error %s", string(ev.Object))
		case "BOOKMARK":
			var p Pod
			if json.Unmarshal(ev.Object, &p) == nil && p.Metadata.ResourceVersion != "" {
				rv = p.Metadata.ResourceVersion
			}
		case "ADDED", "MODIFIED", "DELETED":
			var p Pod
			if json.Unmarshal(ev.Object, &p) != nil {
				continue
			}
			if p.Metadata.ResourceVersion != "" {
				rv = p.Metadata.ResourceVersion
			}
			fn(ev.Type, p)
		}
	}
	return rv, sc.Err()
}
