// Command rknet-certificates gives the agencies of a new cluster their serving
// certificates. The node image is public, so it can't carry them. A Secret that
// exists is kept, and the webhooks are told to trust what is in it.
package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"log"
	"math/big"
	"net"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"rknetes.su/rknetes/pkg/cluster"
)

const (
	namespace = "rknet-system"
	validity  = 10 * 365 * 24 * time.Hour
)

func main() {
	ctx, stop := context.WithTimeout(context.Background(), time.Minute)
	defer stop()
	if err := run(ctx); err != nil {
		stop()
		log.Fatal(err)
	}
}

// admissionService is the Service whose certificate the API server has to trust.
const admissionService = "rknet-admission"

func run(ctx context.Context) error {
	c, err := cluster.New("", "")
	if err != nil {
		return fmt.Errorf("connect to the cluster: %w", err)
	}
	if err := c.Guard(ctx); err != nil {
		return fmt.Errorf("check the cluster: %w", err)
	}
	var ca string
	for _, service := range []string{admissionService, "maxlet", "watch-office"} {
		certificate, err := ensure(ctx, c, service)
		if err != nil {
			return err
		}
		if service == admissionService {
			ca = certificate
		}
	}
	for resource, name := range map[string]string{"validatingwebhookconfigurations": "rknet-agencies", "mutatingwebhookconfigurations": "rknet-origin"} {
		if err := trust(ctx, c, resource, name, ca); err != nil {
			return err
		}
	}
	return nil
}

// secretName follows hack/stand/install.sh: the admission Service is the only
// one whose Secret has another name.
func secretName(service string) string {
	if service == admissionService {
		return "admission-tls"
	}
	return service + "-tls"
}

// ensure returns the base64 of the certificate a service has, or gets now.
func ensure(ctx context.Context, c *cluster.Client, service string) (string, error) {
	secrets, name := c.R("secrets", namespace), secretName(service)
	old, err := secrets.Get(ctx, name, metav1.GetOptions{})
	if err == nil {
		log.Printf("%s: kept", name)
		return cluster.String(old.Object, "data", "tls.crt"), nil
	}
	if !apierrors.IsNotFound(err) {
		return "", fmt.Errorf("read %s: %w", name, err)
	}
	certificate, key, err := issue(service+"."+namespace+".svc", time.Now())
	if err != nil {
		return "", fmt.Errorf("issue %s: %w", name, err)
	}
	encoded := base64.StdEncoding.EncodeToString(certificate)
	secret := &unstructured.Unstructured{Object: cluster.Map{
		"apiVersion": "v1", "kind": "Secret", "type": "kubernetes.io/tls",
		"metadata": cluster.Map{"name": name, "namespace": namespace},
		"data":     cluster.Map{"tls.crt": encoded, "tls.key": base64.StdEncoding.EncodeToString(key)},
	}}
	if _, err := secrets.Create(ctx, secret, metav1.CreateOptions{}); err != nil {
		return "", fmt.Errorf("create %s: %w", name, err)
	}
	log.Printf("%s: issued", name)
	return encoded, nil
}

// issue makes a certificate that is its own authority, for one DNS name of the
// cluster and for a port forwarded to this computer.
func issue(name string, now time.Time) (certificate, key []byte, err error) {
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("make a key: %w", err)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return nil, nil, fmt.Errorf("make a serial number: %w", err)
	}
	template := &x509.Certificate{
		SerialNumber: serial, Subject: pkix.Name{CommonName: name},
		DNSNames: []string{name, name + ".cluster.local"}, IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(validity),
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IsCA:        true, BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, private.Public(), private)
	if err != nil {
		return nil, nil, fmt.Errorf("sign: %w", err)
	}
	raw, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		return nil, nil, fmt.Errorf("encode the key: %w", err)
	}
	return bytes.TrimSpace(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: raw}), nil
}

// trust writes the certificate into every webhook of a configuration.
func trust(ctx context.Context, c *cluster.Client, resource, name, ca string) error {
	configurations := c.Dynamic.Resource(schema.GroupVersionResource{Group: "admissionregistration.k8s.io", Version: "v1", Resource: resource})
	o, err := configurations.Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("read %s: %w", name, err)
	}
	if !setCA(o, ca) {
		return nil
	}
	if _, err := configurations.Update(ctx, o, metav1.UpdateOptions{}); err != nil {
		return fmt.Errorf("update %s: %w", name, err)
	}
	log.Printf("%s: trusts the certificate", name)
	return nil
}

// setCA reports whether it changed anything.
func setCA(o *unstructured.Unstructured, ca string) bool {
	hooks, _, _ := unstructured.NestedSlice(o.Object, "webhooks")
	changed := false
	for _, h := range hooks {
		hook, ok := h.(cluster.Map)
		if !ok || cluster.String(hook, "clientConfig", "caBundle") == ca {
			continue
		}
		if err := unstructured.SetNestedField(hook, ca, "clientConfig", "caBundle"); err == nil {
			changed = true
		}
	}
	if changed {
		_ = unstructured.SetNestedSlice(o.Object, hooks, "webhooks")
	}
	return changed
}
