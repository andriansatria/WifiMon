package router

import (
	"context"
	"sync"
)

// Fake is an in-memory modem for tests and for running the UI without a modem.
type Fake struct {
	mu sync.Mutex

	Devices  []Device
	Stations []Station
	SSIDs    []SSID
	Counters []Counter
	Blocked  BlockList
	LoginErr error

	Logins  int
	Logouts int
	Writes  []string
}

// NewFake returns an in-memory modem with a few SSIDs, for tests and demos.
func NewFake() *Fake {
	return &Fake{
		SSIDs: []SSID{
			{Slot: 1, Name: "Home", Enabled: true},
			{Slot: 2, Name: "Home-kids", Enabled: true},
			{Slot: 5, Name: "Home_5G", Enabled: true},
		},
		Blocked: BlockList{Blacklist: true},
	}
}

func (f *Fake) Login(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.LoginErr != nil {
		return f.LoginErr
	}
	f.Logins++
	return nil
}

func (f *Fake) Logout(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Logouts++
	return nil
}

func (f *Fake) ListDevices(context.Context) ([]Device, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Device(nil), f.Devices...), nil
}

func (f *Fake) ListStations(context.Context) ([]Station, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Station(nil), f.Stations...), nil
}

func (f *Fake) ListSSIDs(context.Context) ([]SSID, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]SSID(nil), f.SSIDs...), nil
}

func (f *Fake) ReadTraffic(context.Context) ([]Counter, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Counter(nil), f.Counters...), nil
}

func (f *Fake) GetBlockedList(context.Context) (BlockList, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.Blocked, nil
}

func (f *Fake) SetSSIDEnabled(_ context.Context, slot int, enabled bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Writes = append(f.Writes, "ssid")
	for i := range f.SSIDs {
		if f.SSIDs[i].Slot == slot {
			f.SSIDs[i].Enabled = enabled
		}
	}
	return nil
}

func (f *Fake) Block(_ context.Context, mac, label string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Writes = append(f.Writes, "block")
	f.Blocked.Enabled = true
	f.Blocked.Entries = append(f.Blocked.Entries, BlockEntry{MAC: NormalizeMAC(mac), Name: label, SSIDName: "SSID-1"})
	return nil
}

func (f *Fake) Unblock(_ context.Context, mac string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Writes = append(f.Writes, "unblock")
	kept := f.Blocked.Entries[:0]
	for _, e := range f.Blocked.Entries {
		if e.MAC != NormalizeMAC(mac) {
			kept = append(kept, e)
		}
	}
	f.Blocked.Entries = kept
	f.Blocked.Enabled = len(kept) > 0
	return nil
}

// Set replaces the modem's state under the lock.
func (f *Fake) Set(fn func(f *Fake)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f)
}
