package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/dynamic/fake"

	"rknetes.su/rknetes/pkg/cluster"
	"rknetes.su/rknetes/pkg/controller"
)

const (
	namespace = "lab"
	podKind   = "Pod"
)

// resources are the kinds a lab may hold and what the API calls them.
var resources = map[string]string{
	podKind: "pods", "Service": "services", "Event": "events", "ConfigMap": "configmaps", "Node": "nodes",
	"EndpointSlice": "endpointslices", "CiliumNetworkPolicy": "ciliumnetworkpolicies",
	"ReestrEntry": "reestrentries", "ThrottlePolicy": "throttlepolicies", "WhitelistMode": "whitelistmodes",
	"SociallySignificantResource": "sociallysignificantresources", "AdvertisingPolicy": "advertisingpolicies",
}

// office is the API that the project's controllers and admission server work
// with: client-go's own in-memory one.
type office struct {
	c     *cluster.Client
	r     *controller.Controller
	start time.Time
	made  int
}

func open() *office {
	kinds := map[schema.GroupVersionResource]string{}
	for kind, resource := range resources {
		kinds[cluster.Resource(resource)] = kind + "List"
	}
	c := &cluster.Client{Dynamic: fake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), kinds)}
	return &office{c: c, r: &controller.Controller{C: c, Namespace: namespace}, start: time.Now().Add(-time.Hour)}
}

// parse reads the documents of a manifest.
func parse(manifest string) ([]*cluster.Object, error) {
	var out []*cluster.Object
	reader := yaml.NewYAMLOrJSONDecoder(bytes.NewBufferString(manifest), 4096)
	for {
		var raw runtime.RawExtension
		err := reader.Decode(&raw)
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("the manifest is not YAML: %w", err)
		}
		if len(raw.Raw) == 0 || string(raw.Raw) == "null" {
			continue
		}
		// The API's own decoder: it keeps whole numbers whole.
		o := &cluster.Object{}
		if err := o.UnmarshalJSON(raw.Raw); err != nil {
			return nil, fmt.Errorf("a document of the manifest is no Kubernetes object: %w", err)
		}
		if o.GetName() == "" || resources[o.GetKind()] == "" {
			return nil, fmt.Errorf("%s %q: this lab has no such object", o.GetKind(), o.GetName())
		}
		o.SetNamespace(namespace)
		out = append(out, o)
	}
}

// create makes objects as kubectl does, one after the other: each is a second
// younger than the one before.
func (o *office) create(ctx context.Context, objects ...*cluster.Object) error {
	for _, object := range objects {
		o.made++
		object.SetCreationTimestamp(metav1.NewTime(o.start.Add(time.Duration(o.made) * time.Second)))
		object.SetUID(types.UID(fmt.Sprintf("uid-%d", o.made)))
		if _, err := o.c.R(resources[object.GetKind()], namespace).Create(ctx, object, metav1.CreateOptions{}); err != nil {
			return fmt.Errorf("create %s %s: %w", object.GetKind(), object.GetName(), err)
		}
	}
	return nil
}

func (o *office) apply(ctx context.Context, manifest string) error {
	objects, err := parse(manifest)
	if err != nil {
		return err
	}
	return o.create(ctx, objects...)
}

func (o *office) list(ctx context.Context, kind string) ([]cluster.Object, error) {
	objects, err := o.c.List(ctx, resources[kind], namespace)
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", resources[kind], err)
	}
	return objects, nil
}

// get returns nil when there is no such object.
func (o *office) get(ctx context.Context, kind, name string) (*cluster.Object, error) {
	object, err := o.c.R(resources[kind], namespace).Get(ctx, name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s %s: %w", kind, name, err)
	}
	return object, nil
}

// condition returns the status and the reason of a condition.
func condition(o *cluster.Object, kind string) (status, reason string) {
	list, _ := o.Object["status"].(cluster.Map)
	all, _ := list["conditions"].([]any)
	for _, c := range all {
		if m, ok := c.(cluster.Map); ok && m["type"] == kind {
			return cluster.String(m, "status"), cluster.String(m, "reason")
		}
	}
	return "", ""
}
