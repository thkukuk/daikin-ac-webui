// Package devicepool wraps daikin-gomod's api.Daikin clients with the
// locking and caching a concurrent web UI needs: api.Daikin's Get*Info and
// SetControlInfo methods are not safe for concurrent use, and HTTP handlers
// need a cheap, lock-free snapshot to render on every request/poll rather
// than hitting the AC unit synchronously.
package devicepool

import (
	"context"
	"errors"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/thkukuk/daikin-ac-webui/internal/config"
	daikin "github.com/thkukuk/daikin-gomod/api"
)

// ErrNotFound is returned by Pool methods when no device matches the given id.
var ErrNotFound = errors.New("device not found")

// Snapshot is a consistent, lock-free copy of a Device's last known state,
// safe to read and render after the Device's lock has been released.
type Snapshot struct {
	Name        string
	Address     string
	LastUpdated time.Time
	Err         error

	Basic   *daikin.BasicInfo
	Control *daikin.ControlInfo
	Sensor  *daikin.SensorInfo
	Power   *daikin.PowerInfo
}

// DomID returns an HTML id-attribute-safe identifier derived from the
// device's address (which may contain dots, invalid in CSS identifiers).
func (s Snapshot) DomID() string {
	return domID(s.Address)
}

func domID(addr string) string {
	return "device-" + strings.ReplaceAll(addr, ".", "-")
}

// device is one AC unit: its api.Daikin client plus the mutex guarding it
// and the last-known state cached for reads.
type device struct {
	name    string
	address string

	mu          sync.Mutex
	client      *daikin.Daikin
	lastUpdated time.Time
	lastErr     error
}

func newDevice(name, address string) *device {
	if name == "" {
		name = address
	}
	return &device{
		name:    name,
		address: address,
		client:  &daikin.Daikin{Address: address},
	}
}

func (d *device) snapshot() Snapshot {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.snapshotLocked()
}

// snapshotLocked builds a Snapshot. Must be called with d.mu held.
func (d *device) snapshotLocked() Snapshot {
	return Snapshot{
		Name:        d.name,
		Address:     d.address,
		LastUpdated: d.lastUpdated,
		Err:         d.lastErr,
		Basic:       d.client.BasicInfo,
		Control:     d.client.ControlInfo,
		Sensor:      d.client.SensorInfo,
		Power:       d.client.PowerInfo,
	}
}

// refresh re-queries the unit's basic/control/sensor/power info, in the
// same order daikin-ac-ctrl uses. Must be called with d.mu held.
func (d *device) refreshLocked() error {
	if err := d.client.GetBasicInfo(); err != nil {
		d.lastErr = err
		return err
	}
	if err := d.client.GetControlInfo(); err != nil {
		d.lastErr = err
		return err
	}
	if err := d.client.GetSensorInfo(); err != nil {
		d.lastErr = err
		return err
	}
	if err := d.client.GetPowerInfo(); err != nil {
		d.lastErr = err
		return err
	}
	d.lastErr = nil
	d.lastUpdated = time.Now()
	return nil
}

func (d *device) refresh() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.refreshLocked(); err != nil {
		slog.Warn("refreshing device failed", "address", d.address, "error", err)
	}
}

// Pool is the set of known AC units, keyed by address.
type Pool struct {
	mu      sync.RWMutex
	devices map[string]*device
	order   []string // address order, for a stable List()
}

// New builds a Pool from cfg's statically configured devices, merged with
// any additional units found via UDP discovery when cfg.Discovery.Enabled.
func New(cfg *config.Config) (*Pool, error) {
	p := &Pool{devices: map[string]*device{}}

	for _, dc := range cfg.Devices {
		p.add(newDevice(dc.Name, dc.Address))
	}

	if cfg.Discovery.Enabled {
		if err := p.discover(cfg.Discovery.Interface); err != nil {
			slog.Warn("device discovery failed", "error", err)
		}
	}

	if len(p.devices) == 0 {
		return nil, errors.New("no devices configured and none found via discovery")
	}
	return p, nil
}

func (p *Pool) add(d *device) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.devices[d.address]; ok {
		return
	}
	p.devices[d.address] = d
	p.order = append(p.order, d.address)
}

func (p *Pool) discover(iface string) error {
	var opts []daikin.Option
	if iface != "" {
		opts = append(opts, daikin.InterfaceOption(iface))
	}
	net, err := daikin.NewNetwork(opts...)
	if err != nil {
		return err
	}
	if err := net.Discover(); err != nil {
		return err
	}
	for addr := range net.Devices {
		p.add(newDevice("", addr))
	}
	return nil
}

// Run refreshes every device every interval, until ctx is done. It also
// refreshes once immediately, so handlers don't render empty state while
// the first interval elapses.
func (p *Pool) Run(ctx context.Context, interval time.Duration) {
	p.RefreshAll()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.RefreshAll()
		}
	}
}

// RefreshAll re-queries every device's basic/control/sensor/power info.
func (p *Pool) RefreshAll() {
	for _, d := range p.snapshotDevices() {
		d.refresh()
	}
}

func (p *Pool) snapshotDevices() []*device {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make([]*device, 0, len(p.order))
	for _, addr := range p.order {
		out = append(out, p.devices[addr])
	}
	return out
}

func (p *Pool) get(id string) (*device, bool) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	d, ok := p.devices[id]
	return d, ok
}

// List returns a snapshot of every known device, in a stable order.
func (p *Pool) List() []Snapshot {
	devices := p.snapshotDevices()
	out := make([]Snapshot, 0, len(devices))
	for _, d := range devices {
		out = append(out, d.snapshot())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Get returns the snapshot for the device identified by id (its address).
func (p *Pool) Get(id string) (Snapshot, bool) {
	d, ok := p.get(id)
	if !ok {
		return Snapshot{}, false
	}
	return d.snapshot(), true
}

// ensureControlInfo makes sure d.client.ControlInfo is populated before a
// caller mutates individual fields on it, so fields it doesn't touch (e.g.
// humidity, fan louvre) keep their last known value instead of being reset
// to zero. Must be called with d.mu held.
func ensureControlInfo(d *device) error {
	if d.client.ControlInfo != nil {
		return nil
	}
	return d.client.GetControlInfo()
}

// SetPower turns the device identified by id on or off.
func (p *Pool) SetPower(id string, on bool) (Snapshot, error) {
	d, ok := p.get(id)
	if !ok {
		return Snapshot{}, ErrNotFound
	}

	d.mu.Lock()
	err := func() error {
		if err := ensureControlInfo(d); err != nil {
			return err
		}
		if on {
			d.client.ControlInfo.Power = daikin.PowerOn
		} else {
			d.client.ControlInfo.Power = daikin.PowerOff
		}
		return d.client.SetControlInfo()
	}()
	if err == nil {
		err = d.refreshLocked()
	} else {
		d.lastErr = err
	}
	snap := d.snapshotLocked()
	d.mu.Unlock()

	return snap, err
}

// Control is the set of operating parameters SetControl may change. A zero
// value field is left untouched.
type Control struct {
	Temperature string
	Mode        string
	Fan         string
}

// SetControl applies the non-empty fields of c to the device identified by id.
func (p *Pool) SetControl(id string, c Control) (Snapshot, error) {
	d, ok := p.get(id)
	if !ok {
		return Snapshot{}, ErrNotFound
	}

	d.mu.Lock()
	err := func() error {
		if err := ensureControlInfo(d); err != nil {
			return err
		}
		ci := d.client.ControlInfo
		if c.Temperature != "" {
			if err := ci.Temperature.Set(c.Temperature); err != nil {
				return err
			}
		}
		if c.Mode != "" {
			if err := ci.Mode.Decode(c.Mode); err != nil {
				return err
			}
		}
		if c.Fan != "" {
			if err := ci.Fan.Decode(c.Fan); err != nil {
				return err
			}
		}
		return d.client.SetControlInfo()
	}()
	if err == nil {
		err = d.refreshLocked()
	} else {
		d.lastErr = err
	}
	snap := d.snapshotLocked()
	d.mu.Unlock()

	return snap, err
}
