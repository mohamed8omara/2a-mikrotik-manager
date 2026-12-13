package mikrotik

import "context"

// Info describes the device the program is talking to.
type Info struct {
	Mode        string `json:"mode"`         // "router" or "mock"
	Identity    string `json:"identity"`
	Version     string `json:"version"`
	BoardName   string `json:"board_name"`
	Uptime      string `json:"uptime"`
	Transport   string `json:"transport"`    // e.g. "api-ssl :8729 (CA verified)"
	VerifiedBy  string `json:"verified_by"`  // how the certificate was checked
	Address     string `json:"address"`
	HotspotUsers int   `json:"hotspot_users"`
}

// HotspotUser is one hotspot account as it exists on the router.
type HotspotUser struct {
	Name            string `json:"name"`
	Password        string `json:"password"`
	Profile         string `json:"profile"`
	LimitBytesTotal int64  `json:"limit_bytes_total"`
	LimitUptime     string `json:"limit_uptime"`
	Comment         string `json:"comment"`
	Disabled        bool   `json:"disabled"`
	// counters kept by the router for this user
	BytesIn  int64  `json:"bytes_in"`
	BytesOut int64  `json:"bytes_out"`
	Uptime   string `json:"uptime"`
}

// Used returns the traffic this card has consumed so far.
func (u HotspotUser) Used() int64 { return u.BytesIn + u.BytesOut }

// UsageSimulator is implemented by the mock router only: it fabricates traffic
// so the dashboard can be exercised without hardware.
type UsageSimulator interface {
	SimulateUsage() error
}

// ActiveSession is one currently connected client.
type ActiveSession struct {
	User     string `json:"user"`
	Address  string `json:"address"`
	MAC      string `json:"mac"`
	Uptime   string `json:"uptime"`
	BytesIn  int64  `json:"bytes_in"`
	BytesOut int64  `json:"bytes_out"`
	Profile  string `json:"profile"`
}

// Router is the contract the app uses. Both the real RouterOS client and the
// mock implement it, so the rest of the program does not know the difference.
type Router interface {
	Mode() string
	Test(ctx context.Context) (*Info, error)
	EnsureProfile(ctx context.Context, name, rateLimit string) error
	AddUser(ctx context.Context, u HotspotUser) error
	ListUsers(ctx context.Context) ([]HotspotUser, error)
	RemoveUser(ctx context.Context, name string) error
	SetUserDisabled(ctx context.Context, name string, disabled bool) error
	SetUserLimits(ctx context.Context, name string, limitBytes int64, limitUptime string) error
	ActiveSessions(ctx context.Context) ([]ActiveSession, error)
	Close() error
}
