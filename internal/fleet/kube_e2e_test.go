package fleet_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kidyoh/tailbee/internal/fleet"
	"github.com/kidyoh/tailbee/internal/kube"
	"github.com/kidyoh/tailbee/internal/storage"
)

// A Kubernetes node end to end, without a cluster: the kubelet's CRI log files and a fake
// API server on one side, a real agent, hub (over pinned HTTPS), pipeline and store on the
// other.
func TestKubernetesNodeEndToEnd(t *testing.T) {
	h := startHub(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	token, _, err := h.hub.CreateJoinToken(ctx, "cluster", -1, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	root := t.TempDir()
	dir := filepath.Join(root, "shop_checkout-5d8f7b9c6d-q2w3e_uid-1", "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	logf, err := os.OpenFile(filepath.Join(dir, "0.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer logf.Close()
	base := time.Now().Add(-time.Minute).UTC()
	for i := 1; i <= 50; i++ {
		fmt.Fprintf(logf, "%s stdout F n=%d\n", base.Add(time.Duration(i)*time.Millisecond).Format(time.RFC3339Nano), i)
	}

	podJSON := func(restarts int, oom bool) map[string]any {
		st := map[string]any{"name": "app", "image": "shop/checkout:3.2", "imageID": "sha256:c1", "ready": true, "restartCount": restarts,
			"state": map[string]any{"running": map[string]any{"startedAt": base.Format(time.RFC3339)}}}
		if oom {
			st["lastState"] = map[string]any{"terminated": map[string]any{"exitCode": 137, "reason": "OOMKilled", "finishedAt": time.Now().UTC().Format(time.RFC3339)}}
		}
		return map[string]any{
			"metadata": map[string]any{"name": "checkout-5d8f7b9c6d-q2w3e", "namespace": "shop", "uid": "uid-1", "resourceVersion": "5",
				"creationTimestamp": base.Format(time.RFC3339), "labels": map[string]string{"app": "checkout", "pod-template-hash": "5d8f7b9c6d"},
				"ownerReferences": []map[string]string{{"kind": "ReplicaSet", "name": "checkout-5d8f7b9c6d"}}},
			"spec":   map[string]any{"nodeName": "node-1", "containers": []map[string]string{{"name": "app", "image": "shop/checkout:3.2"}}},
			"status": map[string]any{"containerStatuses": []any{st}},
		}
	}
	watch := make(chan map[string]any, 4)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("watch") == "" {
			_ = json.NewEncoder(w).Encode(map[string]any{"metadata": map[string]any{"resourceVersion": "5"}, "items": []any{podJSON(0, false)}})
			return
		}
		for {
			select {
			case ev := <-watch:
				b, _ := json.Marshal(ev)
				_, _ = w.Write(append(b, '\n'))
				w.(http.Flusher).Flush()
			case <-r.Context().Done():
				return
			}
		}
	}))
	// Stop the agent's watch before closing the fake API (Close waits for open requests).
	defer func() { cancel(); api.Close() }()

	ag, err := fleet.NewAgent(fleet.AgentConfig{Hub: h.srv.URL, Token: token, Fingerprint: h.fp, Version: "test", Kind: fleet.KindKubernetes,
		FlushEvery: 50 * time.Millisecond, Retry: 50 * time.Millisecond}, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	if err := ag.Enroll(ctx, "node-1", "k8s:prod/node-1"); err != nil {
		t.Fatal(err)
	}
	node := &kube.Node{Name: "node-1", LogRoot: root, API: &kube.API{Base: api.URL}, Sink: ag, Poll: 20 * time.Millisecond}
	go node.Run(ctx)
	go func() { _ = ag.Run(ctx) }()

	eventually(t, "50 lines from the node", 20*time.Second, func() bool { return len(linesOf(t, h, "checkout-5d8f7b9c6d-q2w3e/app", "node-1")) == 50 })
	numbered(t, linesOf(t, h, "checkout-5d8f7b9c6d-q2w3e/app", "node-1"), 50)

	src := sourceID(h, "checkout-5d8f7b9c6d-q2w3e/app", "node-1")
	c, _ := h.reg.Get(src)
	if c.Project != "shop" || c.Service != "checkout" || c.Image != "shop/checkout:3.2" || c.Labels["app"] != "checkout" {
		t.Fatalf("container on the hub: %+v", c)
	}

	// The pod is OOM-killed and restarts: the hub's engine hears about it.
	watch <- map[string]any{"type": "MODIFIED", "object": podJSON(1, true)}
	eventually(t, "OOM on the hub", 20*time.Second, func() bool { return h.evs.find(src, storage.EventOOM) != nil })
	if ev := h.evs.find(src, storage.EventDie); ev == nil || ev.ExitCode != 137 {
		t.Fatalf("die event: %+v", ev)
	}

	hosts, err := h.hub.Hosts(ctx)
	if err != nil || len(hosts) != 1 || hosts[0].Kind != fleet.KindKubernetes || hosts[0].Name != "node-1" {
		t.Fatalf("hosts: %+v %v", hosts, err)
	}
}
