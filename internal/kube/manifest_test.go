package kube

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestAgentManifestIsValidAndMinimal(t *testing.T) {
	out := AgentManifest(ManifestOptions{Hub: "https://logs.example.com", Token: "tbee_join_abc", Fingerprint: "sha256:00ff", Image: "ghcr.io/kidyoh/tailbee:1.2.3", Cluster: "prod"})
	dec := yaml.NewDecoder(bytes.NewReader([]byte(out)))
	kinds := map[string]map[string]any{}
	for {
		var doc map[string]any
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("manifest is not valid YAML: %v\n%s", err, out)
		}
		kinds[doc["kind"].(string)] = doc
	}
	for _, k := range []string{"Namespace", "ServiceAccount", "ClusterRole", "ClusterRoleBinding", "Secret", "DaemonSet"} {
		if kinds[k] == nil {
			t.Fatalf("manifest lacks a %s", k)
		}
	}
	rules := kinds["ClusterRole"]["rules"].([]any)
	if len(rules) != 1 {
		t.Fatalf("RBAC rules: %v", rules)
	}
	r := rules[0].(map[string]any)
	if strings.Join(toStrings(r["resources"]), ",") != "pods" || strings.Join(toStrings(r["verbs"]), ",") != "get,list,watch" {
		t.Fatalf("RBAC is broader than get/list/watch on pods: %v", r)
	}
	sec := kinds["Secret"]["stringData"].(map[string]any)
	if sec["TAILBEE_JOIN_TOKEN"] != "tbee_join_abc" || sec["TAILBEE_FINGERPRINT"] != "sha256:00ff" || sec["TAILBEE_CLUSTER"] != "prod" || sec["TAILBEE_INSECURE_HTTP"] != nil {
		t.Fatalf("secret: %v", sec)
	}
	spec := kinds["DaemonSet"]["spec"].(map[string]any)["template"].(map[string]any)["spec"].(map[string]any)
	c := spec["containers"].([]any)[0].(map[string]any)
	if c["image"] != "ghcr.io/kidyoh/tailbee:1.2.3" || strings.Join(toStrings(c["args"]), " ") != "agent --kubernetes" {
		t.Fatalf("container: %v", c)
	}
	mounts := c["volumeMounts"].([]any)
	if m := mounts[0].(map[string]any); m["mountPath"] != "/var/log/pods" || m["readOnly"] != true {
		t.Fatalf("pod logs not mounted read-only: %v", m)
	}
	sc := c["securityContext"].(map[string]any)
	if sc["readOnlyRootFilesystem"] != true || sc["allowPrivilegeEscalation"] != false {
		t.Fatalf("security context: %v", sc)
	}

	plain := AgentManifest(ManifestOptions{Hub: "http://tailbee.tailbee.svc:7070", Token: "t", Insecure: true, Image: "x"})
	if !strings.Contains(plain, `TAILBEE_INSECURE_HTTP: "true"`) {
		t.Fatal("plain-HTTP hub without the opt-in")
	}
}

func toStrings(v any) []string {
	var out []string
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

func TestHubManifestParses(t *testing.T) {
	b, err := os.ReadFile("../../deploy/kubernetes/hub.yaml")
	if err != nil {
		t.Fatal(err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	var kinds []string
	for {
		var doc map[string]any
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("hub.yaml: %v", err)
		}
		if doc != nil {
			kinds = append(kinds, doc["kind"].(string))
		}
	}
	if strings.Join(kinds, ",") != "Namespace,PersistentVolumeClaim,Deployment,Service" {
		t.Fatalf("kinds: %v", kinds)
	}
}
