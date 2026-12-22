package main

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/pion/webrtc/v4"
)

// A personal invitation contains a bearer URL and the public certificate of
// this server only. It never changes the machine's trusted certificates.
const profileName = "bvn-server.txt"
const profileLimit = 3000

var badProfile = errors.New("服务器配置无效，请向服主索取完整的 BVN1 连接码")
var gameVersion = regexp.MustCompile(`^3\.8\.(8(\.[0-9]{1,3})?|6\.6)$`)
var hostLabel = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

type serverProfile struct {
	invite, host, tag string
	relays            map[string]bool
	certificate       *x509.Certificate
	roots             *x509.CertPool
}

func parseProfile(line string) (*serverProfile, error) {
	line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
	if len(line) > profileLimit || strings.ContainsAny(line, " \r\n\t") {
		return nil, badProfile
	}
	p := strings.Split(line, "|")
	if (len(p) != 3 && len(p) != 4) || p[0] != "BVN1" {
		return nil, badProfile
	}
	if _, err := relayEndpoint(p[1]); err != nil {
		return nil, badProfile
	}
	u, err := url.Parse(p[1])
	if err != nil || u.String() != p[1] || u.ForceQuery || strings.ContainsAny(p[1], "#?%") || len(u.Host) > 253 {
		return nil, badProfile
	}
	host := u.Hostname()
	if addr, e := netip.ParseAddr(host); e == nil {
		if !addr.Is4() || !usableIP(addr) {
			return nil, badProfile
		}
	} else {
		labels := strings.Split(host, ".")
		if len(labels) < 2 || !strings.ContainsAny(labels[len(labels)-1], "abcdefghijklmnopqrstuvwxyz") {
			return nil, badProfile
		}
		for _, label := range labels {
			if !hostLabel.MatchString(label) {
				return nil, badProfile
			}
		}
	}
	s := &serverProfile{invite: p[1], host: host, relays: make(map[string]bool)}
	for _, ip := range strings.Split(p[2], ",") {
		a, err := netip.ParseAddr(ip)
		if err != nil || !a.Is4() || !usableIP(a) || len(s.relays) >= 8 {
			return nil, badProfile
		}
		s.relays[ip] = true
	}
	if len(p) == 4 && strings.HasPrefix(p[3], "ca:") {
		// Optional scoped public roots for hosts with automatically renewed
		// certificates and Windows runtimes without a current root store.
		s.roots = x509.NewCertPool()
		for _, encoded := range strings.Split(strings.TrimPrefix(p[3], "ca:"), ",") {
			der, err := base64.StdEncoding.Strict().DecodeString(encoded)
			if err != nil {
				return nil, badProfile
			}
			ca, err := x509.ParseCertificate(der)
			if err != nil || !ca.IsCA || ca.CheckSignatureFrom(ca) != nil {
				return nil, badProfile
			}
			s.roots.AddCert(ca)
		}
	} else if len(p) == 4 {
		der, err := base64.StdEncoding.Strict().DecodeString(p[3])
		if err != nil {
			return nil, badProfile
		}
		cert, err := x509.ParseCertificate(der)
		if err != nil || cert.IsCA || cert.VerifyHostname(host) != nil {
			return nil, badProfile
		}
		s.certificate = cert
	}
	sum := sha256.Sum256([]byte(line))
	s.tag = fmt.Sprintf("%X", sum[:4])
	return s, nil
}

func (s *serverProfile) tlsConfig() *tls.Config {
	cfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if s != nil {
		cfg.RootCAs = s.roots
	}
	if s != nil && s.certificate != nil {
		cfg.RootCAs = x509.NewCertPool()
		cfg.RootCAs.AddCert(s.certificate)
		// Normal hostname, validity and chain checks still take place first.
		cfg.VerifyConnection = func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 || !bytes.Equal(s.certificate.Raw, cs.PeerCertificates[0].Raw) {
				return errors.New("服务器证书已变更，请重新导入连接码")
			}
			return nil
		}
	}
	return cfg
}

// A room cannot redirect a packaged client to an unrelated STUN/TURN host.
func (s *serverProfile) acceptsICE(list []webrtc.ICEServer) bool {
	if s == nil {
		return true
	} // development clients use their explicit environment
	if len(list) != 1 || len(list[0].URLs) < 1 || len(list[0].URLs) > 2 {
		return false
	}
	for _, target := range list[0].URLs {
		u, err := url.Parse(target)
		if err != nil || u.Scheme != "turn" || u.Fragment != "" || (u.RawQuery != "transport=udp" && u.RawQuery != "transport=tcp") {
			return false
		}
		host, port, err := net.SplitHostPort(u.Opaque)
		n, e := strconv.Atoi(port)
		if err != nil || e != nil || n < 1024 || n > 65535 || strconv.Itoa(n) != port || host != s.host {
			return false
		}
	}
	return true
}

func readSmall(path string, n int64) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil || !stat.Mode().IsRegular() || stat.Size() > n {
		return "", badProfile
	}
	data, err := io.ReadAll(io.LimitReader(f, n+1))
	if err != nil || int64(len(data)) > n {
		return "", badProfile
	}
	return string(data), nil
}

type clientSettings struct {
	server                *serverProfile
	saved, build, problem string
	fixed                 bool
}

func loadSettings(dir, store, invite, relays, build string) clientSettings {
	s := clientSettings{build: build}
	if strings.EqualFold(filepath.Base(dir), "BVN-Online") {
		v, err := readSmall(filepath.Join(dir, "..", "version.json"), 4096)
		var game struct {
			Version string `json:"version"`
		}
		if err != nil || json.Unmarshal([]byte(strings.TrimPrefix(v, "\ufeff")), &game) != nil || !gameVersion.MatchString(game.Version) {
			s.problem = "请把 BVN-Online 放在原版 3.8.8 游戏的 version.json 旁"
			s.build = ""
			return s
		}
		digest := sha256.Sum256([]byte(build + "/" + game.Version))
		s.build = fmt.Sprintf("%x", digest[:6])
	}
	if store != "" {
		s.saved = filepath.Join(store, "BvnOnline", profileName)
	}
	if invite != "" {
		s.fixed = true
		s.server, _ = parseProfile("BVN1|" + strings.TrimSpace(invite) + "|" + strings.TrimSpace(relays))
		if s.server == nil {
			s.problem = "请检查 DVN_INVITE 和 DVN_RELAY_IPS"
		}
		return s
	}
	for _, path := range []string{filepath.Join(dir, profileName), s.saved} {
		if path == "" {
			continue
		}
		line, err := readSmall(path, profileLimit+8)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err == nil {
			s.server, err = parseProfile(line)
		}
		if err != nil {
			s.problem = "服务器配置无效，请重新导入连接码"
		}
		s.fixed = path != s.saved
		break
	}
	return s
}

func (s clientSettings) status(text string) message {
	m := message{T: "profile", Text: text}
	if s.server != nil {
		m.Code = s.server.tag
	}
	if text == "" {
		m.Text = s.problem
	}
	return m
}
func (s *clientSettings) configure(raw string) message {
	if s.build == "" {
		return s.status("")
	}
	next, err := parseProfile(raw)
	if err != nil {
		return s.status(err.Error())
	}
	s.server = next
	s.problem = ""
	if s.fixed {
		return s.status("已临时切换服务器。重启后使用原有配置。")
	}
	if s.saved == "" || saveSetting(s.saved, strings.TrimSpace(raw)) != nil {
		return s.status("已切换。配置未能保存，下次启动请重新导入。")
	}
	return s.status("已保存服务器。下次启动可以直接建房。")
}

func saveSetting(path, line string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".import-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(line + "\n")
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
