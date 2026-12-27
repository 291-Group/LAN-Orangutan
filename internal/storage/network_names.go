package storage

import (
	"net/netip"
	"strings"
	"unicode"

	"github.com/291-Group/LAN-Orangutan/internal/types"
	"github.com/291-Group/LAN-Orangutan/internal/uerr"
)

// MaxNetworkNameLen matches the group and location limits, so a name fits on a
// network card without wrapping.
const MaxNetworkNameLen = 32

// maxNetworkNames bounds how many networks can be named. Nobody has this many,
// but the list is user input and is kept in every save of the state file.
const maxNetworkNames = 256

// canonicalCIDR returns the network in the form scans and cards use
// (192.168.1.0/24), so "192.168.1.7/24" and "192.168.1.0/24" name the same
// network.
func canonicalCIDR(cidr string) (string, error) {
	p, err := netip.ParsePrefix(strings.TrimSpace(cidr))
	if err != nil {
		return "", uerr.Newf("network.invalid", "%q is not a valid network (use CIDR form, e.g. 192.168.1.0/24)", "value", cidr)
	}
	return p.Masked().String(), nil
}

// validateNetworkName trims a network name and checks it is short enough and
// free of control characters.
func validateNetworkName(name string) (string, error) {
	name = strings.TrimSpace(name)
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", uerr.New("networkName.controlChars", "network name cannot contain control characters")
		}
	}
	if len([]rune(name)) > MaxNetworkNameLen {
		return "", uerr.Newf("networkName.tooLong", "network name cannot be longer than %d characters", "max", MaxNetworkNameLen)
	}
	return name, nil
}

// SetNetworkName gives a network the user's own name ("Home Network"), shown
// in place of the one made up from its interface. An empty name removes it.
// Names are kept by network, not by interface, so they survive restarts, a
// renamed interface and every scan.
func (s *Storage) SetNetworkName(cidr, name string) (string, string, error) {
	c, err := canonicalCIDR(cidr)
	if err != nil {
		return "", "", err
	}
	n, err := validateNetworkName(name)
	if err != nil {
		return "", "", err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncLocked()

	if n == "" {
		if _, ok := s.state.NetworkNames[c]; !ok {
			return c, "", nil
		}
		delete(s.state.NetworkNames, c)
		if len(s.state.NetworkNames) == 0 {
			s.state.NetworkNames = nil
		}
		return c, "", s.saveState()
	}
	if _, ok := s.state.NetworkNames[c]; !ok && len(s.state.NetworkNames) >= maxNetworkNames {
		return "", "", uerr.Newf("networkName.tooMany", "at most %d networks can be named", "max", maxNetworkNames)
	}
	if s.state.NetworkNames == nil {
		s.state.NetworkNames = map[string]string{}
	}
	s.state.NetworkNames[c] = n
	return c, n, s.saveState()
}

// NetworkNames returns a copy of the user's network names, keyed by CIDR.
func (s *Storage) NetworkNames() map[string]string {
	defer s.readLock()()
	out := make(map[string]string, len(s.state.NetworkNames))
	for k, v := range s.state.NetworkNames {
		out[k] = v
	}
	return out
}

// NameNetworks fills in Name on each network the user has named. The slice is
// changed in place and returned for convenience.
func (s *Storage) NameNetworks(nets []types.Network) []types.Network {
	names := s.NetworkNames()
	if len(names) == 0 {
		return nets
	}
	for i := range nets {
		if c, err := canonicalCIDR(nets[i].CIDR); err == nil {
			nets[i].Name = names[c]
		}
	}
	return nets
}

// checkNetworkNames validates the network names in a restored backup the way
// SetNetworkName would, dropping blank ones.
func checkNetworkNames(names map[string]string) (map[string]string, error) {
	if len(names) == 0 {
		return nil, nil
	}
	if len(names) > maxNetworkNames {
		return nil, uerr.Newf("networkName.tooMany", "at most %d networks can be named", "max", maxNetworkNames)
	}
	out := make(map[string]string, len(names))
	for cidr, name := range names {
		c, err := canonicalCIDR(cidr)
		if err != nil {
			return nil, err
		}
		n, err := validateNetworkName(name)
		if err != nil {
			return nil, err
		}
		if n != "" {
			out[c] = n
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}
