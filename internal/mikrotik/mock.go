package mikrotik

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// Mock is a stand-in for a real RouterOS device. It keeps hotspot users in a
// JSON file so the whole card workflow (generate, print, list, disable,
// remove) can be exercised without any router on the network.
type Mock struct {
	mu    sync.Mutex
	path  string
	state mockState
}

type mockState struct {
	Profiles map[string]string `json:"profiles"`
	Users    []mockUser        `json:"users"`
}

// mockUser adds the "currently online" flag the real device keeps elsewhere.
type mockUser struct {
	HotspotUser
	Active bool `json:"active"`
}

// NewMock loads (or creates) the mock router state file.
func NewMock(path string) (*Mock, error) {
	m := &Mock{path: path, state: mockState{Profiles: map[string]string{}}}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(b, &m.state); err != nil {
			return nil, fmt.Errorf("ملف وضع التجربة تالف (%s): %w", path, err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if m.state.Profiles == nil {
		m.state.Profiles = map[string]string{}
	}
	return m, nil
}

func (m *Mock) save() error {
	b, err := json.MarshalIndent(m.state, "", "  ")
	if err != nil {
		return err
	}
	tmp := m.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, m.path)
}

func (m *Mock) Mode() string { return "mock" }

func (m *Mock) Test(ctx context.Context) (*Info, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return &Info{
		Mode:         "mock",
		Identity:     "2A-Mock",
		Version:      "6.48.6 (mock)",
		BoardName:    "وضع تجربة — مفيش راوتر حقيقي",
		Uptime:       "1h02m",
		Transport:    "mock",
		VerifiedBy:   "وضع تجربة: مفيش اتصال شبكة",
		Address:      m.path,
		HotspotUsers: len(m.state.Users),
	}, nil
}

func (m *Mock) EnsureProfile(ctx context.Context, name, rateLimit string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.state.Profiles[name]; !ok {
		m.state.Profiles[name] = rateLimit
		return m.save()
	}
	if rateLimit != "" {
		m.state.Profiles[name] = rateLimit
		return m.save()
	}
	return nil
}

func (m *Mock) AddUser(ctx context.Context, u HotspotUser) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.state.Users {
		if existing.Name == u.Name {
			return fmt.Errorf("الكارت %s موجود بالفعل على الراوتر", u.Name)
		}
	}
	m.state.Users = append(m.state.Users, mockUser{HotspotUser: u})
	return m.save()
}

func (m *Mock) ListUsers(ctx context.Context) ([]HotspotUser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]HotspotUser, 0, len(m.state.Users))
	for _, u := range m.state.Users {
		out = append(out, u.HotspotUser)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (m *Mock) RemoveUser(ctx context.Context, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, u := range m.state.Users {
		if u.Name == name {
			m.state.Users = append(m.state.Users[:i], m.state.Users[i+1:]...)
			return m.save()
		}
	}
	return fmt.Errorf("الكارت %s غير موجود على الراوتر", name)
}

func (m *Mock) SetUserDisabled(ctx context.Context, name string, disabled bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.state.Users {
		if m.state.Users[i].Name == name {
			m.state.Users[i].Disabled = disabled
			return m.save()
		}
	}
	return fmt.Errorf("الكارت %s غير موجود على الراوتر", name)
}

func (m *Mock) ActiveSessions(ctx context.Context) ([]ActiveSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []ActiveSession{}
	for _, u := range m.state.Users {
		if !u.Active {
			continue
		}
		out = append(out, ActiveSession{
			User:     u.Name,
			Address:  "10.5.50." + itoa(int(u.BytesIn%200)+10),
			MAC:      "02:00:00:" + hex2(int(u.BytesOut%250)) + ":" + hex2(int(u.BytesIn%250)) + ":01",
			Uptime:   u.Uptime,
			BytesIn:  u.BytesIn,
			BytesOut: u.BytesOut,
			Profile:  u.Profile,
		})
	}
	return out, nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func hex2(n int) string {
	const hexdigits = "0123456789abcdef"
	return string([]byte{hexdigits[(n/16)%16], hexdigits[n%16]})
}

// SetUserLimits rewrites the limits of one card in the mock device.
func (m *Mock) SetUserLimits(ctx context.Context, name string, limitBytes int64, limitUptime string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.state.Users {
		if m.state.Users[i].Name == name {
			if limitBytes > 0 {
				m.state.Users[i].LimitBytesTotal = limitBytes
			}
			if limitUptime != "" {
				m.state.Users[i].LimitUptime = limitUptime
			}
			return m.save()
		}
	}
	return fmt.Errorf("الكارت %s غير موجود على الراوتر", name)
}

// SimulateUsage fabricates traffic for the dashboard demo: a few cards get
// random usage, one of them goes online.
func (m *Mock) SimulateUsage() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.state.Users) == 0 {
		return errors.New("مفيش كروت في وضع التجربة تحاكي عليها")
	}
	for i := range m.state.Users {
		u := &m.state.Users[i]
		if u.LimitBytesTotal == 0 {
			continue
		}
		// deterministic spread: every third card gets usage
		if i%3 != 0 {
			continue
		}
		used := u.LimitBytesTotal / int64(2+i%4)
		u.BytesIn = used * 3 / 4
		u.BytesOut = used - u.BytesIn
		u.Uptime = fmt.Sprintf("%dh%02dm", 1+i%3, (i*7)%60)
		u.Active = i%2 == 0
	}
	return m.save()
}

func (m *Mock) Close() error { return nil }
