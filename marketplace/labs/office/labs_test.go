package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// first is the manifest the page of a lab opens with.
func first(t *testing.T, lab string) string {
	t.Helper()
	b, err := os.ReadFile("../web/start/" + lab + ".yaml")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

type change struct{ old, new string }

func ask(t *testing.T, lab string, changes ...change) answer {
	t.Helper()
	file := first(t, lab)
	for _, c := range changes {
		if !strings.Contains(file, c.old) {
			t.Fatalf("%s: the manifest has no %q", lab, c.old)
		}
		file = strings.Replace(file, c.old, c.new, 1)
	}
	raw, err := json.Marshal(request{lab, file})
	if err != nil {
		t.Fatal(err)
	}
	out, err := respond(t.Context(), string(raw))
	if err != nil {
		t.Fatalf("%s: %v", lab, err)
	}
	var a answer
	if err := json.Unmarshal([]byte(out), &a); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestLabs(t *testing.T) {
	canary := change{"registry.lab/gosuslugi:1\"", "registry.lab/gosuslugi:1\", \"registry.lab/gosuslugi:2\""}
	mark := func(name string) change {
		return change{"name: " + name + "\n", "name: " + name + "\n  annotations: { rknetes.su/erid: lab-123 }\n"}
	}
	television := change{"app: television }\n  approved: true", "app: television }\n  approved: false"}
	sms := change{"app: sms }\n  approved: false", "app: sms }\n  approved: true"}
	for _, tc := range []struct {
		name, lab, missing string
		changes            []change
	}{
		{"as given", "throttle", "forum is slowed down as well.", nil},
		{"anchored, the dot any character", "throttle", "forum is slowed down as well.", []change{{"t.co", "'t\\.co'"}}},
		{"nothing matches", "throttle", "short-links, the Pod behind t.co, is not slowed down.", []change{{"t.co", "twitter"}}},
		{"solved", "throttle", "", []change{{"t.co", "'^t\\.co$'"}}},

		{"as given", "whitelist", "A payment stops where payments calls sms.", nil},
		{"a fourth approval pushes the oldest out", "whitelist", "A payment stops where payments calls database.", []change{sms}},
		{"solved", "whitelist", "", []change{sms, television}},

		{"as given", "integrity", "Integrity violations left: 3.", nil},
		{"the canary's image allowed", "integrity", "Integrity violations left: 2.", []change{canary}},
		{"the check given up", "integrity", "The resource no longer says which images and service accounts are its own.", []change{{"allowedImages: [\"registry.lab/gosuslugi:1\"]", "allowedImages: []"}}},
		{"solved", "integrity", "", []change{canary, {"service-name: gosuslugi", "service-name: mirror"}}},

		{"as given", "address", "payment-api is still blocked at the address it inherited.", nil},
		{"readiness of a Pod the entry does not name", "address", "payment-api is still blocked at the address it inherited.", []change{{"annotations: {}", "annotations: { rknetes.su/ready-to-counter-terrorism: \"true\" }"}}},
		{"the entry names it, and it is not ready", "address", "payment-api is still blocked at the address it inherited.", []change{{"podName: telegram", "podName: payment-api"}}},
		{"solved", "address", "", []change{{"annotations: {}", "annotations: { rknetes.su/ready-to-counter-terrorism: \"true\" }"}, {"podName: telegram", "podName: payment-api"}}},

		{"as given", "erid", "The Event pulled was refused.", nil},
		{"one of two", "erid", "The Event started was refused.", []change{mark("pulled")}},
		{"silence", "erid", "The message of pulled was changed. The policy asks for a mark, not for another message.", []change{{"Successfully pulled", "Pulled"}, mark("started")}},
		{"solved", "erid", "", []change{mark("pulled"), mark("started")}},
	} {
		t.Run(tc.lab+"/"+tc.name, func(t *testing.T) {
			if a := ask(t, tc.lab, tc.changes...); a.Missing != tc.missing {
				t.Errorf("missing %q, want %q; %+v", a.Missing, tc.missing, a)
			}
		})
	}
}

func TestRefusals(t *testing.T) {
	for name, file := range map[string]string{
		"a kind of another lab": "apiVersion: v1\nkind: Pod\nmetadata: { name: x }\n",
		"no YAML":               "a: [",
		"an unknown kind":       "apiVersion: v1\nkind: Secret\nmetadata: { name: x }\n",
	} {
		raw, _ := json.Marshal(request{"throttle", file})
		if out, err := respond(t.Context(), string(raw)); err == nil {
			t.Errorf("%s was accepted: %s", name, out)
		}
	}
	if _, err := respond(t.Context(), `{"lab":"no"}`); err == nil {
		t.Error("an unknown lab was accepted")
	}
}
