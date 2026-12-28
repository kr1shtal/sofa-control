package netutil

import (
	"net"
	"sort"
	"strings"
)

type CandidateIP struct {
	IP        string
	Interface string
	Score     int
}

var virtualKeywords = []string{
	"wsl", "vethernet", "hyper-v", "docker", "vmware", "virtualbox",
	"vbox", "loopback", "tailscale", "zerotier", "hamachi", "radmin",
	"bluetooth", "npcap", "tun", "tap",
}

// DetectLANIPs returns active non-loopback IPv4 addresses sorted with physical Wi-Fi/Ethernet first.
func DetectLANIPs() []CandidateIP {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}

	var candidates []CandidateIP
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}

		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}

		nameLower := strings.ToLower(iface.Name)
		isVirtual := false
		for _, kw := range virtualKeywords {
			if strings.Contains(nameLower, kw) {
				isVirtual = true
				break
			}
		}

		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil {
				continue
			}
			ip4 := ip.To4()
			if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() {
				continue
			}

			score := 50
			if isVirtual {
				score -= 100
			}
			if strings.Contains(nameLower, "wi-fi") || strings.Contains(nameLower, "wifi") || strings.Contains(nameLower, "wlan") {
				score += 30
			} else if strings.Contains(nameLower, "ethernet") || strings.HasPrefix(nameLower, "eth") || strings.HasPrefix(nameLower, "en") {
				score += 25
			}
			if ip4[0] == 192 && ip4[1] == 168 {
				score += 20
			} else if ip4[0] == 10 {
				score += 10
			}

			candidates = append(candidates, CandidateIP{
				IP:        ip4.String(),
				Interface: iface.Name,
				Score:     score,
			})
		}
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		return candidates[i].Score > candidates[j].Score
	})

	return candidates
}

// PrimaryLANIP returns the best detected LAN IPv4 address or "127.0.0.1" as fallback.
func PrimaryLANIP() string {
	ips := DetectLANIPs()
	if len(ips) == 0 {
		return "127.0.0.1"
	}
	return ips[0].IP
}

// IsLoopbackRequest returns true only if remoteAddr originates from localhost (127.0.0.1 or ::1).
func IsLoopbackRequest(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
