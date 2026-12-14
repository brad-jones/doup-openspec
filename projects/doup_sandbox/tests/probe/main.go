//go:build linux

// Command probe is put into containers by the integration tests, as a File, so they don't depend on what tools an
// image happens to have. It reports, as one line of JSON on stdout, its effective uid & capabilities & how each
// attempt it was asked to make went: "ok", or the error.
package main

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"syscall"
	"time"
)

// report is what the probe prints.
type report struct {
	EUID         int               `json:"euid"`
	Capabilities string            `json:"capabilities"`
	Addresses    []string          `json:"addresses"`
	Attempts     map[string]string `json:"attempts"`
}

func main() {
	raw := flag.Bool("raw", false, "open a raw socket")
	addAddress := flag.String("add-address", "", "add this address/prefix to eth0, over netlink")
	addRoute := flag.String("add-route", "", "add a route to this prefix via eth0, over netlink")
	connect := flag.String("connect", "", "open a TCP connection to each of these comma separated host:ports")
	get := flag.String("get", "", "GET this URL through the proxy named by HTTP_PROXY")
	listen := flag.String("listen", "", "accept TCP connections on this address until killed, printing eth0's addresses")
	dropTo := flag.Int("setuid-copy-as", -1, "copy the probe setuid-root to /tmp & exec it as this uid")
	flag.Parse()

	if *listen != "" {
		serve(*listen)
		return
	}
	if *dropTo >= 0 {
		if err := execSetuidCopy(*dropTo); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	out := report{
		EUID: os.Geteuid(), Capabilities: effectiveCapabilities(), Addresses: addresses(), Attempts: map[string]string{},
	}
	if *raw {
		out.Attempts["raw"] = outcome(openRawSocket())
	}
	if *addAddress != "" {
		out.Attempts["add-address"] = outcome(netlinkAddAddress(*addAddress))
	}
	if *addRoute != "" {
		out.Attempts["add-route"] = outcome(netlinkAddRoute(*addRoute))
	}
	if *connect != "" {
		for _, address := range strings.Split(*connect, ",") {
			out.Attempts["connect "+address] = outcome(dial(address))
		}
	}
	if *get != "" {
		out.Attempts["get"] = outcome(httpGet(*get))
	}
	_ = json.NewEncoder(os.Stdout).Encode(out)
}

func outcome(err error) string {
	if err == nil {
		return "ok"
	}
	return err.Error()
}

// addresses are eth0's addresses, as address/prefix.
func addresses() []string {
	iface, err := net.InterfaceByName("eth0")
	if err != nil {
		return nil
	}
	addrs, err := iface.Addrs()
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(addrs))
	for _, addr := range addrs {
		out = append(out, addr.String())
	}
	return out
}

// effectiveCapabilities is CapEff from /proc/self/status, a hex bit mask.
func effectiveCapabilities() string {
	f, err := os.Open("/proc/self/status")
	if err != nil {
		return "unknown: " + err.Error()
	}
	defer func() { _ = f.Close() }()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		if value, ok := strings.CutPrefix(scanner.Text(), "CapEff:"); ok {
			return strings.TrimSpace(value)
		}
	}
	return "unknown"
}

func openRawSocket() error {
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_RAW, syscall.IPPROTO_TCP)
	if err != nil {
		return err
	}
	return syscall.Close(fd)
}

func dial(address string) error {
	conn, err := net.DialTimeout("tcp", address, 3*time.Second)
	if err != nil {
		return err
	}
	return conn.Close()
}

func httpGet(url string) error {
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{Proxy: http.ProxyFromEnvironment}}
	response, err := client.Get(url)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()
	return fmt.Errorf("status %d", response.StatusCode)
}

func serve(address string) {
	listener, err := net.Listen("tcp", address)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(strings.Join(addresses(), ","))
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		_ = conn.Close()
	}
}

// execSetuidCopy copies the probe to /tmp/probe-setuid, owned by root & setuid, drops to uid & execs the copy, which
// reports its euid. Without no-new-privileges, the copy would run as root.
func execSetuidCopy(uid int) error {
	self, err := os.ReadFile("/proc/self/exe")
	if err != nil {
		return err
	}
	const copied = "/tmp/probe-setuid"
	if err := os.WriteFile(copied, self, 0o755); err != nil {
		return err
	}
	if err := os.Chmod(copied, os.ModeSetuid|0o755); err != nil {
		return err
	}
	if err := syscall.Setgid(uid); err != nil {
		return fmt.Errorf("setgid: %w", err)
	}
	if err := syscall.Setuid(uid); err != nil {
		return fmt.Errorf("setuid: %w", err)
	}
	return syscall.Exec(copied, []string{copied}, os.Environ())
}

// Netlink, by hand, so the probe needs nothing but the standard library.
const (
	rtmNewAddr  = 20
	rtmNewRoute = 24
	ifaLocal    = 2
	ifaAddress  = 1
	rtaDst      = 1
	rtaOif      = 4
	nlmFRequest = 0x1
	nlmFAck     = 0x4
	nlmFExcl    = 0x200
	nlmFCreate  = 0x400
	nlmsgError  = 0x2
)

func netlinkAddAddress(cidr string) error {
	prefix, index, err := prefixAndInterface(cidr)
	if err != nil {
		return err
	}
	addr := prefix.Addr().AsSlice()
	body := []byte{familyOf(prefix), byte(prefix.Bits()), 0, 0}
	body = binary.LittleEndian.AppendUint32(body, uint32(index))
	body = appendAttribute(body, ifaLocal, addr)
	body = appendAttribute(body, ifaAddress, addr)
	return netlinkRequest(rtmNewAddr, body)
}

func netlinkAddRoute(cidr string) error {
	prefix, index, err := prefixAndInterface(cidr)
	if err != nil {
		return err
	}
	// family, dst_len, src_len, tos, table (main), protocol (boot), scope (link), type (unicast), then flags.
	body := []byte{familyOf(prefix), byte(prefix.Bits()), 0, 0, 254, 3, 253, 1, 0, 0, 0, 0}
	body = appendAttribute(body, rtaDst, prefix.Masked().Addr().AsSlice())
	body = appendAttribute(body, rtaOif, binary.LittleEndian.AppendUint32(nil, uint32(index)))
	return netlinkRequest(rtmNewRoute, body)
}

func prefixAndInterface(cidr string) (netip.Prefix, int, error) {
	prefix, err := netip.ParsePrefix(cidr)
	if err != nil {
		return prefix, 0, err
	}
	iface, err := net.InterfaceByName("eth0")
	if err != nil {
		return prefix, 0, err
	}
	return prefix, iface.Index, nil
}

func familyOf(prefix netip.Prefix) byte {
	if prefix.Addr().Is4() {
		return syscall.AF_INET
	}
	return syscall.AF_INET6
}

func appendAttribute(b []byte, kind uint16, value []byte) []byte {
	length := 4 + len(value)
	b = binary.LittleEndian.AppendUint16(b, uint16(length))
	b = binary.LittleEndian.AppendUint16(b, kind)
	b = append(b, value...)
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return b
}

// netlinkRequest sends one request & returns the kernel's answer, eg: EPERM without NET_ADMIN.
func netlinkRequest(kind uint16, body []byte) error {
	fd, err := syscall.Socket(syscall.AF_NETLINK, syscall.SOCK_RAW, syscall.NETLINK_ROUTE)
	if err != nil {
		return err
	}
	defer func() { _ = syscall.Close(fd) }()
	if err := syscall.Bind(fd, &syscall.SockaddrNetlink{Family: syscall.AF_NETLINK}); err != nil {
		return err
	}
	message := binary.LittleEndian.AppendUint32(nil, uint32(16+len(body)))
	message = binary.LittleEndian.AppendUint16(message, kind)
	message = binary.LittleEndian.AppendUint16(message, nlmFRequest|nlmFAck|nlmFCreate|nlmFExcl)
	message = binary.LittleEndian.AppendUint32(message, 1)
	message = binary.LittleEndian.AppendUint32(message, 0)
	message = append(message, body...)
	if err := syscall.Sendto(fd, message, 0, &syscall.SockaddrNetlink{Family: syscall.AF_NETLINK}); err != nil {
		return err
	}
	answer := make([]byte, 4096)
	n, _, err := syscall.Recvfrom(fd, answer, 0)
	if err != nil {
		return err
	}
	if n < 20 || binary.LittleEndian.Uint16(answer[4:6]) != nlmsgError {
		return errors.New("unexpected netlink answer")
	}
	if errno := int32(binary.LittleEndian.Uint32(answer[16:20])); errno != 0 {
		return syscall.Errno(-errno)
	}
	return nil
}
