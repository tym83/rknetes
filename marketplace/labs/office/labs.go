// Command office is the engine of the browser labs: the controllers and the
// admission server of RKNetes, working on objects in memory. The pages send a
// manifest, and get what the agencies made of it and what is still missing.
package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"rknetes.su/rknetes/pkg/admission"
	"rknetes.su/rknetes/pkg/cluster"
)

type request struct {
	Lab  string `json:"lab"`
	File string `json:"file"`
}

// answer is a table for the page, remarks under it, and what the learner has
// not done yet, empty when the lab is solved.
type answer struct {
	Head    []string   `json:"head"`
	Rows    [][]string `json:"rows"`
	Remarks []string   `json:"remarks"`
	Missing string     `json:"missing"`
}

var labs = map[string]func(context.Context, string) (answer, error){
	"throttle": throttle, "whitelist": whitelist, "integrity": integrity, "address": address, "erid": erid,
}

func respond(ctx context.Context, raw string) (string, error) {
	var r request
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		return "", fmt.Errorf("read the request: %w", err)
	}
	lab, ok := labs[r.Lab]
	if !ok {
		return "", fmt.Errorf("there is no lab %q", r.Lab)
	}
	a, err := lab(ctx, r.File)
	if err != nil {
		return "", err
	}
	out, err := json.Marshal(a)
	if err != nil {
		return "", fmt.Errorf("write the answer: %w", err)
	}
	return string(out), nil
}

// The worlds of the labs, as they are before the learner comes.
var (
	//go:embed worlds/throttle.yaml
	throttleWorld string
	//go:embed worlds/whitelist.yaml
	whitelistWorld string
	//go:embed worlds/integrity.yaml
	integrityWorld string
	//go:embed worlds/address.yaml
	addressWorld string
	//go:embed worlds/erid.yaml
	eridWorld string
)

// world makes the lab's objects and then the learner's, which may only be of
// the kinds named.
func world(ctx context.Context, own, manifest string, kinds ...string) (*office, []*cluster.Object, error) {
	o := open()
	if err := o.apply(ctx, own); err != nil {
		return nil, nil, err
	}
	objects, err := parse(manifest)
	if err != nil {
		return nil, nil, err
	}
	for _, object := range objects {
		if !strings.Contains(" "+strings.Join(kinds, " ")+" ", " "+object.GetKind()+" ") {
			return nil, nil, fmt.Errorf("this lab changes %s only, and the manifest has a %s", strings.Join(kinds, " and "), object.GetKind())
		}
	}
	return o, objects, nil
}

const (
	bandwidth = "kubernetes.io/egress-bandwidth"
	reachable = "Reachable" // a column
	payments  = "payments"  // a Pod
)

// throttle: a pattern slows down every Pod it matches.
func throttle(ctx context.Context, manifest string) (answer, error) {
	o, objects, err := world(ctx, throttleWorld, manifest, "ThrottlePolicy")
	if err != nil {
		return answer{}, err
	}
	if err := o.create(ctx, objects...); err != nil {
		return answer{}, err
	}
	if err := o.r.Throttle(ctx, namespace); err != nil {
		return answer{}, fmt.Errorf("the controller: %w", err)
	}
	pods, err := o.list(ctx, podKind)
	if err != nil {
		return answer{}, err
	}
	a := answer{Head: []string{"Pod", "Domain", "Bandwidth"}}
	for i := range pods {
		p := &pods[i]
		rate := p.GetAnnotations()[bandwidth]
		slow, meant := rate != "", p.GetName() == "short-links"
		switch {
		case meant && !slow:
			a.Missing = "short-links, the Pod behind t.co, is not slowed down."
		case !meant && slow && a.Missing == "":
			a.Missing = p.GetName() + " is slowed down as well."
		}
		if !slow {
			rate = "unlimited"
		}
		a.Rows = append(a.Rows, []string{p.GetName(), p.GetAnnotations()["rknetes.su/domain"], rate})
	}
	events, err := o.list(ctx, "Event")
	if err != nil {
		return answer{}, err
	}
	for i := range events {
		a.Remarks = append(a.Remarks, "Event "+cluster.String(events[i].Object, "reason")+": "+cluster.String(events[i].Object, "message"))
	}
	return a, nil
}

// whitelist: only approved resources are reachable, the queue is short, and
// nobody checks what they depend on.
func whitelist(ctx context.Context, manifest string) (answer, error) {
	o, objects, err := world(ctx, whitelistWorld, manifest, "SociallySignificantResource")
	if err != nil {
		return answer{}, err
	}
	if err := o.create(ctx, objects...); err != nil {
		return answer{}, err
	}
	if err := o.r.Whitelist(ctx, namespace); err != nil {
		return answer{}, fmt.Errorf("the controller: %w", err)
	}
	a := answer{Head: []string{"Step of a payment", reachable}}
	for _, step := range [][2]string{{"bank", payments}, {payments, "database"}, {payments, "sms"}} {
		open, err := o.open(ctx, step[0], step[1])
		if err != nil {
			return answer{}, err
		}
		if !open && a.Missing == "" {
			a.Missing = "A payment stops where " + step[0] + " calls " + step[1] + "."
		}
		a.Rows = append(a.Rows, []string{step[0] + " calls " + step[1], reach[open]})
	}
	if err := o.verdicts(ctx, &a); err != nil {
		return answer{}, err
	}
	smuggled, err := o.open(ctx, "bank", "smuggler")
	if err != nil {
		return answer{}, err
	}
	if smuggled && a.Missing == "" {
		a.Missing = "The whitelist lets the bank reach smuggler too."
	}
	return a, nil
}

// integrity: one endpoint that is not the resource's own closes all of it.
func integrity(ctx context.Context, manifest string) (answer, error) {
	o, objects, err := world(ctx, integrityWorld, manifest, "SociallySignificantResource", podKind, "EndpointSlice")
	if err != nil {
		return answer{}, err
	}
	if err := o.create(ctx, objects...); err != nil {
		return answer{}, err
	}
	if err := o.r.Whitelist(ctx, namespace); err != nil {
		return answer{}, fmt.Errorf("the controller: %w", err)
	}
	a := answer{Head: []string{"Connection", reachable}}
	open, err := o.open(ctx, "client", "gosuslugi-0")
	if err != nil {
		return answer{}, err
	}
	a.Rows = append(a.Rows, []string{"client calls gosuslugi-0", reach[open]})
	resource, err := o.get(ctx, "SociallySignificantResource", "gosuslugi")
	if err != nil {
		return answer{}, err
	}
	if resource == nil {
		return answer{}, errors.New("the resource gosuslugi is gone")
	}
	violations := cluster.Strings(resource.Object, "status", "violations")
	for _, v := range violations {
		a.Remarks = append(a.Remarks, "Violation "+v)
	}
	if err := o.verdicts(ctx, &a); err != nil {
		return answer{}, err
	}
	switch {
	case len(cluster.Strings(resource.Object, "spec", "allowedImages")) == 0 || len(cluster.Strings(resource.Object, "spec", "allowedServiceAccounts")) == 0:
		a.Missing = "The resource no longer says which images and service accounts are its own."
	case len(violations) > 0:
		a.Missing = fmt.Sprintf("Integrity violations left: %d.", len(violations))
	case !open:
		a.Missing = "gosuslugi is still closed."
	}
	return a, nil
}

// reuseAddress plays yesterday: the entry was made for telegram and the
// controller saw it, then telegram went and its address became free.
func (o *office) reuseAddress(ctx context.Context) error {
	entry := cluster.NewObject("rknetes.su/v1alpha1", "ReestrEntry", namespace, "telegram", cluster.Map{"podName": "telegram"})
	if err := o.create(ctx, entry); err != nil {
		return err
	}
	if err := o.r.Reestr(ctx, namespace); err != nil {
		return fmt.Errorf("the controller: %w", err)
	}
	if err := o.c.R("pods", namespace).Delete(ctx, "telegram", metav1.DeleteOptions{}); err != nil {
		return fmt.Errorf("delete telegram: %w", err)
	}
	return nil
}

// applyToAddress applies the manifest and gives its Pod the address that
// telegram had.
func (o *office) applyToAddress(ctx context.Context, objects []*cluster.Object) error {
	seen := map[string]bool{}
	for _, object := range objects {
		seen[object.GetKind()+"/"+object.GetName()] = true
		if object.GetKind() == podKind {
			object.Object["status"] = cluster.Map{"podIP": "10.42.0.17"}
			if err := o.create(ctx, object); err != nil {
				return err
			}
			continue
		}
		if err := o.c.Patch(ctx, "reestrentries", namespace, object.GetName(), cluster.Map{"spec": object.Object["spec"]}); err != nil {
			return fmt.Errorf("apply the entry: %w", err)
		}
	}
	if !seen["Pod/payment-api"] || !seen["ReestrEntry/telegram"] || len(seen) != 2 {
		return errors.New("the manifest has to hold the entry telegram and the Pod payment-api")
	}
	return nil
}

// address: the registry blocks an address, and the address outlives its Pod.
func address(ctx context.Context, manifest string) (answer, error) {
	o, objects, err := world(ctx, addressWorld, manifest, "ReestrEntry", podKind)
	if err != nil {
		return answer{}, err
	}
	if err := o.reuseAddress(ctx); err != nil {
		return answer{}, err
	}
	if err := o.applyToAddress(ctx, objects); err != nil {
		return answer{}, err
	}
	for range 2 { // the second look is of what the first one wrote
		if err := o.r.Reestr(ctx, namespace); err != nil {
			return answer{}, fmt.Errorf("the controller: %w", err)
		}
	}
	open, err := o.open(ctx, "client", "payment-api")
	if err != nil {
		return answer{}, err
	}
	a := answer{Head: []string{"Connection", reachable}, Rows: [][]string{{"client calls payment-api, 10.42.0.17", reach[open]}}}
	pod, err := o.get(ctx, podKind, "payment-api")
	if err != nil {
		return answer{}, err
	}
	if status, reason := condition(pod, "BornBlocked"); status != "" {
		a.Remarks = append(a.Remarks, "Pod payment-api: BornBlocked="+status+", "+reason)
	}
	applied, err := o.get(ctx, "ReestrEntry", "telegram")
	if err != nil {
		return answer{}, err
	}
	if status, reason := condition(applied, "Applied"); status != "" {
		a.Remarks = append(a.Remarks, "ReestrEntry telegram: Applied="+status+", "+reason)
	}
	if !open {
		a.Missing = "payment-api is still blocked at the address it inherited."
	}
	return a, nil
}

// erid: an Event that reports a success is an advertisement.
func erid(ctx context.Context, manifest string) (answer, error) {
	o, objects, err := world(ctx, eridWorld, manifest, "Event")
	if err != nil {
		return answer{}, err
	}
	want := map[string]string{
		"pulled": `Successfully pulled image "postgres:17"`, "started": "Started container postgres", "backoff": "Back-off restarting failed container postgres",
	}
	a := answer{Head: []string{"Event", "Message", "Admission"}}
	server := &admission.Server{C: o.c}
	for _, event := range objects {
		message := cluster.String(event.Object, "message")
		if want[event.GetName()] != message && a.Missing == "" {
			a.Missing = "The message of " + event.GetName() + " was changed. The policy asks for a mark, not for another message."
		}
		delete(want, event.GetName())
		verdict, err := admit(ctx, server, "/erid", event)
		if err != nil {
			return answer{}, err
		}
		if verdict != "" && a.Missing == "" {
			a.Missing = "The Event " + event.GetName() + " was refused."
		}
		if verdict == "" {
			verdict = "admitted"
		}
		a.Rows = append(a.Rows, []string{event.GetName(), message, verdict})
	}
	if len(want) > 0 && a.Missing == "" {
		a.Missing = "An Event is gone. All three have to be reported."
	}
	return a, nil
}

// admit asks the admission server the way the API server does, and returns
// why it refused.
func admit(ctx context.Context, server *admission.Server, path string, object *cluster.Object) (string, error) {
	review := admission.Review{APIVersion: "admission.k8s.io/v1", Kind: "AdmissionReview", Request: &admission.Request{
		UID: "lab", Namespace: namespace, Name: object.GetName(), Operation: "CREATE", Object: object.Object,
	}}
	body, err := json.Marshal(review)
	if err != nil {
		return "", fmt.Errorf("write the review: %w", err)
	}
	w := httptest.NewRecorder()
	server.ServeHTTP(w, httptest.NewRequestWithContext(ctx, http.MethodPost, path, bytes.NewReader(body)))
	review = admission.Review{}
	if err := json.NewDecoder(w.Body).Decode(&review); err != nil || review.Response == nil {
		return "", fmt.Errorf("the admission server answered %d", w.Code)
	}
	if review.Response.Allowed {
		return "", nil
	}
	return fmt.Sprintf("%d %s: %s", review.Response.Status.Code, review.Response.Status.Reason, review.Response.Status.Message), nil
}

// open says whether one Pod of the lab reaches another.
func (o *office) open(ctx context.Context, from, to string) (bool, error) {
	source, err := o.get(ctx, podKind, from)
	if err != nil {
		return false, err
	}
	target, err := o.get(ctx, podKind, to)
	if err != nil {
		return false, err
	}
	if source == nil || target == nil {
		return false, fmt.Errorf("the Pods %s and %s have to exist", from, to)
	}
	return o.reaches(ctx, source, target)
}

// verdicts adds what the controller wrote about each resource.
func (o *office) verdicts(ctx context.Context, a *answer) error {
	list, err := o.list(ctx, "SociallySignificantResource")
	if err != nil {
		return err
	}
	for i := range list {
		status, reason := condition(&list[i], "Whitelisted")
		if status == "" {
			status, reason = "not decided", "not approved"
		}
		a.Remarks = append(a.Remarks, "Resource "+list[i].GetName()+": Whitelisted="+status+", "+reason)
	}
	return nil
}

// reach is how a table names an open and a closed connection.
var reach = map[bool]string{true: "yes", false: "blocked"}
