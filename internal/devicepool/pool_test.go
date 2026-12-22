package devicepool

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	daikin "github.com/thkukuk/daikin-gomod/api"
	"github.com/thkukuk/daikin-ac-webui/internal/config"
)

// fakeUnit stubs a Daikin unit's HTTP/CSV API well enough to exercise Pool's
// refresh and control round-trips without a real device.
type fakeUnit struct {
	mu                  sync.Mutex
	pow, mode, fan      string
	stemp               string
	setControlInfoCalls int
}

func newFakeUnit() *fakeUnit {
	return &fakeUnit{pow: "0", mode: "3", fan: "A", stemp: "22.0"}
}

func (f *fakeUnit) server() *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/common/basic_info", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "ret=OK,name=Test,ver=1_0_0,rev=0,type=aircon")
	})
	mux.HandleFunc("/aircon/get_control_info", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		fmt.Fprintf(w, "ret=OK,pow=%s,mode=%s,stemp=%s,shum=0,f_rate=%s,f_dir=0",
			f.pow, f.mode, f.stemp, f.fan)
	})
	mux.HandleFunc("/aircon/get_sensor_info", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "ret=OK,htemp=24.0,otemp=10.0,hhum=50")
	})
	mux.HandleFunc("/aircon/get_day_power_ex", func(w http.ResponseWriter, r *http.Request) {
		zeros := strings.Repeat("0/", 23) + "0"
		fmt.Fprintf(w, "ret=OK,curr_day_heat=%s,curr_day_cool=%s", zeros, zeros)
	})
	mux.HandleFunc("/aircon/set_control_info", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		f.mu.Lock()
		f.pow = q.Get("pow")
		f.mode = q.Get("mode")
		f.fan = q.Get("f_rate")
		f.stemp = q.Get("stemp")
		f.setControlInfoCalls++
		f.mu.Unlock()
		fmt.Fprint(w, "ret=OK")
	})
	return httptest.NewServer(mux)
}

func newTestPool(t *testing.T, addr string) *Pool {
	t.Helper()
	cfg := &config.Config{
		Devices:   []config.Device{{Name: "Test Unit", Address: addr}},
		Discovery: config.Discovery{Enabled: false},
	}
	pool, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return pool
}

func mustHostPort(t *testing.T, rawURL string) string {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("parsing %q: %v", rawURL, err)
	}
	return u.Host
}

func TestRefreshAllPopulatesSnapshot(t *testing.T) {
	unit := newFakeUnit()
	srv := unit.server()
	defer srv.Close()

	pool := newTestPool(t, mustHostPort(t, srv.URL))
	pool.RefreshAll()

	snaps := pool.List()
	if len(snaps) != 1 {
		t.Fatalf("got %d devices, want 1", len(snaps))
	}
	snap := snaps[0]
	if snap.Err != nil {
		t.Fatalf("unexpected error: %v", snap.Err)
	}
	if snap.Name != "Test Unit" {
		t.Errorf("Name = %q, want %q", snap.Name, "Test Unit")
	}
	if got := snap.Control.Power.String(); got != "Off" {
		t.Errorf("Power = %q, want Off", got)
	}
	if got := snap.Sensor.HomeTemperature.String(); got != "24.0" {
		t.Errorf("HomeTemperature = %q, want 24.0", got)
	}
}

func TestSetPowerAndGet(t *testing.T) {
	unit := newFakeUnit()
	srv := unit.server()
	defer srv.Close()

	pool := newTestPool(t, mustHostPort(t, srv.URL))
	pool.RefreshAll()
	addr := pool.List()[0].Address

	snap, err := pool.SetPower(addr, true)
	if err != nil {
		t.Fatalf("SetPower: %v", err)
	}
	if got := snap.Control.Power.String(); got != "On" {
		t.Errorf("Power = %q, want On", got)
	}

	// Get() must reflect the same state without talking to the device again.
	cached, ok := pool.Get(addr)
	if !ok {
		t.Fatalf("Get(%q): not found", addr)
	}
	if got := cached.Control.Power.String(); got != "On" {
		t.Errorf("cached Power = %q, want On", got)
	}
}

func TestSetControlAppliesOnlyGivenFields(t *testing.T) {
	unit := newFakeUnit()
	srv := unit.server()
	defer srv.Close()

	pool := newTestPool(t, mustHostPort(t, srv.URL))
	pool.RefreshAll()
	addr := pool.List()[0].Address

	snap, err := pool.SetControl(addr, Control{Temperature: "26.0"})
	if err != nil {
		t.Fatalf("SetControl: %v", err)
	}
	if got := snap.Control.Temperature.String(); got != "26.0" {
		t.Errorf("Temperature = %q, want 26.0", got)
	}
	// Mode/fan weren't touched, so they must keep their previous value.
	if got := snap.Control.Mode.String(); got != "Cool" {
		t.Errorf("Mode = %q, want Cool (unchanged)", got)
	}
	if got := snap.Control.Fan.String(); got != "Auto" {
		t.Errorf("Fan = %q, want Auto (unchanged)", got)
	}

	snap, err = pool.SetControl(addr, Control{Mode: fmt.Sprint(int(daikin.ModeHeat))})
	if err != nil {
		t.Fatalf("SetControl: %v", err)
	}
	if got := snap.Control.Mode.String(); got != "Heat" {
		t.Errorf("Mode = %q, want Heat", got)
	}
	if got := snap.Control.Temperature.String(); got != "26.0" {
		t.Errorf("Temperature = %q, want 26.0 (unchanged)", got)
	}
}

func TestSetPowerUnknownDevice(t *testing.T) {
	pool := newTestPool(t, "127.0.0.1:1")
	if _, err := pool.SetPower("no-such-device", true); err != ErrNotFound {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}
