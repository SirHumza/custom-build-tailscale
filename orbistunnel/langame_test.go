package main

import (
	"encoding/json"
	"net"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The LAN game peer forwards both TCP and UDP on one port, from
// 127.0.0.1 to the peer, on the same port number.
func TestLANGamePeerRules(t *testing.T) {
	def := lanGamePeer{Host: "gaming-pc"}
	var got []string
	for _, r := range def.rules() {
		got = append(got, r.String())
	}
	want := []string{
		"tcp 127.0.0.1:27015 -> gaming-pc:27015",
		"udp 127.0.0.1:27015 -> gaming-pc:27015",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("default port rules:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if a := def.address(); a != "127.0.0.1:27015" {
		t.Errorf("address = %q, want 127.0.0.1:27015", a)
	}

	alt := lanGamePeer{Host: "office-pc", Port: 27915}
	if r := alt.rules(); len(r) != 2 || r[0].String() != "tcp 127.0.0.1:27915 -> office-pc:27915" || r[1].String() != "udp 127.0.0.1:27915 -> office-pc:27915" {
		t.Errorf("custom port rules: %v", r)
	}

	if r := (lanGamePeer{}).rules(); r != nil {
		t.Errorf("no host: got %v, want no rules", r)
	}
	if cfg := (config{}); cfg.lanGameRules() != nil {
		t.Errorf("no peer in config: got %v", cfg.lanGameRules())
	}

	// An IPv6 peer address is bracketed in the target.
	v6 := lanGamePeer{Host: "fd7a:115c:a1e0::2"}
	if r := v6.rules(); len(r) != 2 || r[0].Target != "[fd7a:115c:a1e0::2]:27015" {
		t.Errorf("ipv6 peer rules: %v", r)
	}
}

func TestValidateLANGamePeer(t *testing.T) {
	for _, p := range []lanGamePeer{{}, {Host: "gaming-pc"}, {Host: "100.64.0.2", Port: 27015}, {Host: "fd7a::2"}} {
		if err := validateLANGamePeer(p); err != nil {
			t.Errorf("%v: unexpected error %v", p, err)
		}
	}
	for _, p := range []lanGamePeer{{Host: "bad host"}, {Host: "a/b"}} {
		if err := validateLANGamePeer(p); err == nil {
			t.Errorf("%v: expected an error", p)
		}
	}
}

// A new config exposes Remote Play's UDP ports and the LAN game port.
func TestDefaultUDPPortsIncludeLANGame(t *testing.T) {
	cfg := defaultConfig()
	for _, port := range []uint16{9295, 9296, 9297, 9302, 27015} {
		if !slices.Contains(cfg.UDPPorts, port) {
			t.Errorf("default udpPorts %v missing %d", cfg.UDPPorts, port)
		}
	}
}

// Setting a peer from the status page forwards its port on 127.0.0.1, in
// both protocols; clearing it takes the forward away again. A port already
// used by a Sunshine host or a user forward is refused.
func TestLANGameHandler(t *testing.T) {
	d := newTestDaemon(t)
	h := d.webHandler()
	const console = "127.0.0.1:5000"

	// A free port for both protocols, so the test does not depend on 27015
	// being free on the machine running it.
	_, portStr, _ := net.SplitHostPort(freePort(t))
	port, _ := strconv.Atoi(portStr)
	defer d.fwd.set(nil)

	w := request(t, h, "POST", "/api/langame", console, lanGamePeer{Host: "gaming-pc", Port: uint16(port)}, nil)
	if w.Code != 200 {
		t.Fatalf("set peer: %d %s", w.Code, w.Body)
	}
	if d.cfg.LANGamePeer == nil || d.cfg.LANGamePeer.Host != "gaming-pc" || d.cfg.LANGamePeer.Port != uint16(port) {
		t.Fatalf("peer in config: %+v", d.cfg.LANGamePeer)
	}
	if !d.fwd.listensOnTCP(uint16(port)) || !d.fwd.listensOnUDP(uint16(port)) {
		t.Error("the peer's port is not forwarded over both TCP and UDP")
	}
	saved, err := loadConfig(d.cfgPath)
	if err != nil || saved.LANGamePeer == nil || saved.LANGamePeer.Host != "gaming-pc" {
		t.Errorf("saved peer: %+v, %v", saved.LANGamePeer, err)
	}

	// The status page sees the peer and the address to use in the game.
	w = request(t, h, "GET", "/api/status", console, nil, nil)
	var st statusInfo
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st.LanGame.Host != "gaming-pc" || st.LanGame.Port != port || st.LanGame.Address != "127.0.0.1:"+portStr {
		t.Errorf("status lanGame: %+v", st.LanGame)
	}

	// A peer on a Sunshine host's port (47989) is refused and changes
	// nothing.
	d.cfg.SunshineHosts = []sunshineHost{{Host: "stream-pc"}}
	w = request(t, h, "POST", "/api/langame", console, lanGamePeer{Host: "other-pc", Port: 47989}, nil)
	if w.Code != 400 {
		t.Errorf("peer on a sunshine port: %d, want 400 (%s)", w.Code, w.Body)
	}
	if d.cfg.LANGamePeer == nil || d.cfg.LANGamePeer.Host != "gaming-pc" {
		t.Errorf("refused peer changed the config: %+v", d.cfg.LANGamePeer)
	}
	d.cfg.SunshineHosts = nil
	if err := d.fwd.set(d.localForwardRules()); err != nil {
		t.Fatal(err)
	}

	// A bad host name is refused.
	w = request(t, h, "POST", "/api/langame", console, lanGamePeer{Host: "bad host"}, nil)
	if w.Code != 400 {
		t.Errorf("bad host: %d, want 400", w.Code)
	}

	// Clearing the peer removes the forward.
	w = request(t, h, "POST", "/api/langame", console, lanGamePeer{Host: ""}, nil)
	if w.Code != 200 {
		t.Fatalf("clear peer: %d %s", w.Code, w.Body)
	}
	if d.cfg.LANGamePeer != nil {
		t.Errorf("peer after clearing: %+v", d.cfg.LANGamePeer)
	}
	if d.fwd.listensOnTCP(uint16(port)) || d.fwd.listensOnUDP(uint16(port)) {
		t.Error("the port is still forwarded after the peer was cleared")
	}
	if saved, _ := loadConfig(d.cfgPath); saved.LANGamePeer != nil {
		t.Errorf("cleared peer still in the saved config: %+v", saved.LANGamePeer)
	}
}

// dialLocalService must reach a service bound to loopback, and one bound to
// the console's LAN address only.
func TestDialLocalService(t *testing.T) {
	loop, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer loop.Close()
	port := uint16(loop.Addr().(*net.TCPAddr).Port)
	c, err := dialLocalService(port)
	if err != nil {
		t.Fatalf("loopback service: %v", err)
	}
	c.Close()

	ip := lanIP()
	if ip == "127.0.0.1" {
		t.Skip("no LAN address on this machine")
	}
	lan, err := net.Listen("tcp", net.JoinHostPort(ip, "0"))
	if err != nil {
		t.Fatal(err)
	}
	defer lan.Close()
	port = uint16(lan.Addr().(*net.TCPAddr).Port)
	// Some machines report a LAN address (a VPN interface, say) that cannot
	// be dialed even by the host itself; there is nothing to test on those.
	if probe, err := net.DialTimeout("tcp", net.JoinHostPort(ip, strconv.Itoa(int(port))), 2*time.Second); err != nil {
		t.Skipf("this machine cannot dial its own LAN address %s: %v", ip, err)
	} else {
		probe.Close()
	}
	c, err = dialLocalService(port)
	if err != nil {
		t.Fatalf("service bound to the LAN address %s: %v", ip, err)
	}
	c.Close()

	// Nothing listening: still an error, so the caller declines the
	// connection as before.
	ln, pc := listenBoth(t)
	_, pstr, _ := net.SplitHostPort(ln.Addr().String())
	ln.Close()
	pc.Close()
	if _, err := dialLocalService(uint16(mustAtoi(pstr))); err == nil {
		t.Error("a port with no service dialed successfully")
	}
}

func mustAtoi(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		panic(err)
	}
	return n
}
