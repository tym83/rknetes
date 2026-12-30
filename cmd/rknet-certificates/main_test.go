package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic/fake"

	"rknetes.su/rknetes/pkg/cluster"
)

func TestIssuedCertificateServesItsNameOnly(t *testing.T) {
	now := time.Now()
	certificate, key, err := issue("maxlet.rknet-system.svc", now)
	if err != nil {
		t.Fatal(err)
	}
	pair, err := tls.X509KeyPair(certificate, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	for name, good := range map[string]bool{"maxlet.rknet-system.svc": true, "127.0.0.1": true, "watch-office.rknet-system.svc": false} {
		_, err := leaf.Verify(x509.VerifyOptions{Roots: pool, DNSName: name, CurrentTime: now})
		if (err == nil) != good {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestEnsureKeepsWhatExists(t *testing.T) {
	c := &cluster.Client{Dynamic: fake.NewSimpleDynamicClient(runtime.NewScheme())}
	first, err := ensure(context.Background(), c, "rknet-admission")
	if err != nil {
		t.Fatal(err)
	}
	second, err := ensure(context.Background(), c, "rknet-admission")
	if err != nil {
		t.Fatal(err)
	}
	if first == "" || first != second {
		t.Error("the second run issued another certificate")
	}
	s, err := c.R("secrets", namespace).Get(context.Background(), "admission-tls", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if raw, err := base64.StdEncoding.DecodeString(cluster.String(s.Object, "data", "tls.key")); err != nil || len(raw) == 0 {
		t.Errorf("the Secret has no key: %v", err)
	}
}

func TestSetCAReachesEveryWebhookOnce(t *testing.T) {
	hook := func() any { return cluster.Map{"clientConfig": cluster.Map{"service": cluster.Map{"name": "x"}}} }
	o := &unstructured.Unstructured{Object: cluster.Map{"webhooks": []any{hook(), hook()}}}
	if !setCA(o, "Y2E=") || setCA(o, "Y2E=") {
		t.Error("the certificate has to change the object the first time, and only then")
	}
	hooks, _, _ := unstructured.NestedSlice(o.Object, "webhooks")
	for _, h := range hooks {
		if cluster.String(h.(cluster.Map), "clientConfig", "caBundle") != "Y2E=" {
			t.Errorf("a webhook was left out: %v", h)
		}
	}
}
