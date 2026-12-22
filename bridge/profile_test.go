package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"
)

const testProfile = "BVN1|https://192.0.2.30/0123456789abcdef0123456789abcdef0123/|192.0.2.30"

func TestServerProfile(t *testing.T) {
	s, e := parseProfile("\ufeff" + testProfile + "\r\n")
	if e != nil || s.tag == "" || s.certificate != nil {
		t.Fatal("valid profile rejected")
	}
	if !s.allowedRelay("192.0.2.30") || s.allowedRelay("192.0.2.31") {
		t.Fatal("wrong room relay")
	}
	ok := func(addr string) bool { return s.acceptsICE([]webrtc.ICEServer{{URLs: []string{addr}}}) }
	if !ok("turn:192.0.2.30:3478?transport=udp") || !ok("turn:192.0.2.30:13478?transport=tcp") {
		t.Fatal("wrong server rejected")
	}
	for _, addr := range []string{"turn:127.0.0.1:3478?transport=udp", "turn:192.0.2.30:80?transport=tcp", "turn:x@192.0.2.30:3478?transport=tcp", "turn:192.0.2.30:3478", "stun:192.0.2.30:3478", "turn:192.0.2.30:0?transport=udp"} {
		if ok(addr) {
			t.Fatal("unexpected target accepted")
		}
	}
	for _, bad := range []string{"", "not-a-code", testProfile + "|junk", testProfile + "|", testProfile + "\n" + testProfile, testProfile + "|" + strings.Repeat("A", profileLimit),
		strings.Replace(testProfile, "https", "http", 1), strings.Replace(testProfile, "https://", "https://abc@", 1),
		strings.Replace(testProfile, ".30/", ".30:443/", 1), strings.Replace(testProfile, "/|", "/?test=1|", 1),
		strings.Replace(testProfile, "/|", "/#|", 1), strings.Replace(testProfile, "/|", "/?|", 1),
		strings.Replace(testProfile, ".30/", ".30./", 1),
		strings.Replace(testProfile, "0123/", "012/ ", 1),
		strings.ReplaceAll(testProfile, "192.0.2.30", "127.0.0.1"), strings.ReplaceAll(testProfile, "192.0.2.30", "169.254.169.254"),
		testProfile + ",::1", testProfile + ",127.0.0.1", testProfile + ",host", testProfile + ",192.0.2.00"} {
		if _, e := parseProfile(bad); e == nil {
			t.Errorf("bad profile accepted (%d bytes)", len(bad))
		}
	}
	domain := strings.Replace(testProfile, "192.0.2.30", "match.example.org", 1)
	if _, e := parseProfile(domain); e != nil {
		t.Fatal("valid DNS name rejected")
	}
}

func TestProfileSelection(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "BVN-Online")
	store := filepath.Join(root, "settings")
	bind := func() clientSettings { return loadSettings(dir, store, "", "", defaultBuild) }
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	version := func(v string) { write(filepath.Join(root, "version.json"), fmt.Sprintf(`{"version":"%s"}`, v)) }
	for _, v := range []string{"", "3.7", "3.8.8.xx", "3.8.80.6", "4.0.0"} {
		version(v)
		current := bind()
		if current.build != "" || current.configure(testProfile).Code != "" {
			t.Fatal("unsupported layout accepted")
		}
	}
	version("3.8.8.6")
	a := bind()
	if len(a.build) != 12 || a.problem != "" || a.server != nil {
		t.Fatal("first start")
	}
	tag := a.configure(testProfile).Code
	if tag == "" || bind().server.tag != tag {
		t.Fatal("paste not saved")
	}
	if a.configure("anything").Code != tag || bind().server.tag != tag {
		t.Fatal("bad paste replaced a working profile")
	}
	b := strings.Replace(testProfile, "01234567", "f1234567", 1)
	if a.configure(b).Code == tag || bind().server.tag == tag {
		t.Fatal("cannot switch server")
	}
	version("3.8.8")
	if bind().build == "" || a.build == bind().build {
		t.Fatal("game revisions can cross")
	}
	version("3.8.8.6")
	write(filepath.Join(dir, profileName), testProfile)
	original := bind()
	if original.server.tag != tag || !original.fixed {
		t.Fatal("portable profile ignored")
	}
	if original.configure(b).Code == tag || bind().server.tag != tag {
		t.Fatal("temporary switch overwrote portable configuration")
	}
	write(filepath.Join(dir, profileName), strings.Repeat("a", profileLimit+10))
	if bind().server != nil {
		t.Fatal("bad local file silently fell through to another server")
	}
}

func makeLocalCert(t *testing.T, ip string, end time.Time) (tls.Certificate, string) {
	t.Helper()
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	c := &x509.Certificate{SerialNumber: big.NewInt(1), IPAddresses: []net.IP{net.ParseIP(ip)}, NotBefore: time.Now().Add(-2 * time.Hour), NotAfter: end, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, BasicConstraintsValid: true}
	der, e := x509.CreateCertificate(rand.Reader, c, c, &key.PublicKey, key)
	if e != nil {
		t.Fatal(e)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, testProfile + "|" + base64.StdEncoding.EncodeToString(der)
}
func TestPinScopeAndExpiry(t *testing.T) {
	expires := time.Now().Add(time.Hour)
	cert, line := makeLocalCert(t, "192.0.2.30", expires)
	_, other := makeLocalCert(t, "192.0.2.30", expires)
	_, wrong := makeLocalCert(t, "192.0.2.31", expires)
	expired, old := makeLocalCert(t, "192.0.2.30", time.Now().Add(-time.Hour))
	if _, e := parseProfile(wrong); e == nil {
		t.Fatal("server name not verified")
	}
	request := func(c tls.Certificate, p string) bool {
		s, e := parseProfile(p)
		if e != nil {
			return false
		}
		server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
		server.TLS = &tls.Config{Certificates: []tls.Certificate{c}}
		server.StartTLS()
		defer server.Close()
		client := roomHTTPClient(s)
		defer client.CloseIdleConnections()
		tr := client.Transport.(*http.Transport)
		if tr.TLSClientConfig.InsecureSkipVerify {
			t.Fatal("normal certificate verification disabled")
		}
		tr.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
		}
		resp, e := client.Get(s.invite)
		if e != nil {
			return false
		}
		defer resp.Body.Close()
		return resp.StatusCode == 204
	}
	if !request(cert, line) || request(cert, other) || request(cert, testProfile) || request(expired, old) {
		t.Fatal("incorrect local trust scope")
	}
}

func TestScopedProfileRoots(t *testing.T) {
	// Some runtimes do not have a recent public root store. A supplied
	// root set must stay private to this one connection profile.
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	root := &x509.Certificate{
		SerialNumber: big.NewInt(11), NotBefore: time.Now().Add(-time.Hour),
		NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageCertSign,
		IsCA: true, BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, root, root, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	line := testProfile + "|ca:" + base64.StdEncoding.EncodeToString(der)
	s, err := parseProfile(line)
	if err != nil || s.roots == nil || s.tlsConfig().RootCAs != s.roots || s.tlsConfig().InsecureSkipVerify {
		t.Fatal("profile root not scoped")
	}
	plain, err := parseProfile(testProfile)
	if err != nil || plain.tlsConfig().RootCAs != nil {
		t.Fatal("another profile inherited the roots")
	}
	_, endEntity := makeLocalCert(t, "192.0.2.30", time.Now().Add(time.Hour))
	for _, bad := range []string{testProfile + "|ca:", line + ",", line + ",junk",
		strings.Replace(endEntity, testProfile+"|", testProfile+"|ca:", 1)} {
		if _, err := parseProfile(bad); err == nil {
			t.Fatal("invalid root accepted")
		}
	}
}

func TestUIProfilePrivacy(t *testing.T) {
	// The profile line and bearer URL must never be echoed to the game.
	in, out := new(bytes.Buffer), new(bytes.Buffer)
	enc := json.NewEncoder(in)
	for _, cmd := range []message{{T: "create"}, {T: "configure", Text: testProfile}, {T: "configure", Text: "not valid"}, {T: "quit"}} {
		if err := enc.Encode(cmd); err != nil {
			t.Fatal(err)
		}
	}
	// Hold stdin open until quit. An early EOF would cancel the helper
	// before it actually handled the two configuration requests.
	r, w := io.Pipe()
	defer w.Close()
	serveUI(io.MultiReader(in, r), out, clientSettings{build: defaultBuild, fixed: true}, false)
	if strings.Contains(out.String(), "192.0.2") || strings.Contains(out.String(), "0123456789abcdef") {
		t.Fatal("configuration exposed")
	}
	s, _ := parseProfile(testProfile)
	dec := json.NewDecoder(out)
	for pos, kind := range []string{"hello", "profile", "error", "profile", "profile"} {
		var got message
		if err := dec.Decode(&got); err != nil || got.T != kind {
			t.Fatalf("reply %d missing or out of order", pos)
		}
		if pos >= 3 && (got.Code != s.tag || got.Text == "") {
			t.Fatal("valid server not retained after a bad paste")
		}
	}
}
